package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

func TestNormalizeName(t *testing.T) {
	for _, c := range []struct{ name, version, want string }{
		{"7-Zip 24.09 (x64)", "24.09", "7-zip"},
		{"7-Zip 23.01 (x64 edition)", "23.01.00.0", "7-zip"},
		{"Mozilla Firefox (x64 en-US)", "133.0", "mozilla firefox"},
		{"Mozilla Firefox (x64 tr)", "133.0", "mozilla firefox tr"},
		{"Mozilla Firefox ESR (x64 en-US)", "128.5.0", "mozilla firefox esr"},
		{"Python 3.11.9 (64-bit)", "3.11.9150.0", "python"},
		{"Python 3.13", "3.13.1", "python 3.13"},
		{"Git", "2.47.1", "git"},
		{"Notepad++ (64-bit x64)", "8.7.1", "notepad++"},
		{"Git version 2.47.1", "2.47.1", "git"},
	} {
		if got := NormalizeName(c.name, c.version); got != c.want {
			t.Errorf("NormalizeName(%q, %q) = %q; %q beklenirdi", c.name, c.version, got, c.want)
		}
	}
}

// Sürümle gelen gerçek katalog, sık kullanılan uygulamaları doğru kayda eşlemeli ve benzer adlı
// başka kanal veya ürünlere eşlememelidir.
func TestEmbeddedCatalogMatching(t *testing.T) {
	f, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	ix := NewIndex(f)
	if len(f.Entries) < 5000 {
		t.Fatalf("katalog beklenenden küçük: %d", len(f.Entries))
	}
	for _, c := range []struct{ name, version, pub, id, source, want string }{
		{"7-Zip 21.07 (x64)", "21.07", "Igor Pavlov", "7-Zip", "registry", "winget:7zip.7zip"},
		{"Google Chrome", "120.0.6099.109", "Google LLC", "Google Chrome", "registry", "winget:Google.Chrome"},
		{"Mozilla Firefox (x64 en-US)", "121.0", "Mozilla", "Mozilla Firefox 121.0 (x64 en-US)", "registry", "winget:Mozilla.Firefox"},
		{"Mozilla Firefox (x64 tr)", "121.0", "Mozilla", "x", "registry", "winget:Mozilla.Firefox.tr"},
		{"Mozilla Firefox ESR (x64 en-US)", "115.0", "Mozilla", "x", "registry", "winget:Mozilla.Firefox.ESR"},
		{"Notepad++ (64-bit x64)", "8.5", "Notepad++ Team", "Notepad++", "registry", "winget:Notepad++.Notepad++"},
		{"VLC media player", "3.0.16", "VideoLAN", "VLC media player", "registry", "winget:VideoLAN.VLC"},
		{"Adobe Acrobat (64-bit)", "23.001.20093", "Adobe", "{X}", "registry", "winget:Adobe.Acrobat.Reader.64-bit"},
		{"Git", "2.40.0", "The Git Development Community", "Git_is1", "registry", "winget:Git.Git"},
		{"Google Chrome", "120.0", "Sahte Yayımcı A.Ş.", "x", "registry", ""},
		{"Kurum İçi Uygulama", "1.0", "Banka", "x", "registry", ""},
		{"Google Chrome", "120.0", "Google LLC", "x", "appx", ""},
	} {
		e := ix.Match(Installed{Platform: protocol.PlatformWindows, Name: c.name, Version: c.version, Publisher: c.pub, Identifier: c.id, Source: c.source})
		got := ""
		if e != nil {
			got = e.ID
		}
		if got != c.want {
			t.Errorf("Match(%q) = %q; %q beklenirdi", c.name, got, c.want)
		}
		if e != nil && !e.Outdated(c.version) {
			t.Errorf("%q %s eski sayılmalı (katalog %s)", c.name, c.version, e.Version)
		}
	}
	if list, total := ix.Search("windows", "chrome", 5, 0); total == 0 || list[0].ID != "winget:Google.Chrome" {
		t.Errorf("arama Chrome'u başta vermeli: %+v", list)
	}
	// Katalogdaki her yükleyici için komut üretilebilmeli ve dosya yer tutucusu taşımalıdır.
	for _, e := range f.Entries {
		for _, in := range e.Installers {
			if c, err := in.InstallCommand(); err != nil || !strings.Contains(c.Command, protocol.FilePlaceholder) || !protocol.ValidShell(e.Platform, c.Shell) {
				t.Fatalf("%s: komut üretilemedi: %+v, %v", e.ID, c, err)
			}
		}
	}
}

