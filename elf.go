package main

import (
	"debug/elf"
	"fmt"
	"os"
)

// validateELF verifies that path is a regular, little-endian x86-64 ELF executable.
func validateELF(path string) (elf.FileHeader, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return elf.FileHeader{}, fmt.Errorf("cannot access %s: %w", path, err)
	}
	if !stat.Mode().IsRegular() {
		return elf.FileHeader{}, fmt.Errorf("%s is not a regular file", path)
	}

	ef, err := elf.Open(path)
	if err != nil {
		return elf.FileHeader{}, fmt.Errorf("%s is not a valid ELF file: %w", path, err)
	}
	defer ef.Close()

	if ef.Class != elf.ELFCLASS64 {
		return elf.FileHeader{}, fmt.Errorf("%s has unsupported class %s (only ELFCLASS64 supported)", path, ef.Class)
	}
	if ef.Data != elf.ELFDATA2LSB {
		return elf.FileHeader{}, fmt.Errorf("%s has unsupported byte order %s (only little-endian supported)", path, ef.Data)
	}
	if ef.Machine != elf.EM_X86_64 {
		return elf.FileHeader{}, fmt.Errorf("%s has unsupported architecture %s (only x86-64 supported)", path, ef.Machine)
	}
	if ef.Type != elf.ET_EXEC && ef.Type != elf.ET_DYN {
		return elf.FileHeader{}, fmt.Errorf("%s is not an executable ELF (type %s)", path, ef.Type)
	}
	if ef.Entry == 0 {
		return elf.FileHeader{}, fmt.Errorf("%s has zero entry point address", path)
	}

	return ef.FileHeader, nil
}

// checkCompatible ensures both ELF headers match in class, endianness, and architecture.
func checkCompatible(a, b elf.FileHeader) error {
	if a.Class != b.Class || a.Data != b.Data || a.Machine != b.Machine {
		return fmt.Errorf("incompatible ELF binaries: (%s, %s, %s) vs (%s, %s, %s)",
			a.Class, a.Data, a.Machine, b.Class, b.Data, b.Machine)
	}
	return nil
}
