package files

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/collectors/inbox"
)

// within is the fixture's download within a limit (D117): the remote file, refused past the limit.
func (f *fixture) within(ctx context.Context, chatID, msgID int64, path string, limit int64) (bool, error) {
	if data, ok := f.remote[key{chatID, msgID}]; ok && int64(len(data)) > limit {
		return false, nil
	}
	return f.download(ctx, chatID, msgID, path)
}

func makeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range entries {
		entry := must(w.Create(name))
		must(entry.Write([]byte(body)))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A file of any type is downloaded when asked, once, and kept as bytes; a second ask finds it kept (D117).
func TestAFileIsFetchedOnRequestOnce(t *testing.T) {
	f := setup(t)
	f.files.DownloadWithin = f.within
	archive := makeZip(t, map[string]string{"lab/task.txt": "Task 1", "lab/data.csv": "a,b\n1,2\n"})
	f.remote[key{chat, 21}] = archive
	f.add(21, "materials for the lab", []inbox.File{{"kind": "document", "name": "materials.zip",
		"mime": "application/zip", "size": len(archive)}}, now.Add(-time.Hour))
	row := must(f.files.FetchMessageFile(context.Background(), f.message(21), 0))
	if row.Kind != "file" || row.Name == nil || *row.Name != "materials.zip" {
		t.Fatal(row)
	}
	path := f.files.Path(row)
	if !strings.HasSuffix(path, ".bin") || !bytes.Equal(must(os.ReadFile(path)), archive) {
		t.Fatal(path)
	}
	again := must(f.files.FetchMessageFile(context.Background(), f.message(21), 0))
	if again.ID != row.ID || len(f.downloads) != 1 {
		t.Fatal(again, f.downloads)
	}
	served, name, media := f.files.Served(row.ID)
	if served != path || name != "materials.zip" || media != "application/zip" {
		t.Fatal(served, name, media)
	}
	listed := must(ZipListing(path))
	if listed.Total != 2 || len(listed.Entries) != 2 || listed.Note != "" {
		t.Fatal(listed)
	}
}

// A file over the limit, a message with no file and a twin that is not running are refused, and nothing is kept.
func TestAFileOnRequestIsRefused(t *testing.T) {
	f := setup(t)
	big := bytes.Repeat([]byte("x"), 2048)
	f.remote[key{chat, 22}] = big
	f.add(22, "", []inbox.File{{"kind": "document", "name": "big.bin", "size": len(big)}}, now)
	f.add(23, "no file here", nil, now)
	var refused *Refused
	if _, err := f.files.FetchMessageFile(context.Background(), f.message(22), 1024); !errors.As(err, &refused) ||
		!strings.Contains(refused.Msg, "over the limit") {
		t.Fatal(err)
	}
	if _, err := f.files.FetchMessageFile(context.Background(), f.message(23), 0); !errors.As(err, &refused) {
		t.Fatal(err)
	}
	if _, err := f.files.FetchMessageFile(context.Background(), f.message(22), 0); !IsNotNow(err) {
		t.Fatal("no twin:", err)
	}
	f.files.DownloadWithin = f.within
	f.remote[key{chat, 22}] = append(big, big...) // the file grew past the limit after the message was stored
	if _, err := f.files.FetchMessageFile(context.Background(), f.message(22), 3000); !errors.As(err, &refused) {
		t.Fatal(err)
	}
	if row := must(f.files.Row("tg", chat, 22)); row != nil {
		t.Fatal(row)
	}
	for _, name := range listDir(t, filepath.Join(f.files.DataDir, "files")) {
		if strings.HasSuffix(name, ".part") {
			t.Fatal("a part left:", name)
		}
	}
}

// A zip's listing reads its directory only: unsafe names are flagged, names are cleaned and a huge declared size warns.
func TestZipListing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(path, makeZip(t, map[string]string{"../../etc/passwd": "x", "ok\x07.txt": "y"}), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsZip(path) {
		t.Fatal("not a zip")
	}
	listed := must(ZipListing(path))
	unsafe, cleaned := false, false
	for _, e := range listed.Entries {
		unsafe = unsafe || e.Unsafe && strings.Contains(e.Name, "..")
		cleaned = cleaned || e.Name == "ok_.txt"
	}
	if listed.Total != 2 || !unsafe || !cleaned {
		t.Fatal(listed)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	// a directory that declares 3 GB: nothing is decompressed, so the bytes behind it need not be real
	entry := must(w.CreateRaw(&zip.FileHeader{Name: "bomb.bin", Method: zip.Deflate, CompressedSize64: 4,
		UncompressedSize64: 3 << 30}))
	must(entry.Write([]byte{3, 0, 0, 0}))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	bomb := filepath.Join(dir, "bomb.zip")
	if err := os.WriteFile(bomb, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if listed := must(ZipListing(bomb)); !strings.Contains(listed.Note, "zip bomb") {
		t.Fatal(listed)
	}
	notZip := filepath.Join(dir, "b.zip")
	if err := os.WriteFile(notZip, []byte("PK but not really"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ZipListing(notZip); err == nil {
		t.Fatal("read a broken zip")
	}
}
