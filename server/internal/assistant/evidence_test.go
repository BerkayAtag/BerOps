package assistant

import (
	"context"
	"strings"
	"testing"
)

func TestEvidenceSelection(t *testing.T) {
	for _, tc := range []struct{ question, output, want string }{
		{"Yeniden gönder seçilince hedefler korunur mu?", `{"text":"Evet","source":"resubmit"}`, "onay taşınmaz"},
		{"Yeniden gönder seçilince hedefler korunur mu?", `{"text":"Evet","source":"patch"}`, "doğrulayamıyorum"},
		{"Yama dağıtımı aynı anda iki farklı cihazdan başlatılabilir mi?", `{"text":"Evet","source":"none"}`, "doğrulayamıyorum"},
		{"Lisans süresi dolmadan kaç gün önce bildirim gönderilir?", `{"text":"90 gün"}`, "doğrulayamıyorum"},
	} {
		r, err := fake(t, reply(tc.output)).Chat(context.Background(), Request{Mode: "help", Message: tc.question})
		if err != nil || !strings.Contains(r.Text, tc.want) || strings.Contains(r.Text, "Evet") {
			t.Errorf("%s: %q %v", tc.question, r.Text, err)
		}
	}
}
