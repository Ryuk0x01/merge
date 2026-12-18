package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	trailerMagic = "MRGELF01"
	trailerSize  = 24 // 8 (magic) + 8 (len1) + 8 (len2)
)

// bundleTrailer is stored in the final 24 bytes of a merged executable:
//
//	[Go stub ELF] [bin1 raw bytes] [bin2 raw bytes] [magic(8) | len1(8) | len2(8)]
type bundleTrailer struct {
	Magic [8]byte
	Len1  uint64
	Len2  uint64
}

type payloadSpan struct {
	Offset int64
	Size   int64
}

// mergeBinaries validates both ELF inputs and writes a standalone executable
// containing this Go binary as the stub followed by bin1, bin2, and the trailer.
func mergeBinaries(stubPath, in1, in2, outPath string) error {
	if err := preventOverwrite(outPath, in1, in2); err != nil {
		return err
	}

	h1, err := validateELF(in1)
	if err != nil {
		return err
	}
	h2, err := validateELF(in2)
	if err != nil {
		return err
	}
	if err := checkCompatible(h1, h2); err != nil {
		return err
	}

	if stat, err := os.Stat(outPath); err == nil && stat.IsDir() {
		return fmt.Errorf("output path %s is a directory", outPath)
	}

	tmp, err := os.CreateTemp(filepath.Dir(outPath), ".merge-*")
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		_ = tmp.Close()
		if !keep {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := copyFile(tmp, stubPath); err != nil {
		return fmt.Errorf("failed to copy launcher stub: %w", err)
	}
	len1, err := copyFile(tmp, in1)
	if err != nil {
		return fmt.Errorf("failed to package %s: %w", in1, err)
	}
	len2, err := copyFile(tmp, in2)
	if err != nil {
		return fmt.Errorf("failed to package %s: %w", in2, err)
	}

	var trailer bundleTrailer
	copy(trailer.Magic[:], trailerMagic)
	trailer.Len1 = uint64(len1)
	trailer.Len2 = uint64(len2)
	if err := binary.Write(tmp, binary.LittleEndian, &trailer); err != nil {
		return fmt.Errorf("failed to write trailer: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close output file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return fmt.Errorf("failed to set permissions on %s: %w", outPath, err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return fmt.Errorf("failed to write %s: %w", outPath, err)
	}
	keep = true
	return nil
}

// readTrailer checks whether exePath ends with a bundle trailer.
// Returns (nil, false, nil) when no trailer magic is present (binder mode).
func readTrailer(exePath string) ([]payloadSpan, bool, error) {
	f, err := os.Open(exePath)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	fileSize := uint64(stat.Size())
	if fileSize < trailerSize {
		return nil, false, nil
	}

	if _, err := f.Seek(int64(fileSize-trailerSize), io.SeekStart); err != nil {
		return nil, false, err
	}
	var trailer bundleTrailer
	if err := binary.Read(f, binary.LittleEndian, &trailer); err != nil {
		return nil, false, err
	}
	if string(trailer.Magic[:]) != trailerMagic {
		return nil, false, nil
	}

	dataEnd := fileSize - trailerSize
	if trailer.Len1 == 0 || trailer.Len2 == 0 || trailer.Len2 > dataEnd || trailer.Len1 > dataEnd-trailer.Len2 {
		return nil, true, fmt.Errorf("corrupt bundle trailer in %s", exePath)
	}

	off2 := dataEnd - trailer.Len2
	off1 := off2 - trailer.Len1
	return []payloadSpan{
		{Offset: int64(off1), Size: int64(trailer.Len1)},
		{Offset: int64(off2), Size: int64(trailer.Len2)},
	}, true, nil
}

func preventOverwrite(outPath string, inputs ...string) error {
	outAbs, _ := filepath.Abs(outPath)
	outStat, outErr := os.Stat(outPath)
	for _, in := range inputs {
		if inAbs, err := filepath.Abs(in); err == nil && inAbs == outAbs {
			return fmt.Errorf("output path %s must not match input %s", outPath, in)
		}
		if outErr == nil {
			if inStat, err := os.Stat(in); err == nil && os.SameFile(inStat, outStat) {
				return fmt.Errorf("output path %s refers to the same file as %s", outPath, in)
			}
		}
	}
	return nil
}

func copyFile(dst io.Writer, srcPath string) (int64, error) {
	src, err := os.Open(srcPath)
	if err != nil {
		return 0, err
	}
	defer src.Close()
	return io.Copy(dst, src)
}