func TestChooseInstaller(t *testing.T) {
	e := &Entry{Platform: "windows", Installers: []Installer{{Arch: ArchX64, Type: TypeMSI}, {Arch: ArchX64, Type: TypeNSIS}, {Arch: ArchX86, Type: TypeNSIS}}}
	for _, c := range []struct {
		t    Target
		want string
		same bool
	}{
		{Target{GOARCH: "amd64"}, "x64msi", true},
		{Target{GOARCH: "amd64", AppArch: "x64", Family: FamilyOther}, "x64nullsoft", true},
		{Target{GOARCH: "amd64", AppArch: "x86", Family: FamilyOther}, "x86nullsoft", true},
		{Target{GOARCH: "386"}, "x86nullsoft", true},
		{Target{GOARCH: "386", Family: FamilyMSI}, "x86nullsoft", false},
	} {
		in, same, ok := e.Choose(c.t)
		if !ok || in.Arch+in.Type != c.want || same != c.same {
			t.Errorf("Choose(%+v) = %s%s %v; %s beklenirdi", c.t, in.Arch, in.Type, same, c.want)
		}
	}
	if _, _, ok := (&Entry{Platform: "darwin", Installers: []Installer{{Arch: ArchARM64}}}).Choose(Target{GOARCH: "amd64"}); ok {
		t.Error("Intel Mac'e Apple Silicon paketi verilmemeli")
	}
}

func TestInstallCommands(t *testing.T) {
	for _, c := range []struct {
		in   Installer
		want string
	}{
		{Installer{Type: TypeMSI}, `msiexec.exe /i "{file}" /qn /norestart`},
		{Installer{Type: TypeMSI, Switches: "/quiet ALLUSERS=1"}, `msiexec.exe /i "{file}" /quiet ALLUSERS=1 /norestart`},
		{Installer{Type: TypeNSIS, Switches: "/S /PreventRebootRequired=true"}, "start \"\" /wait \"{file}\" /S /PreventRebootRequired=true\r\nexit /b %ERRORLEVEL%"},
		{Installer{Type: TypeInno, Switches: "/VERYSILENT /MERGETASKS=!runcode"}, "start \"\" /wait \"{file}\" /SUPPRESSMSGBOXES /NORESTART /SP- /VERYSILENT /MERGETASKS=!runcode\r\nexit /b %ERRORLEVEL%"},
	} {
		if got, err := c.in.InstallCommand(); err != nil || got.Command != c.want {
			t.Errorf("%s: %q, %v", c.in.Type, got.Command, err)
		}
	}
	for _, sw := range []string{"/S & calc.exe", "/S | x", "/S > c:\\x", "%TEMP%", "a\r\nb"} {
		if SafeSwitches(sw) {
			t.Errorf("anahtar reddedilmeli: %q", sw)
		}
	}
	for _, a := range []string{"../x.app", "a/../../x.pkg", "x'.app", "$(id).app", "-x.app", "x.sh"} {
		if SafeArtifact(a) {
			t.Errorf("yapıt reddedilmeli: %q", a)
		}
	}
	c, err := Installer{Type: TypeMacDMG, Artifact: "Google Chrome.app"}.InstallCommand()
	if err != nil || !strings.Contains(c.Command, "spctl --assess --type execute") {
		t.Errorf("macOS uygulaması kurulmadan önce Apple onayı doğrulanmalı: %v", err)
	}
}

