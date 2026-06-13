package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func (a *App) explainCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "explain <command>",
		Short: "Explain a shell command token by token",
		Long: `explain queries explainshell.com and prints a man-page annotation for each
token of the given command.

The command may be passed as a single quoted string or as multiple arguments:

  xsh explain "git commit -am hello"
  xsh explain git commit -am hello`,
		Example: `  xsh explain "git commit -am hello"
  xsh explain "tar -xzvf archive.tar.gz"
  xsh explain "find . -name '*.go' -type f"
  xsh explain "ls -lah | grep foo"
  xsh explain --format json "curl -s https://example.com"`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			command := strings.Join(args, " ")
			a.progressf("fetching explanation for: %s", command)

			result, err := a.client.Explain(cmd.Context(), command)
			if err != nil {
				return codeError(exitError, err)
			}
			if len(result.Parts) == 0 {
				fmt.Fprintf(os.Stderr, "no explanation found for: %s\n", command)
				return codeError(exitNoData, nil)
			}

			return a.render(os.Stdout, result)
		},
	}
	return cmd
}
