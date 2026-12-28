package build

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/cve"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// caskJSON, Homebrew'un cask API'sindeki (formulae.brew.sh/api/cask.json) alanlardır.
type caskJSON struct {
	Token      string                       `json:"token"`
	Name       []string                     `json:"name"`
	Desc       string                       `json:"desc"`
	Homepage   string                       `json:"homepage"`
	URL        string                       `json:"url"`
	URLSpecs   map[string]any               `json:"url_specs"`
	Version    string                       `json:"version"`
	SHA256     string                       `json:"sha256"`
	Artifacts  []map[string]json.RawMessage `json:"artifacts"`
	Variations map[string]struct {
		URL     *string `json:"url"`
		Version *string `json:"version"`
		SHA256  *string `json:"sha256"`
	} `json:"variations"`
	Deprecated bool `json:"deprecated"`
	Disabled   bool `json:"disabled"`
	DependsOn  struct {
		Arch []struct {
			Type string `json:"type"`
		} `json:"arch"`
	} `json:"depends_on"`
}

// Casks, cask listesinden katalog kayıtları üretir.
func Casks(data []byte, logf func(string, ...any)) ([]*catalog.Entry, error) {
	var list []caskJSON
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	logf("homebrew: %d cask", len(list))
	reasons := map[string]int{}
	var out []*catalog.Entry
	for _, c := range list {
		e, reason := caskEntry(c)
		if e == nil {
			reasons[reason]++
			continue
		}
		out = append(out, e)
	}
	for _, r := range slices.SortedFunc(mapKeys(reasons), strings.Compare) {
		logf("  atlandı: %-28s %d", r, reasons[r])
	}
	return out, nil
}

// intelRelease, Intel Mac varyasyonlarının anahtarıdır (macOS adı); "arm64_" önekliler Apple
// Silicon, "x86_64_linux" ise Linux'tur.
var intelRelease = regexp.MustCompile(`^[a-z_]+$`)

func caskEntry(c caskJSON) (*catalog.Entry, string) {
	if c.Disabled || c.Deprecated {
		return nil, "kullanımdan kalkmış"
	}
	if cve.NormalizeVersion(c.Version) == "" {
		return nil, "sürüm karşılaştırılamaz"
	}
	for k := range c.URLSpecs {
		if k != "verified" {
			return nil, "özel indirme başlığı gerekiyor"
		}
	}
	artifact, bundles, reason := caskArtifact(c.Artifacts)
	if reason != "" {
		return nil, reason
	}
	mk := func(url, sha string) (catalog.Installer, bool) {
		in := catalog.Installer{URL: url, SHA256: sha, Machine: true, Artifact: artifact}
		if sha == "no_check" {
			in.SHA256 = ""
		}
		p := strings.ToLower(strings.SplitN(url, "?", 2)[0])
		switch {
		case strings.HasSuffix(p, ".pkg"):
			in.Type, in.Artifact = catalog.TypeMacPKG, ""
		case strings.HasSuffix(p, ".zip"):
			in.Type = catalog.TypeMacZIP
		case strings.HasSuffix(p, ".dmg"):
			in.Type = catalog.TypeMacDMG
		default:
			return in, false // uzantısı belirsiz veya tar tabanlı arşivler
		}
		return in, true
	}
	e := &catalog.Entry{ID: "cask:" + c.Token, Platform: protocol.PlatformDarwin, Version: strings.SplitN(c.Version, ",", 2)[0],
		Description: clip(c.Desc, 240), Homepage: c.Homepage, BundleIDs: bundles}
	e.Name = c.Token
	if len(c.Name) > 0 {
		e.Name = c.Name[0]
	}
	if strings.HasSuffix(artifact, ".app") {
		if n := strings.TrimSuffix(path.Base(artifact), ".app"); n != e.Name {
			e.Names = []string{n}
		}
	}
	// Üst düzey değerler Apple Silicon içindir; Intel farklıysa en yeni Intel varyasyonu alınır.
	arm, ok := mk(c.URL, c.SHA256)
	if !ok {
		return nil, "arşiv türü desteklenmiyor"
	}
	intelOnly := len(c.DependsOn.Arch) > 0 && !slices.ContainsFunc(c.DependsOn.Arch, func(a struct {
		Type string `json:"type"`
	}) bool {
		return a.Type == "arm"
	})
	armOnly := len(c.DependsOn.Arch) == 1 && c.DependsOn.Arch[0].Type == "arm"
	intelURL, intelSHA := "", ""
	for _, rel := range []string{"tahoe", "sequoia", "sonoma", "ventura", "monterey"} {
		if v, ok := c.Variations[rel]; ok && intelRelease.MatchString(rel) && (v.Version == nil || *v.Version == c.Version) {
			u, s := c.URL, c.SHA256
			if v.URL != nil {
				u = *v.URL
			}
			if v.SHA256 != nil {
				s = *v.SHA256
			}
			if u != c.URL || s != c.SHA256 {
				intelURL, intelSHA = u, s
			}
			break
		}
	}
	switch {
	case armOnly:
		arm.Arch = catalog.ArchARM64
		e.Installers = []catalog.Installer{arm}
	case intelURL != "":
		arm.Arch = catalog.ArchARM64
		e.Installers = []catalog.Installer{arm}
		if in, ok := mk(intelURL, intelSHA); ok {
			in.Arch = catalog.ArchX64
			e.Installers = append(e.Installers, in)
		}
	case intelOnly:
		arm.Arch = catalog.ArchX64 // Rosetta gerekir; Apple Silicon'a yedek olarak sunulur
		e.Installers = []catalog.Installer{arm}
	default:
		arm.Arch = catalog.ArchAny
		e.Installers = []catalog.Installer{arm}
	}
	if err := e.Validate(); err != nil {
		return nil, err.Error()
	}
	return e, ""
}

