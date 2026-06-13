// Package explainshell is the library behind the xsh command: the HTTP client,
// request shaping, and the typed data models for explainshell.com.
//
// The site parses man pages and annotates each token of a shell command with
// the relevant manual section. Explain sends a command string to the public
// /explain endpoint, parses the returned HTML, and returns a structured result.
package explainshell

import (
	"context"
	"fmt"
	htmlpkg "html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to explainshell.com.
const DefaultUserAgent = "xsh/dev (+https://github.com/tamnd/explainshell-cli)"

// DefaultBaseURL is the production explainshell endpoint.
const DefaultBaseURL = "https://explainshell.com"

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   DefaultBaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to explainshell over HTTP.
type Client struct {
	http      *http.Client
	userAgent string
	baseURL   string
	rate      time.Duration
	retries   int

	last time.Time
}

// NewClient returns a Client configured from cfg.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	return &Client{
		http:      &http.Client{Timeout: cfg.Timeout},
		userAgent: cfg.UserAgent,
		baseURL:   strings.TrimRight(cfg.BaseURL, "/"),
		rate:      cfg.Rate,
		retries:   cfg.Retries,
	}
}

// Explanation holds a single token and its man-page description.
type Explanation struct {
	Token       string `json:"token"`
	Description string `json:"description"`
}

// Result holds the parsed output for a full command.
type Result struct {
	Command string        `json:"command"`
	Parts   []Explanation `json:"parts"`
}

// Explain fetches and parses the explainshell.com explanation for command.
// command may be a full shell invocation, e.g. "git commit -am hello".
func (c *Client) Explain(ctx context.Context, command string) (Result, error) {
	rawURL := c.baseURL + "/explain?cmd=" + url.QueryEscape(command)
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return Result{}, fmt.Errorf("explain %q: %w", command, err)
	}
	parts, err := parseHTML(string(body))
	if err != nil {
		return Result{}, fmt.Errorf("parse %q: %w", command, err)
	}
	return Result{Command: command, Parts: parts}, nil
}

// ─── HTTP primitives ─────────────────────────────────────────────────────────

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.rate <= 0 {
		return
	}
	if wait := c.rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// ─── HTML parsing ────────────────────────────────────────────────────────────

// parseHTML extracts (token, description) pairs from the explainshell HTML.
//
// The page embeds two parallel structures:
//
//  1. #command — one <span helpref="help-N"> per token (the command text).
//     The simplecommandstart span is the program name (linked to man page);
//     other spans are individual flags / arguments.
//
//  2. #help — one <div class="help-box" id="help-N"> per token, in the same
//     order, containing the HTML-formatted man description.
//
// We extract both using plain string scanning so we avoid the x/net/html
// dependency. The HTML is machine-generated and stable enough for this.
func parseHTML(html string) ([]Explanation, error) {
	tokens := extractTokens(html)
	helpBoxes := extractHelpBoxes(html)

	if len(tokens) == 0 && len(helpBoxes) == 0 {
		return nil, fmt.Errorf("no explanation found — the command may not be in the man-page database")
	}

	// Pair by index; tokens[i] matches helpBoxes[i].
	n := len(tokens)
	if len(helpBoxes) < n {
		n = len(helpBoxes)
	}

	out := make([]Explanation, 0, n)
	for i := 0; i < n; i++ {
		tok := htmlpkg.UnescapeString(strings.TrimSpace(tokens[i]))
		desc := htmlpkg.UnescapeString(stripHTMLTags(helpBoxes[i]))
		desc = collapseWhitespace(desc)
		if tok == "" && desc == "" {
			continue
		}
		out = append(out, Explanation{Token: tok, Description: desc})
	}
	return out, nil
}

// extractTokens returns the text content of every <span helpref="help-N"> in
// document order, stripping any nested <a> links (man-page links appear here).
func extractTokens(html string) []string {
	var tokens []string
	rest := html
	for {
		idx := strings.Index(rest, `helpref="help-`)
		if idx < 0 {
			break
		}
		// Walk back to find the opening '<span'
		start := strings.LastIndex(rest[:idx], "<span")
		if start < 0 {
			rest = rest[idx+1:]
			continue
		}
		// Find the closing '>'
		tagEnd := strings.Index(rest[start:], ">")
		if tagEnd < 0 {
			rest = rest[idx+1:]
			continue
		}
		tagEnd += start + 1 // absolute index of first char after '>'

		// Find </span>
		spanClose := strings.Index(rest[tagEnd:], "</span>")
		if spanClose < 0 {
			rest = rest[idx+1:]
			continue
		}
		inner := rest[tagEnd : tagEnd+spanClose]
		tokens = append(tokens, stripHTMLTags(inner))
		rest = rest[tagEnd+spanClose+len("</span>"):]
	}
	return tokens
}

// extractHelpBoxes returns the inner HTML of each <div class="help-box" id="help-N">.
func extractHelpBoxes(html string) []string {
	var boxes []string
	rest := html
	for {
		// Find a help-box div.
		marker := `class="help-box"`
		idx := strings.Index(rest, marker)
		if idx < 0 {
			break
		}
		// Find the closing '>' of the opening div tag.
		tagEnd := strings.Index(rest[idx:], ">")
		if tagEnd < 0 {
			rest = rest[idx+1:]
			continue
		}
		tagEnd += idx + 1

		// Find the matching </div>. Nested divs are not expected inside help-box
		// in this HTML, so a simple search is safe.
		closeIdx := strings.Index(rest[tagEnd:], "</div>")
		if closeIdx < 0 {
			rest = rest[idx+1:]
			continue
		}
		inner := rest[tagEnd : tagEnd+closeIdx]
		boxes = append(boxes, inner)
		rest = rest[tagEnd+closeIdx+len("</div>"):]
	}
	return boxes
}

// stripHTMLTags removes all HTML/XML tags from s.
func stripHTMLTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
			b.WriteRune(' ')
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// collapseWhitespace normalises runs of whitespace (including newlines) to
// single spaces and trims the result.
func collapseWhitespace(s string) string {
	var b strings.Builder
	prevSpace := true
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !prevSpace {
				b.WriteByte(' ')
			}
			prevSpace = true
		} else {
			b.WriteRune(r)
			prevSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}
