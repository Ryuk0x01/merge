# Merge — ELF Binary Binder (Go)

**Merge** is an educational Linux ELF binary binder written in pure Go (standard library only). It combines two compatible x86-64 ELF executables into a single standalone executable that runs both programs sequentially while preserving their original functionality.

> **Disclaimer:** This project is for educational purposes only. Unauthorized use of binary modification or binding techniques is prohibited and may be illegal.

---

## 1. Explanation of the Binder

Merge uses a single compiled Go binary that operates in two modes depending on whether a bundle trailer is appended to itself:

1. **Binder mode (`./merge bin1 bin2 -o bin3`):** Validates that both inputs are compatible little-endian x86-64 ELF executables (`debug/elf`), then writes a new executable containing:
   - A copy of the `merge` binary (the launcher stub).
   - The raw bytes of `bin1`.
   - The raw bytes of `bin2`.
   - A fixed 24-byte trailer (`magic`, `len1`, `len2`).
2. **Launcher mode (`./bin3`):** When executed, the binary checks its final 24 bytes via `os.Executable()`. Finding the `MRGELF01` trailer, it calculates both payload offsets, extracts each payload to a private temporary file (`0700`), closes the file before calling `execve` (to avoid `ETXTBSY`), executes `bin1` then `bin2` sequentially as separate child processes, removes each temporary file afterward, and propagates any non-zero exit code.

### Why Append Instead of Rewriting Entry Points?

Linux executes an ELF file based on its header and `PT_LOAD` program headers, mapping only the segments declared in the file into memory. Trailing bytes after the last segment are ignored by the kernel loader. Appending both original ELF executables keeps their headers, sections, dynamic linking metadata, and entry points completely intact and avoids fragile native machine-code patching.

### Potential Real-World Applications

- Self-extracting software installers and portable deployment bundles.
- Chaining diagnostic or setup utilities into a single distributable tool.
- Demonstrating packaging, process spawning, and tamper-detection concepts in security education.

---

## 2. Project Structure

```text
merge/
├── go.mod              # Go module (standard library only)
├── main.go             # Entry point, CLI parsing, and mode dispatch
├── elf.go              # ELF validation and compatibility checks
├── binder.go           # Payload packaging and 24-byte trailer I/O
├── runner.go           # Safe temp extraction and sequential child execution
├── testdata/
│   ├── bin1.c          # Prints "Message from bin1"
│   └── bin2.c          # Prints "Message from bin2"
└── README.md
```

---

## 3. Walkthrough

Step-by-step flow when running `./merge bin1 bin2 -o bin3` and then `./bin3`:

1. **Parse CLI arguments (`main.go`):** Expects exactly two input paths and `-o <output>`. With no arguments, prints the welcome/usage banner and exits `0`.
2. **Prevent input overwrite (`binder.go`):** Rejects `-o` if it points to the same file as either input or to a directory.
3. **Validate ELF inputs (`elf.go`):** Opens each file with `debug/elf` and checks:
   - Regular file and valid ELF magic (`0x7f 'E' 'L' 'F'`).
   - Class: `ELFCLASS64` (64-bit).
   - Byte order: `ELFDATA2LSB` (little-endian).
   - Architecture: `EM_X86_64`.
   - Type: `ET_EXEC` or `ET_DYN` (PIE) with non-zero entry point (`e_entry != 0`).
   - Both inputs match in class, endianness, and machine architecture.
4. **Build the output binary (`binder.go`):** Writes `[stub][bin1][bin2][trailer]` to a temp file in the output directory, sets executable permissions (`0755`), and atomically renames it to `bin3`. The original `bin1` and `bin2` are never modified.
5. **Execute `./bin3` (`runner.go`):**
   - Reads the final 24 bytes and verifies the `MRGELF01` magic and bounds.
   - Computes `off2 = fileSize - 24 - len2` and `off1 = off2 - len1`.
   - Extracts `bin1` to a temp file (`0700`), closes it, executes it with inherited `stdin`/`stdout`/`stderr`/environment and forwarded arguments, and deletes the temp file.
   - If `bin1` exits with status `0`, repeats for `bin2`. If either fails, stops and propagates the exit code.

---

## 4. Binary File Structure

### ELF64 Header (first 64 bytes)

