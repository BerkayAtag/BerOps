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
		limit = protocol.NoticeLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(path), "BerOps-Prompt.exe"), p.Operation, strconv.Itoa(p.Seconds), strconv.Itoa(p.Deferrals), strconv.Itoa(p.DeferMinutes), strconv.FormatBool(p.Force), p.Message)
	cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(token)}
	cmd.Dir = filepath.Dir(path)
	if err = cmd.Start(); err != nil {
		return 0, errors.New("bildirim gösterilemedi")
	}
	// Pencere açıldıktan sonra sonlandırılması, askıya alınması veya oturum değişmesi onay sayılmaz;
	// zorunlu işlem yine sürer (bkz. dismissedMandatory).
	err = cmd.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || ctx.Err() != nil || windows.WTSGetActiveConsoleSessionId() != session {
		return 0, nil
	}
	return exit.ExitCode(), nil
}

// bootTime, bilgisayarın son açılış zamanıdır.
func bootTime() time.Time { return time.Now().Add(-windows.DurationSinceBoot()) }

// Kullanıcı onaylamış veya yönetici zorlamıştır. /f olmadan oturum açık kullanıcı varken komut
// reddedilebilir; ilk istekteki 60 saniyelik Windows uyarısı çalışmayı kaydetmek için son süredir.
func requestRestart(ctx context.Context, delay int) error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	return exec.CommandContext(ctx, filepath.Join(dir, "shutdown.exe"), "/r", "/f", "/t", strconv.Itoa(delay), "/c", "BerOps: çalışmanızı kaydedin. / Save your work.").Run()
}
