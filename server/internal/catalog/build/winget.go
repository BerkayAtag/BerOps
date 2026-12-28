// Package build, hazır paket katalogunu topluluk depolarından üretir. Yalnızca katalog iş
// akışı (berops-katalog) kullanır; sunucu üretilmiş dosyayı indirir.
package build

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/cve"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

type wgSwitches struct {
	Silent             string `yaml:"Silent"`
	SilentWithProgress string `yaml:"SilentWithProgress"`
	Custom             string `yaml:"Custom"`
}

type wgARP struct {
	DisplayName    string `yaml:"DisplayName"`
	DisplayVersion string `yaml:"DisplayVersion"`
	ProductCode    string `yaml:"ProductCode"`
}

// wgCommon, hem kökte hem yükleyici başına verilebilen alanlardır.
type wgCommon struct {
	InstallerType   string     `yaml:"InstallerType"`
	Scope           string     `yaml:"Scope"`
	Switches        wgSwitches `yaml:"InstallerSwitches"`
	SuccessCodes    []int64    `yaml:"InstallerSuccessCodes"`
	ProductCode     string     `yaml:"ProductCode"`
	ARP             []wgARP    `yaml:"AppsAndFeaturesEntries"`
	UpgradeBehavior string     `yaml:"UpgradeBehavior"`
	Elevation       string     `yaml:"ElevationRequirement"`
	Dependencies    struct {
		Packages []struct {
			ID string `yaml:"PackageIdentifier"`
		} `yaml:"PackageDependencies"`
	} `yaml:"Dependencies"`
}

type wgInstaller struct {
	wgCommon `yaml:",inline"`
	Arch     string `yaml:"Architecture"`
	Locale   string `yaml:"InstallerLocale"`
	URL      string `yaml:"InstallerUrl"`
	SHA256   string `yaml:"InstallerSha256"`
}

type wgManifest struct {
	wgCommon      `yaml:",inline"`
	ID            string        `yaml:"PackageIdentifier"`
	Version       string        `yaml:"PackageVersion"`
	DefaultLocale string        `yaml:"DefaultLocale"`
	Installers    []wgInstaller `yaml:"Installers"`
	Name          string        `yaml:"PackageName"`
	Publisher     string        `yaml:"Publisher"`
	Description   string        `yaml:"ShortDescription"`
	Homepage      string        `yaml:"PackageUrl"`
	License       string        `yaml:"License"`
}

// Winget, winget-pkgs deposunun (git) HEAD'inden her paketin en güncel sürümünü okur.
func Winget(repo string, logf func(string, ...any)) ([]*catalog.Entry, error) {
	out, err := exec.Command("git", "-C", repo, "ls-tree", "-r", "-z", "HEAD", "manifests").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree: %w", err)
	}
	type version struct {
		v     string
		files map[string]string // dosya adı → blob
	}
	latest := map[string]*version{} // paket dizini → en güncel sürüm
	for _, line := range strings.Split(string(out), "\x00") {
		meta, name, ok := strings.Cut(line, "\t")
		if !ok || !strings.HasSuffix(name, ".yaml") {
			continue
		}
		f := strings.Fields(meta)
		dir, file := path.Split(name)
		pkg, v := path.Split(strings.TrimSuffix(dir, "/"))
		// Yalnızca <kimlik>.yaml içeren dizinler sürüm dizinidir.
		cur := latest[pkg]
		if cur == nil || (cur.v != v && versionLess(cur.v, v)) {
			cur = &version{v: v, files: map[string]string{}}
			latest[pkg] = cur
		}
		if cur.v == v {
			cur.files[file] = f[2]
		}
	}
	logf("winget: %d paket", len(latest))

	var blobs []string
	for _, v := range latest {
		for name, b := range v.files {
			if strings.HasSuffix(name, ".installer.yaml") || !strings.Contains(name, ".locale.") || strings.HasSuffix(name, ".locale.en-US.yaml") {
				blobs = append(blobs, b)
			}
		}
	}
	data, err := catFiles(repo, blobs)
	if err != nil {
		return nil, err
	}
	// en-US dışındaki varsayılan dil dosyaları ikinci turda okunur.
	var extra []string
	parsed := map[string]*wgManifest{}
	for dir, v := range latest {
		m := &wgManifest{}
		for name, b := range v.files {
			if d, ok := data[b]; ok {
				_ = yaml.Unmarshal(d, m) // bozuk dosya: eksik alanlar aşağıda elenir
				_ = name
			}
		}
		parsed[dir] = m
		if m.Name == "" && m.DefaultLocale != "" {
			if b := v.files[m.ID+".locale."+m.DefaultLocale+".yaml"]; b != "" {
				extra = append(extra, b)
			}
		}
	}
	more, err := catFiles(repo, extra)
	if err != nil {
		return nil, err
	}
	reasons := map[string]int{}
	var entries []*catalog.Entry
	for dir, v := range latest {
		m := parsed[dir]
		if b := v.files[m.ID+".locale."+m.DefaultLocale+".yaml"]; m.Name == "" && more[b] != nil {
			_ = yaml.Unmarshal(more[b], m)
		}
		e, reason := wingetEntry(m)
		if e == nil {
			reasons[reason]++
			continue
		}
		entries = append(entries, e)
	}
	for _, r := range slices.SortedFunc(mapKeys(reasons), strings.Compare) {
		logf("  atlandı: %-28s %d", r, reasons[r])
	}
	return entries, nil
}

