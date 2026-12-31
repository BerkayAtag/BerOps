package assistant

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScriptTemplatesAreValid(t *testing.T) {
	files, err := scriptFiles.ReadDir("scripts")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for i := range scriptEntries {
		s := &scriptEntries[i]
		if s.tr == "" || s.en == "" || s.note == "" || s.noteEN == "" || s.minutes == 0 || s.ps+s.cmd == "" {
			t.Errorf("%s: eksik alan", s.id)
		}
		for shell, name := range map[string]string{"powershell": s.ps, "cmd": s.cmd} {
			if name == "" {
				continue
			}
			used[name] = true
			code := s.code(shell, nil)
			if code == "" || len(code) > 6000 || !strings.Contains(code, "exit ") {
				t.Errorf("%s: boş, çok uzun veya çıkış kodsuz (%d)", name, len(code))
			}
			if denied(code) {
				t.Errorf("%s: yasak kalıp %q", name, deniedCode.FindString(code))
			}
			if m := lint(shell, code); m != "" {
				t.Errorf("%s: %s", name, m)
			}
			if mutates(shell, code) == s.readOnly {
				t.Errorf("%s: salt okunur etiketi yanlış", name)
			}
			for kind, sample := range s.params {
				if !strings.Contains(code, sample) {
					t.Errorf("%s: %s örneği yok", name, kind)
				}
			}
		}
		for _, p := range strings.Split(s.tr+"|"+s.en, "|") {
			if h, ok := scripts.exact(p, analyze(p).without(scriptNoise)); !ok || h.topic.id != s.id {
				t.Errorf("%q: %s bulunamadı (%v)", p, s.id, analyze(p).roots)
			}
		}
	}
	if len(used) != len(files) {
		t.Errorf("%d dosya var, %d kullanılıyor", len(files), len(used))
	}
	t.Logf("%d şablon, %d dosya", len(scriptEntries), len(files))
}

func TestScriptSelection(t *testing.T) {
	offline := &Client{}
	for _, tc := range []struct{ shell, q, want string }{
		{"powershell", "MSI paketini sessiz kuran bir PowerShell betiği yaz", "$Msi = 'C:\\Temp\\paket.msi'"},
		{"powershell", `C:\Kurulum\app.msi dosyasını sessiz kuran betik yaz`, `$Msi = 'C:\Kurulum\app.msi'`},
		{"powershell", `C:\Kurulum\app.exe dosyasını sessiz kuran betik yaz`, `$Kurucu = 'C:\Kurulum\app.exe'`},
		{"cmd", "MSI sessiz kurulum betiği", `set "MSI=C:\Temp\paket.msi"`},
		{"powershell", "WinRM hizmeti durmuşsa başlatan betik", "$HizmetAdi = 'WinRM'"},
		{"cmd", "Spooler hizmetini denetleyip durmuşsa başlatan betik", `set "HIZMET=Spooler"`},
		{"powershell", "Eski kullanıcı profillerini temizleyen script", "$SadeceListele = $true"},
		{"powershell", "write a script to repair windows update", "SoftwareDistribution"},
		{"powershell", "donanım envanterini CSV olarak raporlayan betik", "Export-Csv"},
		{"powershell", "çalışan hizmetleri listeleyen betik", "Get-Service"},
	} {
		r, err := offline.Chat(context.Background(), Request{Mode: "draft", Shell: tc.shell, Message: tc.q})
		if err != nil || r.Draft == nil || r.Draft.Shell != tc.shell || !strings.Contains(r.Draft.Code, tc.want) || !strings.Contains(r.Text, "SYSTEM") {
			t.Errorf("%s: %v %+v", tc.q, err, r)
		}
	}
	// Kabuğun şablonu yoksa kullanıcı doğru kabuğa yönlendirilir.
	r, err := offline.Chat(context.Background(), Request{Mode: "draft", Shell: "cmd", Message: "windows update onaran betik"})
	if err != nil || r.Draft != nil || !strings.Contains(r.Text, "PowerShell seçip") {
		t.Errorf("%v %+v", err, r)
	}
	r, err = offline.Chat(context.Background(), Request{Mode: "help", Message: "Sağlık denetimi betiği yaz"})
	if err != nil || !strings.HasSuffix(r.Text, "· betik-saglik") {
		t.Errorf("%v %s", err, r.Text)
	}
	for _, q := range []string{"profilleri silmeden listeleyen betik", "excel dosyalarını birleştiren betik", "hizmet durdurmayı engelleyen betik"} {
		if h, _, ok := findScript(q, analyze(q)); ok {
			t.Errorf("%s: %s seçildi", q, h.topic.id)
		}
	}
}

