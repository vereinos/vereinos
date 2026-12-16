package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vereinos/vereinos/core/internal/termframe"
)

// The terminal agent is the entry point of a terminal container: it waits
// for the one connection of the core on pty.sock, then runs the shell in a
// PTY and passes input and output as frames (docs/supervisor.md,
// "Terminal").
const (
	// terminalMount is where the container sees <run>/terminal/<tid>.
	terminalMount = "/run/vos-terminal"
	// PTYSocketName is the socket of the agent in <run>/terminal/<tid>.
	PTYSocketName = "pty.sock"
	// terminalCoreAddr is where vos reaches the core by default; the agent
	// passes it on to CoreSocketName in the terminal directory.
	terminalCoreAddr = "127.0.0.1:8300"

	terminalIdle    = 15 * time.Minute
	terminalMaxLife = 60 * time.Minute
	// terminalGrace is how long the processes of the shell have between
	// SIGHUP and SIGKILL.
	terminalGrace = 2 * time.Second
	// terminalInitTimeout bounds the wait for the init frame once the core
	// has connected.
	terminalInitTimeout = 30 * time.Second
	// terminalWriteTimeout bounds one frame to the core; a core that
	// reads nothing for so long ends the session.
	terminalWriteTimeout = time.Minute
	// terminalDrain is how long output may still come after the shell
	// was killed (a process outside its group may hold the PTY).
	terminalDrain = time.Second
)

// Reasons a session ends, as the log of the agent names them.
const (
	endExit    = "exit"
	endClosed  = "closed"
	endInvalid = "invalid_frame"
	endIdle    = "idle"
	endMaxLife = "max_duration"
	endStopped = "stopped"
	endFailed  = "failed"
)

// agentConfig are the settings of the agent. They are fixed in the image;
// tests shorten the limits and use their own paths.
type agentConfig struct {
	// dir holds pty.sock and core.sock.
	dir string
	// coreAddr is the TCP address passed on to dir/core.sock.
	coreAddr string
	shell    string
	home     string
	idle     time.Duration
	maxLife  time.Duration
	grace    time.Duration
	// initTimeout bounds the wait for the init frame.
	initTimeout time.Duration
}

func defaultAgentConfig() agentConfig {
	return agentConfig{
		dir: terminalMount, coreAddr: terminalCoreAddr, shell: "/bin/sh", home: "/home",
		idle: terminalIdle, maxLife: terminalMaxLife, grace: terminalGrace, initTimeout: terminalInitTimeout,
	}
}

// shellProcess is the shell of a session in its PTY: reading gives its
// output, writing passes input.
type shellProcess interface {
	io.ReadWriter
	resize(rows, cols uint16) error
	// exited is closed when the shell has ended; exitCode is valid then.
	exited() <-chan struct{}
	exitCode() int
	// stop sends SIGHUP to the process group of the shell and SIGKILL
	// after grace, and returns once the shell has ended.
	stop(grace time.Duration)
	// closeTTY closes the PTY; a pending read returns.
	closeTTY() error
}

// terminalAgent is the internal command `vos-supervisor terminal-agent`,
// the entry point of the image vos-terminal. It takes no flags: paths
// and limits are fixed. Its log names neither input, output nor token.
func terminalAgent(ctx context.Context, args []string, _ Env, log *slog.Logger) error {
	fs := newFlags("terminal-agent")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	return runAgent(ctx, defaultAgentConfig(), log)
}

// runAgent serves one session and returns when it has ended.
func runAgent(ctx context.Context, cfg agentConfig, log *slog.Logger) error {
	started := time.Now()
	deadline := started.Add(cfg.maxLife)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ln, err := listenPTY(filepath.Join(cfg.dir, PTYSocketName))
	if err != nil {
		return err
	}
	coreURL := "http://" + cfg.coreAddr
	var fwd sync.WaitGroup
	if cln, err := net.Listen("tcp", cfg.coreAddr); err != nil {
		log.Warn("terminal: vos cannot reach the core", "err", errKind(err))
	} else {
		coreURL = "http://" + cln.Addr().String()
		fwd.Go(func() {
			serveRelay(ctx, cln, dialTo("unix", filepath.Join(cfg.dir, CoreSocketName)), relayCoreMaxConns,
				"terminal: the core did not accept the connection", log)
		})
	}
	// Deferred calls run last in, first out: this cancel stops the
	// forwarder before fwd.Wait waits for it. The first defer cancel only
	// covers the early return above.
	defer fwd.Wait()
	defer cancel()

	conn, err := acceptOne(ctx, ln, deadline)
	if err != nil {
		reason := endMaxLife
		if ctx.Err() != nil {
			reason = endStopped
		}
		log.Info("terminal session ended", "reason", reason, "connected", false)
		return nil
	}
	defer conn.Close()
	s := &agentSession{cfg: cfg, conn: conn, deadline: deadline, coreURL: coreURL}
	reason, code := s.run(ctx)
	log.Info("terminal session ended", "reason", reason, "exit_code", code,
		"duration", time.Since(started).Round(time.Second).String(), "bytes_in", s.in.Load(), "bytes_out", s.out.Load())
	return nil
}

