package version

import "runtime/debug"

// Version is set at build time with -ldflags "-X github.com/vereinos/vereinos/core/internal/version.Version=2026.10.0".
// Without it, development builds report "dev+<commit>" (".dirty" with uncommitted changes) so testers can tell
// which state they run. Go stamps the commit for go build and for go run -buildvcs=true.
var Version = "dev"

func init() {
	if Version == "dev" {
		bi, ok := debug.ReadBuildInfo()
		Version = devVersion(bi, ok)
	}
}

func devVersion(bi *debug.BuildInfo, ok bool) string {
	if !ok || bi == nil {
		return "dev"
	}
	var rev string
	var dirty bool
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return "dev"
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	v := "dev+" + rev
	if dirty {
		v += ".dirty"
	}
	return v
}
