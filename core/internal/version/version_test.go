package version

import (
	"runtime/debug"
	"testing"
)

func TestDevVersion(t *testing.T) {
	settings := func(kv ...string) *debug.BuildInfo {
		bi := &debug.BuildInfo{}
		for i := 0; i < len(kv); i += 2 {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
		}
		return bi
	}
	tests := []struct {
		name string
		bi   *debug.BuildInfo
		ok   bool
		want string
	}{
		{"no build info", nil, false, "dev"},
		{"no vcs stamp", settings("GOOS", "linux"), true, "dev"},
		{"clean", settings("vcs.revision", "93ff2e223f14c639fc81066c84f0bdb0a03b6f72", "vcs.modified", "false"), true, "dev+93ff2e2"},
		{"dirty", settings("vcs.revision", "93ff2e223f14c639fc81066c84f0bdb0a03b6f72", "vcs.modified", "true"), true, "dev+93ff2e2.dirty"},
		{"short revision", settings("vcs.revision", "abc"), true, "dev+abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := devVersion(tt.bi, tt.ok); got != tt.want {
				t.Errorf("devVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}
