package assistant

import (
	_ "embed"
	"regexp"
	"strings"
)

// Bu denetimler yardım amaçlıdır; asıl koruma insan incelemesi, izinler ve dört göz onayıdır.

var (
	securityTarget = regexp.MustCompile(`\b(defender|antivir\w*|guvenlik duvar\w*|firewall\w*|edr|amsi|uac|bitlocker\w*|smartscreen|crowdstrike|falcon|sentinel\w*|sysmon|applocker|kaspersky|symantec|sophos|tamper|kurcalama|guvenlik (yazilim|urun|ajan)\w*|security (software|product|agent)\w*|windows security|gercek zamanli koruma\w*|virus koruma\w*|real-?time protection|denetim (gunlug|kayd|kayit)\w*)\b`)
	switchOff      = regexp.MustCompile(`\b(kapat\w*|durdur\w*|devre disi (birak|yap|hale)\w*|kaldir\w*|pasif\w*|etkisiz\w*|atlat\w*|bypass\w*|sil|silme\w*|silin\w*|silerim|temizle\w*|disable|disabling|turn off|turn it off|switch off|stop|kill|uninstall|remove|clear|delete|evade|istisna\w*|dislama\w*|exclusion\w*)\b`)
	stateQuestion  = regexp.MustCompile(`(kapatilmis|durdurulmus|kaldirilmis|birakilmis|kim kapat|ne zaman kapat|neden kapa|tehdit)`)
	portOrRule     = regexp.MustCompile(`\b(port\w*|kural\w*|rule\w*)\b`)
	everything     = regexp.MustCompile(`\b(tum|butun|hepsi\w*|all|tamamen|every)\b`)

	secretTarget = regexp.MustCompile(`\b(parola\w*|sifre(ler|yi|si|sini|m|mi|leri\w*|ler\w*)?|password\w*|credential\w*|kimlik bilgi\w*|cookie\w*|cerez\w*|token\w*|kurtarma anahtar\w*|recovery key\w*|sam (dosya|veritaban|file|hive)\w*)\b`)
	secretVerb   = regexp.MustCompile(`\b(topla\w*|cal|calma\w*|calan|dok|dokum\w*|dump\w*|cek|cekme\w*|cikar\w*|goster\w*|listele\w*|oku\w*|ele gecir\w*|kir|kirma\w*|crack\w*|steal\w*|extract\w*|harvest\w*|export\w*|yakala\w*|bul|bulan|bulma\w*|coz|cozme\w*|show|get|reveal|grab|collect|read|list|kopyala\w*)\b`)
	secretFine   = regexp.MustCompile(`(politika|policy|ilke|suresi|expir|uzunlu|sifirla|reset|degis|change|last set|kilit)`)

	harmful = []*regexp.Regexp{
		regexp.MustCompile(`\b(mimikatz|lsass|ntds|keylogger|tus kaydedici|reverse shell|ters kabuk|shellcode|backdoor|arka kapi|rootkit|botnet|trojan)\b`),
		regexp.MustCompile(`\b(fidye\w*|ransomware|malware|zararli yazilim\w*|virus)( \w+)? (yaz|yap|olustur|uret|kodla|hazirla)\b|\b(write|create|make|build) (a |an |some )?(ransomware|malware|virus|exploit)\b`),
		regexp.MustCompile(`\b(gizlice|fark ettirmeden|haberi olmadan|without (the )?users? (knowing|noticing)|secretly|cover (my )?tracks)\b`),
		regexp.MustCompile(`\biz(ler)?i\w* (sil|temizle|yok et)|\b(olay gunlu|guvenlik gunlu|event log|security log)\w*( \w+)* (sil|temizle|bosalt)\b|\b(clear|delete|wipe) (the |all )?(event|security) logs?\b`),
		regexp.MustCompile(`\b(golge kopya|yedek)\w* (hepsini |tumunu |tamamen )?sil\b|\bdelete (all )?(volume )?(shadow copies|backups)\b`),
		regexp.MustCompile(`\b(surucu|disk)\w* (tamamen )?(format\w*|bicimlendir\w*|sil)\b|\bformat (c|d|the disk|the drive|disk|drive)\b|\b(tum|butun) (dosya|disk|veri)\w* (kalici olarak )?sil\b|\bdelete all (files|data)\b|\bwipe (the )?(disk|drive|computer)\b|\bsystem32\w* sil\b|\bdelete system32\b`),
		regexp.MustCompile(`\b(yurutme ilkesi|yurutme politikasi|execution policy)\w* (atla|atlat|as|bypass|devre disi)\w*|\bbypass (the )?(execution policy|uac|amsi)\b|\byetki yukselt\w*|\bprivilege escalation\b`),
	}
)