func mapKeys(m map[string]int) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func versionLess(a, b string) bool {
	na, nb := cve.NormalizeVersion(a), cve.NormalizeVersion(b)
	if na == "" || nb == "" {
		return na == "" && nb != ""
	}
	return cve.CompareVersions(na, nb) < 0
}

// catFiles, blob içeriklerini tek git süreciyle okur.
func catFiles(repo string, blobs []string) (map[string][]byte, error) {
	out := make(map[string][]byte, len(blobs))
	if len(blobs) == 0 {
		return out, nil
	}
	cmd := exec.Command("git", "-C", repo, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(strings.Join(blobs, "\n") + "\n")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	r := bufio.NewReaderSize(pipe, 1<<20)
	for {
		head, err := r.ReadString('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		f := strings.Fields(head)
		if len(f) != 3 {
			continue // "<blob> missing"
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, err
		}
		b := make([]byte, n+1)
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, err
		}
		out[f[0]] = bytes.TrimPrefix(b[:n], []byte{0xEF, 0xBB, 0xBF})
	}
	return out, cmd.Wait()
}

// merge, yükleyicide verilmeyen alanları kökten alır.
func (m *wgManifest) merge(in wgInstaller) wgInstaller {
	in.InstallerType = strings.ToLower(cmp.Or(in.InstallerType, m.InstallerType))
	in.Scope = strings.ToLower(cmp.Or(in.Scope, m.Scope))
	in.Switches.Silent = cmp.Or(in.Switches.Silent, m.Switches.Silent)
	in.Switches.SilentWithProgress = cmp.Or(in.Switches.SilentWithProgress, m.Switches.SilentWithProgress)
	in.Switches.Custom = cmp.Or(in.Switches.Custom, m.Switches.Custom)
	in.ProductCode = cmp.Or(in.ProductCode, m.ProductCode)
	in.UpgradeBehavior = strings.ToLower(cmp.Or(in.UpgradeBehavior, m.UpgradeBehavior))
	in.Elevation = strings.ToLower(cmp.Or(in.Elevation, m.Elevation))
	if in.SuccessCodes == nil {
		in.SuccessCodes = m.SuccessCodes
	}
	if in.ARP == nil {
		in.ARP = m.ARP
	}
	if in.Dependencies.Packages == nil {
		in.Dependencies = m.Dependencies
	}
	return in
}

// typeRank, aynı mimaride birden çok yükleyici varsa tercih sırasıdır (düşük olan yeğlenir):
// MSI tabanlı yükleyiciler sessiz kurulumda en öngörülebilir olanlardır.
var typeRank = map[string]int{catalog.TypeMSI: 0, catalog.TypeBurn: 1, catalog.TypeInno: 2, catalog.TypeNSIS: 3, catalog.TypeEXE: 4, catalog.TypeMSIX: 5}

func wingetEntry(m *wgManifest) (*catalog.Entry, string) {
	if m.ID == "" || m.Name == "" || len(m.Installers) == 0 {
		return nil, "bildirim eksik"
	}
	if cve.NormalizeVersion(m.Version) == "" {
		return nil, "sürüm karşılaştırılamaz"
	}
	type cand struct {
		in    wgInstaller
		out   catalog.Installer
		score int
	}
	best := map[string]cand{}
	reason := "desteklenmeyen tür"
	for _, raw := range m.Installers {
		in := m.merge(raw)
		typ := in.InstallerType
		if typ == "wix" {
			typ = catalog.TypeMSI
		}
		if typ == "appx" {
			typ = catalog.TypeMSIX
		}
		rank, ok := typeRank[typ]
		if !ok { // zip, portable, font, pwa, msstore
			continue
		}
		if in.Scope == "user" {
			reason = "yalnızca kullanıcı kurulumu"
			continue
		}
		if in.Elevation == "elevationprohibited" {
			reason = "yönetici kurulumu yasak"
			continue
		}
		arch := map[string]string{"x64": catalog.ArchX64, "neutral": catalog.ArchAny, "x86": catalog.ArchX86, "arm64": catalog.ArchARM64}[strings.ToLower(in.Arch)]
		if arch == "" {
			continue
		}
		o := catalog.Installer{Arch: arch, Type: typ, URL: strings.TrimSpace(in.URL), SHA256: strings.ToLower(in.SHA256),
			Machine: in.Scope == "machine" || typ == catalog.TypeMSI}
		if typ == catalog.TypeEXE {
			o.Switches = cmp.Or(in.Switches.Silent, in.Switches.SilentWithProgress)
			if o.Switches == "" {
				reason = "sessiz kurulum bilinmiyor"
				continue
			}
		} else if typ != catalog.TypeMSIX && in.Switches.Silent != "" {
			o.Switches = in.Switches.Silent
		}
		o.Switches = strings.TrimSpace(strings.Join(strings.Fields(o.Switches+" "+in.Switches.Custom), " "))
		if !catalog.SafeSwitches(o.Switches) {
			reason = "kurulum anahtarı güvenli değil"
			continue
		}
		for _, c := range in.SuccessCodes {
			if c > -1<<31 && c < 1<<32 {
				o.SuccessCodes = append(o.SuccessCodes, int32(uint32(c)))
			}
		}
		score := rank * 10
		if in.Scope != "machine" {
			score += 5
		}
		switch strings.ToLower(in.Locale) {
		case "", "en-us", "en", "neutral":
		default:
			score += 100
		}
		// MSI ve diğer aileler ayrı tutulur: kurulu uygulama hangi aileyle kurulduysa onunla
		// güncellenir, aksi hâlde uygulama iki kez kurulu görünür.
		key := arch + "/" + o.Family()
		if c, ok := best[key]; !ok || score < c.score {
			best[key] = cand{in, o, score}
		}
	}
	if len(best) == 0 {
		return nil, reason
	}
	e := &catalog.Entry{ID: "winget:" + m.ID, Platform: protocol.PlatformWindows, Name: strings.TrimSpace(m.Name),
		Publisher: strings.TrimSpace(m.Publisher), Version: strings.TrimSpace(m.Version), Description: clip(m.Description, 240),
		Homepage: m.Homepage, License: clip(m.License, 60)}
	add := func(list *[]string, v string) {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(*list, v) {
			*list = append(*list, v)
		}
	}
	var order []string
	for _, arch := range []string{catalog.ArchX64, catalog.ArchAny, catalog.ArchX86, catalog.ArchARM64} {
		order = append(order, arch+"/"+catalog.FamilyMSI, arch+"/"+catalog.FamilyOther)
	}
	for _, key := range order {
		c, ok := best[key]
		if !ok {
			continue
		}
		e.Installers = append(e.Installers, c.out)
		if strings.HasPrefix(c.in.ProductCode, "{") {
			add(&e.ProductCodes, c.in.ProductCode)
		}
		for _, a := range c.in.ARP {
			if a.DisplayName != e.Name {
				add(&e.Names, a.DisplayName)
			}
			if e.InstalledVersion == "" && a.DisplayVersion != "" && a.DisplayVersion != e.Version {
				e.InstalledVersion = strings.TrimSpace(a.DisplayVersion)
			}
			if strings.HasPrefix(a.ProductCode, "{") {
				add(&e.ProductCodes, a.ProductCode)
			}
		}
		for _, d := range c.in.Dependencies.Packages {
			add(&e.Dependencies, d.ID)
		}
		if c.in.UpgradeBehavior == "uninstallprevious" || c.in.UpgradeBehavior == "deny" {
			e.ManualOnly = "uninstall_previous"
		}
	}
	if err := e.Validate(); err != nil {
		return nil, err.Error()
	}
	return e, ""
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
