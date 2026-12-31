package assistant

import (
	"regexp"
	"strconv"
	"strings"
)

// Komut açıklaması modele sorulmaz: komut ayrıştırılır, her adım sözlükten yazılır.

// "ad|Türkçe|İngilizce" satırları. Adlar küçük harfle aranır.
const glossaryText = `
Get-Service|hizmetleri ve durumlarını okur|reads services and their state
Start-Service|hizmeti başlatır|starts a service
Stop-Service|hizmeti durdurur|stops a service
Restart-Service|hizmeti durdurup yeniden başlatır|restarts a service
Set-Service|hizmetin başlangıç türü gibi ayarlarını değiştirir|changes service settings such as startup type
Get-Process|çalışan süreçleri okur|reads running processes
Stop-Process|süreci sonlandırır, kaydedilmemiş veri kaybolabilir|ends a process; unsaved data may be lost
Start-Process|program başlatır|starts a program
Get-CimInstance|WMI/CIM üzerinden sistem ve donanım bilgisi okur|reads system and hardware data through WMI/CIM
Get-WmiObject|eski yöntemle WMI bilgisi okur, yerine Get-CimInstance önerilir|reads WMI data the old way; prefer Get-CimInstance
Invoke-CimMethod|bir CIM sınıfının yöntemini çağırır|calls a CIM method
Remove-CimInstance|CIM nesnesini siler|deletes a CIM object
Get-WinEvent|olay günlüğünden kayıt okur|reads event log records
Get-EventLog|klasik olay günlüklerini okur, yerine Get-WinEvent önerilir|reads classic event logs; prefer Get-WinEvent
Get-HotFix|yüklü Windows düzeltmelerini listeler|lists installed hotfixes
Get-ChildItem|klasördeki, kayıt defterindeki veya sertifika deposundaki öğeleri listeler|lists items in a folder, registry key or certificate store
Get-Item|tek bir öğenin bilgisini okur|reads one item
Get-ItemProperty|dosya veya kayıt defteri değerlerini okur|reads file or registry values
Set-ItemProperty|kayıt defteri veya öğe değerini değiştirir|changes a registry or item value
New-ItemProperty|kayıt defterine değer ekler|adds a registry value
Remove-ItemProperty|kayıt defteri değerini siler|deletes a registry value
New-Item|dosya, klasör veya anahtar oluşturur|creates a file, folder or key
Remove-Item|dosya, klasör veya anahtarı kalıcı olarak siler|permanently deletes files, folders or keys
Copy-Item|dosya veya klasör kopyalar|copies files or folders
Move-Item|dosya veya klasör taşır|moves files or folders
Rename-Item|öğeyi yeniden adlandırır|renames an item
Test-Path|yolun var olup olmadığını denetler|checks whether a path exists
Get-Content|dosya içeriğini satır satır okur|reads file content line by line
Set-Content|dosyanın içeriğini değiştirir|replaces file content
Add-Content|dosyanın sonuna ekler|appends to a file
Out-File|çıktıyı dosyaya yazar|writes output to a file
Export-Csv|sonuçları CSV dosyasına yazar|writes results to a CSV file
Import-Csv|CSV dosyasını nesne olarak okur|reads a CSV file as objects
ConvertTo-Json|nesneleri JSON metnine çevirir|converts objects to JSON
Get-FileHash|dosyanın özet değerini hesaplar|calculates a file hash
Get-Acl|izinleri okur|reads permissions
Set-Acl|izinleri değiştirir|changes permissions
Where-Object|koşula uyan nesneleri süzer, uymayanları eler|keeps only objects matching a condition
Select-Object|yalnız seçilen özellikleri veya ilk/son kayıtları alır|keeps only chosen properties or first/last items
Sort-Object|sonuçları sıralar|sorts results
Group-Object|aynı değerdeki sonuçları gruplar ve sayar|groups and counts equal values
Measure-Object|sayar, toplar veya ortalama alır|counts, sums or averages
ForEach-Object|her nesne için parantez içindeki işlemi yapar|runs the block for every object
Select-String|metin içinde arama yapar|searches text
Format-Table|çıktıyı tablo olarak biçimlendirir|formats output as a table
Format-List|çıktıyı liste olarak biçimlendirir|formats output as a list
Out-Null|çıktıyı atar|discards output
Write-Output|çıktı yazar|writes output
Write-Host|ekrana yazar|writes to the host
Start-Sleep|belirtilen süre bekler|waits
Get-Date|geçerli tarih ve saati verir|returns current date and time
Test-NetConnection|ping, TCP port veya yol testi yapar|tests ping, a TCP port or a route
Test-Connection|ping gönderir|sends pings
Resolve-DnsName|DNS sorgusu yapar|performs a DNS query
Get-NetTCPConnection|TCP bağlantılarını ve dinlenen portları okur|reads TCP connections and listening ports
Get-NetAdapter|ağ bağdaştırıcılarını okur|reads network adapters
Get-NetIPAddress|IP adreslerini okur|reads IP addresses
Get-NetIPConfiguration|IP, ağ geçidi ve DNS özetini okur|reads IP, gateway and DNS summary
Clear-DnsClientCache|DNS önbelleğini temizler|clears the DNS cache
New-NetFirewallRule|güvenlik duvarı kuralı ekler|adds a firewall rule
Get-NetFirewallRule|güvenlik duvarı kurallarını okur|reads firewall rules
Get-ScheduledTask|zamanlanmış görevleri okur|reads scheduled tasks
Get-ScheduledTaskInfo|görevin son sonucu ve sonraki çalışmasını okur|reads last result and next run of a task
Register-ScheduledTask|zamanlanmış görev oluşturur|creates a scheduled task
Unregister-ScheduledTask|zamanlanmış görevi siler|deletes a scheduled task
Get-LocalUser|yerel hesapları okur|reads local accounts
Get-LocalGroupMember|yerel grubun üyelerini okur|reads members of a local group
Add-LocalGroupMember|yerel gruba üye ekler|adds a member to a local group
Remove-LocalGroupMember|yerel gruptan üye çıkarır|removes a member from a local group
Repair-WindowsImage|Windows bileşen deposunu denetler veya onarır|checks or repairs the component store
Restart-Computer|bilgisayarı yeniden başlatır|restarts the computer
Stop-Computer|bilgisayarı kapatır|shuts the computer down
Get-BitLockerVolume|BitLocker durumunu okur|reads BitLocker state
Get-MpComputerStatus|Defender durumunu okur|reads Defender state
Start-MpScan|Defender taraması başlatır|starts a Defender scan
Invoke-Command|kodu bu veya uzak bilgisayarda çalıştırır|runs code locally or on a remote computer
Invoke-WebRequest|web adresine istek gönderir, dosya indirebilir|sends a web request; can download files
New-Object|.NET veya COM nesnesi oluşturur|creates a .NET or COM object
msiexec|Windows Installer ile MSI kurar, onarır veya kaldırır|installs, repairs or removes an MSI with Windows Installer
sfc|korunan sistem dosyalarını denetler, /scannow ile onarır|checks protected system files; /scannow repairs them
dism|Windows görüntüsünü ve özelliklerini yönetir|manages the Windows image and features
chkdsk|diskin dosya sistemini denetler|checks a disk file system
robocopy|klasörleri kopyalar, 0-7 çıkış kodları başarıdır|copies folders; exit codes 0-7 are success
xcopy|dosya ve klasör kopyalar|copies files and folders
sc|hizmetleri sorgular veya yapılandırır|queries or configures services
net|hizmet, kullanıcı ve paylaşımları yönetir|manages services, users and shares
netsh|ağ ayarlarını gösterir veya değiştirir|shows or changes network settings
netstat|ağ bağlantılarını ve portları listeler|lists connections and ports
ipconfig|IP ayarlarını gösterir, yeniler veya DNS önbelleğini temizler|shows or renews IP settings or flushes DNS
reg|kayıt defterini okur veya değiştirir|reads or changes the registry
schtasks|zamanlanmış görevleri yönetir|manages scheduled tasks
taskkill|süreci sonlandırır|ends a process
tasklist|süreçleri listeler|lists processes
shutdown|kapatma veya yeniden başlatma zamanlar|schedules a shutdown or restart
gpupdate|grup ilkelerini yeniden uygular|reapplies Group Policy
gpresult|uygulanan grup ilkelerini gösterir|shows applied Group Policy
wevtutil|olay günlüklerini sorgular, aktarır veya ayarlar|queries, exports or configures event logs
icacls|NTFS izinlerini gösterir veya değiştirir|shows or changes NTFS permissions
powercfg|güç ayarlarını yönetir|manages power settings
findstr|metin içinde arar|searches text
del|dosya siler|deletes files
rd|klasör siler|removes folders
copy|dosya kopyalar|copies files
dir|klasör içeriğini listeler|lists a folder
ping|hedefe erişimi sınar|tests reachability
w32tm|zaman eşitlemeyi yönetir|manages time sync
dsregcmd|Entra ID ve etki alanı katılım durumunu gösterir|shows Entra ID and domain join state
pnputil|sürücü paketlerini yönetir|manages driver packages
wusa|MSU güncellemesi kurar|installs an MSU update
powershell|PowerShell komutunu çalıştırır|runs a PowerShell command
`

