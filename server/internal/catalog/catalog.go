// Package catalog, hazır paket kataloğudur: Windows için winget-pkgs, macOS için Homebrew
// cask topluluk depolarından üretilen, satıcının kendi indirme adresini, SHA-256 özetini ve
// sessiz kurulum bilgisini taşıyan kayıtlar. Dosyaların kendisi katalogda yoktur; sunucu
// gerektiğinde satıcıdan indirir, doğrular ve paket kütüphanesine ekler.
package catalog

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Schema, katalog dosyasının biçim sürümüdür.
const Schema = 1

// MaxFileBytes, sıkıştırılmış katalog dosyasının kabul edilen en büyük boyutudur.
const MaxFileBytes = 64 << 20

// File, katalog dosyasıdır (katalog.json.gz).
type File struct {
	Schema    int               `json:"schema"`
	Generated time.Time         `json:"generated"`
	Sources   map[string]string `json:"sources"`
	Entries   []*Entry          `json:"entries"`
}

// Entry, bir uygulamanın en güncel sürümüdür.
type Entry struct {
	ID          string `json:"id"` // winget:Mozilla.Firefox, cask:firefox
	Platform    string `json:"platform"`
	Name        string `json:"name"`
	Publisher   string `json:"publisher,omitempty"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	License     string `json:"license,omitempty"`
	// Names, uygulamanın makinede görünen adlarıdır (Programlar ve Özellikler / .app adı).
	Names []string `json:"names,omitempty"`
	// ProductCodes, MSI ürün kodlarıdır; BundleIDs, macOS paket kimlikleridir.
	ProductCodes []string `json:"product_codes,omitempty"`
	BundleIDs    []string `json:"bundle_ids,omitempty"`
	// InstalledVersion, makinede görünen sürüm katalog sürümünden farklıysa doludur.
	InstalledVersion string      `json:"installed_version,omitempty"`
	Installers       []Installer `json:"installers"`
	Dependencies     []string    `json:"dependencies,omitempty"`
	// ManualOnly doluysa otomatik güncellenmez; değer nedendir (uninstall_previous, variants).
	ManualOnly string `json:"manual_only,omitempty"`
	Featured   bool   `json:"featured,omitempty"`
}

// Yükleyici türleri. Kurulum komutu türden üretilir (Package).
const (
	TypeMSI     = "msi"
	TypeBurn    = "burn"
	TypeNSIS    = "nullsoft"
	TypeInno    = "inno"
	TypeEXE     = "exe"
	TypeMSIX    = "msix"
	TypeMacPKG  = "mac_pkg" // doğrudan .pkg
	TypeMacDMG  = "mac_dmg" // .dmg içinde .app veya .pkg
	TypeMacZIP  = "mac_zip" // .zip içinde .app veya .pkg
	ArchX64     = "x64"     // Windows x64 / Intel Mac
	ArchARM64   = "arm64"   // Apple Silicon
	ArchAny     = "any"     // mimariden bağımsız veya universal
	ArchX86     = "x86"     // 32 bit Windows (x64 makinede de çalışır)
	maxSwitches = 1000
)

// Installer, bir mimari için yükleyicidir.
type Installer struct {
	Arch string `json:"arch"`
	Type string `json:"type"`
	URL  string `json:"url"`
	// SHA256 boşsa kaynak sabit özet yayımlamıyordur (macOS'ta "no_check"); bu durumda dosya
	// hedef makinede Apple imzası ve onayı (Gatekeeper) doğrulanarak kurulur.
	SHA256   string `json:"sha256,omitempty"`
	Switches string `json:"switches,omitempty"`
	// Machine true ise yükleyicinin makine geneli kurulum yaptığı bilinir.
	Machine      bool    `json:"machine,omitempty"`
	SuccessCodes []int32 `json:"success_codes,omitempty"`
	// Artifact, macOS'ta arşivden kurulacak .app veya .pkg adıdır.
	Artifact string `json:"artifact,omitempty"`
}

// Read, sıkıştırılmış katalogu okur ve doğrular. Geçersiz kayıtlar atlanır.
func Read(r io.Reader) (*File, error) {
	zr, err := gzip.NewReader(io.LimitReader(r, MaxFileBytes))
	if err != nil {
		return nil, fmt.Errorf("katalog açılamadı: %w", err)
	}
	defer zr.Close()
	var f File
	if err := json.NewDecoder(io.LimitReader(zr, 1<<30)).Decode(&f); err != nil {
		return nil, fmt.Errorf("katalog okunamadı: %w", err)
	}
	if f.Schema != Schema {
		return nil, fmt.Errorf("katalog biçimi desteklenmiyor (%d); sunucuyu güncelleyin", f.Schema)
	}
	seen := map[string]bool{}
	f.Entries = slices.DeleteFunc(f.Entries, func(e *Entry) bool {
		if e == nil || seen[e.ID] || e.Validate() != nil {
			return true
		}
		seen[e.ID] = true
		return false
	})
	if len(f.Entries) == 0 {
		return nil, errors.New("katalogda geçerli kayıt yok")
	}
	return &f, nil
}

// Write, katalogu sıkıştırarak yazar.
func Write(w io.Writer, f *File) error {
	zw, _ := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err := json.NewEncoder(zw).Encode(f); err != nil {
		return err
	}
	return zw.Close()
}

var (
	idRe    = regexp.MustCompile(`^(winget|cask):[A-Za-z0-9][A-Za-z0-9.+@_-]{0,200}$`)
	shaRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	artPath = regexp.MustCompile(`^([^/'"\\$` + "`" + `\x00-\x1f]{1,200}/){0,4}[^/'"\\$` + "`" + `\x00-\x1f]{1,200}\.(app|pkg|mpkg)$`)
	// switchRe, kabuk işleci içeren anahtarları reddeder: anahtarlar SYSTEM olarak çalışan bir
	// komut satırına eklenir.
	badSwitch = regexp.MustCompile("[&|<>^%\r\n\x00`]")
	codeRe    = regexp.MustCompile(`^\{[0-9A-Fa-f-]{36}\}$`)
)

