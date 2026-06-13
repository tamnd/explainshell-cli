package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/tamnd/explainshell-cli/explainshell"
)

// render writes a Result to w in the chosen format.
func (a *App) render(w io.Writer, result explainshell.Result) error {
	switch a.format {
	case "json":
		return renderJSON(w, result)
	case "jsonl":
		return renderJSONL(w, result)
	default:
		return renderText(w, result, a.color)
	}
}

func renderJSON(w io.Writer, result explainshell.Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}

func renderJSONL(w io.Writer, result explainshell.Result) error {
	enc := json.NewEncoder(w)
	for _, p := range result.Parts {
		if err := enc.Encode(p); err != nil {
			return err
		}
	}
	return nil
}

// renderText prints a human-readable two-column table: TOKEN | DESCRIPTION.
func renderText(w io.Writer, result explainshell.Result, color bool) error {
	fmt.Fprintf(w, "Command: %s\n\n", result.Command)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	// Header.
	if color {
		fmt.Fprintf(tw, "\033[1mTOKEN\tDESCRIPTION\033[0m\n")
	} else {
		fmt.Fprintf(tw, "TOKEN\tDESCRIPTION\n")
	}
	fmt.Fprintf(tw, "%s\t%s\n", strings.Repeat("-", 20), strings.Repeat("-", 50))

	for _, p := range result.Parts {
		desc := p.Description
		// Wrap long descriptions at ~72 chars so the table stays readable.
		desc = wrapAt(desc, 72)
		lines := strings.Split(desc, "\n")
		for i, line := range lines {
			if i == 0 {
				fmt.Fprintf(tw, "%s\t%s\n", p.Token, line)
			} else {
				fmt.Fprintf(tw, "\t%s\n", line)
			}
		}
	}
	return tw.Flush()
}

// wrapAt wraps s to at most width characters per line on word boundaries.
func wrapAt(s string, width int) string {
	if len(s) <= width {
		return s
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return s
	}
	var b strings.Builder
	lineLen := 0
	for i, w := range words {
		if i == 0 {
			b.WriteString(w)
			lineLen = len(w)
		} else if lineLen+1+len(w) > width {
			b.WriteByte('\n')
			b.WriteString(w)
			lineLen = len(w)
		} else {
			b.WriteByte(' ')
			b.WriteString(w)
			lineLen += 1 + len(w)
		}
	}
	return b.String()
}
