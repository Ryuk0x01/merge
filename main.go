package main

import (
	"fmt"
	"os"
)

const (
	welcomeMsg = "Welcome to the merge program."
	usageMsg   = "Usage: ./merge source-binary1 source-binary2 -o output-binary"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	exePath, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	// If a bundle trailer is present at EOF, act as the launcher for both payloads.
	bundle, ok, err := readTrailer(exePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	if ok {
		return runBundle(exePath, bundle, args)
	}

	// Otherwise, act as the binder.
	if len(args) == 0 {
		fmt.Println(welcomeMsg)
		fmt.Println(usageMsg)
		return 0
	}

	in1, in2, out, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n%s\n", err, usageMsg)
		return 1
	}

	if err := mergeBinaries(exePath, in1, in2, out); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	fmt.Printf("%s and %s merged into %s successfully!\n", in1, in2, out)
	return 0
}

func parseArgs(args []string) (in1, in2, out string, err error) {
	var inputs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-o" {
			if out != "" {
				return "", "", "", fmt.Errorf("duplicate -o flag")
			}
			if i+1 >= len(args) || args[i+1] == "" {
				return "", "", "", fmt.Errorf("missing output file after -o")
			}
			i++
			out = args[i]
			continue
		}
		if len(arg) > 1 && arg[0] == '-' {
			return "", "", "", fmt.Errorf("unknown flag: %s", arg)
		}
		inputs = append(inputs, arg)
	}

	if len(inputs) != 2 {
		return "", "", "", fmt.Errorf("expected exactly 2 input binaries, got %d", len(inputs))
	}
	if out == "" {
		return "", "", "", fmt.Errorf("missing required -o output flag")
	}
	return inputs[0], inputs[1], out, nil
}
