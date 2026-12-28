//go:build !windows

package remote

import (
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/creack/pty"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

type unixPTY struct {
	f    *os.File
	cmd  *exec.Cmd
	once sync.Once
	done chan struct{}
	code int
}

func startPTY(shell string, cols, rows int) (ptyProcess, error) {
	path, args := "/bin/sh", []string{"-i"}
	if shell == protocol.ShellZsh {
		path, args = "/bin/zsh", []string{"-l"}
	}
	cmd := exec.Command(path, args...)
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "/"
		if st, err := os.Stat("/var/root"); err == nil && st.IsDir() {
			home = "/var/root"
		}
	}
	cmd.Dir = home
	// launchd daemon'ının ortamı neredeyse boştur; kabuk için temel değerler tamamlanır.
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "LANG=en_US.UTF-8", "HOME="+home,
		"PATH=/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, err
	}
	p := &unixPTY{f: f, cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		p.code = cmd.ProcessState.ExitCode()
		close(p.done)
	}()
	return p, nil
}

func (p *unixPTY) Read(b []byte) (int, error)  { return p.f.Read(b) }
func (p *unixPTY) Write(b []byte) (int, error) { return p.f.Write(b) }

func (p *unixPTY) Resize(cols, rows int) error {
	return pty.Setsize(p.f, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (p *unixPTY) Wait() int { <-p.done; return p.code }

func (p *unixPTY) Close() error {
	p.once.Do(func() {
		// Kabuk kendi oturumunun lideridir (setsid): grup sonlandırılır, uçbirim kapanınca
		// ön plandaki komutlar da SIGHUP alır.
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGHUP)
		_ = p.f.Close()
		select {
		case <-p.done:
		default:
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		}
	})
	return nil
}
