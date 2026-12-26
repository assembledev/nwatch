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

const usage = `Usage: nwatch COMMAND [ARGS]

  probe [OPTIONS] TARGET                  Check once (exit 1 if waiting)
  add   [OPTIONS] TARGET                  Save a watch if still waiting
  list                                    Show saved results offline
  check [ID]                              Check one or all watches
  rm ID                                   Cancel a watch

Targets for probe and add:
  PACKAGE ['>=VERSION']
  --pr NUMBER       Nixpkgs pull request
  --commit SHA      Nixpkgs commit (7-40 hex digits)

Options for probe and add:
  --branch BRANCH   Nixpkgs branch (default: nixos-unstable)
  --system SYSTEM   Nix system for packages (default: local system)`

var (
	attributePath  = regexp.MustCompile(`^[a-zA-Z0-9_+@'-]+(\.[a-zA-Z0-9_+@'-]+)*$`)
	minimumVersion = regexp.MustCompile(`^>=[a-zA-Z0-9][a-zA-Z0-9._+~-]*$`)
	prNumber       = regexp.MustCompile(`^[1-9][0-9]*$`)
	commitSHA      = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
)

func main() {
	os.Exit(run(os.Args[1:], branchHead))
}

func help() int {
	fmt.Println(usage)
	return 0
}

func run(args []string, resolve func(string) (string, error)) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return help()
	}
	switch args[0] {
	case "probe", "add":
		return runTarget(args[0], args[1:], resolve)
	case "list", "check", "rm":
		return runSaved(args[0], args[1:], resolve)
	default:
		return fail("unknown command %q\n%s", args[0], usage)
	}
}

func runSaved(command string, args []string, resolve func(string) (string, error)) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		return help()
	}
	if command == "list" {
		if len(args) != 0 {
			return fail("usage: nwatch list")
		}
		list, err := loadWatches()
		if err != nil {
			return fail("%v", err)
		}
		list.print(os.Stdout)
		return 0
	}
	if command == "check" && len(args) == 0 {
		return checkWatches(0, resolve)
	}
	if len(args) != 1 {
		line(os.Stderr, red, usage)
		return 2
	}
	id, err := strconv.Atoi(args[0])
	if err != nil || id < 1 {
		return fail("expected a positive watch ID")
	}
	if command == "rm" {
		return removeWatch(id)
	}
	return checkWatches(id, resolve)
}

func runTarget(command string, args []string, resolve func(string) (string, error)) int {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var t target
	flags.StringVar(&t.Branch, "branch", "nixos-unstable", "")
	flags.StringVar(&t.System, "system", "", "")
	flags.Func("pr", "", func(value string) error {
		if !prNumber.MatchString(value) {
			return fmt.Errorf("expected a positive PR number")
		}
		t.PR = value
		return nil
	})
	flags.Func("commit", "", func(value string) error {
		if !commitSHA.MatchString(value) {
			return fmt.Errorf("expected 7-40 hex digits")
		}
		t.Commit = strings.ToLower(value)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return help()
		}
		return fail("%v", err)
	}
	switch {
	case t.Branch == "":
		return fail("expected a branch name")
	case t.isChange():
		if flags.NArg() != 0 || t.System != "" || (t.PR != "" && t.Commit != "") {
			return fail("use --pr or --commit without a package, version or --system")
		}
	case flags.NArg() < 1 || flags.NArg() > 2:
		line(os.Stderr, red, usage)
		return 2
	case !attributePath.MatchString(flags.Arg(0)):
		return fail("expected a package attribute like hello or python3Packages.requests")
	case flags.NArg() == 2 && !minimumVersion.MatchString(flags.Arg(1)):
		return fail("expected a quoted minimum version, e.g. '>=2.4'")
	default:
		t.Package = flags.Arg(0)
		t.Minimum = strings.TrimPrefix(flags.Arg(1), ">=")
	}

	if command == "add" {
		return addWatch(t, resolve)
	}
	r, err := t.probe(resolve)
	if err != nil {
		return fail("%v", err)
	}
	return t.show(r, false)
}

func fail(format string, args ...any) int {
	line(os.Stderr, red, "nwatch: "+fmt.Sprintf(format, args...))
	return 2
}
