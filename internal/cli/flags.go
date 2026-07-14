package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Rionlyu/kube-job-doctor/internal/kubeconfig"
	"github.com/spf13/cobra"
)

var liveFlagNames = []string{"kubeconfig", "context", "namespace", "request-timeout"}

func rejectOfflineLiveFlags(command *cobra.Command) error {
	changed := make([]string, 0, len(liveFlagNames))
	for _, name := range liveFlagNames {
		flag := command.Flags().Lookup(name)
		if flag == nil {
			flag = command.InheritedFlags().Lookup(name)
		}
		if flag != nil && flag.Changed {
			changed = append(changed, "--"+name)
		}
	}
	if len(changed) != 0 {
		return usageErrorf("offline snapshot mode cannot use live flag(s): %s", strings.Join(changed, ", "))
	}
	return nil
}

func validateRequestTimeout(flags *kubeconfig.Flags) error {
	duration, err := time.ParseDuration(flags.RequestTimeout)
	if err != nil {
		return usageErrorf("invalid --request-timeout %q: %v", flags.RequestTimeout, err)
	}
	if duration < 0 {
		return usageErrorf("--request-timeout cannot be negative")
	}
	return nil
}

func requireNoArgs(command string, args []string) error {
	if len(args) != 0 {
		return usageErrorf("%s accepts no arguments", command)
	}
	return nil
}

func writeAll(writer io.Writer, data []byte) error {
	if _, err := io.Copy(writer, bytes.NewReader(data)); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}
