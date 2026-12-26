package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNtfyDelivery(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing or incorrect bearer token")
		}
		var got struct{ Topic, Title, Message string }
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		if got.Topic != "my-topic" || got.Title != "hello on main" ||
			got.Message != "2.8 → 2.10  (wanted >=2.9)\nx86_64-linux at 123456789abc" {
			t.Errorf("unexpected notification: %+v", got)
		}
		if calls.Add(1) == 1 {
			http.Error(w, "test-token on my-topic", http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"event":"message","id":"ack","topic":"my-topic"}`)
	}))
	defer server.Close()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("NWATCH_REQUIRE_NOTIFICATION", "1")
	writeConfig(t, dir, fmt.Sprintf(`{"destination":"ntfy","ntfy":{"server":%q,"topic":"my-topic","tokenFile":"token"}}`, server.URL))
	token := filepath.Join(dir, "nwatch", "token")
	if err := os.WriteFile(token, []byte("test-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const rev = "123456789abcdef"
	seedWatches(t, watch{
		target: target{Package: "hello", Minimum: "2.9", Branch: "main", System: "x86_64-linux"}, Revision: rev,
		Match: true, Previous: "2.8", Version: "2.10",
	})
	resolve := func(string) (string, error) { return rev, nil }
	if run([]string{"check"}, resolve) != 2 || calls.Load() != 1 {
		t.Fatal("expected one failed attempt")
	}
	list, err := loadWatches()
	if err != nil || len(list.Watches) != 1 || list.Watches[0].NotifyError != "ntfy returned HTTP 429" {
		t.Fatalf("unexpected pending delivery: %+v, %v", list, err)
	}
	if run([]string{"check", "1"}, resolve) != 0 || run([]string{"check"}, nil) != 0 || calls.Load() != 2 {
		t.Fatal("expected a successful retry and an idle check")
	}
}

func TestNtfyResponse(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{200, `{"id":"ok","event":"message","topic":"hello"}`, ""},
		{200, "<html>Sign in</html>", "invalid ntfy response"},
		{200, `{"id":"ok","event":"message","topic":"other"}`, "invalid ntfy response"},
		{307, "", "ntfy returned HTTP 307"},
		{401, "", "ntfy returned HTTP 401"},
		{503, "", "ntfy returned HTTP 503"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" || r.URL.Path != "/" {
				t.Error("unexpected authorization or redirect")
			}
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(tc.status)
			fmt.Fprint(w, tc.body)
		}))
		send, err := (ntfyConfig{Server: server.URL + "/", Topic: "hello"}).notifier("")
		if err != nil {
			t.Fatal(err)
		}
		if got := send(t.Context(), "title", "body"); got != tc.want {
			t.Errorf("HTTP %d: got %q, want %q", tc.status, got, tc.want)
		}
		server.Close()
	}
}

func TestNtfyConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, fields := range []string{
		`"topic":"test"`,
		`"server":"https://example.org"`,
		`"server":"https://user:secret@example.org","topic":"test"`,
		`"server":"https://example.org/test","topic":"test"`,
		`"server":"https://example.org","topic":"bad/topic"`,
		`"server":"https://example.org","topic":"test","token":"secret"`,
		fmt.Sprintf(`"server":"https://example.org","topic":"test","tokenFile":%q`, empty),
		fmt.Sprintf(`"server":"https://example.org","topic":"test","tokenFile":%q`, empty+".missing"),
	} {
		writeConfig(t, dir, `{"destination":"ntfy","ntfy":{`+fields+`}}`)
		if _, err := configuredDestination(); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected a safe configuration error for %s, got %v", fields, err)
		}
	}
}