type meaning struct{ name, tr, en string }

var glossary = func() map[string]meaning {
	m := map[string]meaning{}
	for _, line := range strings.Split(strings.TrimSpace(glossaryText), "\n") {
		p := strings.Split(line, "|")
		m[strings.ToLower(p[0])] = meaning{p[0], p[1], p[2]}
	}
	return m
}()

var verbMeaning = map[string][2]string{
	"get": {"bilgi okur", "reads information"}, "set": {"ayar değiştirir", "changes settings"}, "new": {"yeni bir öğe oluşturur", "creates an item"},
	"remove": {"siler veya kaldırır", "removes an item"}, "add": {"ekler", "adds an item"}, "start": {"başlatır", "starts something"}, "stop": {"durdurur", "stops something"},
	"test": {"sınama yapar", "runs a test"}, "enable": {"etkinleştirir", "enables something"}, "disable": {"devre dışı bırakır", "disables something"},
	"clear": {"temizler", "clears something"}, "search": {"arama yapar", "searches"}, "export": {"dışa aktarır", "exports"}, "import": {"içe aktarır", "imports"},
	"repair": {"onarır", "repairs something"}, "restart": {"yeniden başlatır", "restarts something"}, "update": {"günceller", "updates something"}, "install": {"kurar", "installs something"},
	"uninstall": {"kaldırır", "uninstalls something"}, "resolve": {"çözümler", "resolves something"}, "convertto": {"biçim dönüştürür", "converts data"}, "convertfrom": {"biçim dönüştürür", "converts data"},
}

