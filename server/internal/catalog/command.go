package catalog

import (
	"fmt"
	"path"
	"strings"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Command, yükleyicinin kütüphane paketine karşılık gelen kurulum tanımıdır.
type Command struct {
	Installer    string
	Shell        string
	Command      string
	SuccessCodes []int32
}

// powershell'de tek tırnaklı metin.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// InstallCommand, yükleyici türünden sessiz kurulum komutunu üretir. {file}, ajanın indirdiği
// dosyanın yoludur.
func (in Installer) InstallCommand() (Command, error) {
	codes := func(def ...int32) []int32 {
		for _, c := range in.SuccessCodes {
			dup := false
			for _, d := range def {
				dup = dup || d == c
			}
			if !dup && len(def) < 20 {
				def = append(def, c)
			}
		}
		return def
	}
	sw := func(base string) string { return strings.TrimSpace(base + " " + in.Switches) }
	// start /wait, GUI alt sistemli yükleyicilerin bitmesini bekler ve çıkış kodunu taşır.
	run := func(args string) string {
		return "start \"\" /wait \"{file}\" " + args + "\r\nexit /b %ERRORLEVEL%"
	}
	switch in.Type {
	case TypeMSI:
		args := in.Switches
		if !strings.Contains(strings.ToLower(args), "/q") {
			args = strings.TrimSpace("/qn " + args)
		}
		if !strings.Contains(strings.ToLower(args), "/norestart") {
			args += " /norestart"
		}
		return Command{protocol.InstallerMSI, protocol.ShellCmd, `msiexec.exe /i "{file}" ` + args, codes(0, 3010, 1641)}, nil
	case TypeBurn:
		return Command{protocol.InstallerEXE, protocol.ShellCmd, run(sw("/quiet /norestart")), codes(0, 3010, 1641)}, nil
	case TypeNSIS:
		return Command{protocol.InstallerEXE, protocol.ShellCmd, run(withDefault(in.Switches, "/S")), codes(0, 3010)}, nil
	case TypeInno:
		return Command{protocol.InstallerEXE, protocol.ShellCmd, run(withDefault(in.Switches, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-")), codes(0, 3010)}, nil
	case TypeEXE:
		return Command{protocol.InstallerEXE, protocol.ShellCmd, run(in.Switches), codes(0, 3010, 1641)}, nil
	case TypeMSIX:
		// Tüm kullanıcılar için sağlanır; açık oturumlarda bir sonraki girişte güncellenir.
		return Command{protocol.InstallerFile, protocol.ShellPowerShell,
			"$ErrorActionPreference = 'Stop'\r\nAdd-AppxProvisionedPackage -Online -PackagePath \"{file}\" -SkipLicense | Out-Null\r\nexit 0", codes(0, 3010)}, nil
	case TypeMacPKG:
		return Command{protocol.InstallerPKG, protocol.ShellSh, macVerifyPKG + `verify_pkg "{file}"
/usr/sbin/installer -pkg "{file}" -target /`, codes(0)}, nil
	case TypeMacDMG, TypeMacZIP:
		if !SafeArtifact(in.Artifact) {
			return Command{}, fmt.Errorf("arşiv içeriği geçersiz: %q", in.Artifact)
		}
		// Arşivin içeriği betikte doğrulanıp kurulur; ajan imajı kendisi açmaz.
		return Command{protocol.InstallerFile, protocol.ShellSh, macArchive(in.Type, in.Artifact), codes(0)}, nil
	}
	return Command{}, fmt.Errorf("bilinmeyen yükleyici türü: %s", in.Type)
}

// withDefault, verilmeyen varsayılan anahtarları başa ekler (büyük/küçük harf duyarsız).
func withDefault(switches string, def ...string) string {
	have := " " + strings.ToLower(switches) + " "
	out := make([]string, 0, len(def)+1)
	for _, d := range def {
		if !strings.Contains(have, " "+strings.ToLower(d)+" ") {
			out = append(out, d)
		}
	}
	return strings.TrimSpace(strings.Join(append(out, switches), " "))
}

// macVerifyPKG, paketin Apple'ın onayladığı bir geliştirici tarafından imzalandığını doğrular.
const macVerifyPKG = `set -eu
verify_pkg() {
	if ! /usr/sbin/spctl --assess --type install -vv "$1" 2>&1; then
		echo "Paketin Apple imzası veya onayı doğrulanamadı; kurulum yapılmadı." >&2
		exit 90
	fi
}
`

// macArchive, .dmg veya .zip içindeki .app/.pkg'yi doğrulayıp kuran betiği üretir. .app önce
// yanına kopyalanır, sonra yer değiştirir; kopyalama yarıda kalırsa eski sürüm bozulmaz.
func macArchive(typ, artifact string) string {
	var b strings.Builder
	b.WriteString(macVerifyPKG)
	b.WriteString(`WORK=$(/usr/bin/mktemp -d /private/tmp/berops.XXXXXX)
cleanup() {
	/usr/bin/hdiutil detach "$WORK/m" -force >/dev/null 2>&1 || true
	/bin/rm -rf "$WORK"
}
trap cleanup EXIT
mkdir "$WORK/m"
`)
	if typ == TypeMacDMG {
		// Lisans sözleşmeli imajlar onay ister; yanıt otomatik verilir.
		b.WriteString("/usr/bin/yes | /usr/bin/hdiutil attach -nobrowse -readonly -noautoopen -mountpoint \"$WORK/m\" \"{file}\" >/dev/null\n")
	} else {
		b.WriteString("/usr/bin/ditto -x -k \"{file}\" \"$WORK/m\"\n")
	}
	fmt.Fprintf(&b, "SRC=\"$WORK/m/\"'%s'\n", artifact)
	b.WriteString(`[ -e "$SRC" ] || { echo "Arşivde beklenen dosya yok: $SRC" >&2; exit 91; }
`)
	if !strings.HasSuffix(artifact, ".app") {
		b.WriteString("verify_pkg \"$SRC\"\n/usr/sbin/installer -pkg \"$SRC\" -target /\n")
		return b.String()
	}
	fmt.Fprintf(&b, "NAME='%s'\n", path.Base(artifact))
	b.WriteString(`if ! /usr/sbin/spctl --assess --type execute -vv "$SRC" 2>&1; then
	echo "Uygulamanın Apple imzası veya onayı doğrulanamadı; kurulum yapılmadı." >&2
	exit 90
fi
NEW="/Applications/.berops-yeni-$$.app"
OLD="/Applications/.berops-eski-$$.app"
/bin/rm -rf "$NEW" "$OLD"
/usr/bin/ditto "$SRC" "$NEW"
/usr/sbin/chown -R root:admin "$NEW"
if [ -e "/Applications/$NAME" ]; then /bin/mv "/Applications/$NAME" "$OLD"; fi
if ! /bin/mv "$NEW" "/Applications/$NAME"; then
	[ -e "$OLD" ] && /bin/mv "$OLD" "/Applications/$NAME"
	exit 92
fi
/bin/rm -rf "$OLD"
echo "Kuruldu: /Applications/$NAME"
`)
	return b.String()
}

// MSUpdateCommand, sunucunun Microsoft Update Kataloğu'ndan indirdiği güncellemeyi kuran
// komuttur. Dosyanın Microsoft imzası hedef makinede yeniden doğrulanır. .zip, birden çok
// dosyadan oluşan (denetim noktası gerektiren) güncellemedir; target içindeki asıl dosyadır.
func MSUpdateCommand(ext, target string) (Command, error) {
	const verify = `$ErrorActionPreference = 'Stop'
function Test-MicrosoftSignature([string]$path) {
  $s = Get-AuthenticodeSignature -LiteralPath $path
  if ($s.Status -ne 'Valid' -or $s.SignerCertificate.Subject -notmatch 'O=Microsoft Corporation') {
    Write-Output "Microsoft imzası doğrulanamadı: $path ($($s.Status))"
    exit 90
  }
}
function Complete-Update([int]$code) {
  Write-Output "Çıkış kodu: $code"
  switch ($code) {
    2359302 { Write-Output 'Güncelleme zaten kurulu.'; exit 0 }
    -2145124329 { Write-Output 'Güncelleme bu makineye uygun değil.'; exit 91 }
    -2146498530 { Write-Output 'Güncelleme bu makineye uygun değil.'; exit 91 }
    default { exit $code }
  }
}
$file = "{file}"
`
	ok := []int32{0, 3010, 1641}
	mk := func(body string) (Command, error) {
		return Command{protocol.InstallerFile, protocol.ShellPowerShell, verify + body, ok}, nil
	}
	switch strings.ToLower(ext) {
	case ".msu":
		return mk(`Test-MicrosoftSignature $file
$p = Start-Process -FilePath "$env:SystemRoot\System32\wusa.exe" -ArgumentList ('"{0}" /quiet /norestart' -f $file) -Wait -PassThru
Complete-Update $p.ExitCode`)
	case ".cab":
		return mk(`Test-MicrosoftSignature $file
& "$env:SystemRoot\System32\dism.exe" /Online /Add-Package "/PackagePath:$file" /Quiet /NoRestart
Complete-Update $LASTEXITCODE`)
	case ".exe":
		return mk(`Test-MicrosoftSignature $file
$p = Start-Process -FilePath $file -ArgumentList '/quiet /norestart' -Wait -PassThru
Complete-Update $p.ExitCode`)
	case ".zip":
		if target == "" || strings.ContainsAny(target, `/\'"$`+"`") {
			return Command{}, fmt.Errorf("güncelleme dosya adı geçersiz: %q", target)
		}
		return mk(`$dir = Join-Path (Split-Path -Parent $file) 'msu'
Expand-Archive -LiteralPath $file -DestinationPath $dir -Force
Get-ChildItem -LiteralPath $dir -File | ForEach-Object { Test-MicrosoftSignature $_.FullName }
$target = Join-Path $dir ` + psQuote(target) + `
& "$env:SystemRoot\System32\dism.exe" /Online /Add-Package "/PackagePath:$target" /Quiet /NoRestart
$code = $LASTEXITCODE
Remove-Item -LiteralPath $dir -Recurse -Force -ErrorAction SilentlyContinue
Complete-Update $code`)
	}
	return Command{}, fmt.Errorf("desteklenmeyen güncelleme dosyası: %s", ext)
}
