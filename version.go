package main

import (
	"runtime/debug"
	"strings"
)

// Set by GoReleaser via -ldflags "-X main.version=... -X main.commit=... -X main.date=...".
var (
	version = "dev"
	commit  = ""
	date    = ""
)

// versionString returns the release version, falling back to the module
// version and VCS data that the Go toolchain embeds (e.g. "go install
// github.com/dansailer/redish@v1.2.3").
func versionString() string {
	v, c, d := version, commit, date
	if info, ok := debug.ReadBuildInfo(); ok {
		if v == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
		for _, s := range info.Settings {
			switch {
			case s.Key == "vcs.revision" && c == "":
				c = s.Value
			case s.Key == "vcs.time" && d == "":
				d = s.Value
			}
		}
	}
	var details []string
	if c != "" {
		details = append(details, "commit "+c[:min(len(c), 12)])
	}
	if d != "" {
		details = append(details, "built "+d)
	}
	if len(details) == 0 {
		return v
	}
	return v + " (" + strings.Join(details, ", ") + ")"
}
