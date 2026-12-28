package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/BerkayAtag/BerOps/server/internal/catalog"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const sha = "6DC822569E777D9A3ECD5FFCBC22B55600AF87E6C5D9810A64E8566CF5A4AF9F"

func TestWinget(t *testing.T) {
	repo := t.TempDir()
	pkg := func(v, installer string) {
		dir := filepath.Join(repo, "manifests/o/Ornek/Uygulama", v)
		write(t, filepath.Join(dir, "Ornek.Uygulama.yaml"), "PackageIdentifier: Ornek.Uygulama\nPackageVersion: "+v+"\nDefaultLocale: tr-TR\n")
		write(t, filepath.Join(dir, "Ornek.Uygulama.locale.tr-TR.yaml"), "PackageIdentifier: Ornek.Uygulama\nPackageName: Örnek\nPublisher: Örnek A.Ş.\n")
		write(t, filepath.Join(dir, "Ornek.Uygulama.installer.yaml"), "PackageIdentifier: Ornek.Uygulama\nPackageVersion: "+v+"\n"+installer)
	}
	pkg("1.9.0", "InstallerType: msi\nInstallers:\n- Architecture: x64\n  InstallerUrl: https://x.example/a.msi\n  InstallerSha256: "+sha+"\n")
	pkg("1.10.0", `InstallerType: nullsoft
Scope: machine
AppsAndFeaturesEntries:
- DisplayName: Örnek 1.10
  DisplayVersion: 1.10.0.5
Installers:
- Architecture: x64
  InstallerUrl: https://x.example/a.exe
  InstallerSha256: `+sha+`
- Architecture: x64
  InstallerType: wix
  InstallerUrl: https://x.example/a.msi
  InstallerSha256: `+sha+`
- Architecture: x64
  Scope: user
  InstallerUrl: https://x.example/kullanici.exe
  InstallerSha256: `+sha+"\n")
	write(t, filepath.Join(repo, "manifests/o/Ornek/Tasinabilir/1.0/Ornek.Tasinabilir.yaml"),
		"PackageIdentifier: Ornek.Tasinabilir\nPackageVersion: 1.0\nPackageName: T\nInstallerType: portable\nInstallers:\n- Architecture: x64\n  InstallerUrl: https://x.example/t.exe\n  InstallerSha256: "+sha+"\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git: %v %s", err, out)
		}
	}
	list, err := Winget(repo, t.Logf)
	if err != nil || len(list) != 1 {
		t.Fatalf("kayıtlar = %v, %v", list, err)
	}
	e := list[0]
	if e.ID != "winget:Ornek.Uygulama" || e.Version != "1.10.0" || e.InstalledVersion != "1.10.0.5" || e.Name != "Örnek" || len(e.Installers) != 2 {
		t.Fatalf("kayıt = %+v", e)
	}
	if e.Installers[0].Type != catalog.TypeMSI || e.Installers[1].Type != catalog.TypeNSIS {
		t.Errorf("her aileden bir yükleyici olmalı: %+v", e.Installers)
	}
}

func TestCasks(t *testing.T) {
	list, err := Casks([]byte(`[
 {"token":"firefox","name":["Mozilla Firefox"],"desc":"Web browser","url":"https://x.example/Firefox%20133.0.dmg","url_specs":{},"version":"133.0","sha256":"`+
		"6dc822569e777d9a3ecd5ffcbc22b55600af87e6c5d9810a64e8566cf5a4af9f"+`",
  "artifacts":[{"uninstall":[{"quit":"org.mozilla.firefox"}]},{"app":["Firefox.app"]},{"zap":[{"trash":["~/x"]}]}],"variations":{}},
 {"token":"cift","name":["Çift"],"url":"https://x.example/arm.zip","version":"2.0,99","sha256":"no_check","artifacts":[{"app":["Çift.app"]}],
  "variations":{"sequoia":{"url":"https://x.example/intel.zip"},"x86_64_linux":{"url":"https://x.example/l"}}},
 {"token":"eski","url":"https://x.example/a.dmg","version":"1","sha256":"no_check","disabled":true,"artifacts":[{"app":["A.app"]}]},
 {"token":"secimli","url":"https://x.example/a.pkg","version":"1.0","sha256":"no_check","artifacts":[{"pkg":["a.pkg",{"choices":[]}]}]},
 {"token":"betikli","url":"https://x.example/a.dmg","version":"1.0","sha256":"no_check","artifacts":[{"installer":[{"manual":"x"}]}]}
]`), t.Logf)
	if err != nil || len(list) != 2 {
		t.Fatalf("cask'ler = %+v, %v", list, err)
	}
	if e := list[0]; e.Installers[0].Arch != catalog.ArchAny || e.Installers[0].Type != catalog.TypeMacDMG || e.BundleIDs[0] != "org.mozilla.firefox" {
		t.Errorf("firefox = %+v", e)
	}
	if e := list[1]; e.Version != "2.0" || len(e.Installers) != 2 || e.Installers[1].Arch != catalog.ArchX64 || e.Installers[0].SHA256 != "" {
		t.Errorf("çift mimarili = %+v", e)
	}
}
