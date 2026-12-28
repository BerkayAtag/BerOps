//go:build windows

package remote

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// conPTY, Windows sözde konsolunda (Windows 10 1809 / Server 2019 ve sonrası) çalışan kabuktur.
type conPTY struct {
	hpc     windows.Handle
	in, out *os.File
	proc    windows.Handle
	job     windows.Handle
	done    chan struct{}
	code    int
	mu      sync.Mutex
	closed  bool
}

var procCreatePseudoConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole")

func shellCommandLine(shell string) (string, error) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	if shell == protocol.ShellPowerShell {
		return `"` + sys + `\WindowsPowerShell\v1.0\powershell.exe" -NoLogo`, nil
	}
	return `"` + sys + `\cmd.exe"`, nil
}

func startPTY(shell string, cols, rows int) (ptyProcess, error) {
	line, err := shellCommandLine(shell)
	if err != nil {
		return nil, err
	}
	if procCreatePseudoConsole.Find() != nil {
		return startPipeShell(shell, line) // Windows Server 2016 ve öncesi
	}
	// Uçlar: kabuk inR'den okur, outW'ye yazar; ajan diğer uçları tutar.
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		inW.Close()
		return nil, err
	}
	var hpc windows.Handle
	err = windows.CreatePseudoConsole(windows.Coord{X: int16(cols), Y: int16(rows)},
		windows.Handle(inR.Fd()), windows.Handle(outW.Fd()), 0, &hpc)
	// Sözde konsol kendi kopyalarını tutar.
	inR.Close()
	outW.Close()
	if err != nil {
		inW.Close()
		outR.Close()
		return nil, fmt.Errorf("sözde konsol: %w", err)
	}
	p := &conPTY{hpc: hpc, in: inW, out: outR, done: make(chan struct{})}
	if err := p.start(line); err != nil {
		windows.ClosePseudoConsole(hpc)
		inW.Close()
		outR.Close()
		return nil, err
	}
	go func() {
		_, _ = windows.WaitForSingleObject(p.proc, windows.INFINITE)
		var code uint32
		_ = windows.GetExitCodeProcess(p.proc, &code)
		p.code = int(int32(code))
		close(p.done)
	}()
	return p, nil
}

func (p *conPTY) start(line string) error {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	// Öznitelik değeri, işaretçi değil sözde konsol tanıtıcısının kendisidir.
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
		*(*unsafe.Pointer)(unsafe.Pointer(&p.hpc)), unsafe.Sizeof(p.hpc)); err != nil {
		return err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	// Boş tanıtıcılarla STARTF_USESTDHANDLES: ajanın yönlendirilmiş standart akışları kabuğa
	// geçmez, kabuk sözde konsolu kullanır.
	si.Flags = windows.STARTF_USESTDHANDLES
	cmdline, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return err
	}
	dir := os.Getenv("SystemDrive") + `\`
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	job, err := killOnCloseJob()
	if err != nil {
		return err
	}
	var pi windows.ProcessInformation
	// Süreç askıda başlatılır; alt süreç üretemeden Job Object'e alınır.
	err = windows.CreateProcess(nil, cmdline, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_SUSPENDED, nil, cwd, &si.StartupInfo, &pi)
	if err != nil {
		windows.CloseHandle(job)
		return err
	}
	defer windows.CloseHandle(pi.Thread)
	if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		windows.CloseHandle(job)
		return err
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		windows.CloseHandle(job)
		windows.CloseHandle(pi.Process)
		return err
	}
	p.proc, p.job = pi.Process, job
	return nil
}

func killOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	ext := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	ext.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&ext)), uint32(unsafe.Sizeof(ext))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func (p *conPTY) Read(b []byte) (int, error)  { return p.out.Read(b) }
func (p *conPTY) Write(b []byte) (int, error) { return p.in.Write(b) }

func (p *conPTY) Resize(cols, rows int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("terminal kapandı")
	}
	return windows.ResizePseudoConsole(p.hpc, windows.Coord{X: int16(cols), Y: int16(rows)})
}

func (p *conPTY) Wait() int { <-p.done; return p.code }

func (p *conPTY) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.mu.Unlock()
	_ = windows.TerminateJobObject(p.job, 1)
	<-p.done
	// Eski Windows sürümlerinde ClosePseudoConsole kalan çıktı okunana kadar bloklar; çıktıyı
	// ajanın okuma döngüsü boşaltır ve kapanınca EOF alır.
	go func() {
		windows.ClosePseudoConsole(p.hpc)
		time.Sleep(time.Second) // okuyucu son kareyi ve EOF'u alsın
		p.in.Close()
		p.out.Close()
		windows.CloseHandle(p.job)
		windows.CloseHandle(p.proc)
	}()
	return nil
}
