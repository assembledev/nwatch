package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const alertFailed = "alert failed"

// A failed delivery leaves the package observation valid for the next check.
func (w *watch) deliver() bool {
	w.NotifyError = ""
	if w.Error != "" || !w.Match {
		return false
	}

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
		return true
	case errors.Is(err, exec.ErrNotFound):
		w.NotifyError = "notify-send not found (install libnotify)"
	case ctx.Err() != nil:
		w.NotifyError = "desktop notification timed out"
	default:
		w.NotifyError = alertFailed
	}
	return false
}
