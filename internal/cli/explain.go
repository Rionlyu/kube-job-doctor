package cli

import (
	"fmt"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/collect"
	"github.com/Rionlyu/kube-job-doctor/internal/diagnose"
	"github.com/Rionlyu/kube-job-doctor/internal/kubeconfig"
	"github.com/Rionlyu/kube-job-doctor/internal/lineage"
	"github.com/Rionlyu/kube-job-doctor/internal/report"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	"github.com/Rionlyu/kube-job-doctor/internal/version"
	"github.com/spf13/cobra"
)

type explainOptions struct {
	output              string
	snapshotPath        string
	snapshotOut         string
	redactEventMessages bool
}

func newExplainCommand(
	streams Streams,
	deps dependencies,
	kubeFlags *kubeconfig.Flags,
) *cobra.Command {
	opts := explainOptions{output: string(report.FormatText)}
	command := &cobra.Command{
		Use:   "explain SUBJECT | --snapshot PATH",
		Short: "Produce an evidence-backed lifecycle diagnosis",
		Args: func(command *cobra.Command, args []string) error {
			offline := command.Flags().Changed("snapshot")
			switch {
			case offline && len(args) != 0:
				return usageErrorf("subject argument and --snapshot are mutually exclusive")
			case offline && opts.snapshotPath == "":
				return usageErrorf("--snapshot requires a file path")
			case !offline && len(args) == 0:
				return usageErrorf("explain requires a subject or --snapshot")
			case !offline && len(args) > 1:
				return usageErrorf("explain accepts exactly one subject")
			default:
				return nil
			}
		},
		RunE: func(command *cobra.Command, args []string) error {
			format, err := report.ParseFormat(opts.output)
			if err != nil {
				return usageError(err)
			}
			if command.Flags().Changed("snapshot") {
				return runOfflineExplain(command, streams, opts, format)
			}
			return runLiveExplain(command, streams, deps, kubeFlags, opts, format, args[0])
		},
	}
	command.Flags().StringVar(&opts.snapshotPath, "snapshot", "", "read a strict, digest-verified snapshot file")
	command.Flags().StringVarP(&opts.output, "output", "o", opts.output, "report format: text or json")
	command.Flags().StringVar(&opts.snapshotOut, "snapshot-out", "", "write the exact collected snapshot to this file")
	command.Flags().BoolVar(
		&opts.redactEventMessages,
		"redact-event-messages",
		false,
		"replace Event messages with stable digest markers",
	)
	return command
}

func runOfflineExplain(
	command *cobra.Command,
	streams Streams,
	opts explainOptions,
	format report.Format,
) error {
	if err := rejectOfflineLiveFlags(command); err != nil {
		return err
	}
	if command.Flags().Changed("snapshot-out") {
		return usageErrorf("offline snapshot mode cannot use --snapshot-out")
	}
	if command.Flags().Changed("redact-event-messages") {
		return usageErrorf("offline snapshot mode cannot use --redact-event-messages")
	}
	snapshot, err := snapshotio.ReadFile(command.Context(), opts.snapshotPath)
	if err != nil {
		return operationalError("load offline snapshot", err)
	}
	diagnosis, err := diagnose.Diagnose(command.Context(), snapshot, diagnose.Options{
		Source:      v1alpha1.DiagnosisSourceSnapshot,
		ToolVersion: version.Version,
	})
	if err != nil {
		return operationalError("diagnose offline snapshot", err)
	}
	if err := report.Write(streams.Out, diagnosis, format); err != nil {
		return operationalError("render diagnosis", err)
	}
	return nil
}

func runLiveExplain(
	command *cobra.Command,
	streams Streams,
	deps dependencies,
	kubeFlags *kubeconfig.Flags,
	opts explainOptions,
	format report.Format,
	rawSubject string,
) error {
	subject, err := lineage.ParseSubject(rawSubject)
	if err != nil {
		return usageError(err)
	}
	if command.Flags().Changed("snapshot-out") && opts.snapshotOut == "" {
		return usageErrorf("--snapshot-out requires a file path")
	}
	if opts.snapshotOut == "-" {
		return usageErrorf("--snapshot-out must name a file; use the snapshot command for stdout")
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
	snapshot, err := session.collector.Collect(command.Context(), subject, collect.Options{
		Namespace:           session.namespace,
		ContextMarker:       session.contextMarker,
		ToolVersion:         version.Version,
		RedactEventMessages: opts.redactEventMessages,
	})
	if err != nil {
		return operationalError("collect live evidence", err)
	}
	if opts.snapshotOut != "" {
		if err := snapshotio.WriteFileAtomic(command.Context(), opts.snapshotOut, snapshot, false); err != nil {
			return operationalError("write collected snapshot", err)
		}
	}
	diagnosis, err := diagnose.Diagnose(command.Context(), snapshot, diagnose.Options{
		Source:      v1alpha1.DiagnosisSourceLive,
		ToolVersion: version.Version,
	})
	if err != nil {
		return operationalError("diagnose live snapshot", err)
	}
	if err := report.Write(streams.Out, diagnosis, format); err != nil {
		return operationalError("render diagnosis", err)
	}
	return nil
}
