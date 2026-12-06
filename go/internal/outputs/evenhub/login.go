package evenhub

// The plugin's sign-in (D108): the web app's code from the bot, or a link that opens the bot. Either gives the page a
// session of its own, which the widget then reads from the same storage as the key.
//
//	POST /evenhub/login/send              the bot sends the owner a code (the web app's: one code at a time)
//	POST /evenhub/login/code  {"code"}    the code for a session: {"key": token}
//	POST /evenhub/login/link              a link to the bot: {"url", "wait"}
//	GET  /evenhub/login/wait?wait=…       {"state": "waiting" | "done" | "expired"}, with "key" once when done
//
// A link is two secrets. Its id goes to Telegram as the start parameter (t.me/<bot>?start=g2-<id>) and stays in the
// chat, where it may be forwarded; the wait secret stays in the page, and only it takes the session, once. The owner's
// /start with the id makes the session (Approve); anyone else's is not answered by the bot at all.
//
// The sessions are the web app's (its list of devices shows and ends them) under one device name, web.GlassesDevice:
// the web app refuses them as a cookie, the hub takes only them, so a token kept in the Even app reads the plugin's
// routes and nothing else.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/IvanIkra/infomaster/go/internal/httpx"
)

// StartPrefix marks the bot's start parameter of a link.
const StartPrefix = "g2-"

const (
	LinkTTL      = 600 // seconds a link waits for the owner
	LinksPending = 8   // links waiting at once: the route is public
	LinksPerHour = 30
)

// LoginError is a refusal of the sign-in with its status and its text in the asked language.
type LoginError struct {
	Status int
	Text   string
}

func (e *LoginError) Error() string { return e.Text }

// Login is the sign-in's state. Its functions are the web app's (internal/app wires them); nil ones turn a way off.
type Login struct {
	// Send has the bot send the owner a code.
	Send func(ctx context.Context) error
	// Check is a session's token for the code, the session the glasses'.
	Check func(code any) (string, error)
	// Start makes a session of the glasses; its token.
	Start func() (string, error)
	// Valid is whether a token is a live session of the glasses.
	Valid func(token string) (bool, error)
	// Bot is the bot's username, "" while it is not running.
	Bot     func() string
	Seconds func() float64

	mu    sync.Mutex
	links map[string]*link // by the id in the start parameter
	made  []float64        // when links were made, the last hour
}

type link struct {
	wait    string
	expires float64
	token   string // the session, once the owner started the bot
}

func secret() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil // [A-Za-z0-9_-], 22 characters: a start parameter's alphabet
}

// prune drops the expired links; the lock is held.
func (l *Login) prune(now float64) {
	for id, k := range l.links {
		if now >= k.expires {
			delete(l.links, id)
		}
	}
	hour := l.made[:0]
	for _, at := range l.made {
		if now-at < 3600 {
			hour = append(hour, at)
		}
	}
	l.made = hour
}

// NewLink is a link's id and its wait secret; a *LoginError when too many are made or waiting.
func (l *Login) NewLink(lang string) (id, wait string, err error) {
	w := loginWords(lang)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Seconds()
	l.prune(now)
	if len(l.links) >= LinksPending || len(l.made) >= LinksPerHour {
		return "", "", &LoginError{http.StatusTooManyRequests, w.tooMany}
	}
	if id, err = secret(); err != nil {
		return "", "", err
	}
	if wait, err = secret(); err != nil {
		return "", "", err
	}
	if l.links == nil {
		l.links = map[string]*link{}
	}
	l.links[id] = &link{wait: wait, expires: now + LinkTTL}
	l.made = append(l.made, now)
	return id, wait, nil
}

// Approve is the owner's /start with a link's id: the link gets a session. False for an unknown, expired or used id.
func (l *Login) Approve(id string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(l.Seconds())
	k := l.links[id]
	if k == nil || k.token != "" || l.Start == nil {
		return false, nil
	}
	token, err := l.Start()
	if err != nil {
		return false, err
	}
	k.token = token
	return true, nil
}

// Wait is a link's state for its wait secret: "waiting", "done" with the token (once: the link is gone after), or
// "expired" for anything else.
func (l *Login) Wait(wait string) (state, token string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(l.Seconds())
	for id, k := range l.links {
		if wait != "" && same(wait, k.wait) {
			if k.token == "" {
				return "waiting", ""
			}
			delete(l.links, id)
			return "done", k.token
		}
	}
	return "expired", ""
}

type loginText struct{ tooMany, noBot, noCode string }

func loginWords(lang string) loginText {
	if lang == "ru" {
		return loginText{"Слишком много ссылок для входа: попробуйте позже.", "Бот не запущен.", "Введите код."}
	}
	return loginText{"Too many sign-in links for now: try again later.", "The bot is not running.", "Type the code."}
}

// --- the routes --------------------------------------------------------------------------------------------

func (h *Hub) loginRoutes(mux *http.ServeMux) {
	if h.Login == nil {
		return
	}
	mux.HandleFunc("POST /evenhub/login/send", h.loginSend)
	mux.HandleFunc("POST /evenhub/login/code", h.loginCode)
	mux.HandleFunc("POST /evenhub/login/link", h.loginLink)
	mux.HandleFunc("GET /evenhub/login/wait", h.loginWait)
	for _, path := range []string{"/evenhub/login/send", "/evenhub/login/code", "/evenhub/login/link", "/evenhub/login/wait"} {
		mux.HandleFunc("OPTIONS "+path, h.preflight)
	}
}

// signedIn writes a sign-in's answer: the value, a *LoginError with its status, any other failure as 503.
func signedIn(w http.ResponseWriter, value any, err error) {
	var refused *LoginError
	switch {
	case errors.As(err, &refused):
		writeJSON(w, refused.Status, map[string]string{"error": refused.Text})
	case err != nil:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
	default:
		writeJSON(w, http.StatusOK, value)
	}
}

func (h *Hub) loginSend(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if h.Login.Send == nil {
		signedIn(w, nil, &LoginError{http.StatusServiceUnavailable, loginWords(h.langOf(r)).noBot})
		return
	}
	err := h.Login.Send(r.Context())
	signedIn(w, map[string]bool{"sent": true}, err)
}

func (h *Hub) loginCode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	value, err := httpx.ReadJSON(r, 1024)
	data, _ := value.(map[string]any)
	if err != nil || data == nil || h.Login.Check == nil {
		signedIn(w, nil, &LoginError{http.StatusBadRequest, loginWords(h.langOf(r)).noCode})
		return
	}
	token, err := h.Login.Check(data["code"])
	signedIn(w, map[string]string{"key": token}, err)
}

func (h *Hub) loginLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	lang := h.langOf(r)
	bot := ""
	if h.Login.Bot != nil {
		bot = strings.TrimPrefix(h.Login.Bot(), "@")
	}
	if bot == "" || h.Login.Start == nil {
		signedIn(w, nil, &LoginError{http.StatusServiceUnavailable, loginWords(lang).noBot})
		return
	}
	id, wait, err := h.Login.NewLink(lang)
	signedIn(w, map[string]string{"url": "https://t.me/" + bot + "?start=" + StartPrefix + id, "wait": wait}, err)
}

func (h *Hub) loginWait(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	state, token := h.Login.Wait(r.URL.Query().Get("wait"))
	out := map[string]string{"state": state}
	if token != "" {
		out["key"] = token
	}
	writeJSON(w, http.StatusOK, out)
}
