package supervisor

import (
	"slices"
	"testing"
)

func TestTerminalAppletsNotDenied(t *testing.T) {
	for _, a := range terminalApplets {
		if slices.Contains(terminalDeniedApplets, a) {
			t.Errorf("applet %q is on the deny list", a)
		}
	}
	// Spot checks that the deny list covers each kind.
	for _, a := range []string{"wget", "nc", "telnet", "ftpget", "ping", "ip", "ifconfig", "httpd", "ssh", "su", "mount", "chroot", "insmod", "modprobe"} {
		if !slices.Contains(terminalDeniedApplets, a) {
			t.Errorf("deny list lacks %q", a)
		}
	}
}

func TestTerminalAppletsUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range terminalApplets {
		if seen[a] {
			t.Errorf("applet %q twice", a)
		}
		seen[a] = true
	}
	for _, a := range []string{"sh", "ls", "[", "vi", "stty", "reset"} {
		if !seen[a] {
			t.Errorf("applet %q missing", a)
		}
	}
	if seen["busybox"] || seen["vos"] || seen["vos-supervisor"] {
		t.Error("an applet would shadow a program of the image")
	}
}
