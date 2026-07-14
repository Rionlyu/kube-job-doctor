// Command job-doctor provides read-only diagnostics for Kubernetes Jobs and
// Kueue Workloads.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/Rionlyu/kube-job-doctor/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Run(ctx, os.Args[1:], cli.Streams{
		In:     os.Stdin,
		Out:    os.Stdout,
		ErrOut: os.Stderr,
	})
	stop()
	os.Exit(code)
}
