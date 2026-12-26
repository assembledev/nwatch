package main

import (
	"fmt"
	"os"
	"os/signal"
	"slices"
	"syscall"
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
	notify, err := configuredDestination()
	if err != nil {
		return fail("%v", err)
	}
	if notify == nil && os.Getenv("NWATCH_REQUIRE_NOTIFICATION") == "1" {
		return fail("scheduled checks require a notification destination; set destination to desktop or ntfy in nwatch/config.json")
	}

	// Handle a closed pipe as a write error before committing the watchlist.
	signal.Ignore(syscall.SIGPIPE)
	defer signal.Reset(syscall.SIGPIPE)

	updates := refresh(watches, resolve)
	var checked []watch
	err = editWatches(func(current *watchlist) error {
		checked = current.apply(updates, notify)
		if notify == nil {
			return showChecks(os.Stdout, os.Stderr, checked, "matched")
		}
		return nil
	})
	if err == nil && notify != nil {
		err = showChecks(os.Stdout, os.Stderr, checked, "notified")
	}
	if err != nil {
		return fail("%v", err)
	}
	if slices.ContainsFunc(checked, watch.hasError) {
		return 2
	}
	return 0
}

func (w watch) hasError() bool {
	return w.Error != "" || w.NotifyError != ""
}

func (w watch) lastSuccess() time.Time {
	if w.Error != "" {
		return w.LastGood
	}
	return w.Checked
}

type update struct {
	lastSuccess time.Time
	result      *watch
}

// Apply results under the watchlist lock. A concurrent success supersedes
// our lookup; a failed lookup leaves the last successful observation intact.
func (l *watchlist) apply(updates map[int]update, notify notifier) []watch {
	// Bound delivery time under the lock, even when many watches match.
	deadline := time.Now().Add(15 * time.Second)

	var checked []watch
	active := l.Watches[:0]
	for _, w := range l.Watches {
		u, ok := updates[w.ID]
		if !ok || !w.lastSuccess().Equal(u.lastSuccess) {
			active = append(active, w)
			continue
		}
		w = *u.result
		w.NotifyError = ""
		if w.Error == "" && w.Match && notify != nil {
			w.NotifyError = w.deliver(deadline, notify)
		}
		checked = append(checked, w)
		if w.Match && !w.hasError() {
			continue
		}
		if !w.Match {
			w.Previous = ""
		}
		active = append(active, w)
	}
	l.Watches = active
	return checked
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
			// A PR may merge or close even if the watched branch hasn't moved.
			case w.Revision != "" && w.Revision == rev && w.Error == "" && (w.PR == "" || w.Match):
				w.Checked = time.Now().UTC()
			case w.isChange():
				r, err := w.probeChange(rev)
				if err != nil {
					w.failed(err.Error())
				} else {
					w.record(r)
				}
			default:
				key := batch{rev, w.System}
				batches[key] = append(batches[key], w)
			}
		}
	}
	return batches
}

func refresh(watches []watch, resolve func(string) (string, error)) map[int]update {
	updates := make(map[int]update, len(watches))
	for i, w := range watches {
		updates[w.ID] = update{w.lastSuccess(), &watches[i]}
	}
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
				w.record(results[i])
			}
		}
	}
	return updates
}

func (w *watch) record(r result) {
	w.PRState = r.PRState
	if r.Title != "" {
		w.Title = r.Title
	}
	if r.Version != w.Version {
		w.Previous = w.Version
	}
	w.Revision, w.Version, w.Match = r.Revision, r.Version, r.Match
	w.Checked, w.Error, w.LastGood = time.Now().UTC(), "", time.Time{}
}

func (w *watch) failed(message string) {
	if w.Error == "" && w.Revision != "" {
		w.LastGood = w.Checked
	}
	w.Error = message
	w.Checked = time.Now().UTC()
}
