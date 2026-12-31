package assistant

import (
	"embed"
	"regexp"
	"strconv"
	"strings"
)

//go:embed scripts
var scriptFiles embed.FS

// script gözden geçirilmiş çok satırlı bir betik şablonudur. Dosyalar scripts klasöründedir;
// kabuğun dosyası yoksa o kabuk için şablon yoktur.
type script struct {
	id, tr, en string
	ps, cmd    string // gömülü dosya adları
	readOnly   bool
	minutes    int // beklenen en uzun süre
	params     map[string]string
	note       string
	noteEN     string
}

var scriptEntries = []script{
	{id: "betik-msi-kur", ps: "msi-kur.ps1", cmd: "msi-kur.cmd", minutes: 30, params: map[string]string{"path": `C:\Temp\paket.msi`},
		tr:     "msi kur|msi sessiz kur|sessiz msi kurulumu|msi sessiz kur günlük tut|msi kurulumu çıkış kodu|msi sessiz kurulumu günlük ve çıkış kodu|msi kur hata yönetimi|msi dosyasını sessiz kur|msi dosyasını kur",
		en:     "install msi|silent msi install|install msi with logging and exit code",
		note:   "MSI paketini sessiz kurar, ayrıntılı günlük yazar, 1618 (başka kurulum sürüyor) kodunda yeniden dener ve çıkış kodunu yorumlar; 3010 kodunu günlüğe yazıp 0 döndürür. CMD sürümü yeniden denemez.",
		noteEN: "Installs an MSI silently with a verbose log, retries on 1618 and interprets the exit code; 3010 is logged and returned as 0. The CMD version does not retry."},
	{id: "betik-uygulama-kaldir", ps: "uygulama-kaldir.ps1", minutes: 30,
		tr:     "uygulama kaldır|msi kaldır|msi sessiz kaldır|programı sessiz kaldır|uygulamayı adına göre kaldır",
		en:     "uninstall application|silent uninstall|uninstall program by name",
		note:   "Adı birebir eşleşen MSI ürünlerini kayıt defterinden bulup sessiz kaldırır; kurulu değilse 0 ile çıkar. EXE ile kurulan programlar kapsam dışıdır.",
		noteEN: "Finds MSI products with that exact name in the registry and removes them silently; exits 0 if absent. EXE installers are not covered."},
	{id: "betik-exe-kur", ps: "exe-kur.ps1", minutes: 30, params: map[string]string{"path": `C:\Temp\kurulum.exe`},
		tr:     "exe kur|exe sessiz kur|exe dosyasını sessiz kur|exe dosyasını kur|program eskiyse güncelle|uygulama kurulu değilse kur|program kurulu değilse kur|uygulama sürümü eskiyse güncelle",
		en:     "install exe|silent exe install|install missing application|update outdated application",
		note:   "Kurulu sürümü denetler; eksik veya eskiyse imzası geçerli EXE dosyasını sessiz kurar ve sonucu doğrular. Sessiz parametre (/S) kurucuya göre değişir.",
		noteEN: "Checks the installed version, silently installs a validly signed EXE if missing or old, then verifies. The silent switch (/S) depends on the installer."},
	{id: "betik-hizmet-onar", ps: "hizmet-onar.ps1", cmd: "hizmet-onar.cmd", minutes: 2, params: map[string]string{"service": "Spooler"},
		tr:     "hizmet onar|hizmet durmuşsa başlat|hizmeti denetle durmuşsa başlat|hizmet çalışmıyorsa başlat|hizmet tespit düzeltme|durmuş hizmeti başlat|hizmeti denetle onar|hizmet takılırsa düzelt|print spooler takılırsa düzelt",
		en:     "repair service|start service if stopped|detect and fix stopped service",
		note:   "Hizmetin başlangıç türünü otomatik yapar, durmuşsa başlatır ve çalışır kaldığını doğrular.",
		noteEN: "Sets the service to automatic, starts it if stopped and verifies that it stays running."},
	{id: "betik-disk-uyari", ps: "disk-uyari.ps1", readOnly: true, minutes: 1,
		tr:     "disk uyarısı|disk doluluk uyarısı|disk doluluk denetimi|disk 90 üstü uyarı|disk yüzde 90 üstü uyarı|disk 90 üzerinde dolu uyarı|disk doluluk 90 üstü uyarı",
		en:     "disk usage warning|disk full alert|warn when disk is over 90 percent",
		note:   "Yerel disklerden biri yüzde 90'dan fazla doluysa uyarı yazar ve 1 ile çıkar; böylece hedef BerOps içinde başarısız görünür.",
		noteEN: "Warns and exits 1 if any local disk is more than 90 percent full, so the target shows as failed in BerOps."},
	{id: "betik-disk-temizle", ps: "disk-temizle.ps1", minutes: 15,
		tr:     "disk temizle|disk temizliği|geçici dosyaları temizle|geçici dosyaları sil|temp klasörünü temizle|disk alanı aç",
		en:     "clean disk|disk cleanup|clean temp files|delete temp files",
		note:   "Windows geçici klasöründeki 7 günden eski dosyaları hedefler. İlk çalıştırmada yalnız ölçer; silmek için $SadeceListele değerini $false yapın.",
		noteEN: "Targets files older than 7 days in the Windows temp folder. It only measures first; set $SadeceListele to $false to delete."},
	{id: "betik-profil-temizle", ps: "profil-temizle.ps1", minutes: 60,
		tr:     "profil temizle|eski profilleri sil|eski kullanıcı profillerini sil|eski kullanıcı profillerini temizle|kullanılmayan profilleri sil|kullanılmayan kullanıcı profillerini temizle|90 günden eski profilleri sil|90 gündür kullanılmayan profilleri sil",
		en:     "clean user profiles|delete old user profiles|remove unused profiles",
		note:   "90 gündür kullanılmayan ve açık olmayan profilleri bulur. İlk çalıştırmada yalnız listeler; silmek için $SadeceListele değerini $false yapın. Silinen profil geri gelmez.",
		noteEN: "Finds profiles unused for 90 days and not loaded. It only lists first; set $SadeceListele to $false to delete. Deleted profiles cannot be recovered."},
	{id: "betik-kayit-defteri", ps: "kayit-defteri-duzelt.ps1", minutes: 1,
		tr:     "kayıt defteri değerini denetle düzelt|kayıt defteri tespit düzeltme|kayıt defteri değeri yanlışsa düzelt|kayıt defteri değeri ayarla|kayıt defteri uyumluluk",
		en:     "registry detect and fix|check and set registry value|registry compliance",
		note:   "Kayıt defteri değerini denetler, yalnız farklıysa düzeltir ve yazılanı yeniden okuyup doğrular.",
		noteEN: "Checks a registry value, fixes it only if different and reads it back."},
	{id: "betik-windows-update", ps: "windows-update-onar.ps1", minutes: 30,
		tr:     "windows update onar|windows update sıfırla|windows update bileşenlerini sıfırla|güncelleme sorununu gider",
		en:     "repair windows update|reset windows update components",
		note:   "Güncelleme hizmetlerini durdurur, önbellek klasörlerini silmeden yeniden adlandırır, hizmetleri her durumda geri açar ve aramayı sınar.",
		noteEN: "Stops update services, renames cache folders without deleting them, always restarts the services and tests a search."},
	{id: "betik-sistem-onar", ps: "sistem-onar.ps1", minutes: 60,
		tr:     "sistem dosyalarını onar|dism sfc onar|dism sfc|bozuk sistem dosyalarını onar|windows görüntüsünü onar",
		en:     "repair system files|dism and sfc repair",
		note:   "Bileşen deposunu tarar, bozuksa DISM ile onarır, ardından SFC çalıştırır. Onarım için Windows Update veya kurulum kaynağı gerekir.",
		noteEN: "Scans the component store, repairs with DISM if needed, then runs SFC. Repair needs Windows Update or an installation source."},
	{id: "betik-gorev", ps: "zamanlanmis-gorev.ps1", minutes: 1, params: map[string]string{"task": "GunlukBakim"},
		tr:     "zamanlanmış görev|zamanlanmış görev ekle|günlük zamanlanmış görev|her gece çalışan görev|her gün çalışan zamanlanmış görev",
		en:     "scheduled task|daily scheduled task",
		note:   "SYSTEM hesabıyla her gün çalışan görevi oluşturur veya günceller; kaçırılan çalışma açılışta tamamlanır.",
		noteEN: "Creates or updates a daily SYSTEM task; a missed run starts when the machine is next available."},
	{id: "betik-yazici", ps: "yazici-kur.ps1", minutes: 5,
		tr:     "yazıcı kur|yazıcı ekle|ip yazıcı kur|ip yazıcı ekle|ağ yazıcısı kur|ağ yazıcısı ekle",
		en:     "install printer|add ip printer",
		note:   "TCP/IP portunu ve yazıcıyı ekler, varsa günceller. Yazıcı sürücüsü önceden kurulu olmalıdır.",
		noteEN: "Adds the TCP/IP port and printer or updates them. The driver must already be installed."},
	{id: "betik-yerel-yonetici", ps: "yerel-yonetici-denetle.ps1", minutes: 2,
		tr:     "yerel yöneticileri denetle|yerel yönetici denetimi|izinsiz yerel yöneticileri kaldır|izinsiz yerel yöneticileri bul|yetkisiz yerel yöneticileri kaldır|yerel yönetici uyumluluk",
		en:     "audit local administrators|remove unauthorized local administrators",
		note:   "İzin listesinde olmayan yerel yöneticileri bulur. İlk çalıştırmada yalnız listeler ve 1 ile çıkar; çıkarmak için listeyi doldurup $SadeceListele değerini $false yapın.",
		noteEN: "Finds local administrators not on the allow list. It only lists first and exits 1; fill the list and set $SadeceListele to $false to remove them."},
	{id: "betik-envanter", ps: "envanter-raporu.ps1", minutes: 2,
		tr:     "envanter raporu|donanım envanteri|donanım envanteri csv|envanter csv raporu|bilgisayar envanteri csv|envanter topla|donanım envanteri topla csv",
		en:     "inventory report|hardware inventory csv",
		note:   "Model, seri numarası, işletim sistemi, RAM ve boş alanı CSV dosyasına ve iş çıktısına yazar.",
		noteEN: "Writes model, serial, OS, RAM and free space to CSV and to the job output."},
	{id: "betik-olay-raporu", ps: "olay-raporu.ps1", minutes: 5,
		tr:     "olay günlüğü raporu|hata raporu|olay günlüğü hataları csv|olay günlüğü hatalarını raporla|olay günlüğü csv raporu|son 24 saatteki hataları raporla|son 24 saatteki hatalar csv raporu",
		en:     "event log report|error report csv",
		note:   "Son 1 günün kritik ve hata olaylarını CSV dosyasına yazar, en sık tekrarlananları iş çıktısında özetler.",
		noteEN: "Writes critical and error events of the last day to CSV and summarizes the most frequent ones."},
	{id: "betik-sertifika", ps: "sertifika-denetle.ps1", readOnly: true, minutes: 1,
		tr:     "sertifika süresini denetle|sertifika denetimi|süresi dolacak sertifikaları denetle|süresi dolacak sertifikalar|sertifika süresi uyarı",
		en:     "certificate expiry check|check expiring certificates",
		note:   "30 gün içinde süresi dolacak bilgisayar sertifikası varsa listeler ve 1 ile çıkar; böylece hedef BerOps içinde başarısız görünür.",
		noteEN: "Lists computer certificates expiring within 30 days and exits 1 so that the target shows as failed in BerOps."},
	{id: "betik-saglik", ps: "saglik-denetimi.ps1", readOnly: true, minutes: 2,
		tr:     "sağlık denetimi|bilgisayar sağlık denetimi|makine sağlığını denetle|sağlık raporu|uyumluluk denetimi",
		en:     "health check|computer health check|compliance check",
		note:   "Boş alan, açık kalma süresi, bekleyen yeniden başlatma, temel hizmetler ve Defender durumunu denetler; sorun varsa 1 ile çıkar.",
		noteEN: "Checks free space, uptime, pending restart, key services and Defender; exits 1 on any problem."},
	{id: "betik-klasor-kopyala", cmd: "klasor-kopyala.cmd", minutes: 60,
		tr:     "klasör kopyala|klasör yedekle|robocopy|robocopy kopyala|robocopy çıkış kodu",
		en:     "copy folder|robocopy|backup folder",
		note:   "Klasörü robocopy ile kopyalar ve 0–7 kodlarını başarıya çevirir; hedefteki dosyaları silmez.",
		noteEN: "Copies a folder with robocopy and maps codes 0–7 to success; deletes nothing in the target."},
	{id: "betik-log-temizle", cmd: "log-temizle.cmd", minutes: 15, params: map[string]string{"path": `C:\Loglar`},
		tr:     "log temizle|eski log dosyalarını sil|eski log dosyalarını temizle|30 günden eski log dosyalarını sil|log dosyalarını temizle",
		en:     "clean log files|delete old log files",
		note:   "30 günden eski .log dosyalarını bulur. İlk çalıştırmada yalnız listeler; silmek için SIL değerini 1 yapın.",
		noteEN: "Finds .log files older than 30 days. It only lists first; set SIL to 1 to delete."},
}

