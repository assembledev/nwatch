package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type ntfyConfig struct {
	Server    string  `json:"server"`
	Topic     string  `json:"topic"`
	TokenFile *string `json:"tokenFile"`
}

var ntfyTopic = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)

func (c ntfyConfig) notifier(configDir string) (notifier, error) {
	u, err := url.Parse(c.Server)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || u.RequestURI() != "/" || u.Fragment != "" {
		return nil, errors.New("ntfy.server must be an HTTP or HTTPS server URL without a topic or credentials")
	}
	if !ntfyTopic.MatchString(c.Topic) {
		return nil, errors.New("ntfy.topic must contain 1-64 letters, digits, underscores or dashes")
	}
	var token string
	if c.TokenFile != nil {
		path := *c.TokenFile
		if !filepath.IsAbs(path) {
			path = filepath.Join(configDir, path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading ntfy.tokenFile: %w", err)
		}
		token = strings.TrimSpace(string(data))
		if token == "" || strings.ContainsAny(token, " \t\r\n") {
			return nil, errors.New("ntfy.tokenFile must contain one access token")
		}
	}

	client := http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(ctx context.Context, title, body string) string {
		payload, err := json.Marshal(map[string]string{"topic": c.Topic, "title": title, "message": body})
		if err != nil {
			return alertFailed
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Server, bytes.NewReader(payload))
		if err != nil {
			return "invalid ntfy server URL"
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return "ntfy request timed out"
			}
			return "ntfy request failed"
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Sprintf("ntfy returned HTTP %d", resp.StatusCode)
		}
		var ack struct{ ID, Event, Topic string }
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&ack); err != nil ||
			ack.ID == "" || ack.Event != "message" || ack.Topic != c.Topic {
			return "invalid ntfy response"
		}
		return ""
	}, nil
}
