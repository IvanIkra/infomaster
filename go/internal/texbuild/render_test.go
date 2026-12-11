package texbuild

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pngBytes is a w x h picture: plain white, or noise (what a photograph's PNG weighs).
func pngBytes(t *testing.T, w, h int, noise bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(1))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{255, 255, 255, 255}
			if noise {
				c = color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// fakeRenderer is a mutool stand-in: the file has three pages; a PDF with "BROKEN" fails, "SLOW" sleeps, "BIG"
// draws a noisy page at 130 dpi and a plain one at less. Each call's resolution and range are logged in calls.
func fakeRenderer(t *testing.T) (Renderer, string) {
	t.Helper()
	dir := t.TempDir()
	small, big := filepath.Join(dir, "small.png"), filepath.Join(dir, "big.png")
	if err := os.WriteFile(small, pngBytes(t, 8, 8, false), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(big, pngBytes(t, 700, 700, true), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(dir, "calls")
	script := filepath.Join(dir, "mutool")
	body := `#!/bin/sh
pat=; dpi=; edge=; space=; pdf=; range=
while [ $# -gt 0 ]; do
  case "$1" in
    -o) pat=$2; shift 2;;
    -r) dpi=$2; shift 2;;
    -w|-h) edge=$2; shift 2;;
    -c) space=$2; shift 2;;
    -q) shift;;
    *) if [ -z "$pdf" ]; then pdf=$1; else range=$1; fi; shift;;
  esac
done
echo "$dpi $range $edge $space $(env | grep -c '^SECRET=')" >> ` + calls + `
grep -q BROKEN "$pdf" && { echo "error: cannot open document" >&2; exit 1; }
grep -q SLOW "$pdf" && sleep 2
src=` + small + `
if grep -q BIG "$pdf" && [ "$dpi" = 130 ]; then src=` + big + `; fi
n=${range%-*}; to=${range#*-}
while [ "$n" -le "$to" ]; do
  [ "$n" -le 3 ] && cp "$src" "$(printf "$pat" "$n")"
  n=$((n+1))
done
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return Renderer{Command: []string{script}, WorkDir: dir}, calls
}

func readCalls(t *testing.T, path string) []string {
	data, _ := os.ReadFile(path)
	os.Remove(path)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func noJobDirs(t *testing.T, rd Renderer) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(rd.WorkDir, "render-*")); len(left) != 0 {
		t.Fatalf("render directories left: %v", left)
	}
}

func TestRender(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	t.Setenv("SECRET", "x")
	rd, calls := fakeRenderer(t)
	ctx := context.Background()

	got, err := rd.Render(ctx, strings.NewReader("%PDF- plain"), 2, 3)
	if err != nil || len(got.Pages) != 2 || got.Pages[0].Page != 2 || got.Pages[1].Page != 3 ||
		got.Pages[0].Media != "image/png" || !bytes.HasPrefix(got.Pages[0].Data, []byte("\x89PNG")) {
		t.Fatalf("plain: %+v %v", got, err)
	}
	// the resolution, the page range, the size cap, the colour space; none of the service's environment
	if c := readCalls(t, calls); len(c) != 1 || c[0] != fmt.Sprintf("%d 2-3 %d rgb 0", RenderDPI, RenderEdge) {
		t.Fatalf("arguments: %q", c)
	}
	noJobDirs(t, rd)

	// the pages the file has are drawn, the rest is left
	got, err = rd.Render(ctx, strings.NewReader("%PDF- plain"), 3, 4)
	if err != nil || len(got.Pages) != 1 || got.Pages[0].Page != 3 {
		t.Fatalf("past the end: %+v %v", got, err)
	}
	var failed *Failure
	if _, err = rd.Render(ctx, strings.NewReader("%PDF- plain"), 4, 5); !errors.As(err, &failed) ||
		!strings.Contains(failed.Log, "none of the pages") {
		t.Fatalf("none: %v", err)
	}

	for _, r := range [][2]int{{0, 1}, {3, 2}, {1, MaxRenderPages + 1}} {
		if _, err := rd.Render(ctx, strings.NewReader("x"), r[0], r[1]); !errors.Is(err, ErrPages) {
			t.Fatalf("range %v: %v", r, err)
		}
	}
	if _, err := rd.Render(ctx, strings.NewReader("BROKEN"), 1, 1); !errors.As(err, &failed) ||
		!strings.Contains(failed.Log, "cannot open document") {
		t.Fatalf("broken: %v", err)
	}
	slow := rd
	slow.Timeout = 300 * time.Millisecond
	if _, err := slow.Render(ctx, strings.NewReader("SLOW"), 1, 1); !errors.As(err, &failed) ||
		!strings.Contains(failed.Log, "stopped") {
		t.Fatalf("slow: %v", err)
	}
	if _, err := (Renderer{Command: []string{"/no/such/mutool"}}).Render(ctx, strings.NewReader("x"), 1, 1); !errors.Is(err, ErrNoRenderer) {
		t.Fatalf("no renderer: %v", err)
	}
	if got := program([]string{"nice", "-n", "10", "mutool", "draw"}); got != "mutool" {
		t.Fatalf("program: %q", got)
	}
	noJobDirs(t, rd)
}

// A photographic page goes as a JPEG, a page over the limit is drawn again at a lower resolution, and the pictures
// of a call are held to a total.
func TestRenderSizes(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	rd, calls := fakeRenderer(t)
	ctx := context.Background()

	got, err := rd.Render(ctx, strings.NewReader("BIG"), 1, 1)
	if err != nil || got.Pages[0].Media != "image/jpeg" || !bytes.HasPrefix(got.Pages[0].Data, []byte("\xff\xd8")) {
		t.Fatalf("jpeg: %v", err)
	}
	if _, err := rd.Render(ctx, strings.NewReader("plain"), 1, 1); err != nil {
		t.Fatal(err)
	}
	readCalls(t, calls)

	// a page whose picture stays over the limit is drawn at 100, then 72, then refused
	rd.MaxImage = 10 << 10
	got, err = rd.Render(ctx, strings.NewReader("BIG"), 2, 2)
	if err != nil || got.Pages[0].Media != "image/png" || len(got.Pages[0].Data) > rd.MaxImage {
		t.Fatalf("lower: %+v %v", got, err)
	}
	c := strings.Join(readCalls(t, calls), "|")
	if !strings.Contains(c, "130 2-2 ") || !strings.Contains(c, "100 2-2 ") {
		t.Fatalf("calls: %s", c)
	}
	rd.MaxImage = 10
	var failed *Failure
	if _, err := rd.Render(ctx, strings.NewReader("BIG"), 2, 2); !errors.As(err, &failed) ||
		!strings.Contains(failed.Log, "over 10 bytes") {
		t.Fatalf("too big: %v", err)
	}
	if c := strings.Join(readCalls(t, calls), "|"); !strings.Contains(c, "72 2-2 ") {
		t.Fatalf("calls: %s", c)
	}

	// the total: the pages that do not fit are named
	rd.MaxImage = 0
	plain := len(pngBytes(t, 8, 8, false))
	rd.MaxTotal = plain*2 + 1
	got, err = rd.Render(ctx, strings.NewReader("plain"), 1, 3)
	if err != nil || len(got.Pages) != 2 || fmt.Sprint(got.LeftOut) != "[3]" {
		t.Fatalf("total: %+v %v", got, err)
	}
	noJobDirs(t, rd)
}

func TestRenderHandlerAndClient(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	rd, _ := fakeRenderer(t)
	server := httptest.NewServer(HandlerWith(Compiler{}, rd))
	defer server.Close()
	client := NewClient(server.URL)
	path := filepath.Join(t.TempDir(), "a.pdf")
	write := func(body string) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()

	write("%PDF- plain")
	got, err := client.Render(ctx, path, 1, 2)
	if err != nil || len(got.Pages) != 2 || got.Pages[1].Page != 2 || !bytes.HasPrefix(got.Pages[1].Data, []byte("\x89PNG")) {
		t.Fatalf("render: %+v %v", got, err)
	}
	write("BROKEN")
	var failed *Failure
	if _, err := client.Render(ctx, path, 1, 1); !errors.As(err, &failed) || !strings.Contains(failed.Log, "cannot open") {
		t.Fatalf("broken: %v", err)
	}
	resp, err := http.Post(server.URL+"/render?from=1&to=9", "application/pdf", strings.NewReader("x"))
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("too many pages: %v %v", resp, err)
	}
	resp, err = http.Post(server.URL+"/render", "application/pdf", strings.NewReader("x"))
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("no pages: %v %v", resp, err)
	}
	if _, err := client.Render(ctx, filepath.Join(t.TempDir(), "none.pdf"), 1, 1); err == nil {
		t.Fatal("a file that is not there")
	}

	// one render at a time, and a build does not stand in its way
	write("SLOW")
	done := make(chan error)
	go func() { _, err := client.Render(ctx, path, 1, 1); done <- err }()
	time.Sleep(500 * time.Millisecond)
	write("plain")
	if _, err := client.Render(ctx, path, 1, 1); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("busy: %v", err)
	}
	<-done

	// an image without mutool, and a builder that has no such route
	none := httptest.NewServer(HandlerWith(Compiler{}, Renderer{Command: []string{"/no/such/mutool"}}))
	defer none.Close()
	if _, err := NewClient(none.URL).Render(ctx, path, 1, 1); err == nil || !strings.Contains(err.Error(), "mupdf-tools") {
		t.Fatalf("no mutool: %v", err)
	}
	old := httptest.NewServer(http.NotFoundHandler())
	defer old.Close()
	if _, err := NewClient(old.URL).Render(ctx, path, 1, 1); err == nil || !strings.Contains(err.Error(), "older") {
		t.Fatalf("old builder: %v", err)
	}
	if _, err := NewClient("http://127.0.0.1:1").Render(ctx, path, 1, 1); err == nil || !strings.Contains(err.Error(), "not reachable") {
		t.Fatalf("gone: %v", err)
	}
	noJobDirs(t, rd)
}

// With mutool installed, a page of a real PDF is drawn.
func TestRealMutool(t *testing.T) {
	if _, err := exec.LookPath("mutool"); err != nil {
		t.Skip("no mutool")
	}
	pdf := "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]>>endobj\ntrailer<</Root 1 0 R/Size 4>>\n%%EOF\n"
	got, err := Renderer{WorkDir: t.TempDir(), Command: []string{"mutool", "draw"}}.Render(context.Background(),
		strings.NewReader(pdf), 1, 1)
	if err != nil || len(got.Pages) != 1 || !bytes.HasPrefix(got.Pages[0].Data, []byte("\x89PNG")) {
		t.Fatalf("real: %+v %v", got, err)
	}
}
