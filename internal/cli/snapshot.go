package cli

import (
	"fmt"

	"github.com/Rionlyu/kube-job-doctor/internal/collect"
	"github.com/Rionlyu/kube-job-doctor/internal/kubeconfig"
	"github.com/Rionlyu/kube-job-doctor/internal/lineage"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	"github.com/Rionlyu/kube-job-doctor/internal/version"
	"github.com/spf13/cobra"
)

type snapshotOptions struct {
	output              string
	force               bool
	redactEventMessages bool
}

func newSnapshotCommand(
	streams Streams,
	deps dependencies,
	kubeFlags *kubeconfig.Flags,
) *cobra.Command {
	var opts snapshotOptions
	command := &cobra.Command{
		Use:   "snapshot SUBJECT -o PATH",
		Short: "Collect a portable sanitized JSON snapshot",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageErrorf("snapshot accepts exactly one subject")
			}
			return nil
		},
		RunE: func(command *cobra.Command, args []string) error {
			if opts.output == "" {
				return usageErrorf("snapshot requires --output PATH (use - for stdout)")
			}
			if opts.output == "-" && opts.force {
				return usageErrorf("--force cannot be used when snapshot output is stdout")
			}
			subject, err := lineage.ParseSubject(args[0])
			if err != nil {
				return usageError(err)
			}
			if err := validateRequestTimeout(kubeFlags); err != nil {
				return err
			}
			session, err := deps.newLive(kubeFlags)
			if err != nil {
				return operationalError("initialize live Kubernetes access", err)
			}
			if session.collector == nil {
				return operationalError("initialize live Kubernetes access", fmt.Errorf("collector is nil"))
			}
			collected, err := session.collector.Collect(command.Context(), subject, collect.Options{
				Namespace:           session.namespace,
				ContextMarker:       session.contextMarker,
				ToolVersion:         version.Version,
				RedactEventMessages: opts.redactEventMessages,
			})
			if err != nil {
				return operationalError("collect live evidence", err)
			}
			if opts.output == "-" {
				data, err := snapshotio.Marshal(collected)
				if err != nil {
					return operationalError("encode collected snapshot", err)
				}
				if err := writeAll(streams.Out, data); err != nil {
					return operationalError("write collected snapshot", err)
				}
				return nil
			}
			if err := snapshotio.WriteFileAtomic(command.Context(), opts.output, collected, opts.force); err != nil {
				return operationalError("write collected snapshot", err)
			}
			return nil
		},
	}
	command.Flags().StringVarP(&opts.output, "output", "o", "", "snapshot path, or - for stdout")
	command.Flags().BoolVar(&opts.force, "force", false, "replace an existing snapshot file")
	command.Flags().BoolVar(
		&opts.redactEventMessages,
		"redact-event-messages",
		false,
		"replace Event messages with stable digest markers",
	)
	return command
}