// Açıklamaya değer, sonucu değiştiren parametreler.
var switchMeaning = []struct {
	re     *regexp.Regexp
	tr, en string
}{
	{regexp.MustCompile(`(?i)\s-Recurse\b`), "-Recurse: alt klasörleri de kapsar", "-Recurse: includes subfolders"},
	{regexp.MustCompile(`(?i)\s-Force\b`), "-Force: gizli öğeleri de kapsar veya onay sormadan zorlar", "-Force: includes hidden items or skips confirmation"},
	{regexp.MustCompile(`(?i)\s-WhatIf\b`), "-WhatIf: değişiklik yapmadan ne olacağını yazar", "-WhatIf: only shows what would happen"},
	{regexp.MustCompile(`(?i)\s-Confirm:\$false`), "-Confirm:$false: onay sormaz", "-Confirm:$false: does not ask"},
	{regexp.MustCompile(`(?i)\s-(ErrorAction|EA)\s+(SilentlyContinue|Ignore)`), "-ErrorAction SilentlyContinue: hataları gizler", "-ErrorAction SilentlyContinue: hides errors"},
	{regexp.MustCompile(`(?i)\s-FilterHashtable\b`), "-FilterHashtable: günlük, kimlik, düzey ve zamana göre kaynakta süzer (Level 1 kritik, 2 hata, 3 uyarı)", "-FilterHashtable: filters by log, ID, level and time at the source (1 critical, 2 error, 3 warning)"},
	{regexp.MustCompile(`(?i)\s-ComputerName\b`), "-ComputerName: belirtilen bilgisayarı hedefler", "-ComputerName: targets the named computer"},
	{regexp.MustCompile(`(?i)\s-Wait\b`), "-Wait: bitmesini bekler", "-Wait: waits for completion"},
	{regexp.MustCompile(`(?i)\s-PassThru\b`), "-PassThru: sonuç nesnesini döndürür (çıkış kodu için)", "-PassThru: returns the result object (for the exit code)"},
	{regexp.MustCompile(`(?i)\s/q(n|uiet)\b`), "/qn, /quiet: ekran göstermeden kurar", "/qn, /quiet: no user interface"},
	{regexp.MustCompile(`(?i)[\s/-]norestart\b`), "norestart: kendiliğinden yeniden başlatmaz, gerekiyorsa 3010 döner", "norestart: does not restart; returns 3010 if one is needed"},
	{regexp.MustCompile(`(?i)\s/l\*vx?\b`), "/l*v: ayrıntılı günlük yazar", "/l*v: writes a verbose log"},
	{regexp.MustCompile(`(?i)\s/MIR\b`), "/MIR: hedefi kaynağın aynası yapar, fazla dosyaları SİLER", "/MIR: mirrors the source and DELETES extra files"},
	{regexp.MustCompile(`(?i)\s/scannow\b`), "/scannow: bozuk dosyaları bulur ve onarır", "/scannow: finds and repairs corrupt files"},
	{regexp.MustCompile(`(?i)\s/restorehealth\b`), "/restorehealth: bileşen deposunu onarır", "/restorehealth: repairs the component store"},
}

