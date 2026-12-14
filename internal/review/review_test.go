package review

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tripwire fails the test if anything tries to use the network.
type tripwire struct {
	called bool
}

func (t *tripwire) RoundTrip(*http.Request) (*http.Response, error) {
	t.called = true
	return nil, errors.New("network must not be used")
}

// TestNoNetworkWithoutKey is the privacy guarantee: no key, no request.
func TestNoNetworkWithoutKey(t *testing.T) {
	tw := &tripwire{}
	c := NewClient(Config{
		Key:   "",
		URL:   "https://example.invalid/v1/chat/completions",
		Model: "test-model",
		HTTP:  &http.Client{Transport: tw},
	})

	_, err := c.Review(context.Background(), Request{
		LevelTitle: "Wake Up",
		Exercise:   "package wakeup\n",
		Failure:    "Awake() = \"\", want \"I am awake\"",
	})
	if err == nil {
		t.Fatal("Review with no key returned nil error")
	}
	if !errors.Is(err, ErrNoKey) {
		t.Fatalf("Review error = %v, want ErrNoKey", err)
	}
	if tw.called {
		t.Fatal("a network request was attempted without an API key")
	}
}

func TestWhitespaceKeyIsNoKey(t *testing.T) {
	tw := &tripwire{}
	c := NewClient(Config{Key: "   ", HTTP: &http.Client{Transport: tw}})
	if _, err := c.Review(context.Background(), Request{}); !errors.Is(err, ErrNoKey) {
		t.Fatalf("Review error = %v, want ErrNoKey", err)
	}
	if tw.called {
		t.Fatal("network attempted with a whitespace key")
	}
}

func TestReviewRoundTrip(t *testing.T) {
	const key = "test-key-123"

	var gotAuth, gotModel string
	var gotMessages int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		var req chatRequest
		_ = json.Unmarshal(body, &req)
		gotModel = req.Model
		gotMessages = len(req.Messages)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"Look at the return value."}}]}`)
	}))
	defer srv.Close()

	c := NewClient(Config{
		Key:   key,
		URL:   srv.URL,
		Model: "tiny-model",
		HTTP:  srv.Client(),
	})
	prose, err := c.Review(context.Background(), Request{
		LevelTitle:  "Wake Up",
		LevelLesson: "A function and a test.",
		Exercise:    "package wakeup\n\nfunc Awake() string { return \"\" }\n",
		Failure:     "Awake() = \"\", want \"I am awake\"",
	})
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	if prose != "Look at the return value." {
		t.Fatalf("prose = %q", prose)
	}
	if gotAuth != "Bearer "+key {
		t.Fatalf("Authorization = %q, want bearer token", gotAuth)
	}
	if gotModel != "tiny-model" {
		t.Fatalf("model = %q, want tiny-model", gotModel)
	}
	if gotMessages != 2 {
		t.Fatalf("messages = %d, want 2", gotMessages)
	}
}

func TestErrorDoesNotLeakKey(t *testing.T) {
	const key = "super-secret-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "bad credentials")
	}))
	defer srv.Close()

	c := NewClient(Config{Key: key, URL: srv.URL, HTTP: srv.Client()})
	_, err := c.Review(context.Background(), Request{})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("error leaked the API key: %v", err)
	}
}

func TestParseTOML(t *testing.T) {
	src := `
# comment
api_key = "sk-abc"
api_url = "https://example.test/v1/chat/completions" # inline comment
model = gpt-test
[ignored]
other = "x"
`
	got := parseTOML(src)
	if got["api_key"] != "sk-abc" {
		t.Fatalf("api_key = %q", got["api_key"])
	}
	if got["api_url"] != "https://example.test/v1/chat/completions" {
		t.Fatalf("api_url = %q", got["api_url"])
	}
	if got["model"] != "gpt-test" {
		t.Fatalf("model = %q", got["model"])
	}
	if got["other"] != "x" {
		t.Fatalf("other = %q", got["other"])
	}
}

func TestLoadConfigEnvWins(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".raftgame.toml"), []byte("api_key = \"from-file\"\nmodel = \"file-model\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAFTGAME_API_KEY", "from-env")
	t.Setenv("RAFTGAME_MODEL", "env-model")

	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Key != "from-env" || cfg.Model != "env-model" {
		t.Fatalf("cfg = %+v, want env values to win", cfg)
	}
}

func TestLoadConfigNoFile(t *testing.T) {
	t.Setenv("RAFTGAME_API_KEY", "")
	cfg, err := LoadConfig(t.TempDir())
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Key != "" {
		t.Fatalf("key = %q, want empty", cfg.Key)
	}
}
