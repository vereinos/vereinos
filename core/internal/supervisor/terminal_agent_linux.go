package supervisor

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

// listenPTY listens on path with mode 0666, like the relay: the agent
// runs as a user the host does not know. path must not exist yet, so a
// second agent in the same container cannot take over; the socket stays
// when the listener closes after the one connection.
func listenPTY(path string) (*net.UnixListener, error) {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, usagef("terminal: %s exists already; the agent serves one session only", PTYSocketName)
	}
	old := syscall.Umask(0)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	syscall.Umask(old)
	if err != nil {
		return nil, fmt.Errorf("terminal: listen: %s", errKind(err))
	}
	ln.SetUnlinkOnClose(false)
	if err := os.Chmod(path, 0o666); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("terminal: socket mode: %s", errKind(err))
	}
	return ln, nil
}

// ptyShell is the shell in a PTY of /dev/ptmx.
type ptyShell struct {
	master *os.File
	cmd    *exec.Cmd
	done   chan struct{}
	code   int
}

// startShell starts cfg.shell -l as the leader of a new session with the
// PTY as its controlling terminal, in cfg.home, with only HOME, PATH and
// TERM in its environment.
func startShell(cfg agentConfig) (shellProcess, error) {
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(cfg.shell, "-l")
	cmd.Env = []string{"HOME=" + cfg.home, "PATH=/bin:/usr/bin", "TERM=xterm-256color"}
	cmd.Dir = cfg.home
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	err = cmd.Start()
	_ = slave.Close()
	if err != nil {
		_ = master.Close()
		return nil, fmt.Errorf("terminal: start the shell: %s", errKind(err))
	}
	p := &ptyShell{master: master, cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			p.code = 128 + int(ws.Signal())
		} else {
			p.code = cmd.ProcessState.ExitCode()
		}
		close(p.done)
	}()
	return p, nil
}

func (p *ptyShell) Read(b []byte) (int, error)  { return p.master.Read(b) }
func (p *ptyShell) Write(b []byte) (int, error) { return p.master.Write(b) }
func (p *ptyShell) exited() <-chan struct{}     { return p.done }
func (p *ptyShell) closeTTY() error             { return p.master.Close() }

func (p *ptyShell) exitCode() int {
	<-p.done
	return p.code
}

func (p *ptyShell) resize(rows, cols uint16) error {
	ws := struct{ rows, cols, x, y uint16 }{rows, cols, 0, 0}
	return ioctl(p.master, syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
}

// stop hangs up the process group of the shell. What is left of it after
// grace gets SIGKILL.
//
// Two phases share one deadline: the select waits for the shell itself.
// If the shell ignores SIGHUP, the select ends at the deadline and the
// loop below does nothing. If the shell ends early, the loop waits for
// the rest of its group (say a background job that ignores SIGHUP) until
// the same deadline. Either way the group gets SIGKILL; for a group that
// is already gone that is harmless.
func (p *ptyShell) stop(grace time.Duration) {
	pgid := p.cmd.Process.Pid
	_ = syscall.Kill(-pgid, syscall.SIGHUP)
	deadline := time.Now().Add(grace)
	select {
	case <-p.done:
	case <-time.After(grace):
	}
	for time.Now().Before(deadline) && syscall.Kill(-pgid, 0) == nil {
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	<-p.done
}

// openPTY opens a new PTY pair; the slave is for the shell.
func openPTY() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("terminal: open /dev/ptmx: %s", errKind(err))
	}
	var n uint32
	if err := ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&n)); err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	var unlock int32
	if err := ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	slave, err = os.OpenFile("/dev/pts/"+strconv.FormatUint(uint64(n), 10), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = master.Close()
		return nil, nil, fmt.Errorf("terminal: open the PTY: %s", errKind(err))
	}
	return master, slave, nil
}

// ioctl runs the ioctl req with argument arg on f without taking f out
// of the poller, so that closing f still ends a pending read.
func ioctl(f *os.File, req uintptr, arg unsafe.Pointer) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var errno syscall.Errno
	if err := rc.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	}); err != nil {
		return err
	}
	if errno != 0 {
		return fmt.Errorf("terminal: ioctl %#x: %w", req, errno)
	}
	return nil
}
