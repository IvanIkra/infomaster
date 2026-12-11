package files

// The listing of a zip a chat member sent (D117): names and declared sizes from its central directory, nothing is
// extracted or decompressed, so a zip bomb costs a listing only. The entries counted are capped before the directory is
// read, and the names are cleaned: they are what a stranger chose.

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/IvanIkra/infomaster/go/internal/pytext"
)

const (
	ZipListMax    = 200    // entries listed
	ZipEntriesMax = 20_000 // entries of a zip whose directory is read at all
	zipNameChars  = 200    // characters of an entry's name
)

// ZipEntry is a zip's entry as its directory declares it.
type ZipEntry struct {
	Name       string `json:"name"`
	Size       uint64 `json:"size"`       // uncompressed, as declared: never checked
	Compressed uint64 `json:"compressed"` //
	Encrypted  bool   `json:"encrypted,omitempty"`
	Unsafe     bool   `json:"unsafe_path,omitempty"` // an absolute path or one that climbs out of its directory
}

// ZipInfo is what a zip's directory says. Entries is empty with a Note when it has too many to read.
type ZipInfo struct {
	Total        int
	Entries      []ZipEntry
	DeclaredSize uint64
	Note         string
}

// IsZip reports a file that is a zip by its first bytes.
func IsZip(path string) bool {
	head := readHead(path, 4)
	return len(head) == 4 && string(head[:2]) == "PK" && (head[2] == 3 && head[3] == 4 || head[2] == 5 && head[3] == 6)
}

func cleanName(name string) string {
	name = strings.ToValidUTF8(name, "�")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '_'
		}
		return r
	}, name)
	return pytext.Cut(name, zipNameChars)
}

// entryCount is the number of entries the end record of a zip declares; 0xFFFF for zip64's.
func entryCount(file *os.File, size int64) (int, error) {
	tail := min(size, 22+65535)
	buf := make([]byte, tail)
	if _, err := file.ReadAt(buf, size-tail); err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	for i := len(buf) - 22; i >= 0; i-- {
		if buf[i] == 'P' && buf[i+1] == 'K' && buf[i+2] == 5 && buf[i+3] == 6 {
			return int(binary.LittleEndian.Uint16(buf[i+10:])), nil
		}
	}
	return 0, errors.New("not a zip: no end of directory")
}

// ZipListing reads a zip's directory.
func ZipListing(path string) (*ZipInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	count, err := entryCount(file, stat.Size())
	if err != nil {
		return nil, err
	}
	if count >= ZipEntriesMax || count == 0xFFFF {
		return &ZipInfo{Total: count, Note: "too many entries to list; download it by download_url"}, nil
	}
	reader, err := zip.NewReader(file, stat.Size())
	if err != nil && (reader == nil || !errors.Is(err, zip.ErrInsecurePath)) {
		return nil, err
	}
	info := &ZipInfo{Total: len(reader.File)}
	for n, entry := range reader.File {
		info.DeclaredSize += entry.UncompressedSize64
		if n >= ZipListMax {
			continue
		}
		name := entry.Name
		unsafe := strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") || strings.Contains(name, "..")
		info.Entries = append(info.Entries, ZipEntry{Name: cleanName(name), Size: entry.UncompressedSize64,
			Compressed: entry.CompressedSize64, Encrypted: entry.Flags&1 != 0, Unsafe: unsafe})
	}
	if info.Total > ZipListMax {
		info.Note = "only the first entries are listed"
	}
	if info.DeclaredSize > 2<<30 {
		info.Note = strings.TrimSpace(info.Note + " The declared size is over 2 GB: do not unpack it blindly (a zip bomb?).")
	}
	return info, nil
}
