package remarkable

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// memAt serves b as if it were mapped at address base.
type memAt struct {
	base int64
	b    []byte
}

func (m memAt) ReadAt(p []byte, off int64) (int, error) {
	return bytes.NewReader(m.b).ReadAt(p, off-m.base)
}

func putChunk(b []byte, at int, size uint64) {
	binary.LittleEndian.PutUint64(b[at+8:], size)
}

func TestFindImageChunk(t *testing.T) {
	const base = 0x7f0000000000
	const image = 3 * pageSize
	b := make([]byte, 8*pageSize)
	putChunk(b, 0, 2*pageSize|1)                      // too small
	putChunk(b, 1*pageSize, (image+16+5*pageSize)|2)  // too large
	putChunk(b, 3*pageSize, (image+16+pageSize-16)|2) // fits
	r := memRange{base, base + int64(len(b))}

	got, ok := findImageChunk(memAt{base, b}, r, image)
	if !ok {
		t.Fatal("chunk not found")
	}
	if want := int64(base + 3*pageSize + 16); got != want {
		t.Errorf("got 0x%x, want 0x%x", got, want)
	}

	// The image must fit inside the range.
	r.end = base + 4*pageSize
	if _, ok := findImageChunk(memAt{base, b}, r, image); ok {
		t.Error("found a chunk that runs past the end of the range")
	}
}

func TestAnonRangesAfterCard0(t *testing.T) {
	maps := `ffff8c027000-ffff8c18d000 rw-s 00000000 00:06 109                        /dev/dri/card0
ffff8c9f1000-ffff8cb57000 rw-s 00000000 00:06 109                        /dev/dri/card0
ffff8cb57000-ffff8d7e0000 rw-p 00000000 00:00 0
ffff8d7e0000-ffff8d7f0000 ---p 00000000 00:00 0
ffff8d7f0000-ffff8dff0000 rw-p 00000000 00:00 0
ffff8e800000-ffff8eaed000 r--p 00000000 b3:03 1572                       /usr/lib/locale/locale-archive
`
	path := filepath.Join(t.TempDir(), "maps")
	if err := os.WriteFile(path, []byte(maps), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := anonRangesAfterCard0(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []memRange{
		{0xffff8cb57000, 0xffff8d7e0000},
		{0xffff8d7f0000, 0xffff8dff0000},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d ranges %x, want %x", len(got), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("range %d: got %x, want %x", i, got[i], want[i])
		}
	}

	if err := os.WriteFile(path, []byte("ffff8cb57000-ffff8d7e0000 rw-p 00000000 00:00 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := anonRangesAfterCard0(path); err == nil {
		t.Error("no error without a /dev/dri/card0 mapping")
	}
}

func TestDetectModel(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]DeviceModel{
		"reMarkable Tatsu\n":   RemarkablePaperPure,
		"reMarkable Ferrari\n": RemarkablePaperPro,
	} {
		path := filepath.Join(dir, "machine")
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := detectModel(path); got != want {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
	if got := detectModel(filepath.Join(dir, "missing")); got != RemarkablePaperPro {
		t.Errorf("missing file: got %v, want RemarkablePaperPro", got)
	}
}
