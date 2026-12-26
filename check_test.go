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
	alerts := recordNotifications(t)
	rev := pinnedRevision(t)
	resolve := func(string) (string, error) { return rev, nil }
	seedWatches(t,
		watch{target: target{Package: "steam", Branch: "main", System: "aarch64-linux"}}, // throws on non-x86
		watch{target: target{Package: "hello", Minimum: "2.9", Branch: "main", System: "aarch64-linux"}, Revision: "old"},
		watch{target: target{Package: "hello", Minimum: "9999", Branch: "main", System: "aarch64-linux"}, Revision: "old", Version: "9999", Match: true, NotifyError: "offline"},
		watch{target: target{Package: "nwatch-missing-test", Branch: "main", System: "aarch64-linux"}},
	)
	if run([]string{"check"}, resolve) != 2 {
		t.Fatal("expected a package error")
	}
	l, err := loadWatches()
	if err != nil || len(l.Watches) != 3 {
		t.Fatalf("load: %+v, %v", l, err)
	}
	w := l.Watches
	if w[0].Error == "" || w[1].ID != 3 || w[1].Revision != rev || w[1].Version == "" {
		t.Fatalf("expected the failed watch and the two pending watches: %+v", w)
	}
	if w[1].Match || w[1].NotifyError != "" || w[1].Previous != "" {
		t.Fatalf("stale delivery after rollback: %+v", w[1])
	}
	if w[2].Revision != rev || w[2].Version != "" || w[2].Match {
		t.Fatalf("missing package: %+v", w[2])
	}
	want := "--app-name=nwatch\n--\nhello on main\nFirst seen at " + w[1].Version + "  (wanted >=2.9)\naarch64-linux at " + rev[:12] + "\n"
	if got := alerts(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	t.Setenv("PATH", "") // A successful check at the same revision needs no Nix.
	if run([]string{"check", "3"}, resolve) != 0 {
		t.Fatal("waiting should exit 0")
	}
	after, err := loadWatches()
	if err != nil || after.Watches[0] != w[0] || !after.Watches[1].Checked.After(w[1].Checked) || after.Watches[2] != w[2] {
		t.Fatalf("check by ID touched the wrong watches: %+v, %v", after, err)
	}
}

func TestRetryUnchangedRevision(t *testing.T) {
	alerts := recordNotifications(t)
	rev := pinnedRevision(t)
	then := time.Now().UTC().Add(-time.Hour)
	seedWatches(t, watch{
		target:   target{Package: "hello", Branch: "one", System: "x86_64-linux"},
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
	if strings.Contains(out.String(), "old") || !strings.Contains(out.String(), "unknown") || !strings.Contains(out.String(), "offline") {
		t.Fatalf("stale success after failed check: %s", out.String())
	}
	if run([]string{"check"}, func(string) (string, error) { return rev, nil }) != 0 {
		t.Fatal("retry failed")
	}
	l, err = loadWatches()
	if err != nil || len(l.Watches) != 0 {
		t.Fatalf("expected the watch to retire: %+v, %v", l, err)
	}
	if got := alerts(); strings.Count(got, "hello on one\nold → ") != 1 || strings.Contains(got, "→ old") {
		t.Fatalf("stale result after retry: %q", got)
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
	alerts := recordNotifications(t)
	seedWatches(t, watch{target: target{Package: "hello", Branch: "one"}, Revision: "abc", Match: true})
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
	if alerts() != "" {
		t.Fatal("sent a notification for a removed watch")
	}
}
