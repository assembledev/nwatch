package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestHelp(t *testing.T) {
	for _, command := range []string{"probe", "add", "list", "check", "rm"} {
		for _, flag := range []string{"-h", "--help"} {
			if code := run([]string{command, flag}, nil); code != 0 {
				t.Errorf("%s %s: exit %d", command, flag, code)
			}
		}
	}
}

func TestVerdict(t *testing.T) {
	for _, tc := range []struct {
		result  result
		minimum string
		want    string
	}{
		{result{}, "", "hello: not found"},
		{result{Found: true, Match: true}, "", "hello: available"},
		{result{Found: true, Match: true, Version: "2.12"}, "", "hello: 2.12 available"},
		{result{Found: true, Match: true, Version: "2.12"}, "2.12", "hello: 2.12 satisfies >=2.12"},
		{result{Found: true, Version: "2.12"}, "2.13", "hello: 2.12   need >=2.13"},
	} {
		if got := style(false).verdict(target{Package: "hello", Minimum: tc.minimum}, tc.result, false); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func pinnedRevision(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("requires Nix and access to nixpkgs")
	}
	// Use the dev shell's nixpkgs pin instead of a moving GitHub branch.
	data, err := os.ReadFile("flake.lock")
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Nodes map[string]struct{ Locked struct{ Rev string } }
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatal(err)
	}
	rev := lock.Nodes["nixpkgs"].Locked.Rev
	if rev == "" {
		t.Fatal("missing nixpkgs revision")
	}
	return rev
}

func TestProbe(t *testing.T) {
	rev := pinnedRevision(t)
	for _, tc := range []struct {
		args string
		want int
	}{
		{"hello", 0},
		{"--system x86_64-linux vscode >=1", 0},
		{"hello >=2.9", 0}, // Nix compares numeric components, not strings.
		{"hello >=9999", 1},
		{"--system aarch64-linux python3Packages.requests", 0},
		{"nwatch-missing-package >=1", 1},
		{"lib", 2}, // An attribute set is not a package.
	} {
		t.Run(tc.args, func(t *testing.T) {
			code := run(strings.Fields("probe "+tc.args), func(branch string) (string, error) {
				if branch != "nixos-unstable" {
					t.Fatalf("unexpected default branch %q", branch)
				}
				return rev, nil
			})
			if code != tc.want {
				t.Fatalf("exit %d, want %d", code, tc.want)
			}
		})
	}
}

func TestNixError(t *testing.T) {
	log := `@nix {"level":1,"raw_msg":"a warning"}
@nix {"level":0,"msg":"evaluation trace","raw_msg":"package is broken\nadditional details"}`
	if got := nixError([]byte(log)).Error(); got != "package is broken" {
		t.Errorf("unexpected diagnostic: %q", got)
	}
}

func TestBranchFailure(t *testing.T) {
	code := run([]string{"probe", "--branch", "master", "hello"}, func(branch string) (string, error) {
		if branch != "master" {
			t.Fatalf("unexpected branch %q", branch)
		}
		return "", errors.New("offline")
	})
	if code != 2 {
		t.Fatalf("exit %d, want lookup error", code)
	}
}

func TestInvalidTarget(t *testing.T) {
	for _, args := range []string{
		"probe", "probe a..b", "probe hello =2", "probe hello >=", "probe a b c",
		"probe --pr 0", "probe --pr abc", "probe --commit dead", "probe --commit notasha",
		"probe --pr 1 hello", "probe --commit abc1234 >=1", "probe --pr 1 --commit abc1234",
		"probe --system x86_64-linux --pr 1",
	} {
		code := run(strings.Fields(args), func(string) (string, error) {
			t.Fatalf("%q should fail before resolving a branch", args)
			return "", nil
		})
		if code != 2 {
			t.Errorf("%q: exit %d, want usage error", args, code)
		}
	}
}
