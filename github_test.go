package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func mockGitHub(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	old := nixpkgsAPI
	nixpkgsAPI = server.URL
	t.Cleanup(func() {
		nixpkgsAPI = old
		server.Close()
	})
}

func TestChangeWatches(t *testing.T) {
	t.Setenv("PATH", "") // No Nix needed for changes.
	alerts := recordNotifications(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var state atomic.Value
	state.Store("open")
	mockGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/branches/master":
			fmt.Fprint(w, `{"commit":{"sha":"abc1234"}}`)
		case "/pulls/42":
			if state.Load() == "merged" {
				fmt.Fprint(w, `{"state":"closed","merged":true,"title":"hello: fix build on Linux","merge_commit_sha":"abc1234"}`)
			} else {
				fmt.Fprintf(w, `{"state":%q,"title":"hello: fix build","merged":false,"merge_commit_sha":"test-merge"}`, state.Load())
			}
		case "/compare/abc1234...old":
			fmt.Fprint(w, `{"status":"behind"}`)
		case "/compare/abc1234...abc1234":
			fmt.Fprint(w, `{"status":"identical","base_commit":{"commit":{"message":"Merge pull request #42"}}}`)
		case "/compare/def5678...abc1234":
			fmt.Fprint(w, `{"status":"diverged","base_commit":{"commit":{"message":"hello: fix tests\n\nDetails"}}}`)
		case "/compare/def5678...next":
			fmt.Fprint(w, `{"status":"ahead"}`)
		default:
			t.Errorf("unexpected GitHub request: %s", r.URL)
			http.NotFound(w, r)
		}
	})

	for _, args := range []string{"add --branch master --pr 42", "add --branch master --commit DEF5678"} {
		if run(strings.Fields(args), branchHead) != 0 || run(strings.Fields(args), nil) != 0 {
			t.Fatalf("add or duplicate failed: %s", args)
		}
	}
	list, err := loadWatches()
	if err != nil || len(list.Watches) != 2 {
		t.Fatalf("load: %+v, %v", list, err)
	}
	var out strings.Builder
	for _, w := range list.Watches {
		w.showAdded(&out)
	}
	if want := "#1  PR #42: open, watch added\n    hello: fix build\n    master\n" +
		"#2  commit def5678: watch added\n    hello: fix tests\n    master\n"; out.String() != want {
		t.Fatalf("add:\n%s", out.String())
	}
	out.Reset()
	list.print(&out)
	if strings.Contains(out.String(), "hello:") {
		t.Fatalf("titles in compact list:\n%s", out.String())
	}
	for _, want := range []string{"CHANGE", "PR #42", "open", "commit def5678", "not on branch", "master\n"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in list:\n%s", want, out.String())
		}
	}

	for _, status := range []string{"closed", "open", "merged"} {
		state.Store(status)
		if run([]string{"check", "1"}, func(string) (string, error) { return "old", nil }) != 0 || alerts() != "" {
			t.Fatalf("unexpected error or alert for %s: %q", status, alerts())
		}
		l, err := loadWatches()
		if err != nil || len(l.Watches) != 2 || l.Watches[0].available() != status {
			t.Fatalf("expected %s: %+v, %v", status, l, err)
		}
	}
	if run([]string{"check"}, branchHead) != 0 || !strings.Contains(alerts(), "PR #42 on master\nhello: fix build on Linux\nIncluded at abc1234") {
		t.Fatalf("expected PR delivery on branch: %q", alerts())
	}
	if run([]string{"check"}, func(string) (string, error) { return "next", nil }) != 0 ||
		!strings.Contains(alerts(), "commit def5678 on master\nhello: fix tests\nIncluded at next") {
		t.Fatalf("expected commit delivery: %q", alerts())
	}
	if run(strings.Fields("add --branch master --pr 42"), branchHead) != 0 {
		t.Fatal("immediate match failed")
	}
	if l, err := loadWatches(); err != nil || len(l.Watches) != 0 {
		t.Fatalf("matches still saved: %+v, %v", l, err)
	}
}

func TestChangeFailures(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	mockGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pulls/1":
			fmt.Fprint(w, `{"state":"closed","merged":false}`)
		case "/pulls/3":
			fmt.Fprint(w, `{"merged":true,"merge_commit_sha":"1234567"}`)
		case "/compare/1234567...tip":
			fmt.Fprint(w, `{"status":"behind"}`)
		case "/compare/aaaaaaa...tip":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	})
	resolve := func(string) (string, error) { return "tip", nil }
	for _, args := range []string{"probe --pr 3", "probe --commit 1234567"} {
		if run(strings.Fields(args), resolve) != 1 {
			t.Fatalf("branch behind commit should be waiting: %s", args)
		}
	}
	for _, args := range []string{"add --pr 1", "add --pr 2", "add --commit bbbbbbb", "add --commit aaaaaaa"} {
		if run(strings.Fields(args), resolve) != 2 {
			t.Fatalf("expected error: %s", args)
		}
	}
	l, err := loadWatches()
	if err != nil || len(l.Watches) != 1 || l.Watches[0].Commit != "aaaaaaa" || !strings.Contains(l.Watches[0].Error, "503") {
		t.Fatalf("only transient errors should be saved: %+v, %v", l, err)
	}
}
