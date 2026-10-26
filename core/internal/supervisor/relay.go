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
	// relayCoreMaxConns is the same for the way back to the core; the
	// core serves at most as many per module.
	relayCoreMaxConns = 16
	// relayDrain is how long the relay lets open connections finish after
	// SIGTERM; Docker kills it after 10 seconds anyway.
	relayDrain = 5 * time.Second
)

// relay is the internal command `vos-supervisor relay --listen <socket>
// --to <host>:<port> [--core-listen <addr> --core-to <socket>]` that the
// service vos_relay runs: it passes every connection to the socket on to
// the module and, with the core flags, every TCP connection from the
// module's network on to the socket of the core (the back channel). In
// development with Docker Desktop, where sockets do not cross into the
// VM, --listen-tcp and --core-to-tcp take TCP instead (docs/supervisor.md,
// "Entwicklung mit Docker Desktop"). Its log names neither addresses nor
// content, only the kind of a failure.
func relay(ctx context.Context, args []string, _ Env, log *slog.Logger) error {
	fs := newFlags("relay")
	listen := fs.String("listen", "", "path of the unix socket")
	listenTCP := fs.String("listen-tcp", "", "TCP address to listen on instead of --listen, [<host>]:<port> (development)")
	to := fs.String("to", "", "address of the module, <host>:<port>")
	coreListen := fs.String("core-listen", "", "TCP address the module reaches the core at, [<host>]:<port>")
	coreTo := fs.String("core-to", "", "path of the unix socket of the core")
	coreToTCP := fs.String("core-to-tcp", "", "TCP address of the core instead of --core-to, <host>:<port> (development)")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	switch {
	case (*listen == "") == (*listenTCP == ""):
		return usagef("relay: exactly one of --listen and --listen-tcp is required")
	case *listen != "" && !socketPathOK(*listen):
		return usagef("relay: --listen must be an absolute, clean path of at most %d bytes", maxSocketPath)
	case *listenTCP != "" && !listenAddrOK(*listenTCP):
		return usagef("relay: --listen-tcp must be [<host>]:<port>")
	}
	if !dialAddrOK(*to) {
		return usagef("relay: --to must be <host>:<port>")
	}
	switch {
	case *coreTo != "" && *coreToTCP != "":
		return usagef("relay: only one of --core-to and --core-to-tcp")
	case (*coreListen == "") != (*coreTo == "" && *coreToTCP == ""):
		return usagef("relay: --core-listen and --core-to (or --core-to-tcp) go together")
	case *coreListen != "" && !listenAddrOK(*coreListen):
		return usagef("relay: --core-listen must be [<host>]:<port>")
	case *coreTo != "" && !socketPathOK(*coreTo):
		return usagef("relay: --core-to must be an absolute, clean path of at most %d bytes", maxSocketPath)
	case *coreToTCP != "" && !dialAddrOK(*coreToTCP):
		return usagef("relay: --core-to-tcp must be <host>:<port>")
	}
	var ln net.Listener
	var err error
	if *listen != "" {
		ln, err = listenSocketRelay(*listen)
	} else if ln, err = net.Listen("tcp", *listenTCP); err != nil {
		err = fmt.Errorf("relay: listen: %s", errKind(err))
	}
	if err != nil {
		return err
	}
	var coreLn net.Listener
	if *coreListen != "" {
		if coreLn, err = net.Listen("tcp", *coreListen); err != nil {
			_ = ln.Close()
			return fmt.Errorf("relay: listen for the core: %s", errKind(err))
		}
	}
	dialCore := dialTo("unix", *coreTo)
	if *coreToTCP != "" {
		dialCore = dialTo("tcp", *coreToTCP)
	}
	log.Info("relay ready", "back_channel", coreLn != nil)
	var wg sync.WaitGroup
	wg.Go(func() {
		serveRelay(ctx, ln, dialTo("tcp", *to), relayMaxConns, "relay: the module did not accept the connection", log)
	})
	if coreLn != nil {
		wg.Go(func() {
			serveRelay(ctx, coreLn, dialCore, relayCoreMaxConns, "relay: the core did not accept the connection", log)
		})
	}
	wg.Wait()
	log.Info("relay stopped")
	return nil
}

// listenSocketRelay replaces a socket an earlier relay left at path (never
// another kind of file) and listens there.
func listenSocketRelay(path string) (net.Listener, error) {
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("relay: socket: %s", errKind(err))
	case fi.Mode()&os.ModeSocket == 0:
		return nil, usagef("relay: the socket path exists and is not a socket; it was left alone")
	default:
		// A socket left by an earlier relay of the same module.
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("relay: remove the old socket: %s", errKind(err))
		}
	}
	ln, err := listenRelay(path)
	if err != nil {
		return nil, fmt.Errorf("relay: listen: %s", errKind(err))
	}
	return ln, nil
}

// listenAddrOK accepts [<host>]:<port>.
func listenAddrOK(addr string) bool {
	_, port, err := net.SplitHostPort(addr)
	return err == nil && portOK(port)
}

// dialAddrOK accepts <host>:<port>.
func dialAddrOK(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	return err == nil && host != "" && portOK(port)
}

func socketPathOK(p string) bool {
	return p != "" && filepath.IsAbs(p) && filepath.Clean(p) == p && len(p) <= maxSocketPath
}

func portOK(port string) bool {
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n != 0
}

// dialFunc opens the connection a relayed one is passed on to; it gives
// up when ctx ends.
type dialFunc func(ctx context.Context) (net.Conn, error)

// dialTo dials the one fixed address of a way of the relay, with
// relayDialTimeout.
func dialTo(network, addr string) dialFunc {
	d := net.Dialer{Timeout: relayDialTimeout}
	return func(ctx context.Context) (net.Conn, error) { return d.DialContext(ctx, network, addr) }
}

// serveRelay passes the connections of ln on to what dial opens, at most
// max at once, until ctx ends. Then it closes ln (Go removes a unix
// socket file) and gives open connections relayDrain to finish before it
// closes them. A connection dial cannot pass on is closed and logged with
// failMsg; the next one tries again.
func serveRelay(ctx context.Context, ln net.Listener, dial dialFunc, max int, failMsg string, log *slog.Logger) {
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
			relayConn(kill, c, dial, failMsg, log)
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

// relayConn connects c to what dial opens and copies in both directions
// until both ends are done or kill ends. The end of one direction is
// passed on as a half-close; an error ends both.
func relayConn(kill context.Context, c net.Conn, dial dialFunc, failMsg string, log *slog.Logger) {
	defer c.Close()
	up, err := dial(kill)
	if err != nil {
		log.Warn(failMsg, "err", errKind(err))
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
