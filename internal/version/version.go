// Package version contains QueueFlight build metadata.
package version

import "fmt"

var (
	// Version is replaced at build time for releases.
	Version = "v0.1.0-dev"
	// Commit is the source revision used for the build.
	Commit = "unknown"
	// BuildDate is the RFC 3339 build timestamp, or unknown for local builds.
	BuildDate = "unknown"
	// Dirty records whether the source tree had local changes at build time.
	Dirty = "unknown"
)

// String returns a compact, deterministic version string.
func String() string {
	return fmt.Sprintf("queueflight %s (commit=%s, buildDate=%s, dirty=%s)", Version, Commit, BuildDate, Dirty)
}
