package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/BerkayAtag/BerOps/server/internal/config"
	"github.com/BerkayAtag/BerOps/server/internal/store"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func pgErr(code string) error {
	return fmt.Errorf("veritabanına bağlanılamadı: %w", &pgconn.PgError{Code: code})
}

func TestWaitForStoreRetriesUntilReady(t *testing.T) {
	want := &store.Store{}
	calls := 0
	st, err := waitForStore(context.Background(), quiet, dbRetry{time.Millisecond, 4 * time.Millisecond, 5 * time.Second},
		func(context.Context) (*store.Store, error) {
			if calls++; calls < 5 {
				return nil, pgErr("57P03")
			}
			return want, nil
		})
	if err != nil || st != want || calls != 5 {
		t.Fatalf("%v %v deneme=%d", st, err, calls)
	}
}

func TestWaitForStorePermanentErrorFailsFast(t *testing.T) {
	for _, code := range []string{"28P01", "3D000", "42601"} {
		calls := 0
		_, err := waitForStore(context.Background(), quiet, defaultDBRetry, func(context.Context) (*store.Store, error) {
			calls++
			return nil, pgErr(code)
		})
		if err == nil || calls != 1 {
			t.Errorf("%s: %v deneme=%d", code, err, calls)
		}
	}
}

func TestWaitForStoreIsBounded(t *testing.T) {
	calls := 0
	start := time.Now()
	_, err := waitForStore(context.Background(), quiet, dbRetry{5 * time.Millisecond, 10 * time.Millisecond, 60 * time.Millisecond},
		func(context.Context) (*store.Store, error) {
			calls++
			return nil, pgErr("57P03")
		})
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || calls < 2 || time.Since(start) > 5*time.Second {
		t.Fatalf("%v deneme=%d süre=%s", err, calls, time.Since(start))
	}
}

func TestWaitForStoreCancelIsImmediate(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := waitForStore(ctx, quiet, dbRetry{time.Hour, time.Hour, 24 * time.Hour},
		func(context.Context) (*store.Store, error) { return nil, pgErr("57P03") })
	if !errors.Is(err, context.Canceled) || time.Since(start) > 5*time.Second {
		t.Fatalf("%v süre=%s", err, time.Since(start))
	}
}

// Kapalı porta karşı gerçek bağlantı denenir; iptal edilen serve hatasız ve hızlı biter.
func TestServeStopsWhileDatabaseIsDown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	dsn := "postgres://ber@" + addr + "/ber?sslmode=disable"
	if _, err := store.Open(context.Background(), dsn); !store.IsTransient(err) {
		t.Fatalf("reddedilen bağlantı geçici sayılmadı: %v", err)
	}
	if _, err := store.Open(context.Background(), "postgres://%zz"); err == nil || store.IsTransient(err) {
		t.Fatalf("bozuk adres geçici sayıldı: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, config.Config{DatabaseURL: dsn, DataDir: t.TempDir()}, quiet) }()
	select {
	case err := <-done:
		t.Fatalf("serve veritabanını beklemedi: %v", err)
	case <-time.After(1500 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("durdurma isteği beklemeyi kesmedi")
	}
}

// Veritabanı portu sonradan açılır: bilgisayar açılışındaki sıra gerçek PostgreSQL ile denenir.
func TestWaitForStoreLatePostgres(t *testing.T) {
	base := os.Getenv("BER_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("BER_TEST_DATABASE_URL tanımlı değil")
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	upstream := u.Host
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	u.Host = l.Addr().String()
	l.Close()

	ready := make(chan net.Listener, 1)
	time.AfterFunc(400*time.Millisecond, func() {
		l, err := net.Listen("tcp", u.Host)
		ready <- l
		if err != nil {
			return
		}
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				p, err := net.Dial("tcp", upstream)
				if err != nil {
					return
				}
				defer p.Close()
				go func() { _, _ = io.Copy(p, c) }()
				_, _ = io.Copy(c, p)
			}()
		}
	})
	var logs strings.Builder
	st, err := waitForStore(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), dbRetry{50 * time.Millisecond, 200 * time.Millisecond, 20 * time.Second},
		func(ctx context.Context) (*store.Store, error) { return store.Open(ctx, u.String()) })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if l := <-ready; l != nil {
		defer l.Close()
	}
	if err := st.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "yeniden denenecek") || !strings.Contains(logs.String(), "veritabanı hazır") {
		t.Fatal(logs.String())
	}
}
