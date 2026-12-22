package main

import (
	"fmt"
	"os"
	"slices"
	"time"
)

func checkWatches(id int, resolve func(string) (string, error)) int {
	list, err := loadWatches()
	if err != nil {
		return fail("%v", err)
	}
	watches := list.Watches
	if id != 0 {
		i := slices.IndexFunc(watches, func(w watch) bool { return w.ID == id })
		if i < 0 {
			return fail("no watch #%d", id)
		}
		watches = watches[i : i+1]
	}
	if len(watches) == 0 {
		fmt.Println("No watches.")
		return 0
	}
	dest, err := configuredDestination()
	if err != nil {
		return fail("%v", err)
	}
	if dest == stdout && os.Getenv("NWATCH_REQUIRE_NOTIFICATION") == "1" {
		return fail("scheduled checks require a notification destination; set destination to desktop in nwatch/config.json")
	}

	// Don't hold the file lock during a lookup. Only replace unchanged watches.
	updates := make(map[watch]*watch)
	for i, w := range watches {
		updates[w] = &watches[i]
	}
	refresh(watches, resolve)
	var checked []watch
	var code int
	err = editWatches(func(current *watchlist) error {
		// Only one overlapping check can deliver the same match.
		active := current.Watches[:0]
		for _, w := range current.Watches {
			if next, ok := updates[w]; ok {
				w = *next
				matched := w.Error == "" && w.Match
				w.NotifyError = ""
				if matched && dest == desktop {
					w.NotifyError = w.notifyDesktop()
				}
				checked = append(checked, w)
				if matched && w.NotifyError == "" {
					continue
				}
				// Only a pending alert needs its original diff on the next run.
				if !w.Match {
					w.Previous = ""
				}
			}
			active = append(active, w)
		}
		current.Watches = active
		// For stdout the report itself is delivery. Abort the edit on write failure.
		if dest == stdout {
			var writeErr error
			code, writeErr = showChecks(os.Stdout, os.Stderr, checked, "matched")
			return writeErr
		}
		return nil
	})
	// Logging failures must not cause a second desktop notification.
	if err == nil && dest == desktop {
		code, err = showChecks(os.Stdout, os.Stderr, checked, "notified")
	}
	if err != nil {
		return fail("%v", err)
	}
	return code
}

type batch struct{ rev, system string }

func pending(watches []watch, resolve func(string) (string, error)) map[batch][]*watch {
	branches := make(map[string][]*watch)
	for i, w := range watches {
		branches[w.Branch] = append(branches[w.Branch], &watches[i])
	}
	batches := make(map[batch][]*watch)
	for branch, group := range branches {
		rev, err := resolve(branch)
		for _, w := range group {
			switch {
			case err != nil:
				w.failed(fmt.Sprintf("cannot resolve %s: %v", branch, err))
			case w.Revision != "" && w.Revision == rev && w.Error == "":
				w.Checked = time.Now().UTC()
			default:
				key := batch{rev, w.System}
				batches[key] = append(batches[key], w)
			}
		}
	}
	return batches
}

func refresh(watches []watch, resolve func(string) (string, error)) {
	for key, group := range pending(watches, resolve) {
		targets := make([]target, len(group))
		for i, w := range group {
			targets[i] = w.target
		}
		results, err := evaluate(key.rev, key.system, targets)
		for i, w := range group {
			switch {
			case err != nil:
				w.failed(err.Error())
			case results[i].Invalid != "":
				w.failed(results[i].Invalid)
			default:
				r := results[i]
				if r.Version != w.Version {
					w.Previous = w.Version
				}
				w.Revision, w.Version, w.Match = r.Revision, r.Version, r.Match
				w.Checked, w.Error, w.LastGood = time.Now().UTC(), "", time.Time{}
			}
		}
	}
}

func (w *watch) failed(message string) {
	if w.Error == "" && w.Revision != "" {
		w.LastGood = w.Checked
	}
	w.Error = message
	w.Checked = time.Now().UTC()
}
