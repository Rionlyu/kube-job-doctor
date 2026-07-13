// Command queueflight provides read-only diagnostics for Kubernetes Jobs and
// Kueue Workloads.
package main

import (
	"fmt"
	"os"

	"github.com/Rionlyu/queueflight/internal/version"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(version.String())
		return
	}

	fmt.Fprintln(os.Stdout, "QueueFlight diagnoses stuck Kubernetes Jobs and Kueue Workloads.")
	fmt.Fprintln(os.Stdout, "Status: early development / v0.1")
	fmt.Fprintln(os.Stdout, "Usage: queueflight version")
}
