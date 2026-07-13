// Package cli defines QueueFlight's side-effect-bounded command tree.
package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Rionlyu/queueflight/internal/kubeconfig"
	"github.com/spf13/cobra"
)

// Streams contains the process streams used by QueueFlight.
type Streams struct {
	In     io.Reader
	Out    io.Writer
	ErrOut io.Writer
}

type executionState struct {
	helpWriteError error
}

// Run executes QueueFlight and returns its stable process exit code.
func Run(ctx context.Context, args []string, streams Streams) int {
	return run(ctx, args, streams, defaultDependencies())
}

func run(ctx context.Context, args []string, streams Streams, deps dependencies) int {
	streams = normalizeStreams(streams)
	state := &executionState{}
	root := newRootCommand(streams, deps, state)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil && state.helpWriteError != nil {
		err = operationalError("write help", state.helpWriteError)
	}
	if err != nil {
		_, _ = fmt.Fprintf(streams.ErrOut, "queueflight: %v\n", err)
		return errorExitCode(err)
	}
	return exitSuccess
}

func newRootCommand(streams Streams, deps dependencies, state *executionState) *cobra.Command {
	kubeFlags := kubeconfig.NewFlags()
	root := &cobra.Command{
		Use:           "queueflight",
		Short:         "Explain why Kubernetes Jobs and Kueue Workloads have not started",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErrorf("unknown command %q", args[0])
			}
			return nil
		},
		RunE: func(command *cobra.Command, _ []string) error {
			return command.Help()
		},
	}
	root.SetIn(streams.In)
	root.SetOut(streams.Out)
	root.SetErr(streams.ErrOut)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError(err)
	})
	defaultHelp := root.HelpFunc()
	root.SetHelpFunc(func(command *cobra.Command, args []string) {
		var rendered bytes.Buffer
		originalOut := command.OutOrStdout()
		originalErr := command.ErrOrStderr()
		command.SetOut(&rendered)
		command.SetErr(io.Discard)
		defaultHelp(command, args)
		command.SetOut(originalOut)
		command.SetErr(originalErr)
		if state.helpWriteError == nil {
			state.helpWriteError = writeAll(originalOut, rendered.Bytes())
		}
	})
	root.CompletionOptions.DisableDefaultCmd = true
	kubeFlags.AddFlags(root.PersistentFlags())

	root.AddCommand(newExplainCommand(streams, deps, kubeFlags))
	root.AddCommand(newSnapshotCommand(streams, deps, kubeFlags))
	root.AddCommand(newVersionCommand(streams))
	root.AddCommand(newCompletionCommand(root, streams))
	return root
}

func normalizeStreams(streams Streams) Streams {
	if streams.In == nil {
		streams.In = strings.NewReader("")
	}
	if streams.Out == nil {
		streams.Out = io.Discard
	}
	if streams.ErrOut == nil {
		streams.ErrOut = io.Discard
	}
	return streams
}
