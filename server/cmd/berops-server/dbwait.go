package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/store"
)

// dbRetry, açılışta veritabanını bekleme sınırlarıdır.
type dbRetry struct {
	first, max, total time.Duration
}

// Bilgisayar açılırken PostgreSQL servisi BerOps'tan geç hazır olabilir.
var defaultDBRetry = dbRetry{first: time.Second, max: 30 * time.Second, total: 15 * time.Minute}

// waitForStore, open geçici bir hata verdikçe artan aralıklarla yeniden dener. Kalıcı hatada
// (yanlış parola, eksik veritabanı, bozuk migration) hemen, toplam süre dolunca son hatayla
// döner. Bağlam iptal edilirse beklemeden ctx.Err() döner; servis durdurma isteği bekletilmez.
func waitForStore(ctx context.Context, log *slog.Logger, r dbRetry, open func(context.Context) (*store.Store, error)) (*store.Store, error) {
	start := time.Now()
	delay := r.first
	for attempt := 1; ; attempt++ {
		st, err := open(ctx)
		if err == nil {
			if attempt > 1 {
				log.Info("veritabanı hazır", "deneme", attempt, "bekleme", time.Since(start).Round(time.Millisecond).String())
			}
			return st, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !store.IsTransient(err) {
			return nil, err
		}
		if time.Since(start)+delay > r.total {
			return nil, fmt.Errorf("veritabanı %s içinde hazır olmadı (%d deneme): %w", r.total, attempt, err)
		}
		log.Warn("veritabanı hazır değil; yeniden denenecek", "deneme", attempt, "bekleme", delay.String(), "hata", err)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		delay = min(delay*2, r.max)
	}
}

// openAndMigrate, bağlanır ve bekleyen migration'ları uygular. Her migration ayrı transaction
// içinde olduğundan yarıda kesilen deneme güvenle yinelenir.
func openAndMigrate(url string, log *slog.Logger) func(context.Context) (*store.Store, error) {
	return func(ctx context.Context) (*store.Store, error) {
		st, err := store.Open(ctx, url)
		if err != nil {
			return nil, err
		}
		applied, err := st.Migrate(ctx)
		for _, m := range applied {
			log.Info("migration uygulandı", "migration", m)
		}
		if err != nil {
			st.Close()
			return nil, err
		}
		return st, nil
	}
}