// acceptOne accepts the first connection of ln and closes ln; it gives up
// at deadline or when ctx ends.
func acceptOne(ctx context.Context, ln net.Listener, deadline time.Time) (net.Conn, error) {
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	c, err := ln.Accept()
	_ = ln.Close()
	if err != nil {
		return nil, fmt.Errorf("terminal: accept: %s", errKind(err))
	}
	return c, nil
}

// agentSession is the one session of an agent.
type agentSession struct {
	cfg      agentConfig
	conn     net.Conn
	deadline time.Time
	coreURL  string
	in, out  atomic.Int64
}

// run reads the init frame, starts the shell and passes frames until the
// session ends; then it stops the shell and sends the end frame. It
// returns the reason and the exit code it sent (-1 without a shell).
func (s *agentSession) run(ctx context.Context) (string, int) {
	w := &termframe.Writer{W: s.conn, Timeout: terminalWriteTimeout}
	dec := &termframe.Decoder{R: s.conn}
	_ = s.conn.SetReadDeadline(time.Now().Add(s.cfg.initTimeout))
	first, err := dec.Next()
	if err != nil {
		_ = w.Write(termframe.End, termframe.EndPayload(-1))
		return readEndReason(err), -1
	}
	_ = s.conn.SetReadDeadline(time.Time{})
	if err := writeSessionFile(s.cfg.home, s.coreURL, first.Token, s.deadline); err != nil {
		_ = w.Write(termframe.End, termframe.EndPayload(-1))
		return endFailed, -1
	}
	sh, err := startShell(s.cfg)
	if err != nil {
		_ = w.Write(termframe.End, termframe.EndPayload(-1))
		return endFailed, -1
	}

	readErr := make(chan error, 1)
	inputSeen := make(chan struct{}, 1)
	go func() {
		for {
			f, err := dec.Next()
			if err != nil {
				readErr <- err
				return
			}
			switch f.Type {
			case termframe.Input:
				s.in.Add(int64(len(f.Input)))
				if _, err := sh.Write(f.Input); err != nil {
					readErr <- err
					return
				}
				select {
				case inputSeen <- struct{}{}:
				default:
				}
			case termframe.Resize:
				_ = sh.resize(f.Rows, f.Cols)
			}
		}
	}()
	// outDone gets nil when the PTY has no more output, an error when the
	// core does not take it.
	outDone := make(chan error, 1)
	go func() {
		buf := make([]byte, termframe.MaxPayload)
		for {
			n, err := sh.Read(buf)
			if n > 0 {
				s.out.Add(int64(n))
				if werr := w.Write(termframe.Output, buf[:n]); werr != nil {
					outDone <- werr
					return
				}
			}
			if err != nil {
				outDone <- nil
				return
			}
		}
	}()

	idle := time.NewTimer(s.cfg.idle)
	defer idle.Stop()
	maxLife := time.NewTimer(time.Until(s.deadline))
	defer maxLife.Stop()
	reason, outEnded, connOK := "", false, true
	for reason == "" {
		select {
		case <-sh.exited():
			reason = endExit
		case err := <-readErr:
			reason = readEndReason(err)
		case err := <-outDone:
			outEnded = true
			outDone = nil
			if err != nil {
				reason, connOK = endClosed, false
			}
		case <-inputSeen:
			idle.Reset(s.cfg.idle)
		case <-idle.C:
			reason = endIdle
		case <-maxLife.C:
			reason = endMaxLife
		case <-ctx.Done():
			reason = endStopped
		}
	}
	sh.stop(s.cfg.grace)
	if !outEnded {
		select {
		case <-outDone:
		case <-time.After(terminalDrain):
		}
	}
	_ = sh.closeTTY()
	code := sh.exitCode()
	if connOK {
		_ = w.Write(termframe.End, termframe.EndPayload(code))
	}
	_ = s.conn.Close()
	return reason, code
}

// readEndReason is the reason a failed read of a frame ends the session.
func readEndReason(err error) string {
	if errors.Is(err, termframe.ErrInvalid) {
		return endInvalid
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return endIdle
	}
	return endClosed
}

// writeSessionFile writes the session of vos (~/.config/vereinos/
// session.json, as `vos login` does) with mode 0600, valid until expires.
func writeSessionFile(home, url, token string, expires time.Time) error {
	dir := filepath.Join(home, ".config", "vereinos")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("terminal: session directory: %s", errKind(err))
	}
	data, err := json.Marshal(struct {
		URL       string    `json:"url"`
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}{url, token, expires.UTC()})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "session.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("terminal: session file: %s", errKind(err))
	}
	_, werr := f.Write(data)
	if err := errors.Join(werr, f.Close()); err != nil {
		return fmt.Errorf("terminal: session file: %s", errKind(err))
	}
	return nil
}
