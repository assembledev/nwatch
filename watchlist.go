package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

type watch struct {
	ID int `json:"id"`
	target
	Checked     time.Time `json:"checked"`
	Revision    string    `json:"revision,omitempty"`
	Version     string    `json:"version,omitempty"`
	Previous    string    `json:"previous,omitempty"`
	Match       bool      `json:"match,omitempty"`
	Error       string    `json:"error,omitempty"`
	NotifyError string    `json:"notifyError,omitempty"`
	LastGood    time.Time `json:"lastGood,omitzero"`
}

type watchlist struct {
	LastID  int     `json:"lastID"`
	Watches []watch `json:"watches"`
}

const watchFile = "watches.json"

func (l watchlist) find(t target) int {
	for _, w := range l.Watches {
		if w.target == t {
			return w.ID
		}
	}
	return 0
}

func addWatch(t target, resolve func(string) (string, error)) int {
	if t.System == "" {
		data, err := exec.Command("nix", "eval", "--offline", "--impure", "--raw", "--expr", "builtins.currentSystem").Output()
		if err != nil {
			return fail("cannot determine local Nix system: %v", err)
		}
		t.System = strings.TrimSpace(string(data))
	}
	list, err := loadWatches()
	if err != nil {
		return fail("%v", err)
	}
	if id := list.find(t); id != 0 {
		watchLine(os.Stdout, id, t.Package, "already watching")
		return 0
	}

	r, probeErr := t.probe(resolve)
	if r.Invalid != "" || errors.Is(probeErr, errBranchNotFound) {
		return fail("%v; watch not saved", probeErr)
	}
	if r.Match {
		return t.show(r, true)
	}
	w := watch{target: t, Checked: time.Now().UTC(), Revision: r.Revision, Version: r.Version}
	if probeErr != nil {
		w.Error = probeErr.Error()
	}
	var added bool
	err = editWatches(func(l *watchlist) error {
		// Another add may have finished during the probe.
		w.ID = l.find(t)
		if w.ID == 0 {
			added = true
			l.LastID++
			w.ID = l.LastID
			l.Watches = append(l.Watches, w)
		}
		return nil
	})
	if err != nil {
		return fail("watch not saved: %v", err)
	}
	if !added {
		watchLine(os.Stdout, w.ID, t.Package, "already watching")
		return 0
	}
	if probeErr != nil {
		watchLine(os.Stderr, w.ID, t.Package, colors(os.Stderr).text(red, w.Error)+"; watch added")
		return 2
	}
	w.showAdded(os.Stdout)
	return 0
}

func removeWatch(id int) int {
	var removed string
	err := editWatches(func(l *watchlist) error {
		for i, w := range l.Watches {
			if w.ID == id {
				removed = w.Package
				l.Watches = slices.Delete(l.Watches, i, i+1)
				return nil
			}
		}
		return fmt.Errorf("no watch #%d", id)
	})
	if err != nil {
		return fail("%v", err)
	}
	watchLine(os.Stdout, id, removed, "watch removed")
	return 0
}

func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", d/time.Minute)
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", d/time.Hour)
	default:
		return fmt.Sprintf("%dd ago", d/(24*time.Hour))
	}
}

func stateDir() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "nwatch"), nil
}

func loadWatches() (watchlist, error) {
	var l watchlist
	dir, err := stateDir()
	if err != nil {
		return l, err
	}
	path := filepath.Join(dir, watchFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal(data, &l); err != nil {
		return l, fmt.Errorf("reading %s: %w", path, err)
	}
	if l.Watches == nil {
		return l, fmt.Errorf("invalid watchlist in %s", path)
	}
	return l, nil
}

func editWatches(edit func(*watchlist) error) error {
	dir, err := stateDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Lock the directory: renaming the JSON file replaces its inode.
	lock, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	l, err := loadWatches()
	if err != nil {
		return err
	}
	if err := edit(&l); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".watches-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(l); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, watchFile))
}
