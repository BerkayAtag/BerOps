//go:build windows

package remote

import (
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// pipeShell, sözde konsolu olmayan Windows sürümlerinde (Server 2016) kabuğu borularla
// çalıştırır. Satır düzenleme ve yankı lineEditor'dadır; tam ekran uygulamalar çalışmaz.
type pipeShell struct {
	*lineEditor
	cmd  *exec.Cmd
	job  windows.Handle
	r, w *os.File
	once sync.Once
	done chan struct{}
	code int
}

func startPipeShell(shell, line string) (ptyProcess, error) {
	if shell == protocol.ShellPowerShell {
		line += " -NoExit -Command -"
	} else {
		line += " /q /k chcp 65001 >nul"
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd := &exec.Cmd{Path: os.Getenv("ComSpec"), Stdout: w, Stderr: w, Dir: os.Getenv("SystemDrive") + `\`,
		SysProcAttr: &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW, CmdLine: line}}
	if shell == protocol.ShellPowerShell {
		sys, _ := windows.GetSystemDirectory()
		cmd.Path = sys + `\WindowsPowerShell\v1.0\powershell.exe`
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		r.Close()
		w.Close()
		return nil, err
	}
	job, err := killOnCloseJob()
	if err != nil {
		r.Close()
		w.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		r.Close()
		w.Close()
		return nil, err
	}
	if h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); err == nil {
		_ = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	p := &pipeShell{lineEditor: newLineEditor(stdin, w), cmd: cmd, job: job, r: r, w: w, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		p.code = cmd.ProcessState.ExitCode()
		close(p.done)
	}()
	return p, nil
}

func (p *pipeShell) Read(b []byte) (int, error) { return p.r.Read(b) }
func (p *pipeShell) Resize(int, int) error      { return nil }
func (p *pipeShell) Wait() int                  { <-p.done; return p.code }

func (p *pipeShell) Close() error {
	p.once.Do(func() {
		_ = windows.TerminateJobObject(p.job, 1)
		p.w.Close()
		p.r.Close()
		windows.CloseHandle(p.job)
	})
	return nil
}
