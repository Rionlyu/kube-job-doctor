package version

import (
	"encoding/json"
	"runtime"
	"testing"
)

func TestCurrent(t *testing.T) {
	oldVersion, oldCommit, oldBuildDate, oldDirty := Version, Commit, BuildDate, Dirty
	t.Cleanup(func() {
		Version, Commit, BuildDate, Dirty = oldVersion, oldCommit, oldBuildDate, oldDirty
	})

	Version, Commit, BuildDate, Dirty = "v0.1.0", "abc123", "2026-07-13T00:00:00Z", "false"
	want := Info{
		Version:    "v0.1.0",
		Commit:     "abc123",
		BuildDate:  "2026-07-13T00:00:00Z",
		Dirty:      "false",
		GoVersion:  runtime.Version(),
		TargetOS:   runtime.GOOS,
		TargetArch: runtime.GOARCH,
	}
	if got := Current(); got != want {
		t.Fatalf("Current() = %#v, want %#v", got, want)
	}
}

func TestInfoString(t *testing.T) {
	info := Info{
		Version:    "v0.1.0",
		Commit:     "abc123",
		BuildDate:  "2026-07-13T00:00:00Z",
		Dirty:      "false",
		GoVersion:  "go1.26.5",
		TargetOS:   "linux",
		TargetArch: "arm64",
	}
	want := "queueflight v0.1.0 (commit=abc123, buildDate=2026-07-13T00:00:00Z, dirty=false, goVersion=go1.26.5, target=linux/arm64)"
	if got := info.String(); got != want {
		t.Fatalf("Info.String() = %q, want %q", got, want)
	}
}

func TestStringUsesCurrentMetadata(t *testing.T) {
	oldVersion, oldCommit, oldBuildDate, oldDirty := Version, Commit, BuildDate, Dirty
	t.Cleanup(func() {
		Version, Commit, BuildDate, Dirty = oldVersion, oldCommit, oldBuildDate, oldDirty
	})

	Version, Commit, BuildDate, Dirty = "v0.1.0", "abc123", "2026-07-13T00:00:00Z", "false"
	want := "queueflight v0.1.0 (commit=abc123, buildDate=2026-07-13T00:00:00Z, dirty=false, goVersion=" + runtime.Version() + ", target=" + runtime.GOOS + "/" + runtime.GOARCH + ")"
	if got := String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

func TestInfoJSONFieldNames(t *testing.T) {
	info := Info{
		Version:    "v0.1.0",
		Commit:     "abc123",
		BuildDate:  "2026-07-13T00:00:00Z",
		Dirty:      "false",
		GoVersion:  "go1.26.5",
		TargetOS:   "linux",
		TargetArch: "amd64",
	}

	got, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	want := `{"version":"v0.1.0","commit":"abc123","buildDate":"2026-07-13T00:00:00Z","dirty":"false","goVersion":"go1.26.5","targetOS":"linux","targetArch":"amd64"}`
	if string(got) != want {
		t.Fatalf("json.Marshal() = %s, want %s", got, want)
	}
}
