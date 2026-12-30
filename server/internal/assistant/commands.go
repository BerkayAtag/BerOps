package assistant

import "strings"

// Tam eşleşen salt okunur isteklerde kullanıcı girdisinden komut üretmeyiz.
// Başka bir eylem veya ek koşul varsa standart model akışına dönülür.
var diagnostics = []struct{ topics, cmd, ps, note string }{
	{"bilgisayar adını|makine adını|cihaz adını|hostname", "hostname", "$env:COMPUTERNAME", "Bilgisayar adını gösterir."},
	{"tarih ve saati|tarihi ve saati|sistem saatini", "date /t & time /t", "Get-Date", "Sistem tarihini ve saatini gösterir."},
	{"süreçleri|çalışan süreçleri|işlemleri|çalışan işlemleri", "tasklist", "Get-Process", "Çalışan işlemleri listeler."},
	{"yazdırma biriktiricisi hizmetinin durumunu|spooler durumunu|yazdırma kuyruğu hizmetini", "sc.exe query Spooler", "Get-Service -Name Spooler", "Yazdırma hizmetinin durumunu gösterir."},
	{"c sürücüsündeki boş alanı|c diskindeki boş alanı|c: boş alanını", `dir C:\ /a`, "Get-PSDrive -Name C | Select-Object Name,Free", "C sürücüsündeki boş alanı bayt olarak gösterir. CMD çıktısında son satıra bakın."},
	{"windows sürümünü|işletim sistemi sürümünü", "ver", "Get-CimInstance Win32_OperatingSystem | Select-Object Caption,Version,BuildNumber", "Windows sürümünü gösterir."},
	{"ip yapılandırmasını|ip ayarlarını|ağ yapılandırmasını", "ipconfig /all", "Get-NetIPConfiguration", "Ağ arabirimlerinin IP ayarlarını gösterir."},
	{"yüklü windows düzeltmelerini|kurulu yamaları|yüklü yamaları", "systeminfo", "Get-HotFix", "Sistemin raporladığı düzeltmeleri listeler. Bu liste tüm güncellemeleri kapsamayabilir."},
	{"mevcut klasörde dosyaları|dosyaları|dizindeki dosyaları", "dir /a:-d", "Get-ChildItem -File -Force", "Çalışma klasöründeki dosyaları listeler."},
	{"sistem çalışma süresini|uptime|son açılış zamanını", "systeminfo", "(Get-Date) - (Get-CimInstance Win32_OperatingSystem).LastBootUpTime", "PowerShell geçen süreyi hesaplar. CMD çıktısında sistem açılış zamanını geçerli saatten çıkarın."},
	{"hizmetleri|servisleri", "sc.exe query type= service state= all", "Get-Service", "Windows hizmetlerini listeler."},
	{"dns önbelleğini|dns kayıt önbelleğini", "ipconfig /displaydns", "Get-DnsClientCache", "DNS istemcisinin yerel önbelleğini gösterir."},
	{"sürücüleri|aygıt sürücülerini", "driverquery", "Get-CimInstance Win32_SystemDriver", "Sistem sürücülerini listeler."},
}

func localDraft(r Request) (Reply, bool) {
	if r.Mode != "draft" || !validShell(r.Shell) {
		return Reply{}, false
	}
	q := strings.Join(strings.Fields(strings.ToLower(r.Message)), " ")
	q = strings.TrimSpace(strings.TrimPrefix(q, "salt okunur:"))
	q = strings.TrimSuffix(strings.TrimSuffix(q, "."), "?")
	for _, verb := range []string{" göster", " listele", " sorgula", " yazdır", " getir"} {
		topic, ok := strings.CutSuffix(q, verb)
		if !ok {
			continue
		}
		for _, item := range diagnostics {
			for _, alias := range strings.Split(item.topics, "|") {
				if topic == alias {
					code := item.ps
					if r.Shell == "cmd" {
						code = item.cmd
					}
					return Reply{Text: item.note + " Salt okunur taslaktır; çalıştırılmadı.", Draft: &Draft{Shell: r.Shell, Code: code}}, true
				}
			}
		}
	}
	return Reply{}, false
}