var (
	explainRe    = regexp.MustCompile(`\b(acikla\w*|anlat\w*|ne yapar|ne yapiyor|ne ise yarar|nedir|ne demek|fark\w*|explain|what does|what is|difference)\b`)
	differenceRe = regexp.MustCompile(`\b(fark\w*|difference)\b`)
	backtickRe   = regexp.MustCompile("(?s)`+(?:powershell|cmd)?\\s*([^`]+)`+")
	afterColon   = regexp.MustCompile(`(?s)^[^:\\]{0,80}:\s+(.+)$`)
	trailingAsk  = regexp.MustCompile(`(?i)[\s'’]*(\p{L}*\s+)?(komut\p{L}*|cmdlet\p{L}*|satır\p{L}*|ne yapar|ne yapıyor|ne işe yarar|nedir|ne demek|açıkla\p{L}*|does|do)(\s+(ne yapar|ne yapıyor|ne işe yarar|nedir|açıkla\p{L}*|ne demek))?\s*[?.!]*\s*$`)
	exeName      = regexp.MustCompile(`(?i)^[@(&\s]*(?:[a-z]:\\\S*\\)?([a-z0-9]+)(?:\.exe)?$`)
)

// explain "bu komut ne yapar" sorusunu yerel sözlükle yanıtlar. Tanınan komut yoksa false döner.
func explain(message string, a analysis, english bool) (Reply, bool) {
	if !explainRe.MatchString(a.text) {
		return Reply{}, false
	}
	code, explicit := "", false
	if m := backtickRe.FindStringSubmatch(message); m != nil {
		code, explicit = m[1], true
	} else if m := afterColon.FindStringSubmatch(message); m != nil {
		code, explicit = m[1], true
	}
	names := knownIn(code)
	if len(names) == 0 {
		names = knownIn(message)
		if differenceRe.MatchString(a.text) {
			names = append(names, programsIn(a, names)...)
		}
		// Tek bir programın parametresi soruluyorsa sözlükteki genel tanım yanıt sayılmaz.
		if len(names) == 0 || len(names) == 1 && !strings.Contains(names[0], "-") {
			return Reply{}, false
		}
		explicit = false
		code = message[max(0, strings.Index(message, names[0])):]
	}
	code = strings.TrimSpace(trailingAsk.ReplaceAllString(strings.TrimSpace(code), ""))
	// Yalnız ad geçiyorsa (ör. iki cmdlet'in farkı) tanımlar yeterlidir.
	if !explicit && !strings.ContainsAny(code, "|;{$'\"") && !strings.Contains(code, " -") {
		var b strings.Builder
		for _, n := range names {
			b.WriteString("- " + n + ": " + describeName(n, english) + "\n")
		}
		return Reply{Text: strings.TrimSpace(b.String()) + pick(english, "\n\nKaynak: Yerel komut sözlüğü", "\n\nSource: Local command glossary")}, true
	}

	shell := "powershell"
	body := code
	if m := wrappedPS.FindStringSubmatch(code); m != nil {
		body = m[4]
	} else if len(cmdletRe.FindAllString(code, 1)) == 0 {
		shell = "cmd"
	}
	var b strings.Builder
	b.WriteString(pick(english, "Komutun adımları:", "What the command does:"))
	for i, seg := range segments(body) {
		if i == 12 {
			b.WriteString("\n…")
			break
		}
		b.WriteString("\n" + strconv.Itoa(i+1) + ". " + clip(seg, 90))
		for _, n := range knownIn(seg) {
			b.WriteString("\n   - " + n + ": " + describeName(n, english))
		}
	}
	notes := ""
	for _, s := range switchMeaning {
		if s.re.MatchString(body) {
			notes += "\n- " + pick(english, s.tr, s.en)
		}
	}
	if notes != "" {
		b.WriteString(pick(english, "\n\nParametreler:", "\n\nParameters:") + notes)
	}
	if issue := lint(shell, body); issue != "" {
		b.WriteString("\n\n" + pick(english, "⚠ Sözdizimi uyarısı: ", "⚠ Syntax warning: ") + issue + ".")
	}
	if mutates(shell, body) {
		b.WriteString("\n\n" + pick(english, "⚠ DİKKAT: Bu komut sistemde değişiklik yapabilir. Önce tek bir test makinesinde deneyin.", "⚠ WARNING: This command may change the system. Try it on one test machine first."))
	} else {
		b.WriteString("\n\n" + pick(english, "Salt okunur görünüyor.", "Looks read-only."))
	}
	b.WriteString("\n" + usageTip(body, english))
	return Reply{Text: b.String()}, true
}

