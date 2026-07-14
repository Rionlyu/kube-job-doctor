package cli

import (
	"bytes"
	"encoding/json"

	"github.com/Rionlyu/kube-job-doctor/internal/version"
	"github.com/spf13/cobra"
)

func newVersionCommand(streams Streams) *cobra.Command {
	output := "text"
	command := &cobra.Command{
		Use:   "version",
		Short: "Print Job Doctor build metadata",
		Args: func(_ *cobra.Command, args []string) error {
			return requireNoArgs("version", args)
		},
		RunE: func(_ *cobra.Command, _ []string) error {
			info := version.Current()
			switch output {
			case "text":
				if err := writeAll(streams.Out, []byte(info.String()+"\n")); err != nil {
					return operationalError("write version", err)
				}
			case "json":
				var data bytes.Buffer
				encoder := json.NewEncoder(&data)
				encoder.SetIndent("", "  ")
				encoder.SetEscapeHTML(false)
				if err := encoder.Encode(info); err != nil {
					return operationalError("encode version", err)
				}
				if err := writeAll(streams.Out, data.Bytes()); err != nil {
					return operationalError("write version", err)
				}
			default:
				return usageErrorf("unsupported version output %q (expected text or json)", output)
			}
			return nil
		},
	}
	command.Flags().StringVarP(&output, "output", "o", output, "version output: text or json")
	return command
}
