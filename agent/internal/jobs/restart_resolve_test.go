package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

type exitCode int

func (e exitCode) Error() string { return "çıkış" }
func (e exitCode) ExitCode() int { return int(e) }

func TestSlowShutdownStaysPending(t *testing.T) {
	calls := 0
	err := restartAndWait(context.Background(), func(context.Context, int) error {
		if calls++; calls == 2 {
			return exitCode(1115)
		}
		return nil
	}, time.Millisecond)
	if !errors.Is(err, errRestartPending) {
		t.Fatalf("err=%v", err)
	}
}

// Yeniden başlama olmadan ajan yeniden açılırsa başarı yazılmaz.
func TestRestartResultNeedsReboot(t *testing.T) {
	at := time.Now()
	for _, c := range []struct {
		boot, now time.Duration
		want      string
	}{
		{-time.Hour, time.Minute, protocol.TargetRunning},
		{-time.Hour, restartLimit, protocol.TargetFailed},
		{2 * time.Minute, 3 * time.Minute, protocol.TargetSucceeded},
	} {
		r := &Runner{boot: func() time.Time { return at.Add(c.boot) }, now: func() time.Time { return at.Add(c.now) }}
		e := &journalEntry{Status: protocol.TargetRunning, RestartAt: &at}
		r.resolveRestart(e)
		if e.Status != c.want {
			t.Errorf("%+v: %s", c, e.Status)
		}
	}
}
