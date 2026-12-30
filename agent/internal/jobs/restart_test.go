package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Yeniden başlatma iptal edilirse bekleme süresi olmadan yinelenir ve başarı bildirilmez.
func TestAbortedRestartIsRetriedAndFails(t *testing.T) {
	var delays []int
	err := restartAndWait(context.Background(), func(_ context.Context, delay int) error {
		delays = append(delays, delay)
		return nil
	}, time.Millisecond)
	if err == nil || len(delays) != 2 || delays[0] != 60 || delays[1] != 0 {
		t.Fatalf("err=%v gecikmeler=%v", err, delays)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = restartAndWait(ctx, func(context.Context, int) error { return nil }, time.Hour)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("kapanışta hata: %v", err)
	}
}
