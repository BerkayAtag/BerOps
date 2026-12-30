package assistant

import "strings"

// Kabuğu istemden tahmin ettirmek yerine çıktı şemasında sabitle.
func replyFormat(r Request) map[string]any {
	text := map[string]any{"type": "string", "minLength": 1}
	fields := map[string]any{"text": text}
	required := []string{"text"}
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
		{"paket|adım|hedef|bundle|baseline", "Aksiyonlar > Yeni aksiyon > Toplu paket: uygulama, yama ve CMD/PowerShell adımlarını birleştir. En fazla 20 adım ve 20000 hedef × adım. Yukarı/aşağı düğmeleri sırayı değiştirir. Hata durumunda devam seçeneğini ilgili adımda işaretle; aksi halde o makinede sıra durur."},
		{"şablon|aktar|paket|template", "Toplu paket düzenleyicisinde adı ve adımları JSON olarak dışa aktar, yeniden kullanmak için içe aktar. Tek komutu tek adımlı toplu paket yap. Hedefler kaydedilmez. Komut metni dosyaya girer, sır ekleme."},
		{"tekrar|baseline|yeniden gönder|resubmit", "Aksiyonlar > iş ayrıntısı > Yeniden gönder: tekil iş veya tüm paket adımları kopyalanır. Hedefler, takvim ve onay taşınmaz. Hedef seç, içeriği denetle ve yeni gönderimi onayla."},
		{"iyileştir|güvenlik|düzelt|yama|patch", "Güvenlik > İyileştirme > Düzelt gönderim formunu açar. Tüm makineler yerine tek makine seç, hedef listesini, bakım penceresini ve kademeleri denetle, sonra gönder."},
		{"3010|kurulum|indir|yükle|reboot", "Windows Installer 3010 başarılı kurulum ve yeniden başlatma gereksinimidir. Otomatik yeniden başlatma varsayma. Aksiyon ayrıntısında makine durumunu, çıkış kodunu ve yeniden başlatma işaretini kontrol et. İndirme ile kurulumu ayır; devam eden işi tekrar gönderme."},
		{"komut|berai|taslak|shell|cmd", "Aksiyonlar > Yeni aksiyon > Komut çalıştır: kabuğu seç. BerAI taslak üretir, otomatik çalıştırmaz. İnsan incelemesi, hedef seçimi ve gönderim gerekir; ayrıca onay gerekebilir."},
	} {
		for _, key := range strings.Split(entry.keys, "|") {
			if strings.Contains(q, key) {
				facts = append(facts, entry.text)
				break
			}
		}
	}
	return strings.Join(facts, "\n")
}

const shellGuide = `Windows 11 ve Server için kısa ve uyumlu bir taslak ver. Salt okunur soruda değişiklik yapma. Açıklama text alanında, yalnız komut code alanında olsun. Uydurma parametre, parola, yetki yükseltme veya politika devre dışı bırakma önerme. CMD örnekleri: hostname, date /t & time /t, tasklist, sc.exe query Spooler, dir C:\, ver, ipconfig /all, dir, systeminfo (son açılış zamanı); WMIC kurulu varsayma. PowerShell 5.1 örnekleri: $env:COMPUTERNAME, Get-Date, Get-Process, Get-Service -Name Spooler, Get-PSDrive C, Get-CimInstance Win32_OperatingSystem, Get-NetIPConfiguration, Get-HotFix, Get-ChildItem, (Get-Date) - (Get-CimInstance Win32_OperatingSystem).LastBootUpTime. Kabukları karıştırma. Türkçe sorulara doğal Türkçe yanıt ver. `
