package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Resolve first: Nix can fall back to a stale branch head even with --refresh.
func branchHead(branch string) (string, error) {
	client := http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get("https://api.github.com/repos/NixOS/nixpkgs/branches/" + url.PathEscape(branch))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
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
	System, Version string
	Found, Match    bool
}

func evaluate(rev, system, attr, minimum string) (result, error) {
	cmd := exec.Command("nix", "eval", "--json", "--no-allow-import-from-derivation",
		"--file", "-", "result", "--argstr", "rev", rev, "--argstr", "system", system,
		"--argstr", "attr", attr, "--argstr", "minimum", minimum)
	cmd.Stdin = strings.NewReader(expression)
	// Let Nix show progress while fetching an uncached revision.
	cmd.Stderr = os.Stderr
	// --file enables impure evaluation. Don't inherit local nixpkgs policy.
	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, "NIXPKGS_") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	data, err := cmd.Output()
	if err != nil {
		return result{}, fmt.Errorf("evaluating %s at %s: %w", attr, rev, err)
	}
	var r result
	err = json.Unmarshal(data, &r)
	return r, err
}
