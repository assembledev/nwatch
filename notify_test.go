package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func writeConfig(t *testing.T, dir, config string) {
	t.Helper()
	dir = filepath.Join(dir, "nwatch")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
}

func recordNotifications(t *testing.T) func() string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	writeConfig(t, dir, `{"destination":"desktop"}`)
	path := filepath.Join(dir, "notify-send")
	script := `#!/bin/sh
printf '%s\n' "$@" >> "$0.log"
exit "$NOTIFY_STATUS"
`
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("NOTIFY_STATUS", "0")
	return func() string {
		t.Helper()
		data, err := os.ReadFile(path + ".log")
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(data)
	}
}

func useStdout(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	t.Setenv("NWATCH_REQUIRE_NOTIFICATION", "")
}

func closedFile(t *testing.T) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	return f
}

func TestStdoutDelivery(t *testing.T) {
	useStdout(t)
	t.Setenv("PATH", "") // Neither Nix nor notify-send is needed on a cache hit.
	seedWatches(t, watch{target: target{Package: "hello"}, Revision: "abc", Match: true})
	resolve := func(string) (string, error) { return "abc", nil }

	original := os.Stdout
	defer func() { os.Stdout = original }()
	os.Stdout = closedFile(t)
	if run([]string{"check"}, resolve) != 2 {
		t.Fatal("expected a write error")
	}
	os.Stdout = original
	if run([]string{"check", "1"}, resolve) != 0 {
		t.Fatal("failed to retry terminal delivery")
	}
	if l, err := loadWatches(); err != nil || len(l.Watches) != 0 {
		t.Fatalf("watch was not retired: %+v, %v", l, err)
	}
}

func TestBrokenStderr(t *testing.T) {
	useStdout(t)
	seedWatches(t,
		watch{target: target{Package: "hello", Branch: "main"}, Revision: "abc", Match: true},
		watch{target: target{Package: "other", Branch: "offline"}},
	)
	original := os.Stderr
	defer func() { os.Stderr = original }()
	os.Stderr = closedFile(t)
	code := run([]string{"check"}, func(branch string) (string, error) {
		if branch == "offline" {
			return "", errors.New("offline")
		}
		return "abc", nil
	})
	l, err := loadWatches()
	if code != 2 || err != nil || len(l.Watches) != 1 || l.Watches[0].ID != 2 || l.Watches[0].Error == "" {
		t.Fatalf("exit %d, expected only the failed lookup to remain: %+v, %v", code, l, err)
	}
}

func TestScheduledDestination(t *testing.T) {
	alerts := recordNotifications(t)
	user := t.TempDir()
	system := os.Getenv("XDG_CONFIG_HOME")
	t.Setenv("XDG_CONFIG_HOME", user)
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	t.Setenv("NWATCH_REQUIRE_NOTIFICATION", "1")
	seedWatches(t, watch{target: target{Package: "hello"}, Revision: "abc", Match: true})
	if run([]string{"check"}, nil) != 2 {
		t.Fatal("unconfigured timer should fail before checking")
	}
	t.Setenv("XDG_CONFIG_DIRS", system)
	writeConfig(t, user, `{"destination":"stdout"}`)
	if run([]string{"check"}, nil) != 2 {
		t.Fatal("user stdout setting must override the system desktop setting")
	}
	for _, invalid := range []string{`{`, `{}`, `{"destination":"typo"}`} {
		writeConfig(t, user, invalid)
		if _, err := configuredDestination(); err == nil {
			t.Fatalf("invalid configuration accepted: %s", invalid)
		}
	}
	path := filepath.Join(user, "nwatch", "config.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	if _, err := configuredDestination(); err == nil {
		t.Fatal("broken config symlink fell through to system settings")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if run([]string{"check"}, func(string) (string, error) { return "abc", nil }) != 0 || alerts() == "" {
		t.Fatal("expected delivery via the configured system destination")
	}
}

func TestDeliveryRetry(t *testing.T) {
	rev := pinnedRevision(t)
	alerts := recordNotifications(t)
	seedWatches(t, watch{
		target:   target{Package: "hello", Minimum: "2.9", Branch: "main", System: "x86_64-linux"},
		Revision: "old", Version: "2.8",
	})
	resolve := func(string) (string, error) { return rev, nil }
	t.Setenv("NOTIFY_STATUS", "1")
	if run([]string{"check"}, resolve) != 2 {
		t.Fatal("expected a delivery error")
	}
	l, err := loadWatches()
	if err != nil || len(l.Watches) != 1 || l.Watches[0].Error != "" || l.Watches[0].NotifyError == "" {
		t.Fatalf("expected pending delivery: %+v, %v", l, err)
	}
	var out strings.Builder
	l.print(&out)
	if !strings.Contains(out.String(), "alert pending") || !strings.Contains(out.String(), l.Watches[0].Version) {
		t.Fatal(out.String())
	}

	first := alerts()
	if !strings.Contains(first, "2.8 → "+l.Watches[0].Version+"  (wanted >=2.9)") {
		t.Fatalf("expected a real version transition, got %q", first)
	}
	// Keep notify-send but make Nix unavailable on the retry.
	bin, _, _ := strings.Cut(os.Getenv("PATH"), ":")
	t.Setenv("PATH", bin)
	t.Setenv("NOTIFY_STATUS", "0")
	if run([]string{"check", "1"}, resolve) != 0 || run([]string{"check"}, nil) != 0 {
		t.Fatal("expected a successful retry and an idle check")
	}
	l, err = loadWatches()
	if err != nil || l.LastID != 1 || len(l.Watches) != 0 || alerts() != first+first {
		t.Fatalf("unexpected state after retry: %+v, %v, %q", l, err, alerts())
	}
}

func TestDeliveryTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list watchlist
		updates := make(map[int]update)
		for i := 1; i <= 5; i++ {
			list.Watches = append(list.Watches, watch{ID: i})
			updates[i] = update{result: &watch{ID: i, Match: true}}
		}
		start := time.Now()
		calls := 0
		list.apply(updates, func(ctx context.Context, title, body string) string {
			calls++
			<-ctx.Done()
			return "timed out"
		})
		if calls != 3 || time.Since(start) != 15*time.Second || len(list.Watches) != 5 {
			t.Fatalf("%d attempts in %v, %d watches left", calls, time.Since(start), len(list.Watches))
		}
	})
}

func TestOverlappingChecks(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"second check delivers", nil, 0},
		{"second lookup fails", errors.New("offline"), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alerts := recordNotifications(t)
			seedWatches(t, watch{
				target:   target{Package: "hello", Branch: "main", System: "x86_64-linux"},
				Revision: "abc", Match: true, Checked: time.Now().UTC(),
			})
			code := run([]string{"check", "1"}, func(string) (string, error) {
				second := run([]string{"check"}, func(string) (string, error) { return "abc", tc.err })
				if second != tc.want {
					t.Fatalf("second check: exit %d, want %d", second, tc.want)
				}
				return "abc", nil
			})
			l, err := loadWatches()
			if code != 0 || err != nil || len(l.Watches) != 0 || strings.Count(alerts(), "hello on main") != 1 {
				t.Fatalf("expected one delivery: exit %d, %+v, %v, %q", code, l, err, alerts())
			}
		})
	}
}
