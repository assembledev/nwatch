package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const usage = `Usage: nwatch probe [--branch BRANCH] [--system SYSTEM] PACKAGE ['>=VERSION']
       nwatch add   [--branch BRANCH] [--system SYSTEM] PACKAGE ['>=VERSION']
       nwatch list
       nwatch check [ID]
       nwatch rm ID`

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
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return fail("usage: nwatch list")
		}
		list, err := loadWatches()
		if err != nil {
			return fail("%v", err)
		}
		list.print(os.Stdout)
		return 0
	case "check", "rm":
		if args[0] == "check" && len(args) == 1 {
			return checkWatches(0, resolve)
		}
		if len(args) != 2 {
			line(os.Stderr, red, usage)
			return 2
		}
		id, err := strconv.Atoi(args[1])
		if err != nil || id < 1 {
			return fail("expected a positive watch ID")
		}
		if args[0] == "rm" {
			return removeWatch(id)
		}
		return checkWatches(id, resolve)
	case "probe", "add":
		return runTarget(args, resolve)
	default:
		return fail("unknown command %q\n%s", args[0], usage)
	}
}

func runTarget(args []string, resolve func(string) (string, error)) int {
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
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

	t := target{Package: attr, Minimum: minimum, Branch: *branch, System: *system}
	if args[0] == "add" {
		return addWatch(t, resolve)
	}
	r, err := t.probe(resolve)
	if err != nil {
		return fail("%v", err)
	}
	return t.show(r)
}

func (t target) show(r result) int {
	code := t.showVerdict(r)
	line(os.Stdout, dim, fmt.Sprintf("  %s @ %.12s · %s", t.Branch, r.Revision, r.System))
	return code
}

func (t target) showVerdict(r result) int {
	style, code := green, 0
	if !r.Match {
		style, code = yellow, 1
	}
	line(os.Stdout, style, r.verdict(t.Package, t.Minimum))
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