// programsIn iki aracın karşılaştırıldığı soruda sözlükteki program adlarını toplar.
func programsIn(a analysis, have []string) []string {
	seen := map[string]bool{}
	for _, n := range have {
		seen[strings.ToLower(n)] = true
	}
	var out []string
	for _, w := range a.words {
		if _, ok := glossary[w.fold]; ok && !strings.Contains(w.fold, "-") && w.fold != "powershell" && !seen[w.fold] {
			seen[w.fold] = true
			out = append(out, w.orig)
		}
	}
	return out
}

// knownIn metindeki yerleşik cmdlet'leri ve parça başındaki tanınan programları sırayla döner.
func knownIn(s string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(n string) {
		if k := strings.ToLower(n); !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	for _, seg := range segments(s) {
		if f := strings.Fields(seg); len(f) > 0 {
			if m := exeName.FindStringSubmatch(f[0]); m != nil {
				if _, ok := glossary[strings.ToLower(m[1])]; ok {
					add(m[1])
				}
			}
		}
		for _, m := range cmdletRe.FindAllStringSubmatch(seg, -1) {
			if n := m[2] + "-" + m[3]; knownCmdlets[strings.ToLower(n)] {
				add(n)
			}
		}
	}
	return out
}

func describeName(name string, english bool) string {
	if g, ok := glossary[strings.ToLower(name)]; ok {
		return pick(english, g.tr, g.en)
	}
	verb, noun, _ := strings.Cut(name, "-")
	if v, ok := verbMeaning[strings.ToLower(verb)]; ok {
		return noun + pick(english, " için ", ": ") + pick(english, v[0], v[1])
	}
	return pick(english, "yerleşik Windows cmdlet'i", "built-in Windows cmdlet")
}

// segments komutu tırnak ve parantez dışındaki |, ; & ve satır sonlarından böler.
func segments(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote rune
	cut := func(end int) {
		if t := strings.TrimSpace(s[start:end]); t != "" {
			out = append(out, t)
		}
	}
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote || r == '\n' {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == '(' || r == '{' || r == '[':
			depth++
		case r == ')' || r == '}' || r == ']':
			depth--
		case depth <= 0 && (r == '|' || r == ';' || r == '\n' || r == '&' && strings.TrimSpace(s[start:i]) != ""):
			cut(i)
			start = i + 1
		}
	}
	cut(len(s))
	return out
}

func clip(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}
