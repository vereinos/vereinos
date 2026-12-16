package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/termframe"
)

// Names in the directory of a terminal.
const (
	ptySocketName  = "pty.sock"
	coreSocketName = "core.sock"
	// maxSocketPath is the longest path of a unix socket that works on
	// Linux and macOS (sun_path minus the final NUL).
	maxSocketPath = 103
	// maxResize is the longest resize message.
	maxResize = 128
	// dialTimeout bounds connecting to pty.sock.
	dialTimeout = 5 * time.Second
	// auditTimeout bounds terminal.ended, written after the request.
	auditTimeout = 5 * time.Second
	// startSlack is added to createTimeout for the deadlines of the
	// connection during the start: the steps after POST and the answer.
	startSlack = 10 * time.Second
)

// session is one terminal of one account.
type session struct {
	m *Manager
	// id names the session in the audit log. The supervisor gives the ID
	// of the container (tid) only after terminal.started is written.
	id      string
	account string
	parent  string
	tid     string // set under m.mu
	started time.Time
	// confirm is the confirmation of the terminal; ended says that the
	// session is ending. Both change under m.mu.
	confirm *confirmation
	ended   bool
	// notes are the messages for the browser besides the output, in
	// order (confirm.go).
	notes chan []byte

	coreSrv  *http.Server
	corePath string
	pty      net.Conn
	ptyW     *termframe.Writer
	ws       *websocket.Conn
	// pumps are the goroutines of pump; finish waits for them.
	pumps sync.WaitGroup

	in, out atomic.Int64
}

// startError is a failed start with the answer for the client.
type startError struct {
	status int
	code   string
	err    error
}

func (e *startError) Error() string { return e.code + ": " + e.err.Error() }

// run starts the terminal, passes data until the session ends and
// cleans up. Errors before the upgrade go to the client as JSON.
func (s *session) run(w http.ResponseWriter, r *http.Request) {
	m := s.m
	s.started = time.Now()
	ctx := r.Context()
	// The first start after an update imports the image (up to a minute),
	// longer than ReadTimeout and WriteTimeout of the server: without this
	// the connection breaks and the error answer never arrives. The read
	// deadline also bounds the background read of net/http, which would
	// cancel ctx.
	rc := http.NewResponseController(w)
	startDeadline := time.Now().Add(createTimeout + startSlack)
	_ = rc.SetReadDeadline(startDeadline)
	_ = rc.SetWriteDeadline(startDeadline)
	if _, err := m.opts.Audit.Append(ctx, audit.Entry{
		Actor:  audit.Actor{Type: audit.ActorUser, ID: s.account},
		Action: ActionStarted,
		Target: audit.Target{Type: targetType, ID: s.id},
	}); err != nil {
		m.log.ErrorContext(ctx, "terminal: writing terminal.started failed; the terminal does not start", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := s.start(ctx); err != nil {
		var se *startError
		if !errors.As(err, &se) {
			se = &startError{http.StatusInternalServerError, "internal", err}
		}
		m.log.WarnContext(ctx, "terminal: start failed", "session", s.id, "err", se.err)
		writeError(w, se.status, se.code)
		s.finish(EndStartFailed)
		return
	}
	// A WebSocket outlives ReadTimeout and WriteTimeout of the server.
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// The core checked Origin and Sec-Fetch-Site itself (sameOrigin).
		InsecureSkipVerify: true,
		CompressionMode:    websocket.CompressionDisabled,
	})
	if err != nil {
		m.log.WarnContext(ctx, "terminal: the WebSocket upgrade failed", "session", s.id, "err", err)
		s.finish(EndStartFailed)
		return
	}
	ws.SetReadLimit(termframe.MaxPayload)
	s.ws = ws
	m.log.InfoContext(ctx, "terminal: started", "session", s.id, "terminal", s.tid)
	s.finish(s.pump())
}

