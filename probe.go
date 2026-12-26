package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type target struct {
	Package string `json:"package,omitempty"`
	Minimum string `json:"minimum,omitempty"`
	Branch  string `json:"branch"`
	System  string `json:"system,omitempty"`
	PR      string `json:"pr,omitempty"`
	Commit  string `json:"commit,omitempty"`
}

func (t target) isChange() bool {
	return t.PR != "" || t.Commit != ""
}

func (t target) name() string {
	if t.PR != "" {
		return "PR #" + t.PR
	}
	if t.Commit != "" {
		return fmt.Sprintf("commit %.12s", t.Commit)
	}
	return t.Package
}

//go:embed probe.nix
var expression string

type result struct {
	System, Version, Revision, Title string
	PRState                          string
	Found, Match                     bool
	Invalid                          string
}

func (t target) probe(resolve func(string) (string, error)) (result, error) {
	rev, err := resolve(t.Branch)
	if err != nil {
		return result{}, fmt.Errorf("cannot resolve %s: %w", t.Branch, err)
	}
	if t.isChange() {
		return t.probeChange(rev)
	}
	results, err := evaluate(rev, t.System, []target{t})
	if err != nil {
		return result{}, err
	}
	r := results[0]
	if r.Invalid != "" {
		return r, fmt.Errorf("%s: %s", t.Package, r.Invalid)
	}
	return r, nil
}

func evaluate(rev, system string, targets []target) ([]result, error) {
	input, err := json.Marshal(targets)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("nix", "eval", "--json", "--log-format", "internal-json", "--no-allow-import-from-derivation",
		"--file", "-", "result", "--argstr", "rev", rev, "--argstr", "system", system,
		"--argstr", "targets", string(input))
	cmd.Stdin = strings.NewReader(expression)
	// --file enables impure evaluation. Don't inherit local nixpkgs policy.
	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, "NIXPKGS_") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	if info, err := os.Stderr.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
		timer := time.AfterFunc(5*time.Second, func() {
			line(os.Stderr, dim, fmt.Sprintf("Evaluating nixpkgs %.12s…", rev))
		})
		defer timer.Stop()
	}
	data, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return nil, nixError(exit.Stderr)
		}
		return nil, err
	}
	var results []result
	if err := json.Unmarshal(data, &results); err != nil {
		return nil, err
	}
	if len(results) != len(targets) {
		return nil, fmt.Errorf("Nix returned %d results for %d targets", len(results), len(targets))
	}
	for i := range results {
		results[i].Revision = rev
	}
	return results, nil
}

// raw_msg contains the cause without Nix's evaluation trace.
func nixError(stderr []byte) error {
	for line := range bytes.Lines(stderr) {
		var msg struct {
			Level  int
			Reason string `json:"raw_msg"`
		}
		if json.Unmarshal(bytes.TrimPrefix(line, []byte("@nix ")), &msg) == nil && msg.Level == 0 && msg.Reason != "" {
			reason, _, _ := strings.Cut(msg.Reason, "\n")
			return errors.New(reason)
		}
	}
	return errors.New("Nix evaluation failed")
}
