package texbuild

// Pages of a PDF as pictures (D118): the connector gives Claude a PDF's text, and a scan or a page of formulas has
// none worth reading, so the builder's container also draws pages with MuPDF's `mutool draw` (Alpine's mupdf-tools,
// added to the image by `ADD="mupdf-tools" scripts/tex-image.sh`). It is the same boundary as the TeX build: the
// service never opens an untrusted PDF with a C renderer in its own process (D79); the container has no data, no
// secrets, no way out, a read-only root, one CPU and a memory limit.
//
// A render takes a lock of its own, not the build's: a page takes a second or two, and a chat waits for it, while a
// build takes up to 50 seconds. With one CPU the two only run slower side by side; the memory they share is bounded by
// the PDF's size cap, by the page size cap below and by the container's limit.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	MaxRenderPages = 4                // pages in one call
	RenderDPI      = 130              // legible, and about what the model reads without shrinking an A4 page
	RenderEdge     = 1600             // pixels: the longest side of a page, whatever its size (-r with -w, -h is a maximum)
	MaxImage       = 2 << 20          // bytes of one page's picture; a larger one is drawn again at a lower resolution
	MaxRenderTotal = 8 << 20          // bytes of all the pictures of a call; the pages after it are left out
	RenderTimeout  = 30 * time.Second // of the whole call, every page
	pngPreferred   = 512 << 10        // a PNG up to this size is kept as drawn: sharp text; a larger one may be a photo
	jpegQuality    = 80
)

// lowerDPI are the resolutions a page is drawn again at when its picture is over MaxImage.
var lowerDPI = []int{100, 72}

// ErrNoRenderer is a builder whose image has no mutool.
var ErrNoRenderer = errors.New("the builder has no PDF renderer: mupdf-tools is not in its image")

// ErrPages is a page range the builder refuses (before it runs anything).
var ErrPages = errors.New("bad pages")

// Page is one drawn page; Data is base64 in JSON.
type Page struct {
	Page  int    `json:"page"`
	Media string `json:"media"` // image/png, or image/jpeg for a photographic page
	Data  []byte `json:"data"`
}

// Rendered is the answer of a render: the pictures, and the pages left out for the total's limit.
type Rendered struct {
	Pages   []Page `json:"images"`
	LeftOut []int  `json:"left_out,omitempty"`
}

// Renderer draws pages of a PDF.
type Renderer struct {
	Command  []string      // the renderer and its first arguments; `nice -n 10 mutool draw` by default
	Timeout  time.Duration // of the whole call
	WorkDir  string        // where each call gets a directory of its own; the system's temp by default
	MaxImage int           // bytes of one picture; MaxImage by default
	MaxTotal int           // bytes of all the pictures of a call; MaxRenderTotal by default
}

// DefaultRenderCommand is mutool draw at a low priority.
var DefaultRenderCommand = []string{"nice", "-n", "10", "mutool", "draw"}

// program is the command's executable behind a leading `nice -n N`.
func program(command []string) string {
	if len(command) >= 4 && command[0] == "nice" && command[1] == "-n" {
		return command[3]
	}
	return command[0]
}

// Render draws the pages from..to (1-based, at most MaxRenderPages) of the PDF read from r. A *Failure when mutool
// refuses the file or draws nothing.
func (rd Renderer) Render(ctx context.Context, r io.Reader, from, to int) (*Rendered, error) {
	if from < 1 || to < from || to-from+1 > MaxRenderPages {
		return nil, fmt.Errorf("%w: give from >= 1 and at most %d pages", ErrPages, MaxRenderPages)
	}
	command := rd.Command
	if len(command) == 0 {
		command = DefaultRenderCommand
	}
	if _, err := exec.LookPath(program(command)); err != nil {
		return nil, ErrNoRenderer
	}
	timeout := rd.Timeout
	if timeout == 0 {
		timeout = RenderTimeout
	}
	limit := rd.MaxImage
	if limit == 0 {
		limit = MaxImage
	}
	maxTotal := rd.MaxTotal
	if maxTotal == 0 {
		maxTotal = MaxRenderTotal
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dir, err := os.MkdirTemp(rd.WorkDir, "render-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	pdfPath := filepath.Join(dir, "in.pdf")
	in, err := os.OpenFile(pdfPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(in, r)
	if cerr := in.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	draw := func(dpi, first, last int) error {
		args := append(append([]string{}, command[1:]...), "-q", "-r", strconv.Itoa(dpi), "-w", strconv.Itoa(RenderEdge),
			"-h", strconv.Itoa(RenderEdge), "-c", "rgb", "-o", filepath.Join(dir, "page-%d.png"), pdfPath,
			fmt.Sprintf("%d-%d", first, last))
		cmd := exec.CommandContext(ctx, command[0], args...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir}
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		if ctx.Err() != nil {
			return &Failure{fmt.Sprintf("the render took over %s and was stopped", timeout)}
		}
		if err != nil {
			return &Failure{tail(out.String())}
		}
		return nil
	}
	if err := draw(RenderDPI, from, to); err != nil {
		return nil, err
	}
	result := &Rendered{}
	total := 0
	for n := from; n <= to; n++ {
		path := filepath.Join(dir, fmt.Sprintf("page-%d.png", n))
		page, err := picture(path, n)
		for _, dpi := range lowerDPI {
			if err != nil || len(page.Data) <= limit {
				break
			}
			if err = draw(dpi, n, n); err == nil {
				page, err = picture(path, n)
			}
		}
		if errors.Is(err, os.ErrNotExist) {
			continue // past the file's last page: mutool draws what exists
		}
		if err != nil {
			return nil, err
		}
		if len(page.Data) > limit {
			return nil, &Failure{fmt.Sprintf("page %d is over %d bytes even at %d dpi", n, limit, lowerDPI[len(lowerDPI)-1])}
		}
		if total+len(page.Data) > maxTotal && len(result.Pages) > 0 {
			result.LeftOut = append(result.LeftOut, n)
			continue
		}
		total += len(page.Data)
		result.Pages = append(result.Pages, page)
	}
	if len(result.Pages) == 0 {
		return nil, &Failure{"mutool drew none of the pages: the file has fewer pages, or it is not a PDF it can read"}
	}
	return result, nil
}

// picture is a drawn page as sent: the PNG as drawn, or a JPEG when the page is a photograph and the JPEG is the
// smaller. The PNG is the renderer's own, so decoding it is no parsing of the input.
func picture(path string, n int) (Page, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Page{}, err
	}
	page := Page{Page: n, Media: "image/png", Data: data}
	if len(data) <= pngPreferred {
		return page, nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return page, nil
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, flatten(img), &jpeg.Options{Quality: jpegQuality}); err == nil && out.Len() < len(data) {
		page.Media, page.Data = "image/jpeg", out.Bytes()
	}
	return page, nil
}

// flatten is the image on a white ground, for a JPEG has no alpha.
func flatten(img image.Image) image.Image {
	if opaque, ok := img.(interface{ Opaque() bool }); ok && opaque.Opaque() {
		return img
	}
	b := img.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			w := 0xffff - a
			i := out.PixOffset(x, y)
			out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = uint8((r+w)>>8), uint8((g+w)>>8), uint8((bl+w)>>8), 0xff
		}
	}
	return out
}