func TestDownload(t *testing.T) {
	body := []byte("yükleyici")
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/yok" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	ctx, dir := context.Background(), t.TempDir()

	// Katalogdaki bir adres sunucunun iç ağını hedefleyemez.
	if _, _, _, err := NewFetcher(1<<20, false).Download(ctx, srv.URL, want, dir, nil); !errors.Is(err, errPrivateAddress) {
		t.Errorf("iç ağ adresi reddedilmeli: %v", err)
	}
	f := NewFetcher(1<<20, true)
	path, sha, size, err := f.Download(ctx, srv.URL, want, dir, nil)
	if err != nil || sha != want || size != int64(len(body)) {
		t.Fatalf("indirme: %s %d %v", sha, size, err)
	}
	_ = os.Remove(path)
	if _, _, _, err := f.Download(ctx, srv.URL, strings.Repeat("0", 64), dir, nil); !errors.Is(err, ErrHashMismatch) {
		t.Errorf("özet uyuşmazlığı reddedilmeli: %v", err)
	}
	if _, _, _, err := f.Download(ctx, srv.URL+"/yok", want, dir, nil); err == nil {
		t.Error("404 hata olmalı")
	}
	if _, _, _, err := NewFetcher(3, true).Download(ctx, srv.URL, want, dir, nil); err == nil {
		t.Error("boyut sınırı uygulanmalı")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("başarısız indirmeler geçici dosya bırakmamalı: %v", left)
	}
}

func TestMSUpdateFiles(t *testing.T) {
	page := `downloadInformation[0].files[0].url = 'https://catalog.s.download.windowsupdate.com/c/msdownload/update/software/secu/2024/12/windows11.0-kb5048667-x64_d4ad0ca69de9a02bc356757581e0e0d6960c9f93.msu';
downloadInformation[0].files[1].url = 'https://catalog.s.download.windowsupdate.com/d/x/windows11.0-kb5043080-x64_953449672073f8fb99badb4cc6d5d7849b9c83e8.msu';
downloadInformation[0].files[2].url = 'https://kotu.example/x.msu';`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/DownloadDialog.aspx" || !strings.Contains(r.FormValue("updateIDs"), "11111111-") {
			_, _ = w.Write([]byte("boş"))
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()
	m := &MSUpdate{Fetcher: NewFetcher(1<<20, true), BaseURL: srv.URL}
	files, err := m.Files(context.Background(), "11111111-2222-3333-4444-555555555555")
	if err != nil || len(files) != 3 {
		t.Fatalf("dosyalar = %v, %v", files, err)
	}
	if microsoftHost("kotu.example") || microsoftHost("windowsupdate.com.kotu.example") || !microsoftHost("catalog.s.download.windowsupdate.com") {
		t.Error("yalnızca Microsoft adresleri kabul edilmeli")
	}
	if _, err := m.Files(context.Background(), "22222222-2222-3333-4444-555555555555"); !errors.Is(err, ErrNoUpdateFile) {
		t.Errorf("dosyasız güncelleme: %v", err)
	}
	for name, want := range map[string]bool{"a/windows11.0-kb1-x64.msu": true, "a/Windows10.0-KB2-x64.cab": true,
		"a/updateplatform.amd64fre_1.exe": false, "a/mso-x-none_1.cab": false, "a/windows10.0-kb3-x64-express.cab": false} {
		if installableUpdate(name) != want {
			t.Errorf("installableUpdate(%q) = %v", name, !want)
		}
	}
	if _, err := m.Files(context.Background(), "x'; drop"); err == nil {
		t.Error("geçersiz kimlik reddedilmeli")
	}
	if _, err := MSUpdateCommand(".zip", "a'b.msu"); err == nil {
		t.Error("tırnaklı dosya adı reddedilmeli")
	}
}
