package explainshell_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/explainshell-cli/explainshell"
)

// minimalPage is a minimal snapshot of the explainshell HTML structure for
// "git commit -am hello", containing only the elements the parser cares about.
const minimalPage = `<!DOCTYPE html>
<html>
<body>
<div id="command">
<span class="command0 simplecommandstart" helpref="help-0"><a href="/explain/1/git-commit">git commit(1)</a></span>
<span class="command0" helpref="help-1">-a</span><span class="command0" helpref="help-2">m hello</span>
</div>
<table id="help">
  <tbody>
    <tr><td><div class="help-box" id="help-0"><p>Record changes to the repository</p></div></td></tr>
    <tr><td><div class="help-box" id="help-1"><p><strong>-a</strong>, <strong>--all</strong></p><p>Automatically stage files that have been modified and deleted.</p></div></td></tr>
    <tr><td><div class="help-box" id="help-2"><p><strong>-m</strong> <em>&lt;msg&gt;</em></p><p>Use the given message as the commit message.</p></div></td></tr>
  </tbody>
</table>
</body>
</html>`

func newTestClient(t *testing.T, handler http.HandlerFunc) (*explainshell.Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	cfg := explainshell.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	return explainshell.NewClient(cfg), srv
}

func TestExplain_ParsesTokensAndDescriptions(t *testing.T) {
	client, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/explain" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if ua := r.Header.Get("User-Agent"); ua == "" {
			t.Error("missing User-Agent header")
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(minimalPage))
	})
	defer srv.Close()

	result, err := client.Explain(context.Background(), "git commit -am hello")
	if err != nil {
		t.Fatalf("Explain returned error: %v", err)
	}
	if result.Command != "git commit -am hello" {
		t.Errorf("Command = %q, want %q", result.Command, "git commit -am hello")
	}
	if len(result.Parts) == 0 {
		t.Fatal("Parts is empty, expected at least one explanation")
	}

	// First part should be the command name.
	first := result.Parts[0]
	if !strings.Contains(first.Token, "git commit") {
		t.Errorf("first token = %q, want it to contain %q", first.Token, "git commit")
	}
	if !strings.Contains(first.Description, "Record changes") {
		t.Errorf("first description = %q, want it to contain %q", first.Description, "Record changes")
	}

	// Second part: -a flag.
	if len(result.Parts) < 2 {
		t.Fatal("expected at least 2 parts")
	}
	second := result.Parts[1]
	if !strings.Contains(second.Token, "-a") {
		t.Errorf("second token = %q, want %q", second.Token, "-a")
	}
	if !strings.Contains(second.Description, "stage") {
		t.Errorf("second description = %q, want it to mention staging", second.Description)
	}
}

func TestExplain_EmptyPage(t *testing.T) {
	client, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><p>not found</p></body></html>`))
	})
	defer srv.Close()

	_, err := client.Explain(context.Background(), "notacommand")
	if err == nil {
		t.Error("expected an error for empty page, got nil")
	}
}

func TestExplain_HTTPError(t *testing.T) {
	client, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer srv.Close()

	_, err := client.Explain(context.Background(), "ls")
	if err == nil {
		t.Error("expected an error for 404 response, got nil")
	}
}

func TestExplain_RetriesOn503(t *testing.T) {
	hits := 0
	client, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(minimalPage))
	})
	// Allow 5 retries for this test.
	cfg := explainshell.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	client = explainshell.NewClient(cfg)
	defer srv.Close()

	result, err := client.Explain(context.Background(), "git commit -am hello")
	if err != nil {
		t.Fatalf("Explain returned error after retries: %v", err)
	}
	if len(result.Parts) == 0 {
		t.Error("expected parts after successful retry")
	}
	if hits != 3 {
		t.Errorf("server hit %d times, want 3", hits)
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := explainshell.DefaultConfig()
	if cfg.BaseURL != "https://explainshell.com" {
		t.Errorf("BaseURL = %q, want %q", cfg.BaseURL, "https://explainshell.com")
	}
	if cfg.Rate <= 0 {
		t.Error("Rate should be positive by default")
	}
	if cfg.Retries <= 0 {
		t.Error("Retries should be positive by default")
	}
}
