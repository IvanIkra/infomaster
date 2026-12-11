package files

// Files the owner asks for (D117): Claude, working through the connector, needs a file that was posted in a study chat
// (a lab's archive, an exam's questions), of any type. The twin downloads it when asked, never ahead, into the same
// `files` row and under the same name the batches use, so the retention of the rows is theirs.
//
// What the row holds: the PDF of a message within MaxSize and the image within ImageMaxSize are kept as the batches
// keep them (kind pdf, image: a batch finds them and does not download again); any other file is kind `file`, kept
// as bytes under `<sha256>.bin` (its name and type are the row's and the signed link's: nothing on disk is named by
// a chat member). A row stays the message's only: the one a link's PDF holds (D59) is not overwritten.

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/collectors/inbox"
)

const (
	DefaultMessageFileMax int64 = 50 << 20 // bytes
	OnRequestSlots              = 2        // downloads on request at once: the twin has one connection
	OnRequestTimeout            = 4 * time.Minute
)

// Refused is a request that cannot be done, and why: the text is for the owner's Claude.
type Refused struct{ Msg string }

func (e *Refused) Error() string { return e.Msg }

func refuse(format string, args ...any) error { return &Refused{fmt.Sprintf(format, args...)} }

// flight is a download on request under way, which a second request for the same message waits for.
type flight struct {
	done chan struct{}
	row  *Row
	err  error
}

// Limit is the biggest file fetched on request, in bytes.
func (f *Files) Limit() int64 {
	if f.MessageFileMax > 0 {
		return f.MessageFileMax
	}
	return DefaultMessageFileMax
}

// OwnFile is the message's own file (its first `files` entry), nil for none.
func OwnFile(m *inbox.Message) inbox.File {
	for _, entry := range m.Files {
		if text(entry, "kind") != "" {
			return entry
		}
	}
	return nil
}

// cached is the row of the message's file when it is kept and is this file (the same name, and size for a chat's):
// nil when there is none. A *Refused when the row holds a PDF fetched from a link instead.
func (f *Files) cached(source string, m *inbox.Message, meta inbox.File) (*Row, error) {
	row, err := f.Row(source, m.ChatID, m.MsgID)
	if err != nil || row == nil {
		return nil, err
	}
	if row.URL != nil {
		return nil, refuse("the message's file slot holds a PDF fetched from a link in its text: its own file is not " +
			"kept next to it; ask the owner to send the file to the bot")
	}
	if row.Sha256 != nil && *row.Sha256 != "" && f.Path(row) != "" && sameName(row.Name, meta) &&
		(source == "mail" || sameSize(row.Size, meta)) {
		return row, nil
	}
	return nil, nil
}

// FetchMessageFile is the row of the file of a stored message: kept already, or downloaded now by the twin within
// `limit` bytes (0: Limit). A *Refused when it cannot be done (no file, too big, the file is gone, the twin is busy),
// a *NotNow when the twin is offline or the download failed on the way.
func (f *Files) FetchMessageFile(ctx context.Context, m *inbox.Message, limit int64) (*Row, error) {
	if limit <= 0 {
		limit = f.Limit()
	}
	meta := OwnFile(m)
	if meta == nil {
		return nil, refuse("the message has no file")
	}
	if m.Source == "mail" { // the letter's first PDF, kept when it came; the mailbox is not asked here
		row, err := f.cached("mail", m, meta)
		if err != nil || row != nil {
			return row, err
		}
		return nil, refuse("a letter's file is kept only when it is its first PDF: take it into the library instead")
	}
	if m.Source != "tg" {
		return nil, refuse("no such message")
	}
	if size := Size(meta); size > limit {
		return nil, refuse("the file is %.1f MB, over the limit of %d MB", float64(size)/(1<<20), limit>>20)
	}
	row, err := f.cached("tg", m, meta)
	if err != nil || row != nil {
		return row, err
	}
	if f.DownloadWithin == nil {
		return nil, &NotNow{Msg: "the twin is not running: no file is downloaded"}
	}
	key := strconv.FormatInt(m.ChatID, 10) + "/" + strconv.FormatInt(m.MsgID, 10)
	f.mu.Lock()
	if running := f.flight[key]; running != nil {
		f.mu.Unlock()
		select {
		case <-running.done:
			return running.row, running.err
		case <-ctx.Done():
			return nil, &NotNow{Msg: "waiting for the download of the same file was cut short"}
		}
	}
	call := &flight{done: make(chan struct{})}
	f.flight[key] = call
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.flight, key)
		f.mu.Unlock()
		close(call.done)
	}()
	call.row, call.err = f.downloadMessageFile(ctx, m, meta, limit)
	return call.row, call.err
}

