package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Yalnızca açık seçim veya izinli, tam süreli geri sayım kabul edilir.
func acceptChoice(p protocol.Prompt, code int, elapsed time.Duration) bool {
	return p.Valid() && (code == 10 || (code == 12 && (p.Operation == protocol.JobDeployPackage || p.Force) && elapsed >= time.Duration(p.Seconds)*time.Second))
}

// Kurulum ve zorunlu yeniden başlatma, pencere kapatılarak iptal edilemez.
func dismissedMandatory(p protocol.Prompt, code int) bool {
	mandatory := p.Operation == protocol.JobDeployPackage || (p.Operation == protocol.JobRestart && p.Force)
	return mandatory && code != 10 && code != 11 && code != 12
}

func (r *Runner) prompt(ctx context.Context, job *protocol.Job) error {
	ctx, cancel := context.WithDeadline(ctx, job.ExpiresAt)
	defer cancel()
	p := *job.Prompt
	check := func() error {
		if ctx.Err() != nil || !r.now().Before(job.ExpiresAt) {
			return errors.New("bildirimin süresi doldu")
		}
		// report çatışmayı yutar; işlemden önce sunucunun açık yanıtını iste.
		return r.Client.JobStatus(ctx, job.ID, protocol.JobStatusRequest{Status: protocol.TargetRunning})
	}
	for {
		if err := check(); err != nil {
			return err
		}
		// Geç teslimde kullanıcıya tamamlanamayacak bir erteleme sunma.
		if !r.now().Add(p.Window()).Before(job.ExpiresAt) {
			return errors.New("bildirim ve ertelemeler için kalan süre yetersiz")
		}
		start := time.Now()
		code, err := showPrompt(ctx, p)
		if err != nil {
			return err
		}
		if acceptChoice(p, code, time.Since(start)) {
			return check()
		}
		// Hemen çöken yardımcı kullanıcıyı uyarmamıştır; yalnız görünmüş pencere sayılır.
		if dismissedMandatory(p, code) && time.Since(start) >= 2*time.Second {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(p.Seconds)*time.Second - time.Since(start)):
			}
			return check()
		}
		if code != 11 || p.Deferrals < 1 {
			return errors.New("kullanıcı onayı alınamadı")
		}
		p.Deferrals--
		wait := time.Duration(p.DeferMinutes) * time.Minute
		if p.Deferrals == 0 {
			p.DeferMinutes = 0
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}
