package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os/exec"
	"strings"
	"time"
)

// A failed delivery leaves the package observation valid for the next check.
func (w *watch) deliver() bool {
	w.NotifyError = ""
	if w.Error != "" || !w.Match {
		return false
	}

	title := strings.TrimSpace(w.Package+" "+w.Version) + " reached " + w.Branch
	body := fmt.Sprintf("%s · nixpkgs at %.12s", w.System, w.Revision)
	if w.Minimum != "" {
		body = "Wanted ≥" + w.Minimum + " · " + body
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, "notify-send", "--app-name=nwatch", "--", title, html.EscapeString(body)).Run()
	switch {
	case err == nil:
		return true
	case errors.Is(err, exec.ErrNotFound):
		w.NotifyError = "notify-send not found (install libnotify)"
	case ctx.Err() != nil:
		w.NotifyError = "desktop notification timed out"
	default:
		w.NotifyError = "desktop notification failed"
	}
	return false
}