// start runs the steps before the upgrade: the container, core.sock,
// pty.sock and the init frame with the token.
func (s *session) start(ctx context.Context) error {
	m := s.m
	// Detached: if the client leaves during the start, the core still
	// learns the ID and can delete the container.
	tid, err := m.opts.Supervisor.Create(context.WithoutCancel(ctx))
	switch {
	case errors.Is(err, ErrLimit):
		return &startError{http.StatusConflict, "terminal_limit", err}
	case errors.Is(err, ErrUnavailable):
		return &startError{http.StatusServiceUnavailable, "terminal_unavailable", err}
	case errors.Is(err, ErrStartTimeout):
		return &startError{http.StatusServiceUnavailable, "terminal_start_timeout", err}
	case err != nil:
		return &startError{http.StatusServiceUnavailable, "supervisor_unavailable", err}
	}
	if !ValidID(tid) {
		return &startError{http.StatusServiceUnavailable, "supervisor_unavailable", fmt.Errorf("%w: terminal ID", ErrInvalid)}
	}
	m.mu.Lock()
	s.tid = tid
	m.mu.Unlock()

	dir := m.terminalDir(tid)
	ptyPath := filepath.Join(dir, ptySocketName)
	corePath := filepath.Join(dir, coreSocketName)
	if len(ptyPath) > maxSocketPath || len(corePath) > maxSocketPath {
		return &startError{http.StatusServiceUnavailable, "terminal_unavailable",
			fmt.Errorf("the sockets of the terminal are longer than %d bytes; choose a shorter supervisor_socket", maxSocketPath)}
	}
	token, err := m.opts.Sessions.IssueTerminalToken(s.account, s.parent, tid, s.started.Add(m.limits.MaxDuration))
	if err != nil {
		return err
	}
	if err := s.serveCore(corePath); err != nil {
		return &startError{http.StatusServiceUnavailable, "terminal_unavailable", err}
	}
	fi, err := os.Lstat(ptyPath)
	if err != nil || fi.Mode().Type() != fs.ModeSocket {
		return &startError{http.StatusServiceUnavailable, "terminal_unavailable", fmt.Errorf("pty.sock is not a socket (%v)", err)}
	}
	d := net.Dialer{Timeout: dialTimeout}
	if s.pty, err = d.DialContext(ctx, "unix", ptyPath); err != nil {
		return &startError{http.StatusServiceUnavailable, "terminal_unavailable", fmt.Errorf("connecting to pty.sock: %w", err)}
	}
	s.ptyW = &termframe.Writer{W: s.pty, Timeout: m.limits.Write}
	if err := s.ptyW.Write(termframe.Init, termframe.InitPayload(token)); err != nil {
		return &startError{http.StatusServiceUnavailable, "terminal_unavailable", fmt.Errorf("sending the init frame: %w", err)}
	}
	return nil
}

// serveCore creates core.sock at path (0666; an existing file is an
// error and stays untouched) and serves the API for the shell on it.
func (s *session) serveCore(path string) error {
	ln, err := net.Listen("unix", path)
	if err != nil {
		return fmt.Errorf("creating core.sock: %w", err)
	}
	s.corePath = path
	// The agent runs as another user; the directory guards the socket.
	if err := os.Chmod(s.corePath, 0o666); err != nil {
		_ = ln.Close()
		return fmt.Errorf("core.sock: %w", err)
	}
	s.coreSrv = s.m.opts.NewServer(CoreSockHandler(s.m.coreHandler(), s.tid))
	go func() { _ = s.coreSrv.Serve(ln) }()
	return nil
}

