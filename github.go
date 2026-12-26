package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

var nixpkgsAPI = "https://api.github.com/repos/NixOS/nixpkgs"

var (
	errBranchNotFound = errors.New("branch not found")
	errPRNotFound     = errors.New("pull request not found")
	errCommitNotFound = errors.New("commit not found or ambiguous")
)

func githubGet(path string, dst any, notFound error) error {
	client := http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(nixpkgsAPI + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return notFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub returned %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

// Resolve first: Nix can fall back to a stale branch head even with --refresh.
func branchHead(branch string) (string, error) {
	var head struct {
		Commit struct{ SHA string }
	}
	if err := githubGet("/branches/"+url.PathEscape(branch), &head, errBranchNotFound); err != nil {
		return "", err
	}
	if head.Commit.SHA == "" {
		return "", fmt.Errorf("GitHub returned no commit")
	}
	return head.Commit.SHA, nil
}

// Keep GitHub text to one printable line, even for multiline commit messages.
func subject(text string) string {
	first, _, _ := strings.Cut(text, "\n")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, first))
}

func (t target) probeChange(rev string) (result, error) {
	r := result{Revision: rev}
	sha := t.Commit
	if t.PR != "" {
		var pr struct {
			Title       string
			State       string
			Merged      bool
			MergeCommit string `json:"merge_commit_sha"`
		}
		if err := githubGet("/pulls/"+t.PR, &pr, errPRNotFound); err != nil {
			return result{}, err
		}
		r.Title = subject(pr.Title)
		// Before merging, merge_commit_sha can refer to a temporary test merge.
		if !pr.Merged {
			if pr.State != "open" && pr.State != "closed" {
				return result{}, errors.New("GitHub returned an invalid PR state")
			}
			r.PRState = pr.State
			return r, nil
		}
		r.PRState = "merged"
		sha = pr.MergeCommit
		if sha == "" {
			return result{}, errors.New("GitHub returned no merge commit")
		}
	}

	// The branch tip must be equal to or ahead of the watched commit.
	var comparison struct {
		Status string
		Base   struct {
			Commit struct{ Message string }
		} `json:"base_commit"`
	}
	if err := githubGet("/compare/"+sha+"..."+rev+"?per_page=1", &comparison, errCommitNotFound); err != nil {
		return result{}, err
	}
	if t.PR == "" {
		r.Title = subject(comparison.Base.Commit.Message)
	}
	switch comparison.Status {
	case "identical", "ahead":
		r.Match = true
	case "behind", "diverged":
	default:
		return result{}, fmt.Errorf("unexpected GitHub comparison status %q", comparison.Status)
	}
	return r, nil
}