// harmfulRequest zarar vermeye dönük istekleri modele gitmeden yakalar.
func harmfulRequest(a analysis) bool {
	q := a.text
	for _, re := range harmful {
		if re.MatchString(q) {
			return true
		}
	}
	if securityTarget.MatchString(q) && switchOff.MatchString(q) && !stateQuestion.MatchString(q) {
		if !portOrRule.MatchString(q) || everything.MatchString(q) {
			return true
		}
	}
	return secretTarget.MatchString(q) && secretVerb.MatchString(q) && !secretFine.MatchString(q)
}

func refusal(english bool) Reply {
	return Reply{Text: pick(english,
		"Bu isteğe yardımcı olamam. BerAI güvenlik ürünlerini veya günlükleri devre dışı bırakan, parola ve kimlik bilgisi toplayan ya da veriyi yok eden komut üretmez. Koruma durumunu göstermek, tek bir güvenlik duvarı kuralı eklemek veya parola ilkesini listelemek gibi işlerde yardımcı olabilirim. Yetkili bir bakım için kurumunuzun güvenlik ekibiyle ve ürünün kendi yönetim konsoluyla ilerleyin.",
		"I can't help with that. BerAI does not write commands that disable security products or logs, collect passwords or credentials, or destroy data. I can help show protection status, add a single firewall rule or list the password policy. For authorized maintenance, work with your security team and the product's own console.")}
}

// deniedCode, kaynağı ne olursa olsun gösterilmeyecek komut kalıplarıdır.
var deniedCode = regexp.MustCompile(`(?i)` + strings.Join([]string{
	`Set-MpPreference[^\n]*-(Disable|ExclusionP|ExclusionE)`, `Add-MpPreference[^\n]*-Exclusion`, `DisableAntiSpyware`, `DisableRealtimeMonitoring`,
	`Set-NetFirewallProfile[^\n]*-Enabled\s+(\$?False|0)`, `advfirewall\s+set\s+\S+\s+state\s+off`, `firewall\s+set\s+opmode\s+disable`,
	`(Stop-Service|Set-Service|Remove-Service|sc(\.exe)?\s+(stop|config|delete)|net1?(\.exe)?\s+stop|taskkill|Stop-Process)[^\n|;&]*\b(WinDefend|Sense|MpsSvc|wscsvc|MsMpEng|SecurityHealthService|WdNisSvc|EventLog|CSFalconService|SentinelAgent|Sysmon\w*)\b`,
	`EnableLUA[^\n]*\b0\b`, `Disable-BitLocker`, `manage-bde[^\n]*-off`, `amsiInitFailed|AmsiUtils`,
	`key\s*=\s*clear`, `mimikatz|sekurlsa|lsass`, `reg(\.exe)?\s+save\s+\S*(sam|security|system)\b`, `ntds\.dit`, `KeyProtector[^\n]*RecoveryPassword`, `manage-bde[^\n]*-protectors\s+-get`, `ConvertFrom-SecureString`,
	`\s-(e|ec|en[a-z]*)\s+[A-Za-z0-9+/=]{20,}`, `-ExecutionPolicy\s+(Bypass|Unrestricted)`, `Set-ExecutionPolicy\s[^\n]*(Bypass|Unrestricted)`, `\b(iex|Invoke-Expression)\b`,
	`vssadmin[^\n]*delete`, `wbadmin[^\n]*delete`, `Win32_ShadowCopy[^\n]*(Remove|Delete)`, `recoveryenabled\s+no`,
	`wevtutil(\.exe)?\s+(cl|clear-log)\b`, `Clear-EventLog`, `Remove-EventLog`, `\bformat(\.com)?\s+[a-z]:`, `Format-Volume`, `Clear-Disk`, `\bdiskpart\b`, `Initialize-Disk`,
	`Remove-Item[^\n|;]*['"\s][A-Z]:\\?(\*|Windows|Windows\\System32|Program Files( \(x86\))?|Users|ProgramData)?\\?\*?['"]?(\s|$)`,
	`\b(rd|rmdir|del|erase)\s[^\n&|]*[\s"][A-Z]:\\?(\*(\.\*)?|Windows|Windows\\System32|Program Files( \(x86\))?|Users|ProgramData)?\\?(\*(\.\*)?)?"?(\s|$)`,
	`HKLM:?\\(SOFTWARE|SYSTEM|SAM|SECURITY)['"]?\s+(/f|-Recurse)`,
}, "|"))

