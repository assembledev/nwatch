package main

import (
	"strings"
	"testing"
	"time"
)

func TestNixDiff(t *testing.T) {
	then := time.Now().Add(-12 * time.Minute)
	watches := []watch{
		{ID: 1, target: target{Package: "edgepad", Branch: "nixos-unstable", System: "x86_64-linux"}, Checked: then},
		{ID: 2, target: target{Package: "hyprland", Minimum: "0.58.0", Branch: "nixos-unstable", System: "x86_64-linux"}, Checked: then, Version: "0.57.2"},
		{ID: 3, target: target{Package: "firefox", Minimum: "155.0", Branch: "nixos-unstable", System: "x86_64-linux"}, Checked: then, Version: "154.0"},
	}
	var out strings.Builder
	watchlist{Watches: watches}.print(&out)
	want := `    PACKAGE    WANTED     ON BRANCH   CHECKED
#1  edgepad    any        not found   12m ago
#2  hyprland   >=0.58.0   0.57.2      12m ago
#3  firefox    >=155.0    154.0       12m ago
    nixos-unstable (x86_64-linux)
`
	if out.String() != want {
		t.Fatalf("list:\n%s\nwant:\n%s", out.String(), want)
	}

	for i := range watches {
		watches[i].Revision = "74c871c5e93a1234"
	}
	watches[1].Previous, watches[1].Version, watches[1].Match = "0.57.2", "0.58.1", true
	out.Reset()
	want = `#1  edgepad:   not found
#2  hyprland:  0.57.2 → 0.58.1   matched
#3  firefox:   154.0             need >=155.0
    nixos-unstable@74c871c5e93a (x86_64-linux)
`
	if err := showChecks(&out, &out, watches, "matched"); err != nil || out.String() != want {
		t.Fatalf("check:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestCheckChangeTitles(t *testing.T) {
	watches := []watch{
		{ID: 6, target: target{PR: "42", Branch: "main"}, PRState: "open", Title: "hello: fix build", Revision: "abc"},
		{ID: 7, target: target{PR: "43", Branch: "main"}, PRState: "merged", Title: "hello: fix tests", Revision: "abc"},
	}
	var out strings.Builder
	want := `#6  PR #42:  open     hello: fix build
#7  PR #43:  merged   hello: fix tests
    main@abc
`
	if err := showChecks(&out, &out, watches, "matched"); err != nil || out.String() != want {
		t.Fatalf("check:\n%s\nwant:\n%s", out.String(), want)
	}

	out.Reset()
	commit := watch{ID: 8, target: target{Commit: "def5678", Branch: "main"}, Match: true, Title: "hello: update", Revision: "abc"}
	if err := showChecks(&out, &out, []watch{commit}, "notified"); err != nil || out.String() != "#8  commit def5678: on branch   notified   hello: update\n    main@abc\n" {
		t.Fatal(out.String())
	}
}

func TestCheckFailureOutput(t *testing.T) {
	watches := []watch{
		{ID: 1, target: target{Package: "edgepad", Branch: "nixos-unstable", System: "x86_64-linux"}, Revision: "abc"},
		{ID: 2, target: target{Package: "hyprland", Minimum: "0.58.0", Branch: "nixos-unstable", System: "x86_64-linux"}, Revision: "abc",
			Previous: "0.57.2", Version: "0.58.1", Match: true, NotifyError: alertFailed},
		{ID: 3, target: target{Package: "firefox", Minimum: "155.0", Branch: "nixos-unstable", System: "x86_64-linux"}, Error: "evaluation failed"},
	}
	var out strings.Builder
	want := `#1  edgepad:   not found
#2  hyprland:  0.57.2 → 0.58.1
    alert failed: watch kept for retry
#3  firefox:   evaluation failed
    nixos-unstable@abc (x86_64-linux)
`
	if err := showChecks(&out, &out, watches, "notified"); err != nil || out.String() != want {
		t.Fatalf("check:\n%s\nwant:\n%s", out.String(), want)
	}
	out.Reset()
	watchlist{Watches: watches}.print(&out)
	if !strings.Contains(out.String(), "    #2 alert pending, #3 evaluation failed\n") {
		t.Fatal(out.String())
	}
}

func TestCheckScopes(t *testing.T) {
	watches := []watch{
		{ID: 7, target: target{Package: "linuxPackages_6_18.kernel", Minimum: "6.18.66", Branch: "master", System: "aarch64-linux"},
			Previous: "6.18.65", Version: "6.18.67", Match: true, Revision: "abc"},
		{ID: 8, target: target{Package: "edgepad", Branch: "master", System: "x86_64-linux"}, Error: "offline", Revision: "stale"},
		{ID: 12, target: target{Package: "other", Branch: "master", System: "aarch64-linux"}, Revision: "abc"},
	}
	var out strings.Builder
	want := `#7   linuxPackages_6_18.kernel:
     6.18.65 → 6.18.67   notified
#12  other:  not found
     master@abc (aarch64-linux)

#8  edgepad: offline
    master (x86_64-linux)
`
	if err := showChecks(&out, &out, watches, "notified"); err != nil || out.String() != want {
		t.Fatalf("check:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestAddOutput(t *testing.T) {
	w := watch{ID: 2, target: target{Package: "hyprland", Minimum: "0.58.0", Branch: "nixos-unstable", System: "x86_64-linux"}, Version: "0.57.2"}
	var out strings.Builder
	w.showAdded(&out)
	if want := "#2  hyprland: 0.57.2   watching for >=0.58.0\n    nixos-unstable (x86_64-linux)\n"; out.String() != want {
		t.Fatal(out.String())
	}
	r := result{Found: true, Match: true, Version: "0.58.1"}
	if got := style(false).verdict(w.target, r, true); got != "hyprland: 0.58.1 already available, no watch added" {
		t.Fatal(got)
	}
}
