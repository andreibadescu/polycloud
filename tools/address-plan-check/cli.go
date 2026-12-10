package addressplan

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = "usage: address-plan-check [-list] <file>"

// Run is the command: it checks one file and returns the exit code, 0 with no findings, 1 with findings and 2 on a
// usage error, an unreadable file or one larger than MaxSize. It reads no environment variable and no other file.
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("address-plan-check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, usage)
		fs.PrintDefaults()
	}
	list := fs.Bool("list", false, "after a pass, print every exclusion and address value as <cidr> <path>")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	file := fs.Arg(0)
	data, err := readContract(file)
	if err != nil {
		fmt.Fprintf(stderr, "address-plan-check: %v\n", err)
		return 2
	}

	r := Check(data)
	if len(r.Findings) > 0 {
		for _, f := range r.Findings {
			fmt.Fprintln(stdout, FormatFinding(file, f))
		}
		fmt.Fprintf(stdout, "address-plan-check: %s: %d findings\n", file, len(r.Findings))
		return 1
	}
	if *list {
		for _, v := range r.Values {
			fmt.Fprintf(stdout, "%s %s\n", v.Prefix, v.Path)
		}
	}
	fmt.Fprintf(stdout, "address-plan-check: %s: ok, %d active and %d reserved sites, %d leaf ranges\n", file,
		r.Active, r.Reserved, r.Leaves)
	return 0
}

// readContract reads the whole file, at most MaxSize bytes, through a reader with one byte to spare.
func readContract(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(data) > MaxSize {
		return nil, fmt.Errorf("%s: larger than 1 MiB", name)
	}
	return data, nil
}

// FormatFinding is one finding as the command prints it: <file>:<line>: <rule>: <path>: <message>, without
// <line>: when the line is 0 and without <path>: when there is none (syntax).
func FormatFinding(file string, f Finding) string {
	var b strings.Builder
	b.WriteString(file + ":")
	if f.Line > 0 {
		fmt.Fprintf(&b, "%d:", f.Line)
	}
	b.WriteString(" " + f.Rule + ": ")
	if f.Path != "" {
		b.WriteString(f.Path + ": ")
	}
	b.WriteString(f.Message)
	return b.String()
}