// caskArtifact, kurulacak tek .app veya .pkg'yi ve bilinen paket kimliklerini döner.
func caskArtifact(list []map[string]json.RawMessage) (artifact string, bundles []string, reason string) {
	for _, a := range list {
		for kind, raw := range a {
			switch kind {
			case "app", "pkg":
				var v []json.RawMessage
				if err := json.Unmarshal(raw, &v); err != nil || len(v) == 0 {
					return "", nil, "yapıt okunamadı"
				}
				var name string
				if err := json.Unmarshal(v[0], &name); err != nil {
					return "", nil, "yapıt okunamadı"
				}
				if kind == "app" && len(v) > 1 {
					return "", nil, "yeniden adlandırılan uygulama"
				}
				if kind == "pkg" && len(v) > 1 {
					return "", nil, "seçimli pkg kurulumu"
				}
				if artifact != "" {
					return "", nil, "birden çok uygulama"
				}
				artifact = name
			case "installer", "suite", "artifact", "preflight", "postflight", "stage_only", "colorpicker", "screen_saver", "qlplugin",
				"prefpane", "input_method", "keyboard_layout", "font", "audio_unit_plugin", "vst_plugin", "vst3_plugin", "dictionary",
				"internet_plugin", "mdimporter", "service":
				return "", nil, "özel kurulum adımı"
			case "uninstall":
				var v []map[string]any
				if json.Unmarshal(raw, &v) == nil {
					for _, u := range v {
						switch q := u["quit"].(type) {
						case string:
							bundles = append(bundles, q)
						case []any:
							// Birden çok kimlik yardımcı uygulamaları da içerir; hangisinin ana
							// uygulama olduğu bilinmediğinden eşleştirmede kullanılmaz.
						}
					}
				}
			}
		}
	}
	if artifact == "" {
		return "", nil, "uygulama veya pkg yok"
	}
	bundles = slices.DeleteFunc(bundles, func(b string) bool { return strings.ContainsAny(b, "*? ") })
	return artifact, bundles, ""
}
