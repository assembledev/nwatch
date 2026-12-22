package main

import (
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

type destination string

const (
	stdout  destination = "stdout"
	desktop destination = "desktop"
)

func configuredDestination() (destination, error) {
	home, err := os.UserConfigDir()
	if err != nil {
		return "", err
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
			return "", err
		}
		var config struct {
			Destination destination `json:"destination"`
		}
		if err := json.Unmarshal(data, &config); err != nil {
			return "", fmt.Errorf("reading %s: %w", path, err)
		}
		if config.Destination != stdout && config.Destination != desktop {
			return "", fmt.Errorf("%s: destination must be stdout or desktop", path)
		}
		return config.Destination, nil
	}
	return stdout, nil
}

const alertFailed = "alert failed"

func (w watch) notifyDesktop() string {
	title := w.Package + " on " + w.Branch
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

	// The desktop accepts markup in the body. Keep package metadata literal.
	body = strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(body)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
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