// SafeSwitches, yükleyici anahtarlarının komut satırına eklenebilir olduğunu denetler.
func SafeSwitches(s string) bool { return len(s) <= maxSwitches && !badSwitch.MatchString(s) }

// SafeArtifact, macOS arşiv içi yolunun kabuk betiğinde güvenle kullanılabildiğini denetler.
func SafeArtifact(s string) bool {
	return artPath.MatchString(s) && !strings.Contains("/"+s+"/", "/../") && !strings.HasPrefix(s, "-")
}

// Validate, kaydın güvenle kullanılabilir olduğunu denetler.
func (e *Entry) Validate() error {
	if !idRe.MatchString(e.ID) || e.Name == "" || e.Version == "" || len(e.Name) > 200 || len(e.Version) > 100 {
		return errors.New("kimlik, ad veya sürüm geçersiz")
	}
	if e.Platform != protocol.PlatformWindows && e.Platform != protocol.PlatformDarwin {
		return errors.New("platform geçersiz")
	}
	if len(e.Installers) == 0 {
		return errors.New("yükleyici yok")
	}
	for _, in := range e.Installers {
		if err := in.validate(e.Platform); err != nil {
			return err
		}
	}
	return nil
}

func (in Installer) validate(platform string) error {
	https := strings.HasPrefix(in.URL, "https://")
	if len(in.URL) > 2000 || (!https && !strings.HasPrefix(in.URL, "http://")) {
		return errors.New("indirme adresi geçersiz")
	}
	if !SafeSwitches(in.Switches) {
		return errors.New("kurulum anahtarı güvenli değil")
	}
	switch in.Type {
	case TypeMSI, TypeBurn, TypeNSIS, TypeInno, TypeEXE, TypeMSIX:
		if platform != protocol.PlatformWindows || !shaRe.MatchString(in.SHA256) {
			return errors.New("Windows yükleyicisi SHA-256 özeti gerektirir")
		}
		if in.Type == TypeEXE && strings.TrimSpace(in.Switches) == "" {
			return errors.New("sessiz kurulum anahtarı bilinmiyor")
		}
	case TypeMacPKG, TypeMacDMG, TypeMacZIP:
		if platform != protocol.PlatformDarwin || (in.SHA256 != "" && !shaRe.MatchString(in.SHA256)) || (in.SHA256 == "" && !https) {
			return errors.New("macOS yükleyicisi geçersiz")
		}
		if in.Type != TypeMacPKG && !SafeArtifact(in.Artifact) {
			return errors.New("arşiv içeriği geçersiz")
		}
	default:
		return fmt.Errorf("bilinmeyen yükleyici türü: %s", in.Type)
	}
	return nil
}

// DetectedVersion, kurulumdan sonra envanterde görünmesi beklenen sürümdür.
func (e *Entry) DetectedVersion() string { return cmp.Or(e.InstalledVersion, e.Version) }

// Yükleyici aileleri.
const (
	FamilyMSI   = "msi"
	FamilyOther = "other"
)

// Family, yükleyicinin Programlar ve Özellikler'e MSI ürün koduyla mı kaydolduğunu belirtir.
func (in Installer) Family() string {
	if in.Type == TypeMSI {
		return FamilyMSI
	}
	return FamilyOther
}

// Target, yükleyici seçiminde kullanılan makine ve (güncellemede) kurulu uygulama bilgisidir.
type Target struct {
	GOARCH  string // amd64, arm64, 386
	AppArch string // kurulu uygulamanın mimarisi (x86 ise 32 bit yükleyici yeğlenir)
	Family  string // kurulu uygulamanın yükleyici ailesi; boşsa fark etmez
}

// Choose, hedefe uygun yükleyiciyi seçer. sameFamily, kurulu uygulamayla aynı aileden bir
// yükleyici bulunduğunu belirtir.
func (e *Entry) Choose(t Target) (in Installer, sameFamily, ok bool) {
	var order []string
	switch {
	case e.Platform == protocol.PlatformDarwin && t.GOARCH == "arm64":
		order = []string{ArchARM64, ArchAny, ArchX64}
	case e.Platform == protocol.PlatformDarwin:
		order = []string{ArchX64, ArchAny}
	case t.AppArch == "x86":
		order = []string{ArchX86, ArchAny, ArchX64}
	case t.GOARCH == "arm64":
		order = []string{ArchARM64, ArchX64, ArchAny, ArchX86}
	case t.GOARCH == "386":
		order = []string{ArchX86, ArchAny}
	default:
		order = []string{ArchX64, ArchAny, ArchX86}
	}
	for _, strict := range []bool{true, false} {
		for _, a := range order {
			for _, in := range e.Installers {
				if in.Arch == a && (!strict || t.Family == "" || in.Family() == t.Family) {
					return in, strict, true
				}
			}
		}
	}
	return Installer{}, false, false
}
