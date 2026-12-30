package assistant

import (
	"strings"
	"testing"
)

func TestLocalDraft(t *testing.T) {
	for _, tc := range []struct{ q, shell, code string }{
		{"Makine adını göster", "cmd", "hostname"}, {"IP ayarlarını listele", "powershell", "Get-NetIPConfiguration"}, {"Süreçleri göster ve kapat", "cmd", ""}, {"IP ayarlarını değiştir", "powershell", ""}, {"Makine adını göster; exit", "cmd", ""},
	} {
		r, ok := localDraft(Request{Mode: "draft", Message: tc.q, Shell: tc.shell})
		if ok != (tc.code != "") || ok && (r.Draft.Shell != tc.shell || r.Draft.Code != tc.code) {
			t.Errorf("%s: %+v", tc.q, r)
		}
	}
}

func TestGuide(t *testing.T) {
	for q, want := range map[string]string{"İyileştirme ekranı": "Düzelt", "MSI kodu 3010": "yeniden başlat", "baseline tekrar gönder": "Yeniden gönder", "toplu paket sınırı": "20"} {
		if !strings.Contains(guide(q), want) {
			t.Errorf("%s: %s", q, guide(q))
		}
	}
}
