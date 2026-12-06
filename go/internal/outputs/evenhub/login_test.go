package evenhub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// fakeAuth stands in for the web app's sessions: tokens it made are valid until ended.
type fakeAuth struct {
	sessions map[string]bool
	sent     int
	n        int
}

func (f *fakeAuth) start() (string, error) {
	f.n++
	token := "glasses-token-" + string(rune('a'+f.n))
	f.sessions[token] = true
	return token, nil
}

func loginRig(t *testing.T) (*rig, *fakeAuth, *float64) {
	t.Helper()
	r := newRig(t)
	auth := &fakeAuth{sessions: map[string]bool{}}
	now := 1000.0
	r.hub.Login = &Login{
		Send: func(context.Context) error { auth.sent++; return nil },
		Check: func(code any) (string, error) {
			if code != "123456" {
				return "", &LoginError{Status: 400, Text: "Wrong code."}
			}
			return auth.start()
		},
		Start:   auth.start,
		Valid:   func(token string) (bool, error) { return auth.sessions[token], nil },
		Bot:     func() string { return "example_test_bot" },
		Seconds: func() float64 { return now },
	}
	r.mux = http.NewServeMux()
	r.hub.Routes(r.mux)
	return r, auth, &now
}

func decodeMap(t *testing.T, body string) map[string]string {
	t.Helper()
	var out map[string]string
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return out
}

func TestLoginByCode(t *testing.T) {
	r, auth, _ := loginRig(t)
	if rec := r.do("POST", "/evenhub/login/send", "", ""); rec.Code != 200 || auth.sent != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := r.do("POST", "/evenhub/login/code", "", `{"code":"000000"}`); rec.Code != 400 ||
		decodeMap(t, rec.Body.String())["error"] != "Wrong code." {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := r.do("POST", "/evenhub/login/code", "", `not json`); rec.Code != 400 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec := r.do("POST", "/evenhub/login/code", "", `{"code":"123456"}`)
	token := decodeMap(t, rec.Body.String())["key"]
	if rec.Code != 200 || token == "" || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// the session reads every route the key does; an ended one none
	for _, target := range []string{"/evenhub/widget", "/evenhub/deadlines", "/evenhub/home"} {
		if rec := r.do("GET", target+"?lang=en&key="+token, serial, ""); rec.Code != 200 {
			t.Errorf("%s: %d", target, rec.Code)
		}
	}
	auth.sessions[token] = false
	if rec := r.do("GET", "/evenhub/widget?key="+token, serial, ""); rec.Code != 401 {
		t.Errorf("ended: %d", rec.Code)
	}
	if rec := r.do("OPTIONS", "/evenhub/login/code", "", ""); rec.Code != 204 {
		t.Errorf("preflight: %d", rec.Code)
	}
}

func TestLoginByLink(t *testing.T) {
	r, _, now := loginRig(t)
	rec := r.do("POST", "/evenhub/login/link?lang=en", "", "")
	out := decodeMap(t, rec.Body.String())
	link, err := url.Parse(out["url"])
	if rec.Code != 200 || err != nil || link.Host != "t.me" || link.Path != "/example_test_bot" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	param := link.Query().Get("start")
	// Telegram takes a start parameter of at most 64 characters of [A-Za-z0-9_-]
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`).MatchString(param) || !strings.HasPrefix(param, StartPrefix) {
		t.Fatalf("start %q", param)
	}
	id, wait := strings.TrimPrefix(param, StartPrefix), out["wait"]
	if wait == "" || wait == id || strings.Contains(out["url"], wait) {
		t.Fatalf("the wait secret must not be in the link: %v", out)
	}
	state := func(w string) map[string]string {
		return decodeMap(t, r.do("GET", "/evenhub/login/wait?wait="+w, "", "").Body.String())
	}
	if got := state(wait); got["state"] != "waiting" || got["key"] != "" {
		t.Fatal(got)
	}
	// the id from the chat does not take the session; only the wait secret does
	if got := state(id); got["state"] != "expired" {
		t.Fatal(got)
	}
	if ok, err := r.hub.Login.Approve(id); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := r.hub.Login.Approve(id); ok {
		t.Fatal("a link approved twice")
	}
	got := state(wait)
	if got["state"] != "done" || got["key"] == "" {
		t.Fatal(got)
	}
	if rec := r.do("GET", "/evenhub/widget?key="+got["key"], serial, ""); rec.Code != 200 {
		t.Fatalf("the link's session: %d", rec.Code)
	}
	if again := state(wait); again["state"] != "expired" || again["key"] != "" {
		t.Fatalf("the session is given once: %v", again)
	}
	// a link waits LinkTTL seconds
	_, late, _ := r.hub.Login.NewLink("en")
	lateID := ""
	for k, v := range r.hub.Login.links {
		if v.wait == late {
			lateID = k
		}
	}
	*now += LinkTTL
	if ok, _ := r.hub.Login.Approve(lateID); ok || state(late)["state"] != "expired" {
		t.Fatal("an expired link approved")
	}
}

func TestLoginLinkLimits(t *testing.T) {
	r, _, now := loginRig(t)
	for i := 0; i < LinksPending; i++ {
		if rec := r.do("POST", "/evenhub/login/link", "", ""); rec.Code != 200 {
			t.Fatalf("%d: %d", i, rec.Code)
		}
	}
	if rec := r.do("POST", "/evenhub/login/link?lang=en", "", ""); rec.Code != 429 {
		t.Fatalf("pending: %d", rec.Code)
	}
	// the waiting ones expire, the hour's count stays: 8 + 8 + 8 + 6 links in 30 minutes, then none
	made := LinksPending
	for made < LinksPerHour {
		*now += LinkTTL
		for i := 0; i < LinksPending && made < LinksPerHour; i++ {
			if rec := r.do("POST", "/evenhub/login/link", "", ""); rec.Code != 200 {
				t.Fatalf("%d: %d", made, rec.Code)
			}
			made++
		}
	}
	if rec := r.do("POST", "/evenhub/login/link", "", ""); rec.Code != 429 {
		t.Fatalf("hourly: %d", rec.Code)
	}
	// no bot: no link
	r.hub.Login.Bot = func() string { return "" }
	if rec := r.do("POST", "/evenhub/login/link", "", ""); rec.Code != 503 {
		t.Fatalf("no bot: %d", rec.Code)
	}
}

func TestKeyStillWorksBesideTheLogin(t *testing.T) {
	r, _, _ := loginRig(t)
	if rec := r.do("GET", "/evenhub/widget?key="+key, serial, ""); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if rec := r.do("GET", "/evenhub/widget?key=glasses-token-x", serial, ""); rec.Code != 401 {
		t.Fatal(rec.Code)
	}
}
