//go:build linux && (arm || arm64)

package remarkable

import (
	"io"
	"log"
	"os"
	"sync"
	"time"

	"github.com/owulveryck/goMarkableStream/internal/trace"
)

// relocateEvery limits how often a failing reader looks for xochitl again.
const relocateEvery = 2 * time.Second

// FramebufferReader reads the screen out of xochitl's memory. Offsets passed
// to ReadAt are relative to the first pixel.
//
// When xochitl restarts it gets a new PID and a new screen buffer, and reads
// from the old /proc/<pid>/mem fail. The reader then finds xochitl and its
// buffer again, so the server keeps working without a restart.
type FramebufferReader struct {
	mu            sync.RWMutex
	file          *os.File
	base          int64
	closed        bool
	lastRelocate  time.Time
	relocateMutex sync.Mutex
}

// ReadAt implements io.ReaderAt interface.
func (r *FramebufferReader) ReadAt(p []byte, off int64) (n int, err error) {
	span := trace.BeginSpan("frame_capture")
	defer func() {
		trace.EndSpan(span, map[string]any{
			"bytes_read": n,
			"error":      err != nil,
		})
	}()

	n, err = r.read(p, off)
	if err == nil || !r.relocate() {
		return n, err
	}
	return r.read(p, off)
}

func (r *FramebufferReader) read(p []byte, off int64) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return 0, os.ErrClosed
	}
	return r.file.ReadAt(p, r.base+off)
}

// relocate looks for xochitl and its screen buffer again. It reports whether
// a new location was found.
func (r *FramebufferReader) relocate() bool {
	r.relocateMutex.Lock()
	defer r.relocateMutex.Unlock()
	if time.Since(r.lastRelocate) < relocateEvery {
		return false
	}
	r.lastRelocate = time.Now()

	file, base, err := locate()
	if err != nil {
		log.Printf("framebuffer: xochitl not found again yet: %v", err)
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		file.Close()
		return false
	}
	r.file.Close()
	r.file, r.base = file, base
	log.Printf("framebuffer: found xochitl again (screen at 0x%x)", base)
	return true
}

// Close closes the underlying file handle. Safe to call multiple times.
func (r *FramebufferReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return r.file.Close()
}

// locate opens xochitl's memory and finds the address of the screen buffer.
func locate() (*os.File, int64, error) {
	pid, err := findXochitlPID()
	if err != nil {
		return nil, 0, err
	}
	file, err := os.OpenFile("/proc/"+pid+"/mem", os.O_RDONLY, os.ModeDevice)
	if err != nil {
		return nil, 0, err
	}
	pointerAddr, err := getFramePointer(pid)
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	return file, pointerAddr, nil
}

// GetFileAndPointer returns a reader for the reMarkable framebuffer and the
// offset to read it at. The reader keeps track of where the buffer is, so the
// offset is always 0.
func GetFileAndPointer() (io.ReaderAt, int64, error) {
	file, base, err := locate()
	if err != nil {
		return nil, 0, err
	}
	log.Printf("framebuffer: %s, %dx%d, screen at 0x%x", Model, Config.Width, Config.Height, base)
	return &FramebufferReader{file: file, base: base}, 0, nil
}
