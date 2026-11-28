package remarkable

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// The Paper Pure (Tatsu) keeps its screen as a 1404x1872 BGRA image in a
// single malloc chunk of xochitl's heap, in one of the anonymous mappings that
// follow the last /dev/dri/card0 mapping (on firmware 3.29 it is the first one,
// at +0x282000). The /dev/dri/card0 buffers themselves hold the panel's raw
// 260x1408 scan-out data and are not readable as an image.
//
// A large malloc chunk is page-aligned and starts with a 16-byte header: the
// previous size (8 bytes), then the chunk size with flag bits in the low 3
// bits. The pixels start right after the header.

const (
	pageSize        = 4096
	chunkHeaderSize = 16
	// chunkSlack is how much larger than the image the chunk may be.
	chunkSlack = 4 * pageSize
	// mappingsToSearch is how many anonymous mappings after the last
	// /dev/dri/card0 mapping are searched.
	mappingsToSearch = 8
)

// detectModel reads the SoC machine name: "reMarkable Tatsu" is the Paper
// Pure; anything else is treated as the Paper Pro, as before.
func detectModel(machinePath string) DeviceModel {
	b, err := os.ReadFile(machinePath)
	if err == nil && strings.Contains(string(b), "Tatsu") {
		return RemarkablePaperPure
	}
	return RemarkablePaperPro
}

type memRange struct{ start, end int64 }

// paperPureFramePointer returns the address of the first pixel.
func paperPureFramePointer(pid string) (int64, error) {
	ranges, err := anonRangesAfterCard0("/proc/" + pid + "/maps")
	if err != nil {
		return 0, err
	}
	mem, err := os.Open("/proc/" + pid + "/mem")
	if err != nil {
		return 0, fmt.Errorf("cannot open memory file: %w", err)
	}
	defer mem.Close()
	for _, r := range ranges {
		if addr, ok := findImageChunk(mem, r, Config.SizeBytes); ok {
			return addr, nil
		}
	}
	return 0, fmt.Errorf("no %d-byte screen buffer found after /dev/dri/card0", Config.SizeBytes)
}

// anonRangesAfterCard0 lists the anonymous read-write mappings that follow the
// last /dev/dri/card0 mapping.
func anonRangesAfterCard0(mapsPath string) ([]memRange, error) {
	f, err := os.Open(mapsPath)
	if err != nil {
		return nil, fmt.Errorf("cannot open maps file: %w", err)
	}
	defer f.Close()

	var lines [][]string
	last := -1
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 6 && fields[5] == "/dev/dri/card0" {
			last = len(lines)
		}
		lines = append(lines, fields)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("error reading maps file: %w", err)
	}
	if last < 0 {
		return nil, fmt.Errorf("no mapping found for /dev/dri/card0")
	}

	var out []memRange
	for _, fields := range lines[last+1:] {
		if len(out) == mappingsToSearch {
			break
		}
		if len(fields) != 5 || fields[1] != "rw-p" {
			continue // a file mapping or a guard page
		}
		r, err := parseRange(fields[0])
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func parseRange(s string) (memRange, error) {
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		return memRange{}, fmt.Errorf("invalid memory range %q", s)
	}
	start, err1 := strconv.ParseUint(a, 16, 64)
	end, err2 := strconv.ParseUint(b, 16, 64)
	if err1 != nil || err2 != nil {
		return memRange{}, fmt.Errorf("invalid memory range %q", s)
	}
	return memRange{int64(start), int64(end)}, nil
}

// findImageChunk looks at each page boundary in r for a malloc chunk header
// whose size fits an image of imageSize bytes, and returns where the data
// starts.
func findImageChunk(mem io.ReaderAt, r memRange, imageSize int) (int64, bool) {
	min := uint64(imageSize + chunkHeaderSize)
	max := min + chunkSlack
	hdr := make([]byte, chunkHeaderSize)
	for p := r.start; p+int64(min) <= r.end; p += pageSize {
		if _, err := mem.ReadAt(hdr, p); err != nil {
			continue
		}
		size := binary.LittleEndian.Uint64(hdr[8:]) &^ 7
		if size >= min && size <= max {
			return p + chunkHeaderSize, true
		}
	}
	return 0, false
}