func (f *Files) downloadMessageFile(ctx context.Context, m *inbox.Message, meta inbox.File, limit int64) (*Row, error) {
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	default:
		return nil, refuse("%d files are being downloaded already: try again in a minute", cap(f.slots))
	}
	ctx, cancel := context.WithTimeout(ctx, OnRequestTimeout)
	defer cancel()
	if err := f.mkdir(); err != nil {
		return nil, err
	}
	part := filepath.Join(f.Directory, fmt.Sprintf("ask_%d_%d_%s.part", m.ChatID, m.MsgID, token(4)))
	defer os.Remove(part)
	ok, err := f.DownloadWithin(ctx, m.ChatID, m.MsgID, part, limit)
	if err != nil {
		var refused *Refused
		if IsNotNow(err) || errors.As(err, &refused) {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, &NotNow{Msg: "the download took too long and was stopped"}
		}
		return nil, refuse("Telegram refused the file: %v", err)
	}
	if !ok {
		return nil, refuse("the message or its file is gone, or it is over the limit of %d MB now", limit>>20)
	}
	info, err := os.Stat(part)
	if err != nil || info.Size() > limit {
		return nil, refuse("the file is over the limit of %d MB", limit>>20)
	}
	values, kind, err := f.storeAsked(part, meta, info.Size())
	if err != nil {
		return nil, err
	}
	size := metaSize(meta)
	if size == nil {
		size = ptr(info.Size())
	}
	return f.put("tg", m.ChatID, m.MsgID, inbox.KeptFrom(m), metaName(meta), size, values, kind, nil, 0)
}

// storeAsked keeps the downloaded file the way the batches would keep it when it is a PDF or an image they read, as
// bytes otherwise (a PDF that cannot be read is a file too).
func (f *Files) storeAsked(part string, meta inbox.File, size int64) (stored, string, error) {
	if IsPDF(meta) && size <= MaxSize {
		if values, err := f.store_(part, "pdf"); err == nil {
			return values, "pdf", nil
		}
	}
	if ImageFile([]inbox.File{meta}) != nil && size <= ImageMaxSize {
		if values, err := f.store_(part, "image"); err == nil {
			return values, "image", nil
		}
	}
	values, err := f.store_(part, "file")
	return values, "file", err
}

// Served is the path, the name and the media type a row's file is served with by a signed link; "" for a row that is
// gone or has no file. The route lets only the safe types open in a browser (library/links.ServedType).
func (f *Files) Served(id int64) (path, name, mediaType string) {
	row, err := scanRow(f.db.QueryRow("select "+columns+" from files where id = ?", id).Scan)
	if err != nil || row == nil {
		return "", "", ""
	}
	if path = f.Path(row); path == "" {
		return "", "", ""
	}
	if row.Name != nil {
		name = *row.Name
	}
	return path, name, TypeOf(row, path, name)
}

// TypeOf is the media type of a kept file: by its kind and its first bytes, else by its name.
func TypeOf(row *Row, path, name string) string {
	if row.Kind == "pdf" {
		return "application/pdf"
	}
	if found := MediaType(readHead(path, 16)); found != "" {
		return found
	}
	if kind, _, _ := strings.Cut(mime.TypeByExtension(strings.ToLower(filepath.Ext(name))), ";"); kind != "" {
		return kind
	}
	return "application/octet-stream"
}

func readHead(path string, n int) []byte {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	buf := make([]byte, n)
	got, _ := file.Read(buf)
	return buf[:got]
}