var scripts = func() *index {
	topics := make([]topic, 0, len(scriptEntries))
	for i := range scriptEntries {
		t := newTopic(scriptEntries[i].id, scriptEntries[i].tr, scriptEntries[i].en)
		t.script = &scriptEntries[i]
		topics = append(topics, t)
	}
	return newIndex(topics)
}()

var (
	scriptWord = regexp.MustCompile(`\b(betik\w*|betig\w*|script\w*|ps1|cmd dosyasi|bat dosyasi)\b`)
	// Betik isteğini anlatan ama konusunu belirtmeyen sözcükler eşleştirmeye katılmaz.
	scriptNoise = regexp.MustCompile(`^(betik\w*|betig\w*|script\w*|ps1|bat|cmd|powershell|yaz|yazar|yazin|yazsana|yazabilir|yazip|hazirla\w*|olustur\w*|uret|ornek|ornegi|listeleyen|gosteren|sablon\w*|edip|eden|edecek|yapan|gereken|lazim|kurumsal|tam|duzgun|write|create|template|sample|that|and|if)$`)
)

// without verilen kalıba uyan sözcükleri çözümlemeden çıkarır.
func (a analysis) without(re *regexp.Regexp) analysis {
	b := analysis{extra: a.extra, paths: a.paths, text: a.text}
	for i, w := range a.words {
		if !re.MatchString(w.fold) {
			b.words, b.roots = append(b.words, w), append(b.roots, a.roots[i])
		}
	}
	return b
}