| Field | Offset | Purpose |
| :--- | :--- | :--- |
| `e_ident[0..3]` | `0x00` | Magic bytes `7f 45 4c 46` (`\x7fELF`) identifying an ELF file |
| `e_ident[4]` | `0x04` | Class: `1` = 32-bit (`ELFCLASS32`), `2` = 64-bit (`ELFCLASS64`) |
| `e_ident[5]` | `0x05` | Endianness: `1` = little-endian, `2` = big-endian |
| `e_ident[6]` | `0x06` | ELF version (`1` = `EV_CURRENT`) |
| `e_ident[7]` | `0x07` | OS/ABI (`0` = System V, `3` = Linux) |
| `e_type` | `0x10` | `ET_EXEC` (fixed-address executable) or `ET_DYN` (shared object / PIE) |
| `e_machine` | `0x12` | Target CPU architecture (`62` / `0x3e` = `EM_X86_64`) |
| `e_entry` | `0x18` | Virtual address where execution starts (`_start`) |
| `e_phoff` | `0x20` | File offset of the Program Header Table |

Modern Debian/Kali GCC builds executables as Position-Independent Executables (PIE), so `e_type` is typically `ET_DYN` with a non-zero `e_entry`.

### Program Headers

Program headers tell the Linux kernel how to load the executable into memory:
- `PT_LOAD`: Defines segments (code, read-only data, writable data) mapped from file offsets to virtual memory addresses.
- `PT_INTERP`: Path to the dynamic linker (e.g., `/lib64/ld-linux-x86-64.so.2`) for dynamically linked binaries.

You can inspect these headers directly with:

```sh
readelf -h bin1
readelf -l bin1
```

### Merged Binary Layout

```text
+------------------------------------------------------------+ 0
| Go Launcher Stub (compiled `merge` ELF64 binary)           |
+------------------------------------------------------------+ off1
| Payload 1 (`bin1` original ELF64 bytes)                    |
+------------------------------------------------------------+ off2
| Payload 2 (`bin2` original ELF64 bytes)                    |
+------------------------------------------------------------+ fileSize - 24
| Trailer: "MRGELF01" (8B) | len1 (uint64) | len2 (uint64)   |
+------------------------------------------------------------+ fileSize
```

---

## 5. Usage Instructions

### Build

```sh
go build -o merge .
gcc -Wall -Wextra -o bin1 testdata/bin1.c
gcc -Wall -Wextra -o bin2 testdata/bin2.c
```

### Run

```sh
$> ./bin1
Message from bin1

$> ./bin2
Message from bin2

$> ./merge
Welcome to the merge program.
Usage: ./merge source-binary1 source-binary2 -o output-binary

$> ./merge bin1 bin2 -o bin3
bin1 and bin2 merged into bin3 successfully!

$> ./bin3
Message from bin1
Message from bin2
```

### Test

```sh
go vet ./...
go test -v ./tests/...
```

### Limitations

- Supports only little-endian 64-bit x86-64 Linux ELF executables (`ELFCLASS64`, `ELFDATA2LSB`, `EM_X86_64`).
- Merges exactly two executables per invocation.
- Dynamically linked payloads still rely on compatible system shared libraries on the host.
- Requires a writable, executable temporary directory (`TMPDIR`, default `/tmp`).

---

## 6. Ethical and Legal Report

### Ethical Responsibilities

Binary binders are dual-use tools. While legitimately used for installers and software bundling, attackers can abuse the same concept to disguise malicious payloads inside trusted programs. As a developer and security practitioner:

- Test and run Merge only on software you own or have explicit written authorization to modify and execute.
- Keep execution transparent—this project intentionally excludes stealth, persistence, process injection, obfuscation, and antivirus evasion.
- Clearly disclose when an executable bundles multiple programs.

### Legal Implications

- Repackaging or redistributing third-party software without permission may violate copyright law, software licenses, or terms of service.
- Deploying modified or bound executables on unauthorized systems violates computer crime laws (such as the CFAA in the US, the Computer Misuse Act in the UK, and equivalent laws worldwide).

### Recommendations for Securing Executables Against Tampering

1. **Code Signing and Verification:** Digitally sign binaries (e.g., GPG/Sigstore/Cosign) and verify signatures before execution so appended bytes invalidate trust.
2. **Cryptographic Checksums:** Publish and verify SHA-256 digests (and manifest checks) for released executables.
3. **File Integrity Monitoring (FIM):** Use tools such as AIDE, `dm-verity`, or IMA (Linux Integrity Measurement Architecture) to detect unexpected file size or hash changes.
4. **Least Privilege and Mount Controls:** Mount temporary/user-writable directories such as `/tmp` with `noexec`, `nosuid`, and `nodev` to block runtime payload extraction and execution.
5. **Reproducible Builds and Endpoint Controls:** Build software reproducibly from audited sources and use application allowlisting (e.g., `fapolicyd`, AppArmor, SELinux) on sensitive hosts.