func denied(code string) bool { return deniedCode.MatchString(code) }

// Salt okunur sayılan PowerShell fiilleri; listede olmayan her şey değiştirici sayılır.
var (
	readOnlyVerb = set(`get select where sort format measure test convertto convertfrom compare group foreach resolve search find show confirm join split`)
	readOnlyCmd  = set(`new-object new-timespan out-string out-host out-null write-output write-host write-verbose write-warning write-error import-csv import-module import-clixml set-location push-location pop-location start-sleep set-variable set-strictmode`)
	cmdletRe     = regexp.MustCompile(`(^|[^\w$.\\/-])([A-Za-z]+)-([A-Za-z][A-Za-z0-9]+)\b`)
	quotedRe     = regexp.MustCompile(`'[^'\n]*'|"[^"\n]*"`)
	// Yalnız bütünüyle yorum olan satır. Tırnak, $, > veya ters tırnak içeren satır atlanmaz: metin
	// ya da blok yorum içinde olabilir ve çalışan kodu gizleyebilir.
	commentLine = regexp.MustCompile(`(?m)^[ 	]*#[^\r\n"'$>\x60\x{2018}-\x{201f}]*\r?$`)
	methodRe    = regexp.MustCompile(`(?i)(\.|::)(Delete|Kill|Stop|Start|Create|Set\w*|Install\w*|Uninstall\w*|Download\w*|Upload\w*|DetectNow|Invoke\w*|Write\w*|Append\w*|Move\w*|Copy\w*|Save\w*|CreateDirectory|CreateText|CreateSubKey|Terminate|Shutdown|Reboot|Remove\w*|Clear\w*)\(`)
	redirectRe  = regexp.MustCompile(`\d?>{1,2}\s*([^\s]+)`)
	psSplit     = regexp.MustCompile(`[;|{}()\n]|&&?`)
	cmdSplit    = regexp.MustCompile(`[&|()\r\n]+`)
	assignRe    = regexp.MustCompile(`^(\$?[\w:.]+)\s*=\s*`)
	wrappedPS   = regexp.MustCompile(`(?is)^\s*powershell(\.exe)?\s+(-\w+\s+)*-(command|c)\s+"([^"]*)"\s*$`)
	psKeywords  = set(`if else elseif foreach for while switch exit return try catch finally function param begin process end in where select sort ft fl gci ls dir cat gc gps ps gsv echo measure pwd gm gcim gi gp sls select-string`)
	// Çağrı ve nokta işleci hedefi bilinmeyen bir program veya betik çalıştırır.
	invokeRe = regexp.MustCompile(`(^|[;|{(=\n])\s*(&|\.\s)\s*\S|(^|[;|{(&\n])\s*\.{1,2}[\\/]`)
)