func TestExplain(t *testing.T) {
	offline := &Client{}
	for q, wants := range map[string][]string{
		"Şu komutu açıkla: Get-Service | Where-Object { $_.Status -eq 'Stopped' } | Select-Object Name": {"1. Get-Service", "koşula uyan", "Salt okunur görünüyor"},
		"Bu ne yapar: Remove-Item C:\\Temp\\a -Recurse -Force":                                          {"kalıcı olarak siler", "alt klasörleri", "⚠ DİKKAT"},
		"msiexec komutunu açıkla: msiexec /i paket.msi /qn /norestart /l*v kur.log":                     {"Windows Installer", "3010", "ayrıntılı günlük"},
		"Get-HotFix ne işe yarar?": {"Get-HotFix: yüklü Windows düzeltmelerini"},
		"PowerShell'de Where-Object ile Select-Object arasındaki fark nedir?": {"- Where-Object:", "- Select-Object:"},
		"What does this do: Restart-Service Spooler":                          {"restarts a service", "WARNING"},
		"sfc ile dism arasındaki fark nedir?":                                 {"- sfc:", "- dism:"},
		"`sfc /scannow` ne yapar?":                                            {"onarır", "60 dakika"},
	} {
		r, err := offline.Chat(context.Background(), Request{Mode: "help", Message: q})
		if err != nil {
			t.Errorf("%s: %v", q, err)
		}
		for _, want := range wants {
			if !strings.Contains(r.Text, want) {
				t.Errorf("%s: %q yok:\n%s", q, want, r.Text)
			}
		}
	}
	for _, q := range []string{"xcopy /D parametresi ne işe yarar?", "Dört göz onayı nedir?", "Hedef sekmesi: ne işe yarar?"} {
		if r, ok := explain(q, analyze(q), false); ok {
			t.Errorf("%s: açıklama üretildi: %s", q, r.Text)
		}
	}
}

// Yerel model değerlendirmesinde görülen yanlış taslaklar uyarı almalıdır.
func TestEvaluatedMistakesAreFlagged(t *testing.T) {
	for _, code := range []string{
		"Get-Service -Name 'PrintSpooler'", `Get-Item "C:\Users\$(whoami)\AppData"`, "Get-CimInstance -ClassName Win32_Service -Filter 'Name~SQL*'",
		"Get-ChildItem | Group-Object FullName | ForEach-Object { $_.Sum }",
	} {
		if lint("powershell", code) == "" {
			t.Errorf("uyarı yok: %s", code)
		}
	}
}

func TestNewFeatureGuides(t *testing.T) {
	for q, want := range map[string]string{
		"Çevrimiçi makineleri nasıl seçerim?":              "10.000",
		"Filtreye uyan tüm makineleri nasıl seçerim?":      "10.000",
		"Modele göre makine filtreleyebilir miyim?":        "üretici, model",
		"Kullanıcı kurulumu erteleyebilir mi?":             "0–5",
		"Kurulum en fazla kaç kez ertelenebilir?":          "1–240",
		"Komutun zaman aşımı ne kadar?":                    "60 dakika",
		"Betik hangi hesapla çalışır?":                     "SYSTEM",
		"Yeniden başlatma nasıl ertelenir?":                "Yeniden başlatma adımında",
		"Kurulum öncesi bildirimde erteleme hakkı ver":     "0–5",
		"How do I select all machines matching the filter": "10,000",
	} {
		r, err := (&Client{}).Chat(context.Background(), Request{Mode: "help", Message: q})
		if err != nil || !strings.Contains(r.Text, want) {
			t.Errorf("%s: %v %s", q, err, r.Text)
		}
	}
}

func TestNewReadOnlyRules(t *testing.T) {
	for code, want := range map[string]bool{
		"auditpol /get /category:*": false, "auditpol /set /category:x": true, "dsregcmd /status": false, "dsregcmd /leave": true,
		"gpresult /r": false, `gpresult /h x.html`: true, "winmgmt /verifyrepository": false, "winmgmt /resetrepository": true,
		"defrag C: /A": false, "defrag C:": true, "reagentc /info": false, "reagentc /disable": true, "repadmin /replsummary": false, "repadmin /syncall": true,
		"netdom query fsmo": false, "netdom join x": true, "dism /online /cleanup-image /analyzecomponentstore": false,
	} {
		if got := mutates("cmd", code); got != want {
			t.Errorf("%s: %v", code, got)
		}
	}
	if !mutates("powershell", "Test-ComputerSecureChannel -Repair") || mutates("powershell", "Test-ComputerSecureChannel") {
		t.Error("güvenli kanal onarımı ayırt edilmedi")
	}
}

