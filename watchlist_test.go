package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWatchlist(t *testing.T) {
	alerts := recordNotifications(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	rev := pinnedRevision(t)
	resolve := func(string) (string, error) { return rev, nil }
	mustBeOffline := func(string) (string, error) {
		t.Fatal("unexpected branch lookup")
		return "", nil
	}

	if run([]string{"add", "hello"}, resolve) != 0 || run([]string{"add", "lib"}, resolve) != 2 {
		t.Fatal("expected an immediate match and an invalid target")
	}
	if l, err := loadWatches(); err != nil || len(l.Watches) != 0 {
		t.Fatalf("unexpected watches: %+v, %v", l, err)
	}
	if run([]string{"add", "hello", ">=9999"}, resolve) != 0 {
		t.Fatal("add failed")
	}
	l, err := loadWatches()
	if err != nil || len(l.Watches) != 1 {
		t.Fatalf("load: %+v, %v", l, err)
	}
	w := l.Watches[0]
	if w.ID != 1 || w.Package != "hello" || w.Minimum != "9999" || w.System == "" || w.Version == "" || w.Checked.IsZero() || w.Revision != rev {
		t.Fatalf("bad watch: %+v", w)
	}
	if run([]string{"add", "--system", w.System, "hello", ">=9999"}, mustBeOffline) != 0 {
		t.Fatal("duplicate failed")
	}
	if run([]string{"add", "--branch", "master", "nwatch-missing-test"}, resolve) != 0 {
		t.Fatal("missing package should be watchable")
	}

	t.Setenv("PATH", "")
	if run([]string{"list"}, mustBeOffline) != 0 || run([]string{"rm", "1"}, mustBeOffline) != 0 {
		t.Fatal("offline list or remove failed")
	}
	l, err = loadWatches()
	if err != nil || len(l.Watches) != 1 || l.Watches[0].ID != 2 || l.Watches[0].Branch != "master" {
		t.Fatalf("unexpected remaining watches: %+v, %v", l, err)
	}
	var out strings.Builder
	l.print(&out)
	if !strings.Contains(out.String(), "not found") || !strings.Contains(out.String(), "Last checked") {
		t.Fatal(out.String())
	}
	if run([]string{"rm", "1"}, mustBeOffline) != 2 {
		t.Fatal("unknown ID accepted")
	}
	if alerts() != "" {
		t.Fatal("watchlist edits should not send notifications")
	}
}

func TestUnavailableBranch(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", t.TempDir())
	args := []string{"add", "--system", "x86_64-linux", "hello"}
	if run(args, func(string) (string, error) { return "", errBranchNotFound }) != 2 {
		t.Fatal("expected a branch error")
	}
	if run(args, func(string) (string, error) { return "", errors.New("offline") }) != 2 {
		t.Fatal("expected a lookup error")
	}
	l, err := loadWatches()
	if err != nil || len(l.Watches) != 1 || !strings.Contains(l.Watches[0].Error, "offline") {
		t.Fatalf("expected only the transient failure: %+v, %v", l, err)
	}
	l.Watches[0].Checked = time.Now().Add(-12 * time.Minute)
	var out strings.Builder
	l.print(&out)
	if !strings.Contains(out.String(), "12 min ago") || !strings.Contains(out.String(), "offline") || strings.Contains(out.String(), "not found") {
		t.Fatal(out.String())
	}
}

func TestDamagedWatchlist(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path := filepath.Join(os.Getenv("XDG_STATE_HOME"), "nwatch", "watches.json")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if run([]string{"rm", "1"}, nil) != 2 {
		t.Fatal("expected invalid JSON error")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "{" {
		t.Fatal("corrupt state was overwritten")
	}
}