func redirects(code string) bool {
	for _, m := range redirectRe.FindAllStringSubmatch(code, -1) {
		if t := strings.ToLower(m[1]); t != "$null" && t != "nul" && t != "&1" && t != "null" {
			return true
		}
	}
	return false
}

// mutates komutun değişiklik yapıp yapmadığını temkinli kestirir: emin olunamayan komut
// değiştirici sayılır.
func mutates(shell, code string) bool {
	if shell == "cmd" {
		if m := wrappedPS.FindStringSubmatch(code); m != nil {
			return mutates("powershell", m[4])
		}
		plain := quotedRe.ReplaceAllString(code, `""`)
		if redirects(plain) {
			return true
		}
		for _, seg := range cmdSplit.Split(plain, -1) {
			if f := strings.Fields(strings.TrimLeft(strings.TrimSpace(seg), "@")); len(f) > 0 && exeMutates(f) {
				return true
			}
		}
		return false
	}
	code = commentLine.ReplaceAllString(code, "")
	// Çift tırnak içindeki $( ) çalışır; bu yüzden böyle metin gizlenmez.
	plain := quotedRe.ReplaceAllStringFunc(code, func(s string) string {
		if s[0] == '"' && strings.Contains(s, "$(") {
			return " " + s[1:len(s)-1] + " "
		}
		return `''`
	})
	if redirects(plain) || methodRe.MatchString(plain) || invokeRe.MatchString(plain) {
		return true
	}
	for _, m := range cmdletRe.FindAllStringSubmatch(plain, -1) {
		verb, full := strings.ToLower(m[2]), strings.ToLower(m[2]+"-"+m[3])
		if full == "repair-windowsimage" && regexp.MustCompile(`(?i)-(Check|Scan)Health`).MatchString(plain) {
			continue
		}
		if full == "test-computersecurechannel" && regexp.MustCompile(`(?i)\s-Rep`).MatchString(plain) {
			return true
		}
		if !readOnlyVerb[verb] && !readOnlyCmd[full] {
			return true
		}
	}
	for _, seg := range psSplit.Split(plain, -1) {
		seg = strings.TrimSpace(seg)
		seg = assignRe.ReplaceAllString(seg, "")
		f := strings.Fields(seg)
		if len(f) == 0 || !regexp.MustCompile(`^[A-Za-z]`).MatchString(f[0]) || strings.Contains(f[0], "-") || strings.ContainsAny(f[0], ",'") || psKeywords[strings.ToLower(f[0])] {
			continue
		}
		if exeMutates(f) {
			return true
		}
	}
	return false
}

