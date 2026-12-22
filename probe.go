package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

type target struct {
	Package string `json:"package"`
	Minimum string `json:"minimum,omitempty"`
	Branch  string `json:"branch"`
	System  string `json:"system"`
}

var errBranchNotFound = errors.New("branch not found")

// Resolve first: Nix can fall back to a stale branch head even with --refresh.
func branchHead(branch string) (string, error) {
	client := http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get("https://api.github.com/repos/NixOS/nixpkgs/branches/" + url.PathEscape(branch))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", errBranchNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub returned %s", resp.Status)
	}
	var head struct {
		Commit struct{ SHA string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&head); err != nil {
		return "", err
	}
	if head.Commit.SHA == "" {
		return "", fmt.Errorf("GitHub returned no commit")
	}
	return head.Commit.SHA, nil
}

//go:embed probe.nix
var expression string

type result struct {
	System, Version, Revision string
	Found, Match              bool
	Invalid                   string
}

func (t target) probe(resolve func(string) (string, error)) (result, error) {
	rev, err := resolve(t.Branch)
	if err != nil {
		return result{}, fmt.Errorf("cannot resolve %s: %w", t.Branch, err)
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
