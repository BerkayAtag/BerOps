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
	return mandatory && code != 10 && (code != 11 || p.Deferrals < 1)
}

// restartAndWait başarıyla dönmez: makine kapanınca ctx iptal olur. Hâlâ çalışıyorsa komut
// iptal edilmiştir (shutdown /a); aynı uyarıyla yinelenir, o da sonuç vermezse hata döner.
func restartAndWait(ctx context.Context, request func(context.Context, int) error, grace time.Duration) error {
	busy := false
	for i, delay := range []int{60, 60} {
		// İkinci istek "kapanış sürüyor" diye reddedilebilir; yine de beklenir.
		if err := request(ctx, delay); err != nil {
			if i == 0 {
				return err
			}
			busy = shutdownBusy(err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(grace):
		}
	}
	if busy {
		return errRestartPending
	}
	return errors.New("yeniden başlatma gerçekleşmedi")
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
		code, err := r.show(ctx, p)
		if err != nil {
			// Erteleyip oturumu kapatmak zorunlu işlemi düşürmez.
			if p.Deferrals == job.Prompt.Deferrals || !dismissedMandatory(p, 0) {
				return err
			}
			code = 0
		}
		if acceptChoice(p, code, time.Since(start)) {
			return check()
		}
		// Yardımcı kullanıcıya aittir ve sonlandırılabilir; son uyarıyı Windows da gösterir.
		if dismissedMandatory(p, code) {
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
