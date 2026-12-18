package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// runBundle extracts each embedded ELF binary to a private temporary file,
// executes them sequentially as child processes, and removes each temp file afterward.
func runBundle(exePath string, payloads []payloadSpan, args []string) int {
	self, err := os.Open(exePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to open %s: %v\n", exePath, err)
		return 1
	}
	defer self.Close()

	for i, p := range payloads {
		code, err := execPayload(self, p, args)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: payload %d failed: %v\n", i+1, err)
			return code
		}
		if code != 0 {
			return code
		}
	}
	return 0
}

func execPayload(self *os.File, p payloadSpan, args []string) (int, error) {
	tmp, err := os.CreateTemp("", "merge-*")
	if err != nil {
		return 1, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, io.NewSectionReader(self, p.Offset, p.Size)); err != nil {
		_ = tmp.Close()
		return 1, err
	}
	// Close before execve so Linux does not return ETXTBSY.
	if err := tmp.Close(); err != nil {
		return 1, err
	}
	if err := os.Chmod(tmpPath, 0o700); err != nil {
		return 1, err
	}

	cmd := exec.Command(tmpPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}
