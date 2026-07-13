// Package version contains QueueFlight build metadata.
package version

import (
	"fmt"
	"runtime"
)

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

// Info is the complete, structured metadata for a QueueFlight binary.
//
// Dirty is a string because local development builds may not know whether the
// source tree was dirty. Release tooling can inject "true" or "false".
type Info struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	BuildDate  string `json:"buildDate"`
	Dirty      string `json:"dirty"`
	GoVersion  string `json:"goVersion"`
	TargetOS   string `json:"targetOS"`
	TargetArch string `json:"targetArch"`
}

// Current returns metadata for the running QueueFlight binary.
func Current() Info {
	return Info{
		Version:    Version,
		Commit:     Commit,
		BuildDate:  BuildDate,
		Dirty:      Dirty,
		GoVersion:  runtime.Version(),
		TargetOS:   runtime.GOOS,
		TargetArch: runtime.GOARCH,
	}
}

// String returns complete version metadata in a compact, deterministic form.
func String() string {
	return Current().String()
}

// String returns complete version metadata in a compact, deterministic form.
func (info Info) String() string {
	return fmt.Sprintf(
		"queueflight %s (commit=%s, buildDate=%s, dirty=%s, goVersion=%s, target=%s/%s)",
		info.Version,
		info.Commit,
		info.BuildDate,
		info.Dirty,
		info.GoVersion,
		info.TargetOS,
		info.TargetArch,
	)
}
