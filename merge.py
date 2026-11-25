import argparse
import os
import subprocess
import sys
import tempfile


def is_valid_elf(path: str) -> bool:
    try:
        with open(path, "rb") as f:
            magic = f.read(4)
        return magic == b"\x7fELF"
    except OSError:
        return False


def bytes_to_c_array(data: bytes, var_name: str) -> str:
    hex_bytes = ", ".join(f"0x{b:02x}" for b in data)
    return (
        f"static const unsigned char {var_name}[] = {{ {hex_bytes} }};\n"
        f"static const unsigned int {var_name}_len = {len(data)};\n"
    )


def build_c_runner(bin1_bytes: bytes, bin2_bytes: bytes) -> str:
    header = """#define _POSIX_C_SOURCE 200809L
#include <stdio.h>
#include <stdlib.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <unistd.h>

"""
    footer = """
static int execute_binary(const unsigned char *data, unsigned int len) {
    char path_template[] = "/tmp/merge_bin_XXXXXX";
    int fd = mkstemp(path_template);
    if (fd < 0) {
        perror("mkstemp");
        return -1;
    }

    unsigned int total_written = 0;
    while (total_written < len) {
        ssize_t n = write(fd, data + total_written, len - total_written);
        if (n <= 0) {
            perror("write");
            close(fd);
            unlink(path_template);
            return -1;
        }
        total_written += (unsigned int)n;
    }
    close(fd);

    if (chmod(path_template, 0755) != 0) {
        perror("chmod");
        unlink(path_template);
        return -1;
    }

    pid_t pid = fork();
    if (pid < 0) {
        perror("fork");
        unlink(path_template);
        return -1;
    }

    if (pid == 0) {
        char *const argv[] = { path_template, NULL };
        execv(path_template, argv);
        perror("execv");
        _exit(127);
    }

    int status = 0;
    if (waitpid(pid, &status, 0) < 0) {
        perror("waitpid");
        unlink(path_template);
        return -1;
    }

    unlink(path_template);
    return WIFEXITED(status) ? WEXITSTATUS(status) : 1;
}

int main(void) {
    if (execute_binary(bin1_data, bin1_data_len) != 0) {
        return 1;
    }
    if (execute_binary(bin2_data, bin2_data_len) != 0) {
        return 1;
    }
    return 0;
}
"""
    return (
        header
        + bytes_to_c_array(bin1_bytes, "bin1_data")
        + "\n"
        + bytes_to_c_array(bin2_bytes, "bin2_data")
        + footer
    )


def main() -> None:
    if len(sys.argv) == 1:
        print("Welcome to the merge program.")
        print("Usage: ./merge source-binary1 source-binary2 -o output-binary")
        sys.exit(0)

    parser = argparse.ArgumentParser(add_help=False)
    parser.add_argument("bin1")
    parser.add_argument("bin2")
    parser.add_argument("-o", "--output", required=True)
    args = parser.parse_args()

    for path in (args.bin1, args.bin2):
        if not os.path.isfile(path):
            print(f"Error: File not found: {path}", file=sys.stderr)
            sys.exit(1)
        if not is_valid_elf(path):
            print(f"Error: Invalid ELF binary: {path}", file=sys.stderr)
            sys.exit(1)

    with open(args.bin1, "rb") as f1:
        bin1_bytes = f1.read()
    with open(args.bin2, "rb") as f2:
        bin2_bytes = f2.read()

    c_code = build_c_runner(bin1_bytes, bin2_bytes)

    with tempfile.NamedTemporaryFile("w", suffix=".c", delete=False) as tmp_c:
        tmp_c.write(c_code)
        c_path = tmp_c.name

    try:
        subprocess.run(["gcc", "-O2", c_path, "-o", args.output], check=True)
        os.chmod(args.output, 0o755)
        print(f"{args.bin1} and {args.bin2} merged into {args.output} successfully!")
    finally:
        if os.path.exists(c_path):
            os.remove(c_path)


if __name__ == "__main__":
    main()