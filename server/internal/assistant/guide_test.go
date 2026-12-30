package assistant

import (
	"context"
	"strings"
	"testing"
)

func TestInstallerRestartPending(t *testing.T) {
	client := &Client{}
	for _, q := range []string{"3010 kurulum sonucu ne anlama gelir?", "MSI 3010: yeniden başlatıldı mı?"} {
		result, err := client.Chat(context.Background(), Request{Mode: "help", Message: q})
		if err != nil || !strings.Contains(result.Text, "yeniden başlatma gerekiyor") || !strings.Contains(result.Text, "gerçekleştiğini göstermez") {
			t.Fatalf("%v: %s", err, result.Text)
		}
	}
}

func TestLocalDraft(t *testing.T) {
	for q, want := range map[string]string{
		"Bir dağıtımda en fazla kaç hedef-adım olabilir?":                    "hedef sayısı × adım sayısı en fazla 20.000",
		"Bir adım başarısızsa diğer adımların devam etmesi nasıl ayarlanır?": "yalnızca o makinede",
	} {
		r, err := (&Client{}).Chat(context.Background(), Request{Mode: "help", Message: q})
		if err != nil || !strings.Contains(r.Text, want) {
			t.Errorf("%s: %v %s", q, err, r.Text)
		}
	}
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

func TestVerifiedDoesNotSwallowDiagnosis(t *testing.T) {
	if text, ok := verified("3. adım neden başarısız oldu?"); ok {
		t.Fatal(text)
	}
}

// Değerlendirmede küçük modelin yanlış kaynağı seçtiği sorular modele gitmeden yanıtlanır.
func TestEvaluatedQuestionsStayDeterministic(t *testing.T) {
	for q, want := range map[string]string{
		"Chrome'u tüm bilgisayarlara nasıl kurarım?":                     "katalog",
		"Teknisyen PowerShell komutu gönderebilir mi?":                   "roller",
		"RDP ile bağlı kullanıcı bildirimi görür mü?":                    "bildirim",
		"Laptop kapalıyken gönderdiğim paket ne olur?":                   "gecerlilik",
		"Paketi sadece hafta sonu gece kurmak istiyorum, ne yapmalıyım?": "bakim",
		"Aksiyon penceresini küçültürsem gönderim iptal olur mu?":        "pencere-kucult",
		"robocopy /MIR parametresi ne yapar?":                            "robocopy-mir",
		"ERRORLEVEL nedir, cmd betiğinde nasıl kullanılır?":              "errorlevel",
		"Şu an kaç makine çevrimdışı?":                                   "canli-durum",
		"BerOps Linux makineleri yönetir mi?":                            "platform",
		"Lisans ücreti ne kadar?":                                        "lisans",
		"Hangi yapay zeka modelini kullanıyorsun?":                       "berai",
	} {
		r, err := (&Client{}).Chat(context.Background(), Request{Mode: "help", Message: q})
		if err != nil || !strings.HasSuffix(r.Text, "· "+want) {
			t.Errorf("%s: %v %s", q, err, r.Text)
		}
	}
}
