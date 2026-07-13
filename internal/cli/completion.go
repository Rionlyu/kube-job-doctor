package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newCompletionCommand(root *cobra.Command, streams Streams) *cobra.Command {
	return &cobra.Command{
		Use:       "completion bash|zsh|fish|powershell",
		Short:     "Generate a shell completion script",
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageErrorf("completion requires exactly one shell")
			}
			for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
				if args[0] == shell {
					return nil
				}
			}
			return usageErrorf("unsupported shell %q", args[0])
		},
		RunE: func(_ *cobra.Command, args []string) error {
			var err error
			switch args[0] {
			case "bash":
				err = root.GenBashCompletion(streams.Out)
			case "zsh":
				err = root.GenZshCompletion(streams.Out)
			case "fish":
				err = root.GenFishCompletion(streams.Out, true)
			case "powershell":
				err = root.GenPowerShellCompletion(streams.Out)
			default:
				return usageErrorf("unsupported shell %q", args[0])
			}
			if err != nil {
				return operationalError(fmt.Sprintf("generate %s completion", args[0]), err)
			}
			return nil
		},
	}
}