// findScript isteğe uyan şablonu seçer. "Betik" açıkça istendiyse yakın eşleşme de kabul edilir;
// aynı soru her zaman aynı şablonu verir. near, seçimin tam eşleşme olmadığını bildirir.
func findScript(raw string, a analysis) (h hit, near, ok bool) {
	if preventive.MatchString(a.text) {
		return hit{}, false, false
	}
	b := a.without(scriptNoise)
	// Yol ayıklanırken kaybolan dosya türü konuyu belirler.
	for _, p := range b.paths {
		for _, ext := range []string{"msi", "exe"} {
			if strings.HasSuffix(strings.ToLower(p), "."+ext) && !b.set()[ext] {
				b.words, b.roots = append(b.words, word{ext, ext}), append(b.roots, ext)
			}
		}
	}
	if h, ok := scripts.exact(raw, b); ok {
		return h, false, true
	}
	if !scriptWord.MatchString(a.text) {
		return hit{}, false, false
	}
	for _, w := range b.words {
		if negation[w.fold] || negatedVerb.MatchString(w.fold) {
			return hit{}, false, false
		}
	}
	hits := scripts.search(b, 0.72, 2)
	if len(hits) == 0 || len(hits) == 2 && hits[0].score-hits[1].score < 0.08 {
		return hit{}, false, false
	}
	return hits[0], true, true
}