// pump passes data between WebSocket and pty.sock until the session ends
// and returns why.
func (s *session) pump() string {
	m := s.m
	lim := m.limits
	ends := make(chan string, 4)
	end := func(reason string) {
		select {
		case ends <- reason:
		default:
		}
	}
	input := make(chan struct{}, 1)

	s.goPump(func() {
		for {
			// Without a deadline: a cancelled context would close the
			// WebSocket before the end message. finish closes it.
			typ, data, err := s.ws.Read(context.Background())
			if err != nil {
				if errors.Is(err, websocket.ErrMessageTooBig) {
					end(EndInvalid)
				} else {
					end(EndClientGone)
				}
				return
			}
			switch typ {
			case websocket.MessageBinary:
				if len(data) == 0 {
					continue
				}
				if err := s.ptyW.Write(termframe.Input, data); err != nil {
					end(EndClosed)
					return
				}
				s.in.Add(int64(len(data)))
				select {
				case input <- struct{}{}:
				default:
				}
			case websocket.MessageText:
				rows, cols, ok := parseResize(data)
				if !ok {
					end(EndInvalid)
					return
				}
				if err := s.ptyW.Write(termframe.Resize, termframe.ResizePayload(rows, cols)); err != nil {
					end(EndClosed)
					return
				}
			}
		}
	})
	s.goPump(func() {
		for {
			typ, p, err := termframe.Read(s.pty)
			if err != nil {
				if errors.Is(err, termframe.ErrInvalid) {
					end(EndInvalid)
				} else {
					end(EndClosed)
				}
				return
			}
			switch typ {
			case termframe.Output:
				wctx, cancel := context.WithTimeout(context.Background(), lim.Write)
				err := s.ws.Write(wctx, websocket.MessageBinary, p)
				cancel()
				if err != nil {
					end(EndClientGone)
					return
				}
				s.out.Add(int64(len(p)))
			case termframe.End:
				end(EndExit)
				return
			default:
				end(EndInvalid)
				return
			}
		}
	})
	pingDone := make(chan struct{})
	defer close(pingDone)
	// The messages of the confirmations, in order; the WebSocket takes
	// them next to the output.
	s.goPump(func() {
		for {
			var msg []byte
			select {
			case <-pingDone:
				return
			case msg = <-s.notes:
			}
			wctx, cancel := context.WithTimeout(context.Background(), lim.Write)
			err := s.ws.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				end(EndClientGone)
				return
			}
		}
	})
	s.goPump(func() {
		t := time.NewTicker(lim.Ping)
		defer t.Stop()
		for {
			select {
			case <-pingDone:
				return
			case <-t.C:
			}
			pctx, cancel := context.WithTimeout(context.Background(), lim.Pong)
			err := s.ws.Ping(pctx)
			cancel()
			if err != nil {
				end(EndClientGone)
				return
			}
		}
	})

	idle := time.NewTimer(lim.Idle)
	defer idle.Stop()
	maxLife := time.NewTimer(time.Until(s.started.Add(lim.MaxDuration)))
	defer maxLife.Stop()
	check := time.NewTicker(lim.Check)
	defer check.Stop()
	for {
		select {
		case reason := <-ends:
			return reason
		case <-input:
			idle.Reset(lim.Idle)
		case <-idle.C:
			return EndIdle
		case <-maxLife.C:
			return EndMaxDuration
		case <-check.C:
			if reason := s.check(); reason != "" {
				return reason
			}
		case <-m.down:
			return EndShutdown
		}
	}
}

// goPump runs f as a goroutine of the session; finish waits for it.
func (s *session) goPump(f func()) {
	s.pumps.Add(1)
	s.m.pumping.Add(1)
	go func() {
		defer s.pumps.Done()
		defer s.m.pumping.Add(-1)
		f()
	}()
}

// check looks at the session that opened the terminal, the account and
// the right again. A failed check keeps the terminal open (stability
// first) and is logged; the next one runs after Limits.Check.
func (s *session) check() string {
	m := s.m
	ctx, cancel := context.WithTimeout(context.Background(), m.limits.CheckTimeout)
	defer cancel()
	switch err := m.opts.Sessions.CheckSession(ctx, s.account, s.parent); {
	case errors.Is(err, auth.ErrAccountLocked):
		return EndAccountLocked
	case errors.Is(err, auth.ErrSessionEnded):
		return EndSessionEnded
	case err != nil:
		m.log.WarnContext(ctx, "terminal: checking the session failed", "session", s.id, "err", err)
		return ""
	}
	ok, err := m.opts.Rights.HasRight(ctx, s.account, access.TerminalUse)
	if err != nil {
		m.log.WarnContext(ctx, "terminal: checking the right failed", "session", s.id, "err", err)
		return ""
	}
	if !ok {
		return EndRightRevoked
	}
	return ""
}

