//go:build !linux

package supervisor

import (
	"errors"
	"net"
)

// The terminal agent runs only in its Linux container.
var errAgentLinux = errors.New("terminal-agent runs only on Linux, in the container of a terminal")

func listenPTY(string) (*net.UnixListener, error) { return nil, errAgentLinux }

func startShell(agentConfig) (shellProcess, error) { return nil, errAgentLinux }