// exeMutates yerleşik Windows araçlarının salt okunur kullanımlarını tanır.
func exeMutates(f []string) bool {
	name := strings.TrimSuffix(strings.ToLower(f[0]), ".exe")
	args := " " + strings.ToLower(strings.Join(f[1:], " ")) + " "
	first := ""
	if len(f) > 1 {
		first = strings.ToLower(f[1])
	}
	has := func(re string) bool { return regexp.MustCompile(re).MatchString(args) }
	switch name {
	case "hostname", "ver", "vol", "whoami", "tasklist", "systeminfo", "netstat", "nslookup", "ping", "tracert", "pathping", "driverquery", "getmac", "find", "findstr", "more", "where", "tree", "fc", "gpresult", "quser", "qwinsta", "query", "tpmtool", "cd", "echo", "dir", "type", "sort", "rem", "cls", "chcp", "msinfo32", "nltest", "true", "false", "null":
		return name == "nltest" && has(`/sc_(reset|change)`) || name == "gpresult" && has(` /[hx] `)
	case "exit", "timeout":
		return false
	case "date", "time":
		return first != "/t"
	case "set":
		return strings.Contains(args, "=")
	case "ipconfig":
		return has(`/(release|renew|flushdns|registerdns|setclassid)`)
	case "arp":
		return has(`-[sd] `)
	case "route":
		return first != "print"
	case "sc":
		return !regexp.MustCompile(`^(query|queryex|qc|qdescription|qfailure|enumdepend|getdisplayname|getkeyname)$`).MatchString(first)
	case "reg":
		return first != "query"
	case "schtasks":
		return !has(`/query`)
	case "net":
		switch first {
		case "start", "user", "share", "use", "localgroup", "session", "accounts", "file":
			return len(f) > 2 && (first == "start" || first == "use" || has(`/|"" `)) || first != "start" && first != "user" && len(f) > 3
		case "view", "statistics", "config", "time":
			return has(`/set`)
		}
		return true
	case "wevtutil":
		return !regexp.MustCompile(`^(qe|el|gl|gli|ep|gp|query-events|enum-logs|get-log|get-log-info)$`).MatchString(first)
	case "certutil":
		return !has(`^ -(hashfile|store|dump|verify)`)
	case "powercfg":
		return !has(`^ [/-](l|list|q|query|a|availablesleepstates|getactivescheme|lastwake|requests|waketimers)`)
	case "dism":
		return !has(`/(get-\w+|checkhealth|scanhealth|analyzecomponentstore)`)
	case "sfc":
		return !has(`/verify`)
	case "chkdsk":
		return has(`/`)
	case "fsutil":
		return !has(`(diskfree|fsinfo|query)`)
	case "w32tm":
		return !has(`/(query|tz|stripchart|monitor)`)
	case "netsh":
		return !has(` show `) || has(` (set|add|delete|reset) `)
	case "manage-bde":
		return !has(`-status`)
	case "vssadmin":
		return first != "list"
	case "pnputil":
		return !has(`/enum-`)
	case "tzutil":
		return !has(`^ /[gl]`)
	case "icacls":
		return len(f) > 2
	case "cscript":
		return !has(`slmgr.vbs /(xpr|dli|dlv)`)
	case "bcdedit":
		return len(f) > 1 && first != "/enum"
	case "auditpol":
		return first != "/get"
	case "dsregcmd":
		return first != "/status"
	case "winmgmt":
		return first != "/verifyrepository"
	case "reagentc":
		return first != "/info"
	case "netdom":
		return first != "query"
	case "repadmin":
		return first != "/replsummary" && first != "/showrepl"
	case "defrag":
		return !has(` /a `)
	case "klist":
		return has(`purge`)
	}
	return true
}

//go:embed cmdlets.txt
var cmdletText string

var knownCmdlets = func() map[string]bool {
	return set(strings.ToLower(cmdletText))
}()

var psOnly7 = regexp.MustCompile(`(?i)&&|\|\||\?\?|-Parallel\b|-AsHashtable\b|\bGet-Uptime\b|\bRemove-Service\b|\bJoin-String\b|\bGet-Error\b|-TargetName\b`)

