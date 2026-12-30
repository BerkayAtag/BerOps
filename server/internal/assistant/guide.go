package assistant

import (
	"regexp"
	"strings"
)

var installerRestart = regexp.MustCompile(`\b3010\b`)

// verified, küçük modelin yanlış aktardığı ürün sınırlarını sabit metinle yanıtlar.
func verified(question string) (string, bool) {
	q := strings.ToLower(question)
	switch {
	case strings.Contains(q, "hedef-adım") || strings.Contains(q, "en fazla kaç adım") || strings.Contains(q, "adım sınırı"):
		return "Bir toplu pakette en fazla 20 adım olabilir. Tek gönderimde hedef sayısı × adım sayısı en fazla 20.000 olabilir; örneğin 10 adımlı paket en çok 2.000 makineye gönderilir.", true
	case strings.Contains(q, "adım") && strings.Contains(q, "başarısız") && strings.Contains(q, "devam"):
		return "Toplu pakette ilgili adımın \"Bu adım başarısız olsa da devam et\" kutusunu işaretleyin. İşaretlenmezse sonraki adımlar yalnızca o makinede çalışmaz; diğer makineler etkilenmez.", true
	}
	return "", false
}

const restartNote = "Windows Installer 3010: Kurulum başarılı, yeniden başlatma gerekiyor. Bu kod yeniden başlatmanın gerçekleştiğini göstermez. Aksiyon ayrıntısından hedefi kontrol edin; aynı paketi yeniden göndermek yerine uygun bakım penceresinde yeniden başlatmayı planlayın."

// Kabuğu istemden tahmin ettirmek yerine çıktı şemasında sabitle.
func replyFormat(r Request) map[string]any {
	text := map[string]any{"type": "string", "minLength": 1}
	fields := map[string]any{"text": text}
	required := []string{"text"}
	if r.Mode == "help" && guide(r.Message) != "" {
		ids := []string{"none"}
		for _, line := range strings.Split(guide(r.Message), "\n") {
			id, _, _ := strings.Cut(line, ": ")
			ids = append(ids, id)
		}
		fields["source"] = map[string]any{"type": "string", "enum": ids}
		required = append(required, "source")
	}
	if r.Mode == "draft" {
		required = append(required, "draft")
		fields["draft"] = map[string]any{"type": "object", "additionalProperties": false, "required": []string{"shell", "code"}, "properties": map[string]any{"shell": map[string]any{"type": "string", "enum": []string{r.Shell}}, "code": text}}
	}
	return map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": fields}
}

// Yalnızca yerleşik, sürümle birlikte gözden geçirilen bilgiler modele eklenir.
func guide(question string) string {
	q := strings.ToLower(question)
	var facts []string
	for _, entry := range []struct{ keys, text string }{
		{"bildirim|pop-up|geri sayım|ertele|restart|yeniden başlat", "Aksiyonlar > Yeni aksiyon > Toplu paket: tek Bilgilendirme notu adımıyla işlem yapmadan mesaj gönder. Yeniden başlatma adımında 60–3600 saniye, 0–5 erteleme ve zorlama seçilebilir. Zorlama veri kaybına yol açabilir. Paket kurulumunda 10–3600 saniye ve Şimdi başlat seçeneği var. Etkin Windows konsol oturumu ve bildirim destekli ajan gerekir."},
		{"paket|adım|hedef|bundle|baseline", "Aksiyonlar > Yeni aksiyon > Toplu paket: uygulama, yama ve CMD/PowerShell adımlarını birleştir. En fazla 20 adım ve 20000 hedef × adım. Yukarı/aşağı düğmeleri sırayı değiştirir. Hata durumunda devam seçeneğini ilgili adımda işaretle; aksi halde o makinede sıra durur."},
		{"şablon|aktar|paket|template", "Toplu paket düzenleyicisinde adı ve adımları JSON olarak dışa aktar, yeniden kullanmak için içe aktar. Tek komutu tek adımlı toplu paket yap. Hedefler kaydedilmez. Komut metni dosyaya girer, sır ekleme."},
		{"tekrar|baseline|yeniden gönder|resubmit", "Aksiyonlar > iş ayrıntısı > Yeniden gönder: tekil iş veya tüm paket adımları kopyalanır. Hedefler, takvim ve onay taşınmaz. Hedef seç, içeriği denetle ve yeni gönderimi onayla."},
		{"iyileştir|güvenlik|düzelt|yama|patch", "Güvenlik > İyileştirme > Düzelt gönderim formunu açar. Tüm makineler yerine tek makine seç, hedef listesini, bakım penceresini ve kademeleri denetle, sonra gönder."},
		{"3010|kurulum|indir|yükle|reboot", "Windows Installer 3010 başarılı kurulum ve yeniden başlatma gereksinimidir. Otomatik yeniden başlatma varsayma. Aksiyon ayrıntısında makine durumunu, çıkış kodunu ve yeniden başlatma işaretini kontrol et. İndirme ile kurulumu ayır; devam eden işi tekrar gönderme."},
		{"komut|berai|taslak|shell|cmd", "Aksiyonlar > Yeni aksiyon > Komut çalıştır: kabuğu seç. BerAI taslak üretir, otomatik çalıştırmaz. İnsan incelemesi, hedef seçimi ve gönderim gerekir; ayrıca onay gerekebilir."},
	} {
		for _, key := range strings.Split(entry.keys, "|") {
			if strings.Contains(q, key) {
				id := strings.Split(entry.keys, "|")[0]
				if id == "tekrar" {
					id = "resubmit"
				}
				facts = append(facts, id+": "+entry.text)
				break
			}
		}
	}
	return strings.Join(facts, "\n")
}

const shellGuide = `Windows 11 ve Server için kısa ve uyumlu bir taslak ver. Salt okunur soruda değişiklik yapma. Açıklama text alanında, yalnız komut code alanında olsun. Uydurma parametre, parola, yetki yükseltme veya politika devre dışı bırakma önerme. Türkçe sorulara doğal Türkçe yanıt ver. Örnekler: `
