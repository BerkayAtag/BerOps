package api

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// cleanHost, ajanın bildirdiği kullanıcı ve donanım alanlarını temizler. Geçersiz değer
// heartbeat'i reddettirmez; karakterler atılır, uzun metin kesilir.
func cleanHost(h *protocol.HostInfo, now time.Time) {
	if h.LoggedInUser != nil {
		u := cleanText(*h.LoggedInUser, 256)
		// Yalnızca atılan karakterlerden oluşan ad "kimse yok" sayılmaz, bilinmiyor olur.
		if u == "" && *h.LoggedInUser != "" {
			h.LoggedInUser = nil
		} else {
			h.LoggedInUser = &u
		}
	}
	h.Manufacturer = cleanText(h.Manufacturer, 128)
	h.Model = cleanText(h.Model, 128)
	h.SerialNumber = cleanText(h.SerialNumber, 64)
	if t := h.LastBootAt; t != nil && (t.Year() < 2000 || t.After(now.Add(24*time.Hour))) {
		h.LastBootAt = nil
	}
}

// cleanText, denetim ve biçim karakterlerini (NUL, satır sonu, yön değiştirme) atar ve
// metni en fazla n karaktere indirir.
func cleanText(s string, n int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) && !unicode.Is(unicode.Zs, r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}
