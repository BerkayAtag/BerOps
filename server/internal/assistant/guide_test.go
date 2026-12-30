package assistant

import (
	"strings"
	"testing"
)

func TestGuide(t *testing.T) {
	for q, want := range map[string]string{"İyileştirme ekranı": "Düzelt", "MSI kodu 3010": "yeniden başlat", "baseline tekrar gönder": "Yeniden gönder", "toplu paket sınırı": "20"} {
		if !strings.Contains(guide(q), want) {
			t.Errorf("%s: %s", q, guide(q))
		}
	}
}
