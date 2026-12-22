package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const usage = "Usage: nwatch probe [--branch BRANCH] [--system SYSTEM] PACKAGE ['>=VERSION']"

const (
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	red    = "\x1b[31m"
	dim    = "\x1b[2m"
)

var (
	attributePath  = regexp.MustCompile(`^[a-zA-Z0-9_+@'-]+(\.[a-zA-Z0-9_+@'-]+)*$`)
	minimumVersion = regexp.MustCompile(`^>=[a-zA-Z0-9][a-zA-Z0-9._+~-]*$`)
)

func main() {
	os.Exit(run(os.Args[1:], branchHead))
}

func run(args []string, resolve func(string) (string, error)) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(usage)
		return 0
	}
	if args[0] != "probe" {
		return fail("unknown command %q\n%s", args[0], usage)
	}

	flags := flag.NewFlagSet("probe", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	branch := flags.String("branch", "nixos-unstable", "nixpkgs branch")
	system := flags.String("system", "", "Nix system (default: local system)")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			fmt.Println(usage)
			flags.SetOutput(os.Stdout)
			flags.PrintDefaults()
			return 0
		}
		return fail("%v", err)
	}
	if *branch == "" || flags.NArg() < 1 || flags.NArg() > 2 {
		line(os.Stderr, red, usage)
		return 2
	}
	attr := flags.Arg(0)
	if !attributePath.MatchString(attr) {
		return fail("expected a package attribute like hello or python3Packages.requests")
	}
	if flags.NArg() == 2 && !minimumVersion.MatchString(flags.Arg(1)) {
		return fail("expected a quoted minimum version, e.g. '>=2.4'")
	}
	minimum := strings.TrimPrefix(flags.Arg(1), ">=")

	rev, err := resolve(*branch)
	if err != nil {
		return fail("cannot resolve %s: %v", *branch, err)
	}
	r, err := evaluate(rev, *system, attr, minimum)
	if err != nil {
		return fail("%v", err)
	}

	style, code := green, 0
	if !r.Match {
		style, code = yellow, 1
	}
	line(os.Stdout, style, r.verdict(attr, minimum))
	line(os.Stdout, dim, fmt.Sprintf("  %s @ %.12s · %s", *branch, rev, r.System))
	return code
}

func (r result) verdict(attr, minimum string) string {
	if !r.Found {
		return "✗ " + attr + " not found"
	}
	pkg := strings.TrimSpace(attr + " " + r.Version)
	if minimum == "" {
		return "✓ " + pkg + " available"
	}
	if r.Match {
		return "✓ " + pkg + " satisfies >=" + minimum
	}
	return "✗ " + pkg + " available, need >=" + minimum
}

func fail(format string, args ...any) int {
	line(os.Stderr, red, "nwatch: "+fmt.Sprintf(format, args...))
	return 2
}

func line(out *os.File, style, text string) {
	info, err := out.Stat()
	if err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		text = style + text + "\x1b[0m"
	}
	fmt.Fprintln(out, text)
}