// tail is the end of a renderer's output: its last words say why.
func tail(out string) string {
	out = strings.TrimSpace(out)
	if r := []rune(out); len(r) > 600 {
		out = "…" + string(r[len(r)-600:])
	}
	if out == "" {
		out = "the renderer failed without a message"
	}
	return out
}

// renderHandler serves POST /render?from=N&to=M (a PDF in the body: 200 and JSON {"images": [...]}, 400 for bad
// pages, 413 for a PDF over MaxPDF, 422 and the renderer's words when it refuses the file, 501 when the image has no
// mutool, 503 while another render runs).
func renderHandler(rd Renderer) http.HandlerFunc {
	busy := make(chan struct{}, 1)
	return func(w http.ResponseWriter, r *http.Request) {
		from, err1 := strconv.Atoi(r.URL.Query().Get("from"))
		to, err2 := strconv.Atoi(r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil {
			http.Error(w, "give from and to: the first and the last page", http.StatusBadRequest)
			return
		}
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			http.Error(w, "another render is running", http.StatusServiceUnavailable)
			return
		}
		body := http.MaxBytesReader(w, r.Body, MaxPDF)
		rendered, err := rd.Render(r.Context(), body, from, to)
		var failed *Failure
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			http.Error(w, fmt.Sprintf("the PDF is over %d bytes", MaxPDF), http.StatusRequestEntityTooLarge)
		case errors.Is(err, ErrPages):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, ErrNoRenderer):
			http.Error(w, err.Error(), http.StatusNotImplemented)
		case errors.As(err, &failed):
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusUnprocessableEntity)
			io.WriteString(w, failed.Log)
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(rendered)
		}
	}
}

// Render is the pages from..to of the PDF at path, drawn by the builder; the file is sent as it is, never read
// whole. A *Failure when mutool refuses it.
func (c *Client) Render(ctx context.Context, path string, from, to int) (*Rendered, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxPDF {
		return nil, &Failure{fmt.Sprintf("the PDF is over %d bytes", MaxPDF)}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/render?from=%d&to=%d", c.URL, from, to), f)
	if err != nil {
		return nil, err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "application/pdf")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the TeX builder is not reachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		var rendered Rendered
		if err := json.NewDecoder(io.LimitReader(resp.Body, MaxRenderTotal*2)).Decode(&rendered); err != nil {
			return nil, fmt.Errorf("the TeX builder's pictures are unreadable: %w", err)
		}
		return &rendered, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4000))
	switch resp.StatusCode {
	case http.StatusUnprocessableEntity, http.StatusRequestEntityTooLarge:
		return nil, &Failure{string(body)}
	case http.StatusServiceUnavailable:
		return nil, errors.New("the TeX builder is busy with another render: try again in a moment")
	case http.StatusNotImplemented:
		return nil, errors.New("the TeX builder has no PDF renderer: its image lacks mupdf-tools " +
			`(the owner runs ADD="mupdf-tools" scripts/tex-image.sh)`)
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return nil, errors.New("the TeX builder is older than this service and cannot draw pages: " +
			"the owner runs scripts/tex-image.sh")
	}
	return nil, fmt.Errorf("the TeX builder answered %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}