// Windows PowerShell 5.1 ayrıştırıcısı katalogdaki ve şablonlardaki her PowerShell kodunu çözümler,
// kurulu cmdlet'lerin parametre adlarını doğrular. Hiçbir kod çalıştırılmaz.
func TestPowerShellSyntax(t *testing.T) {
	ps, err := exec.LookPath("powershell.exe")
	if runtime.GOOS != "windows" || err != nil || testing.Short() {
		t.Skip("Windows PowerShell yok")
	}
	type item struct{ ID, Code string }
	var list []item
	for _, topic := range catalog.topics {
		list = append(list, item{topic.id, topic.command.PS})
	}
	for i := range scriptEntries {
		if s := &scriptEntries[i]; s.ps != "" {
			list = append(list, item{s.id, s.code("powershell", nil)})
		}
	}
	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "kod.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", `
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$known = @{}; $missing = @{}; $checked = 0
$items = [IO.File]::ReadAllText($env:BER_PS_ITEMS) | ConvertFrom-Json
foreach ($item in $items) {
  $errors = $null; $tokens = $null
  $ast = [Management.Automation.Language.Parser]::ParseInput($item.Code, [ref]$tokens, [ref]$errors)
  if ($errors) { 'HATA ' + $item.ID + ': ' + $errors[0].Message; continue }
  foreach ($c in $ast.FindAll({ $args[0] -is [Management.Automation.Language.CommandAst] }, $true)) {
    $name = $c.GetCommandName()
    if (-not $name -or $name -notmatch '^[A-Za-z]+-[A-Za-z]') { continue }
    if (-not $known.ContainsKey($name)) { $known[$name] = Get-Command -Name $name -CommandType Cmdlet,Function -ErrorAction SilentlyContinue | Select-Object -First 1 }
    $info = $known[$name]
    if (-not $info) { $missing[$name] = 1; continue }
    foreach ($e in $c.CommandElements) {
      if ($e -isnot [Management.Automation.Language.CommandParameterAst]) { continue }
      $p = $e.ParameterName; $checked++
      $match = @($info.Parameters.Values | Where-Object { $_.Name -like ($p + '*') -or $_.Aliases -contains $p })
      if ($match.Count -eq 0) { 'HATA ' + $item.ID + ': ' + $name + ' -' + $p + ' parametresi yok' }
    }
  }
}
'OZET ' + $items.Count + ' kod, ' + $checked + ' parametre; bu makinede olmayan: ' + (($missing.Keys | Sort-Object) -join ', ')
`)
	cmd.Env = append(os.Environ(), "BER_PS_ITEMS="+file)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Skipf("PowerShell başlatılamadı, sözdizimi DOĞRULANMADI: %v", err)
	}
	if err != nil || !strings.Contains(string(out), "OZET ") {
		t.Fatalf("%v: %s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "HATA ") {
			t.Error(strings.TrimSpace(line))
		} else if strings.TrimSpace(line) != "" {
			t.Log(strings.TrimSpace(line))
		}
	}
}

// evaluationMore ikinci değerlendirme turunun soruları; yanıtlar elle okunur.
var evaluationMore = strings.Split(strings.TrimSpace(`
p: Etki alanıyla güven ilişkisi bozulmuş mu bak
p: Cihaz Entra ID'ye bağlı mı
p: Son bir haftada hesabı kilitlenen kullanıcıları göster
p: BitLocker hangi yöntemle şifrelemiş
p: Son 24 saatte çöken hizmetleri listele
p: Yüklü programların listesini CSV olarak C:\Temp altına kaydet
p: 60 gündür kullanılmayan kullanıcı profillerini göster
p: Ağ kartında hata veren paket var mı
p: WSUS sunucusu hangi adres
p: SQL Server hizmetinin çalıştığı hesabı ve durumunu göster
p: Belirli bir klasördeki dosyaların toplam boyutunu alt klasör bazında CSV'ye yaz
p: MSI'yı sessiz kuran, log tutan ve çıkış kodunu kontrol eden betik yaz
p: Disk doluluk oranı %90'ı geçerse çıkış kodu 1 döndüren betik yaz
p: Print Spooler takılırsa düzelten script lazım
p: Edge'in önbellek klasörünü temizleyen betik yaz
c: Bir klasörü ağ paylaşımına yedekleyen betik
c: Bilgisayarın etki alanı denetleyicisini bul
c: 30 günden eski log dosyalarını temizleyen betik
c: Yazıcı sürücülerini listele
h: Şu komutu açıkla: Get-WinEvent -FilterHashtable @{LogName='System';Id=6008} -MaxEvents 5
h: sfc ile dism arasındaki fark nedir?
h: Sadece HP marka laptoplara paket göndermek istiyorum
h: Oturumu açık olmayan makineleri nasıl seçerim?
h: Kullanıcı toplantıdaysa kurulumu sonraya bırakabilsin mi?
h: Eski ajanlı makinede erteleme çalışır mı?
h: Komut aksiyonum 3010 döndü ve başarısız görünüyor, neden?
h: Gönderdiğim betik HKCU değerini neden kullanıcıda değiştirmiyor?
h: PowerShell'de hata yakalama nasıl yapılır?
h: How long can a command job run before it times out?
h: Filtreyi değiştirirsem seçtiğim makineler kaybolur mu?
`), "\n")

func TestLocalAssistantMore(t *testing.T) {
	old := evaluation
	defer func() { evaluation = old }()
	evaluation = evaluationMore
	TestLocalAssistant(t)
}
