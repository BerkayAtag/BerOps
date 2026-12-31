package jobs

import (
	"errors"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// restartLimit, süren bir kapanışın başarısız sayılmadan önce beklendiği süredir.
const restartLimit = 30 * time.Minute

// errRestartPending, Windows'un kapanışı sürdürdüğünü ve sonucun henüz bilinmediğini bildirir.
var errRestartPending = errors.New("yeniden başlatma sürüyor")

// shutdownBusy: ERROR_SHUTDOWN_IN_PROGRESS (1115) veya ERROR_SHUTDOWN_IS_SCHEDULED (1190).
func shutdownBusy(err error) bool {
	var exit interface{ ExitCode() int }
	return errors.As(err, &exit) && (exit.ExitCode() == 1115 || exit.ExitCode() == 1190)
}

func (r *Runner) setRestarting(job *protocol.Job) time.Time {
	at := r.now()
	r.mu.Lock()
	r.journal[journalKey(job)] = &journalEntry{JobID: job.ID, Status: protocol.TargetRunning, RestartAt: &at, At: at}
	r.mu.Unlock()
	r.save()
	return at
}

// resolveRestart, bilgisayar istekten sonra açıldıysa başarı, süre dolduysa başarısızlık yazar.
// Sonuç henüz bilinmiyorsa false döner. Çağıran r.mu kilidini tutar.
func (r *Runner) resolveRestart(e *journalEntry) bool {
	rep := protocol.JobStatusRequest{Status: protocol.TargetSucceeded}
	switch {
	case r.boot().After(*e.RestartAt):
	case r.now().Sub(*e.RestartAt) < restartLimit:
		return false
	default:
		rep = protocol.JobStatusRequest{Status: protocol.TargetFailed, Error: "yeniden başlatma gerçekleşmedi"}
	}
	e.Status, e.Report, e.Reported, e.RestartAt = rep.Status, &rep, false, nil
	return true
}

func (r *Runner) resolveRestarts() {
	r.mu.Lock()
	changed := false
	for _, e := range r.journal {
		if e.RestartAt != nil && r.resolveRestart(e) {
			changed = true
		}
	}
	r.mu.Unlock()
	if changed {
		r.save()
	}
}