// finish ends the session, always in this order: revoke the token, close
// and remove core.sock, DELETE the terminal, write terminal.ended. The
// end message goes to the browser meanwhile. Once pty.sock and the
// WebSocket are closed, it waits for the goroutines of pump, so a session
// that Manager.Wait counts as ended leaves none behind.
func (s *session) finish(reason string) {
	m := s.m
	// No action of this terminal runs after its end.
	m.cancelConfirmation(s)
	if s.tid != "" {
		m.opts.Sessions.RevokeTerminalToken(s.tid)
	}
	wsDone := make(chan struct{})
	go func() {
		defer close(wsDone)
		if s.ws == nil {
			return
		}
		if reason == EndClientGone {
			_ = s.ws.CloseNow()
			return
		}
		msg, _ := json.Marshal(struct {
			Type   string `json:"type"`
			Reason string `json:"reason"`
		}{"end", reason})
		wctx, cancel := context.WithTimeout(context.Background(), m.limits.Write)
		err := s.ws.Write(wctx, websocket.MessageText, msg)
		cancel()
		if err != nil {
			_ = s.ws.CloseNow()
			return
		}
		_ = s.ws.Close(websocket.StatusNormalClosure, "")
	}()
	if s.pty != nil {
		_ = s.pty.Close()
	}
	if s.coreSrv != nil {
		_ = s.coreSrv.Close()
	}
	if s.corePath != "" {
		if err := os.Remove(s.corePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			m.log.Warn("terminal: removing core.sock failed", "session", s.id, "err", err)
		}
	}
	if s.tid != "" {
		s.delete()
	}
	duration := time.Since(s.started)
	actx, cancel := context.WithTimeout(context.Background(), auditTimeout)
	_, err := m.opts.Audit.Append(actx, audit.Entry{
		Actor:  audit.Actor{Type: audit.ActorUser, ID: s.account},
		Action: ActionEnded,
		Target: audit.Target{Type: targetType, ID: s.id},
		Details: map[string]string{
			"reason":     reason,
			"duration_s": strconv.FormatInt(int64(duration/time.Second), 10),
			"bytes_in":   strconv.FormatInt(s.in.Load(), 10),
			"bytes_out":  strconv.FormatInt(s.out.Load(), 10),
		},
	})
	cancel()
	if err != nil {
		m.log.Error("terminal: writing terminal.ended failed", "session", s.id, "err", err)
	}
	<-wsDone
	s.pumps.Wait()
	m.log.Info("terminal: ended", "session", s.id, "terminal", s.tid, "reason", reason,
		"duration_s", int64(duration/time.Second), "bytes_in", s.in.Load(), "bytes_out", s.out.Load())
}

// delete removes the container through the supervisor, detached from the
// request; it tries again within deleteBudget.
func (s *session) delete() {
	ctx, cancel := context.WithTimeout(context.Background(), deleteBudget)
	defer cancel()
	for {
		err := s.m.opts.Supervisor.Delete(ctx, s.tid)
		if err == nil {
			return
		}
		select {
		case <-ctx.Done():
			s.m.log.Warn("terminal: deleting the terminal failed; the supervisor removes it after at most 61 minutes", "session", s.id, "terminal", s.tid, "err", err)
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// parseResize reads {"type":"resize","rows":r,"cols":c}: exactly these
// fields, at most maxResize bytes, rows and cols 1 to termframe.MaxSize.
func parseResize(b []byte) (uint16, uint16, bool) {
	if len(b) > maxResize {
		return 0, 0, false
	}
	var in struct {
		Type *string `json:"type"`
		Rows *int    `json:"rows"`
		Cols *int    `json:"cols"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.More() || in.Type == nil || in.Rows == nil || in.Cols == nil {
		return 0, 0, false
	}
	if *in.Type != "resize" || !termframe.ValidSize(*in.Rows, *in.Cols) {
		return 0, 0, false
	}
	return uint16(*in.Rows), uint16(*in.Cols), true
}
