package store

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgconn"
)

// IsTransient, hatanın veritabanı sunucusu hazır olunca kendiliğinden geçip geçmeyeceğini
// bildirir. Yanlış parola, eksik veritabanı, bozuk adres ve SQL hataları kalıcıdır.
func IsTransient(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "57P01", pgErr.Code == "57P02", pgErr.Code == "57P03": // kapanıyor, çöktü, henüz açılıyor
			return true
		case strings.HasPrefix(pgErr.Code, "08"), pgErr.Code == "53300": // bağlantı hatası, bağlantı sınırı dolu
			return true
		}
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	// Ağ veya DNS, bilgisayar açılırken PostgreSQL'den sonra hazır olabilir.
	var netErr net.Error
	return errors.As(err, &netErr)
}