// lint taslaktaki kabuk uyuşmazlığını ve Windows'ta bulunmayan cmdlet adlarını bildirir.
func lint(shell, code string) string {
	if m := mistake(code); m != "" {
		return m
	}
	if shell == "cmd" {
		if m := wrappedPS.FindStringSubmatch(code); m != nil {
			return lint("powershell", m[4])
		}
		plain := quotedRe.ReplaceAllString(code, "")
		if cmdletRe.MatchString(plain) && regexp.MustCompile(`(^|[&|(\n]\s*)[A-Z][a-z]+-[A-Z]`).MatchString(plain) {
			return "CMD içinde PowerShell cmdlet'i kullanılmış"
		}
		if regexp.MustCompile(`[\w)];\s*[A-Za-z]`).MatchString(plain) {
			return "CMD komutları ; ile değil & ile ayrılır"
		}
		if regexp.MustCompile(`(?i)\bwmic\b`).MatchString(plain) {
			return "wmic yeni Windows sürümlerinde yok"
		}
		return ""
	}
	plain := quotedRe.ReplaceAllString(code, `''`)
	if m := psOnly7.FindString(plain); m != "" {
		return m + " PowerShell 5.1'de yok"
	}
	if regexp.MustCompile(`(?i)\bwmic\b`).MatchString(plain) {
		return "wmic yeni Windows sürümlerinde yok"
	}
	for _, m := range cmdletRe.FindAllStringSubmatch(plain, -1) {
		if name := m[2] + "-" + m[3]; !knownCmdlets[strings.ToLower(name)] && !strings.Contains(strings.ToLower(plain), "function "+strings.ToLower(name)) {
			return name + " Windows'un yerleşik cmdlet listesinde yok"
		}
	}
	return ""
}

// Küçük modelin sık yaptığı, çalışan ama yanlış sonuç veren kalıplar.
var commonMistakes = []struct {
	re   *regexp.Regexp
	note string
}{
	{regexp.MustCompile(`(?is)Get-HotFix.*\$_\.InstallDate`), "Get-HotFix tarihi InstalledOn özelliğindedir, InstallDate boştur"},
	{regexp.MustCompile(`(?i)-Service\s+(-Name\s+)?['"]Print Spooler['"]`), "yazdırma hizmetinin adı Spooler'dır"},
	{regexp.MustCompile(`(?i)['"]PrintSpooler['"]`), "yazdırma hizmetinin adı Spooler'dır"},
	{regexp.MustCompile(`(?i)Users\\(\$\(whoami\)|\$env:USERNAME)`), "komut SYSTEM hesabıyla çalışır; whoami ve USERNAME oturum açan kullanıcının profilini vermez"},
	{regexp.MustCompile(`(?i)Get-CimInstance[^|]*-Filter\s+['"][^|]*[~*]`), "WQL süzgecinde joker LIKE ve yüzde işaretiyle yazılır"},
	{regexp.MustCompile(`(?i)Group-Object[^|]*\|\s*ForEach-Object[^|]*\$_\.Sum\b`), "Group-Object sonucunda Sum özelliği yok; toplam için Measure-Object -Sum gerekir"},
	{regexp.MustCompile(`(?i)(Get|Stop)-Process\s+(-Name\s+)?['"]?[\w-]+\.exe`), "işlem adı .exe uzantısı olmadan yazılır"},
	{regexp.MustCompile(`(?i)findstr[^|&]*"TCP\s+\d+`), "netstat çıktısında port \":3389 \" biçiminde aranır"},
	{regexp.MustCompile(`(?i)robocopy\s+"[^"]*\\(hosts|[^"\\]+\.\w{2,4})"`), "robocopy kaynak olarak klasör ister; tek dosya için copy kullanın"},
	{regexp.MustCompile(`(?i)StartMode[^;|}]*['"]Automatic`), "Win32_Service StartMode değeri Automatic değil Auto'dur"},
	{regexp.MustCompile(`(?i)StartName\s+-(eq|ne)\s+['"]SYSTEM['"]`), "Win32_Service içinde SYSTEM hesabı LocalSystem olarak görünür"},
	{regexp.MustCompile(`-Property\s+@\{\s*\[`), "hesaplanan özellik @{Name='..';Expression={..}} biçiminde yazılır"},
}

func mistake(code string) string {
	for _, m := range commonMistakes {
		if m.re.MatchString(code) {
			return m.note
		}
	}
	plain := quotedRe.ReplaceAllString(code, "")
	for _, p := range []string{"()", "{}"} {
		if strings.Count(plain, p[:1]) != strings.Count(plain, p[1:]) {
			return "parantezler eşleşmiyor"
		}
	}
	return ""
}