// code şablonu doğrulanmış parametrelerle üretir; kabuğun şablonu yoksa boş döner.
func (s *script) code(shell string, values map[string]string) string {
	name := s.ps
	if shell == "cmd" {
		name = s.cmd
	}
	if name == "" {
		return ""
	}
	raw, err := scriptFiles.ReadFile("scripts/" + name)
	if err != nil {
		return ""
	}
	pairs := make([]string, 0, 2*len(values))
	for kind, v := range values {
		pairs = append(pairs, s.params[kind], v)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	return strings.TrimSpace(strings.NewReplacer(pairs...).Replace(text))
}

func (h hit) scriptReply(shell string, near, english bool) Reply {
	s := h.topic.script
	other := ""
	code := s.code(shell, h.values)
	if code == "" {
		other = map[string]string{"cmd": "powershell", "powershell": "cmd"}[shell]
		code = s.code(other, h.values)
	}
	if denied(code) {
		return refusal(english)
	}
	text := pick(english, s.note, s.noteEN)
	if near {
		text = pick(english, "En yakın hazır betik şablonu; isteğinizdeki ayrıntıları ayrıca uygulayın. ", "Closest ready template; apply the details of your request yourself. ") + text
	}
	text += "\n" + pick(english, "Baştaki ayar satırlarını kendi değerlerinizle değiştirin.", "Edit the settings at the top.")
	if s.readOnly {
		text += "\n" + pick(english, readTR, readEN)
	} else {
		text += "\n" + pick(english, warnTR, warnEN)
	}
	// Şablonlar 3010 kodunu kendisi yorumlar; genel 3010 uyarısı burada yanıltır.
	text += "\n" + usageTip(restarts.ReplaceAllString(code, ""), english)
	if s.minutes > 2 {
		text += pick(english, " Bu betik "+strconv.Itoa(s.minutes)+" dakikaya kadar sürebilir.", " This script may take up to "+strconv.Itoa(s.minutes)+" minutes.")
	}
	if other != "" {
		name := map[string]string{"cmd": "CMD", "powershell": "PowerShell"}[other]
		return Reply{Text: pick(english, "Bu şablon "+name+" içindir; kabuğu "+name+" seçip isteği yineleyin. ", "This template is for "+name+"; switch the shell to "+name+" and ask again. ") + text}
	}
	return Reply{Text: text, Draft: &Draft{Shell: shell, Code: code}}
}

// scriptHelp şablonu yardım panelinde düz metin olarak gösterir.
func (h hit) scriptHelp(a analysis, near, english bool) Reply {
	shell := "powershell"
	if s := h.topic.script; s.ps == "" || s.cmd != "" && a.set()["cmd"] {
		shell = "cmd"
	}
	r := h.scriptReply(shell, near, english)
	if r.Draft == nil {
		return r
	}
	name := map[string]string{"cmd": "CMD", "powershell": "PowerShell"}[shell]
	return Reply{Text: r.Text + "\n\n" + name + ":\n" + r.Draft.Code + pick(english, "\n\nKaynak: Yerel betik şablonu · ", "\n\nSource: Local script template · ") + h.topic.id}
}

var (
	userScoped = regexp.MustCompile(`(?i)HKCU|HKEY_CURRENT_USER|Cert:\\CurrentUser|Get-SmbMapping|net(\.exe)?\s+use\b|\$env:(USERPROFILE|APPDATA|LOCALAPPDATA)|%(USERPROFILE|APPDATA|LOCALAPPDATA)%|gpresult\S*\s+/scope user|Clear-RecycleBin`)
	restarts   = regexp.MustCompile(`(?i)-NoRestart|/norestart|pnputil\S*\s+/add`)
	slow       = regexp.MustCompile(`(?i)scannow|verifyonly|RestoreHealth|ScanHealth|componentcleanup|componentstore|FullScan|chkdsk|Optimize-Volume|Repair-Volume|defrag`)
)

// usageTip komutun BerOps aksiyonunda nasıl davranacağını kısaca açıklar.
func usageTip(code string, english bool) string {
	text := pick(english, "BerOps: Komut çalıştırma aksiyonunda SYSTEM hesabıyla ve ekransız çalışır; yalnız çıkış kodu 0 başarılı sayılır.",
		"BerOps: a Run command job runs it as SYSTEM without a screen; only exit code 0 counts as success.")
	if restarts.MatchString(code) {
		text += pick(english, " 3010, kurulumun başarılı olduğunu ve yeniden başlatma gerektiğini gösterir; komut aksiyonu 3010 kodunu başarısız gösterir, MSI paket aksiyonu başarılı sayar.",
			" 3010 means success with a restart required; a command job shows it as failed, an MSI package job as success.")
	}
	if userScoped.MatchString(code) {
		text += pick(english, " Kullanıcıya özel değerler SYSTEM hesabınınkidir, oturum açan kullanıcınınki değildir.", " Per-user values are those of SYSTEM, not of the signed-in user.")
	}
	if slow.MatchString(code) {
		text += pick(english, " Uzun sürebilir; varsayılan zaman aşımı 60 dakikadır.", " It may take long; the default timeout is 60 minutes.")
	}
	return text
}
