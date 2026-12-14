// Package review asks an OpenAI-compatible chat-completions endpoint for
// mentor prose about one level. It is the ONLY package in raftgame that speaks
// HTTP, and it does nothing at all unless the player supplies an API key.
//
// Privacy contract:
//   - the key comes only from RAFTGAME_API_KEY or .raftgame.toml
//   - the key is never printed, logged, returned, or written anywhere
//   - no analytics, telemetry, crash reporting, or update checks exist
//   - with no key, Review returns ErrNoKey before any request is attempted
package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrNoKey means review is disabled because no API key is configured.
var ErrNoKey = errors.New("no API key configured")

const (
	// A default, not a vendor lock: RAFTGAME_API_URL overrides it and any
	// OpenAI-compatible chat-completions endpoint works.
	defaultURL   = "https://api.openai.com/v1/chat/completions"
	defaultModel = "gpt-4o-mini"

	maxExerciseBytes = 24 * 1024
	maxFailureBytes  = 8 * 1024
)

// Config is the BYOK configuration.
type Config struct {
	Key   string
	URL   string
	Model string
	HTTP  *http.Client // optional, for tests
}

// Request is everything the mentor gets to see.
type Request struct {
	LevelTitle  string
	LevelLesson string
	Exercise    string
	Failure     string
}

// Client performs reviews.
type Client struct {
	cfg Config
}

// NewClient applies defaults and returns a client. The caller's HTTP client is
// preserved so tests can prove no request leaves the process.
func NewClient(cfg Config) *Client {
	if strings.TrimSpace(cfg.URL) == "" {
		cfg.URL = defaultURL
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = defaultModel
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{cfg: cfg}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Review returns the mentor's prose. It never mutates the player's file and
// never echoes the key.
func (c *Client) Review(ctx context.Context, req Request) (string, error) {
	if strings.TrimSpace(c.cfg.Key) == "" {
		return "", ErrNoKey
	}

	payload := chatRequest{
		Model: c.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt(req)},
		},
		Temperature: 0.2,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("review: bad endpoint URL: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.Key)

	resp, err := c.cfg.HTTP.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("review request failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("review: reading response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("review endpoint returned %s: %s", resp.Status, truncate(string(data), 400))
	}

	var out chatResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("review: endpoint returned invalid JSON: %w", err)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("review: endpoint returned no prose")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

const systemPrompt = `You are a patient Go mentor inside a terminal game that teaches distributed systems.
The player hand-writes one file per level and an acceptance test decides the pass.
Explain the concept behind the failure and point at what to change.
Rules:
- Never paste a complete solution. At most a two-line illustrative snippet.
- Keep it under 180 words, in short lines, no preamble.
- Name the Go feature at play (mutex, goroutine, seeded rand, interface) and why it matters.
- Be encouraging without being saccharine.`

func userPrompt(req Request) string {
	var b strings.Builder
	b.WriteString("Level: ")
	b.WriteString(req.LevelTitle)
	b.WriteString("\n\nLesson: ")
	b.WriteString(req.LevelLesson)
	b.WriteString("\n\nTheir exercise.go:\n```go\n")
	b.WriteString(truncate(req.Exercise, maxExerciseBytes))
	b.WriteString("\n```\n\nAcceptance test output:\n```\n")
	b.WriteString(truncate(req.Failure, maxFailureBytes))
	b.WriteString("\n```\n")
	return b.String()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n… (truncated)"
}
