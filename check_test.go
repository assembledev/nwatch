package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func seedWatches(t *testing.T, watches ...watch) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for i := range watches {
		watches[i].ID = i + 1
	}
	if err := editWatches(func(l *watchlist) error {
		l.LastID, l.Watches = len(watches), watches
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPendingBatches(t *testing.T) {
	watches := []watch{
		{target: target{Branch: "one", System: "x86_64-linux"}},
		{target: target{Branch: "two", System: "x86_64-linux"}},
		{target: target{Branch: "one", System: "aarch64-linux"}},
		{target: target{Branch: "three", System: "x86_64-linux"}},
		{target: target{Branch: "one", System: "x86_64-linux"}, Revision: "abc"},
	}
	calls := make(map[string]int)
	groups := pending(watches, func(branch string) (string, error) {
		calls[branch]++
		if branch == "three" {
			return "def", nil
		}
		return "abc", nil
	})
	if calls["one"] != 1 || calls["two"] != 1 || calls["three"] != 1 {
		t.Fatalf("branch lookups: %v", calls)
	}
	if len(groups) != 3 || len(groups[batch{"abc", "x86_64-linux"}]) != 2 ||
		len(groups[batch{"abc", "aarch64-linux"}]) != 1 || len(groups[batch{"def", "x86_64-linux"}]) != 1 {
		t.Fatalf("unexpected batches: %v", groups)
	}
	if watches[4].Checked.IsZero() {
		t.Fatal("unchanged revision was not confirmed")
	}
}

func TestCheck(t *testing.T) {
	rev := pinnedRevision(t)
	resolve := func(string) (string, error) { return rev, nil }
	seedWatches(t,
		watch{target: target{"steam", "", "main", "aarch64-linux"}}, // throws on non-x86
		watch{target: target{"hello", "2.9", "main", "aarch64-linux"}, Revision: "old"},
		watch{target: target{"hello", "9999", "main", "aarch64-linux"}, Revision: "old", Version: "9999", Match: true},
		watch{target: target{"nwatch-missing-test", "", "main", "aarch64-linux"}},
	)
	if run([]string{"check"}, resolve) != 2 {
		t.Fatal("expected a package error")
	}
	l, err := loadWatches()
	if err != nil || len(l.Watches) != 4 {
		t.Fatalf("load: %+v, %v", l, err)
	}
	w := l.Watches
	if w[0].Error == "" || !w[1].Match || w[1].Revision != rev || w[1].Version == "" {
		t.Fatalf("one failure should not hide a match: %+v", w)
	}
	if w[2].Match || w[2].Version != w[1].Version {
		t.Fatalf("stale match after rollback: %+v", w[2])
	}
	if w[3].Revision != rev || w[3].Version != "" || w[3].Match {
		t.Fatalf("missing package: %+v", w[3])
	}
	var out strings.Builder
	l.print(&out)
	if !strings.Contains(out.String(), "✓ "+w[1].Version) || !strings.Contains(out.String(), "not found") {
		t.Fatal(out.String())
	}

	t.Setenv("PATH", "") // A successful check at the same revision needs no Nix.
	if run([]string{"check", "3"}, resolve) != 0 {
		t.Fatal("waiting should exit 0")
	}
	after, err := loadWatches()
	if err != nil || after.Watches[0] != w[0] || after.Watches[1] != w[1] || !after.Watches[2].Checked.After(w[2].Checked) {
		t.Fatalf("check by ID touched the wrong watches: %+v, %v", after, err)
	}
}

func TestRetryUnchangedRevision(t *testing.T) {
	rev := pinnedRevision(t)
	then := time.Now().UTC().Add(-time.Hour)
	seedWatches(t, watch{
		target:   target{"hello", "", "one", "x86_64-linux"},
		Revision: rev, Checked: then, Version: "old", Match: true,
	})
	offline := func(string) (string, error) { return "", errors.New("offline") }
	for range 2 {
		if run([]string{"check"}, offline) != 2 {
			t.Fatal("expected a lookup error")
		}
	}
	l, err := loadWatches()
	if err != nil || l.Watches[0].LastGood != then || l.Watches[0].Version != "old" || !strings.Contains(l.Watches[0].Error, "offline") {
		t.Fatalf("lost previous observation: %+v, %v", l, err)
	}
	var out strings.Builder
	l.print(&out)
	if strings.Contains(out.String(), "✓") || !strings.Contains(out.String(), "offline") {
		t.Fatalf("stale success after failed check: %s", out.String())
	}
	if run([]string{"check"}, func(string) (string, error) { return rev, nil }) != 0 {
		t.Fatal("retry failed")
	}
	l, err = loadWatches()
	if err != nil || !l.Watches[0].Match || l.Watches[0].Version == "old" || l.Watches[0].Error != "" || !l.Watches[0].LastGood.IsZero() {
		t.Fatalf("stale result after retry: %+v, %v", l, err)
	}
}

func TestCheckEmptyAndInvalid(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for args, want := range map[string]int{"check": 0, "check 1": 2, "check 0": 2, "check x": 2, "check 1 2": 2} {
		if code := run(strings.Fields(args), nil); code != want {
			t.Errorf("%s: exit %d, want %d", args, code, want)
		}
	}
}

func TestCheckPreservesEdits(t *testing.T) {
	seedWatches(t, watch{target: target{Package: "hello", Branch: "one"}, Revision: "abc"})
	if run([]string{"check"}, func(string) (string, error) {
		if err := editWatches(func(l *watchlist) error {
			l.LastID = 2
			l.Watches = []watch{{ID: 2, target: target{Package: "other"}}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return "abc", nil
	}) != 0 {
		t.Fatal("check failed")
	}
	l, err := loadWatches()
	if err != nil || len(l.Watches) != 1 || l.Watches[0].ID != 2 || !l.Watches[0].Checked.IsZero() {
		t.Fatalf("concurrent edit lost: %+v, %v", l, err)
	}
}
