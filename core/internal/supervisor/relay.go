package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Limits of the relay.
const (
	relayDialTimeout = 2 * time.Second
	// relayMaxConns is how many connections the relay passes on at once;
	// the next one waits in the backlog of the socket until one ends.
	relayMaxConns = 64
	// relayDrain is how long the relay lets open connections finish after
	// SIGTERM; Docker kills it after 10 seconds anyway.
	relayDrain = 5 * time.Second
)

// relay is the internal command `vos-supervisor relay --listen <socket>
// --to <host>:<port>` that the service vos_relay runs: it passes every
// connection to the socket on to the module. Its log names neither
// addresses nor content, only the kind of a failure.
func relay(ctx context.Context, args []string, _ Env, log *slog.Logger) error {
	fs := newFlags("relay")
	listen := fs.String("listen", "", "path of the unix socket")
	to := fs.String("to", "", "address of the module, <host>:<port>")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *listen == "" || !filepath.IsAbs(*listen) || filepath.Clean(*listen) != *listen || len(*listen) > maxSocketPath {
		return usagef("relay: --listen must be an absolute, clean path of at most %d bytes", maxSocketPath)
	}
	host, port, err := net.SplitHostPort(*to)
	if n, perr := strconv.ParseUint(port, 10, 16); err != nil || host == "" || perr != nil || n == 0 {
		return usagef("relay: --to must be <host>:<port>")
	}
	fi, err := os.Lstat(*listen)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("relay: socket: %s", errKind(err))
	case fi.Mode()&os.ModeSocket == 0:
		return usagef("relay: the socket path exists and is not a socket; it was left alone")
	default:
		// A socket left by an earlier relay of the same module.
		if err := os.Remove(*listen); err != nil {
			return fmt.Errorf("relay: remove the old socket: %s", errKind(err))
		}
	}
	ln, err := listenRelay(*listen)
	if err != nil {
		return fmt.Errorf("relay: listen: %s", errKind(err))
	}
	log.Info("relay ready")
	serveRelay(ctx, ln, *to, relayDialTimeout, relayMaxConns, log)
	log.Info("relay stopped")
	return nil
}

// serveRelay passes the connections of ln on to the TCP address to, at
// most max at once, until ctx ends. Then it closes ln (Go removes the
// socket file) and gives open connections relayDrain to finish before it
// closes them.
func serveRelay(ctx context.Context, ln net.Listener, to string, dial time.Duration, max int, log *slog.Logger) {
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	defer ln.Close()
	// kill ends the connections still open after the drain.
	kill, killAll := context.WithCancel(context.Background())
	defer killAll()
	slots := make(chan struct{}, max)
	var wg sync.WaitGroup
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		c, err := ln.Accept()
		if err != nil {
			<-slots
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				break
			}
			log.Warn("relay: accepting a connection failed", "err", errKind(err))
			time.Sleep(100 * time.Millisecond)
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			relayConn(kill, c, to, dial, log)
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(relayDrain):
		killAll()
		<-done
	}
}

// relayConn connects c to the module and copies in both directions until
// both ends are done or kill ends. The end of one direction is passed on
// as a half-close; an error ends both.
func relayConn(kill context.Context, c net.Conn, to string, dial time.Duration, log *slog.Logger) {
	defer c.Close()
	d := net.Dialer{Timeout: dial}
	up, err := d.DialContext(kill, "tcp", to)
	if err != nil {
		log.Warn("relay: the module did not accept the connection", "err", errKind(err))
		return
	}
	defer up.Close()
	closeBoth := func() {
		_ = c.Close()
		_ = up.Close()
	}
	defer context.AfterFunc(kill, closeBoth)()
	var wg sync.WaitGroup
	pipe := func(dst, src net.Conn) {
		defer wg.Done()
		if _, err := io.Copy(dst, src); err != nil {
			// Unblocks the other direction.
			closeBoth()
			return
		}
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = dst.Close()
		}
	}
	wg.Add(2)
	go pipe(up, c)
	go pipe(c, up)
	wg.Wait()
}

// errKind describes err without the addresses and paths its message holds.
func errKind(err error) string {
	var errno syscall.Errno
	var dns *net.DNSError
	var ne net.Error
	switch {
	case errors.As(err, &errno):
		return errno.Error()
	case errors.As(err, &dns):
		return "name not resolved"
	case errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case errors.Is(err, os.ErrNotExist):
		return "not found"
	case errors.Is(err, os.ErrPermission):
		return "permission denied"
	}
	return "failed"
}
