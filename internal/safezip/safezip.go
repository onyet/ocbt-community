// Package safezip rejects zip archives that look like decompression bombs
// before any entry is inflated. It only inspects the central directory.
package safezip

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
)

const (
	MaxEntries       = 2000
	MaxTotalBytes    = 64 << 20 // total declared uncompressed size
	MaxEntryBytes    = 32 << 20
	MaxRatio         = 200 // uncompressed/compressed for entries larger than ratioFloor
	ratioFloor       = 1 << 20
	MaxXMLReadBytes  = 32 << 20
	defaultErrPrefix = "arsip ditolak"
)

// Validate checks a parsed archive against the limits above.
func Validate(zr *zip.Reader) error {
	if len(zr.File) > MaxEntries {
		return fmt.Errorf("%s: terlalu banyak entri (%d)", defaultErrPrefix, len(zr.File))
	}
	var total uint64
	for _, f := range zr.File {
		if f.UncompressedSize64 > MaxEntryBytes {
			return fmt.Errorf("%s: entri %q terlalu besar setelah dekompresi", defaultErrPrefix, f.Name)
		}
		total += f.UncompressedSize64
		if total > MaxTotalBytes {
			return fmt.Errorf("%s: total ukuran dekompresi melebihi batas", defaultErrPrefix)
		}
		if f.UncompressedSize64 > ratioFloor {
			comp := f.CompressedSize64
			if comp == 0 {
				comp = 1
			}
			if f.UncompressedSize64/comp > MaxRatio {
				return fmt.Errorf("%s: rasio kompresi mencurigakan pada %q", defaultErrPrefix, f.Name)
			}
		}
	}
	return nil
}

// ValidateBytes parses data as a zip archive and validates it.
func ValidateBytes(data []byte) (*zip.Reader, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if err = Validate(zr); err != nil {
		return nil, err
	}
	return zr, nil
}

// LimitedReader caps the number of bytes read from an inflated entry so a
// forged central directory cannot bypass Validate.
func LimitedReader(r io.Reader) io.Reader { return io.LimitReader(r, MaxXMLReadBytes) }
