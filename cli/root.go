// Package cli builds the xsh command tree on top of the explainshell library.
package cli

import (
	"fmt"
	"os"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
	"github.com/tamnd/explainshell-cli/explainshell"
)

// Build metadata, set via -ldflags at release time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// exit codes.
const (
	exitError  = 1
	exitUsage  = 2
	exitNoData = 3
)

// ExitError carries a process exit code up to main.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit %d", e.Code)
}

func (e *ExitError) Unwrap() error { return e.Err }

func codeError(code int, err error) error { return &ExitError{Code: code, Err: err} }

// App holds shared state threaded through every command.
type App struct {
	client *explainshell.Client
	cfg    explainshell.Config

	color  bool
	quiet  bool
	format string
}

// Root builds the root command and its subtree.
func Root() *cobra.Command {
	app := &App{cfg: explainshell.DefaultConfig()}

	root := &cobra.Command{
		Use:   "xsh",
		Short: "Explain shell commands using explainshell.com",
		Long: `xsh explains shell commands by querying explainshell.com, which parses
man pages to annotate every token of a command with its manual section.

  xsh explain "git commit -am hello"
  xsh explain "tar -xzvf archive.tar.gz"
  xsh explain "find . -name '*.go' -type f"

xsh is an independent tool and is not affiliated with explainshell.com.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return app.setup()
		},
	}

	pf := root.PersistentFlags()
	pf.StringVarP(&app.format, "format", "f", "auto", "output format: text|json|jsonl (auto = text on TTY, jsonl piped)")
	pf.BoolVarP(&app.quiet, "quiet", "q", false, "suppress progress on stderr")
	pf.StringVar(&app.cfg.BaseURL, "base-url", app.cfg.BaseURL, "explainshell base URL")
	pf.StringVar(&app.cfg.UserAgent, "user-agent", app.cfg.UserAgent, "User-Agent sent with each request")

	root.AddCommand(
		app.explainCmd(),
		newVersionCmd(),
	)
	return root
}

func (a *App) setup() error {
	if a.format == "" || a.format == "auto" {
		if isatty.IsTerminal(os.Stdout.Fd()) {
			a.format = "text"
		} else {
			a.format = "jsonl"
		}
	}
	switch a.format {
	case "text", "json", "jsonl":
	default:
		return codeError(exitUsage, fmt.Errorf("unknown format %q: want text, json, or jsonl", a.format))
	}
	a.color = isatty.IsTerminal(os.Stdout.Fd())
	a.client = explainshell.NewClient(a.cfg)
	return nil
}

func (a *App) progressf(format string, args ...any) {
	if a.quiet {
		return
	}
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}
