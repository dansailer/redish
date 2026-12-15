package main

import "testing"

func TestVersionString(t *testing.T) {
	oldV, oldC, oldD := version, commit, date
	t.Cleanup(func() { version, commit, date = oldV, oldC, oldD })

	version, commit, date = "v1.2.3", "0123456789abcdef", "2026-12-16T00:00:00Z"
	if got, want := versionString(), "v1.2.3 (commit 0123456789ab, built 2026-12-16T00:00:00Z)"; got != want {
		t.Errorf("versionString() = %q, want %q", got, want)
	}
}
