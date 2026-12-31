package jobs

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// deferState, ertelenebilir kurulum bildiriminin günlükte tutulan durumudur. Kurulum başlamadığı
// için ajan yeniden başlasa da iş sürdürülebilir; kalan hak da yenilenmez.
type deferState struct {
	Left  int       `json:"left"`
	Until time.Time `json:"until"`
	// Reopen, sunucuya "çalışıyor" bildirilmiş olabileceğini ama kurulumun başlamadığını belirtir.
	// Sunucu çalışan işi yeniden vermediğinden önce durum "indiriliyor"a çevrilir.
	Reopen bool `json:"reopen,omitempty"`
}

// errDeferred, işin sonuçlanmadığını ve daha sonra sürdürüleceğini bildirir.
var errDeferred = errors.New("kurulum ertelendi")

// confirmRetry, sunucuya ulaşılamadığında iptal denetiminin yinelenme aralığıdır.
const confirmRetry = 15 * time.Second

func deferrable(job *protocol.Job) bool {
	return job.Kind == protocol.JobInteractive && job.Prompt.Operation == protocol.JobDeployPackage && job.Prompt.Deferrals > 0
}

func (r *Runner) deferred(job *protocol.Job) *deferState {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.journal[journalKey(job)]; e != nil {
		return e.Defer
	}
	return nil
}

func (r *Runner) setDeferred(job *protocol.Job, d deferState) {
	r.mu.Lock()
	r.journal[journalKey(job)] = &journalEntry{JobID: job.ID, Status: protocol.TargetDownloading, Defer: &d, At: r.now()}
	r.mu.Unlock()
	r.save()
}

// wakeAt, erteleme bitince kuyruğu yeniden işletir.
func (r *Runner) wakeAt(t time.Time) {
	time.AfterFunc(max(t.Sub(r.now()), 0), func() { r.Notify(1) })
}

// reportRetry, bildirilemeyen durumların yeniden gönderilme aralığıdır.
const reportRetry = time.Minute

// retrySoon, bildirilemeyen durum için kuyruğu bir kez daha uyandırır. Sunucu "çalışıyor" görünen
// iş için ajanı uyandırmadığından yineleme ajanda başlatılır.
func (r *Runner) retrySoon() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.retrying {
		return
	}
	r.retrying = true
	time.AfterFunc(reportRetry, func() {
		r.mu.Lock()
		r.retrying = false
		r.mu.Unlock()
		r.Notify(1)
	})
}

// reopenDeferred, kurulum başlamadan duran ajanın işini sunucuda yeniden teslim edilebilir yapar.
func (r *Runner) reopenDeferred(ctx context.Context) {
	r.mu.Lock()
	open := map[string]string{}
	for key, e := range r.journal {
		if e.Defer != nil && e.Defer.Reopen && !protocol.FinalTargetStatus(e.Status) {
			open[key] = e.JobID
		}
	}
	r.mu.Unlock()
	for key, id := range open {
		if r.report(ctx, id, protocol.JobStatusRequest{Status: protocol.TargetDownloading}) != nil {
			r.retrySoon()
			continue
		}
		r.mu.Lock()
		r.journal[key].Defer.Reopen = false
		r.mu.Unlock()
		r.save()
	}
}

// confirm, durumu sunucuya bildirir ve işin iptal edilmediğini doğrular. Geçici bağlantı hatası
// kurulumu düşürmez; geçerlilik süresi içinde yeniden denenir.
func (r *Runner) confirm(ctx context.Context, job *protocol.Job, status string) error {
	for {
		if ctx.Err() != nil || !r.now().Before(job.ExpiresAt) {
			return errors.New("bildirimin süresi doldu")
		}
		err := r.Client.JobStatus(ctx, job.ID, protocol.JobStatusRequest{Status: status})
		if err == nil {
			return nil
		}
		var answer interface{ StatusCode() int }
		if errors.As(err, &answer) {
			if code := answer.StatusCode(); code >= 400 && code < 500 && code != http.StatusTooManyRequests {
				return err
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(confirmRetry):
		}
	}
}

// promptInstall, ertelenebilir kurulum bildirimini gösterir; nil dönerse kurulum başlar. Erteleme
// sırasında kuyruk bloklanmaz: durum günlüğe yazılıp errDeferred döner. Sunucuda hedef bu sürede
// "indiriliyor" kalır; böylece iş, süre dolunca veya ajan yeniden açılınca tekrar teslim edilir.
func (r *Runner) promptInstall(parent context.Context, job *protocol.Job) error {
	ctx, cancel := context.WithDeadline(parent, job.ExpiresAt)
	defer cancel()
	p := *job.Prompt
	saved := r.deferred(job)
	if saved != nil {
		p.Deferrals = max(min(saved.Left, p.Deferrals), 0)
	}
	// Haklar kalan geçerlilik süresine sığdırılır; süre daraldıysa kurulum yerine hak düşer.
	for p.Deferrals > 0 && !r.now().Add(p.Window()).Before(job.ExpiresAt) {
		p.Deferrals--
	}
	if p.Deferrals == 0 {
		p.DeferMinutes = 0
	}
	if !r.now().Add(p.Window()).Before(job.ExpiresAt) {
		return errors.New("bildirim için kalan süre yetersiz")
	}
	err := r.confirm(ctx, job, protocol.TargetDownloading)
	if err == nil {
		// Geri sayım sırasında bilgisayar kapanırsa iş açılışta aynı haklarla sürer.
		r.setDeferred(job, deferState{Left: p.Deferrals})
		err = r.askInstall(ctx, job, p, saved != nil)
	}
	if parent.Err() != nil {
		// Ajan duruyor ve kurulum başlamadı; iş açılışta sürdürülür.
		if r.deferred(job) == nil {
			r.setDeferred(job, deferState{Left: p.Deferrals, Reopen: true})
		}
		return errDeferred
	}
	return err
}

func (r *Runner) askInstall(ctx context.Context, job *protocol.Job, p protocol.Prompt, resumed bool) error {
	start := time.Now()
	code, err := r.show(ctx, p)
	if err != nil {
		// İlk bildirim gösterilemediyse kullanıcı haberdar değildir. Sonrasında oturumu kapatmak
		// kurulumu düşürmez.
		if !resumed {
			return err
		}
		code = 0
	}
	elapsed := time.Since(start)
	if code == 11 && p.Deferrals > 0 {
		until := r.now().Add(time.Duration(p.DeferMinutes) * time.Minute)
		r.setDeferred(job, deferState{Left: p.Deferrals - 1, Until: until})
		r.wakeAt(until)
		return errDeferred
	}
	if !acceptChoice(p, code, elapsed) {
		// Pencere kapatıldı veya sonlandırıldı: geri sayımın kalanı beklenir.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(p.Seconds)*time.Second - elapsed):
		}
	}
	// Günlük bildirimden önce yazılır: ajan bu noktadan sonra aniden kapanırsa kurulumun başlayıp
	// başlamadığı bilinemez; iş açılışta başarısız bildirilir ve yeniden kurulmaz.
	r.setJournal(job, protocol.TargetRunning, nil, false)
	return r.confirm(ctx, job, protocol.TargetRunning)
}
