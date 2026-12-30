package jobs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
	"golang.org/x/sys/windows"
)

// Yardımcı yalnızca konsoldaki kullanıcı olarak çalışır; servis ortamı aktarılmaz.
func showPrompt(ctx context.Context, p protocol.Prompt) (int, error) {
	path, err := os.Executable()
	if err != nil {
		return 0, err
	}
	session := windows.WTSGetActiveConsoleSessionId()
	var token windows.Token
	if err = windows.WTSQueryUserToken(session, &token); err != nil {
		return 0, errors.New("etkin konsol oturumu bulunamadı")
	}
	defer token.Close()
	limit := time.Duration(p.Seconds+30) * time.Second
	if p.Operation == protocol.JobNotice {
		limit = 15 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(path), "BerOps-Prompt.exe"), p.Operation, strconv.Itoa(p.Seconds), strconv.Itoa(p.Deferrals), strconv.Itoa(p.DeferMinutes), strconv.FormatBool(p.Force), p.Message)
	cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(token)}
	cmd.Dir = filepath.Dir(path)
	err = cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || ctx.Err() != nil || windows.WTSGetActiveConsoleSessionId() != session {
		return 0, errors.New("bildirim gösterilemedi veya oturum değişti")
	}
	return exit.ExitCode(), nil
}
func requestRestart(ctx context.Context, force bool) error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	args := []string{"/r", "/t", "0"}
	if force {
		args = append(args, "/f")
	}
	return exec.CommandContext(ctx, filepath.Join(dir, "shutdown.exe"), args...).Run()
}
