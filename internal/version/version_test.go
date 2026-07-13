package version

import "testing"

func TestString(t *testing.T) {
	oldVersion, oldCommit, oldBuildDate, oldDirty := Version, Commit, BuildDate, Dirty
	t.Cleanup(func() {
		Version, Commit, BuildDate, Dirty = oldVersion, oldCommit, oldBuildDate, oldDirty
	})

	Version, Commit, BuildDate, Dirty = "v0.1.0", "abc123", "2026-07-13T00:00:00Z", "false"
	want := "queueflight v0.1.0 (commit=abc123, buildDate=2026-07-13T00:00:00Z, dirty=false)"
	if got := String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}
