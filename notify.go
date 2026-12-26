package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// With no notifier, the stdout report is the delivery.
type notifier func(ctx context.Context, title, body string) string

func configuredDestination() (notifier, error) {
	home, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dirs := os.Getenv("XDG_CONFIG_DIRS")
	if dirs == "" {
		dirs = "/etc/xdg"
	}
	for _, dir := range append([]string{home}, filepath.SplitList(dirs)...) {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, "nwatch", "config.json")
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var config struct {
			Destination string     `json:"destination"`
			Ntfy        ntfyConfig `json:"ntfy"`
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&config); err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		if len(bytes.TrimSpace(data[decoder.InputOffset():])) != 0 {
			return nil, fmt.Errorf("%s: unexpected data after configuration", path)
		}
		switch config.Destination {
		case "stdout":
			return nil, nil
		case "desktop":
			return notifyDesktop, nil
		case "ntfy":
			return config.Ntfy.notifier(filepath.Dir(path))
		default:
			return nil, fmt.Errorf("%s: destination must be stdout, desktop or ntfy", path)
		}
	}
	return nil, nil
}

const alertFailed = "alert failed"

func (w watch) deliver(deadline time.Time, send notifier) string {
	timeout := min(5*time.Second, time.Until(deadline))
	if timeout <= 0 {
		return "delivery time limit reached"
	}
	title := w.name() + " on " + w.Branch
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if w.isChange() {
		body := strings.TrimSpace(fmt.Sprintf("%s\nIncluded at %.12s", w.Title, w.Revision))
		return send(ctx, title, body)
	}
	body := "Available"
	if w.Version != "" {
		body = "First seen at " + w.Version
		if w.Previous != "" {
			body = w.Previous + " → " + w.Version
		}
	}
	if w.Minimum != "" {
		body += "  (wanted >=" + w.Minimum + ")"
	}
	body += fmt.Sprintf("\n%s at %.12s", w.System, w.Revision)

	return send(ctx, title, body)
}

func notifyDesktop(ctx context.Context, title, body string) string {
	// The desktop accepts markup in the body. Keep package metadata literal.
	body = strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(body)
	err := exec.CommandContext(ctx, "notify-send", "--app-name=nwatch", "--", title, body).Run()
	switch {
	case err == nil:
		return ""
	case errors.Is(err, exec.ErrNotFound):
		return "notify-send not found (install libnotify)"
	case ctx.Err() != nil:
		return "desktop notification timed out"
	default:
		return alertFailed
	}
}
