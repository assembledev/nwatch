package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recordNotifications(t *testing.T) func() string {
	t.Helper()
	dir := t.TempDir()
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

func TestDeliveryRetry(t *testing.T) {
	t.Setenv("PATH", "") // Delivery can retry without re-evaluating the package.
	alerts := recordNotifications(t)
	seedWatches(t, watch{
		target:   target{"hello", "2.4", "main", "x86_64-linux"},
		Revision: "abc", Version: "2.5", Match: true,
	})
	resolve := func(string) (string, error) { return "abc", nil }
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
	if !strings.Contains(out.String(), "✓ 2.5") || !strings.Contains(out.String(), "notification failed") {
		t.Fatal(out.String())
	}

	t.Setenv("NOTIFY_STATUS", "0")
	if run([]string{"check", "1"}, resolve) != 0 || run([]string{"check"}, nil) != 0 {
		t.Fatal("expected a successful retry and an idle check")
	}
	l, err = loadWatches()
	if err != nil || l.LastID != 1 || len(l.Watches) != 0 || strings.Count(alerts(), "hello 2.5") != 2 {
		t.Fatalf("unexpected state after retry: %+v, %v, %q", l, err, alerts())
	}
}

func TestOverlappingChecks(t *testing.T) {
	alerts := recordNotifications(t)
	seedWatches(t, watch{target: target{"hello", "", "main", "x86_64-linux"}, Revision: "abc", Match: true})
	// Finish the second check while the first one is still resolving the branch.
	code := run([]string{"check"}, func(string) (string, error) {
		if run([]string{"check"}, func(string) (string, error) { return "abc", nil }) != 0 {
			t.Fatal("second check failed")
		}
		return "abc", nil
	})
	if code != 0 || strings.Count(alerts(), "hello reached main") != 1 {
		t.Fatalf("expected one delivery, got %q", alerts())
	}
}
