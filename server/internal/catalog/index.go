package catalog

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/BerkayAtag/BerOps/server/internal/cve"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Index, katalogda arama ve kurulu uygulama → katalog kaydı eşleştirmesidir. Salt okunurdur.
type Index struct {
	File   *File
	byID   map[string]*Entry
	names  map[string][]*Entry // platform + "|" + normalize edilmiş ad
	codes  map[string]*Entry
	bundle map[string][]*Entry
}

// NewIndex, dizini kurar. Kayıtlar öne çıkanlar önce, sonra ada göre sıralanır.
func NewIndex(f *File) *Index {
	ix := &Index{File: f, byID: map[string]*Entry{}, names: map[string][]*Entry{}, codes: map[string]*Entry{}, bundle: map[string][]*Entry{}}
	slices.SortStableFunc(f.Entries, func(a, b *Entry) int {
		if a.Featured != b.Featured {
			if a.Featured {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	for _, e := range f.Entries {
		ix.byID[e.ID] = e
		keys := map[string]bool{}
		for _, n := range append([]string{e.Name}, e.Names...) {
			if k := NormalizeName(n, e.DetectedVersion(), e.Version); k != "" {
				keys[e.Platform+"|"+k] = true
			}
		}
		for k := range keys {
			ix.names[k] = append(ix.names[k], e)
		}
		for _, c := range e.ProductCodes {
			ix.codes[strings.ToUpper(c)] = e
		}
		for _, b := range e.BundleIDs {
			ix.bundle[strings.ToLower(b)] = append(ix.bundle[strings.ToLower(b)], e)
		}
	}
	return ix
}

// Get, kimliğe göre kaydı döner.
func (ix *Index) Get(id string) *Entry { return ix.byID[id] }

// Search, ad, yayımcı ve kimlikte arar; tüm sözcükler geçmelidir. Adı tam veya baştan eşleşen
// kayıtlar öne alınır.
func (ix *Index) Search(platform, q string, limit, offset int) ([]*Entry, int) {
	words := strings.Fields(strings.ToLower(q))
	type hit struct {
		e    *Entry
		rank int
	}
	var hits []hit
	full := strings.Join(words, " ")
	for _, e := range ix.File.Entries {
		if platform != "" && e.Platform != platform {
			continue
		}
		name := strings.ToLower(e.Name)
		hay := name + "\x00" + strings.ToLower(e.Publisher) + "\x00" + strings.ToLower(e.ID)
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(hay, w)
		}
		if !ok {
			continue
		}
		rank := 3
		switch {
		case full == "":
		case name == full:
			rank = 0
		case strings.HasPrefix(name, full):
			rank = 1
		case strings.Contains(name, full):
			rank = 2
		}
		if e.Featured && rank > 0 && full != "" {
			rank = max(rank-2, 0) // sık kullanılanlar benzer adlı az bilinenlerin önüne geçer
		}
		hits = append(hits, hit{e, rank})
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return a.rank - b.rank })
	total := len(hits)
	hits = hits[min(offset, total):]
	hits = hits[:min(limit, len(hits))]
	out := make([]*Entry, len(hits))
	for i, h := range hits {
		out[i] = h.e
	}
	return out, total
}

var (
	longVersion = regexp.MustCompile(`^v?\d+(\.\d+){2,}[a-z0-9.+-]*$`)
	archToken   = map[string]bool{"x64": true, "x86": true, "x86_64": true, "amd64": true, "arm64": true, "64bit": true, "32bit": true,
		"64-bit": true, "32-bit": true, "win64": true, "win32": true, "en-us": true, "en": true, "english": true, "machine": true, "edition": true}
)

// NormalizeName, uygulama adından sürüm ve mimari eklerini atar: "7-Zip 24.09 (x64)" ve sürüm
// "24.09" → "7-zip". Kanal ve ana sürüm bilgisi ("ESR", "Python 3.11", "tr") korunur; farklı
// kanalların birbirinin yerine kurulmaması için eşleşme tam olmalıdır.
func NormalizeName(name string, versions ...string) string {
	fields := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return unicode.IsSpace(r) || r == '(' || r == ')' || r == '[' || r == ']' || r == ',' || r == '®' || r == '™'
	})
	out := fields[:0]
	for _, f := range fields {
		drop := f == "-" || archToken[f] || longVersion.MatchString(f)
		for _, v := range versions {
			v = strings.ToLower(strings.TrimPrefix(v, "v"))
			// Kısa sürümler ("11", "3.11") ana sürümü belirtebilir; yalnızca tam sürüm atılır.
			if t := strings.TrimPrefix(f, "v"); v != "" && strings.Contains(t, ".") && (t == v || strings.Trim(strings.TrimPrefix(v, t+"."), "0.") == "") {
				drop = true // "23.01" ile "23.01.00.0" aynı sürümdür
			}
		}
		if !drop {
			out = append(out, f)
		}
	}
	if n := len(out); n > 1 && out[n-1] == "version" {
		out = out[:n-1]
	}
	return strings.Join(out, " ")
}

// Installed, envanterdeki kurulu uygulamadır.
type Installed struct {
	Platform   string
	Name       string
	Version    string
	Publisher  string
	Identifier string
	Source     string
}

// Match, kurulu uygulamanın katalogdaki karşılığını döner. Belirsizlikte nil döner: yanlış
// uygulamayı kurmaktansa eşleşmemek yeğlenir.
func (ix *Index) Match(a Installed) *Entry {
	switch a.Source {
	case protocol.AppSourcePkg, protocol.AppSourceHomebrew, protocol.AppSourceAppX:
		return nil // makbuz ve depo uygulamaları başka yollarla güncellenir
	case protocol.AppSourceHomebrewCask:
		return ix.byID["cask:"+strings.TrimSpace(a.Identifier)]
	}
	if a.Platform == protocol.PlatformDarwin {
		if a.Identifier != "" {
			if e := pickChannel(ix.bundle[strings.ToLower(a.Identifier)], a.Version); e != nil && samePart(e, a) {
				return e
			}
		}
		if e := pickChannel(ix.names[a.Platform+"|"+NormalizeName(a.Name, a.Version)], a.Version); e != nil && samePart(e, a) {
			return e
		}
		return nil
	}
	if codeRe.MatchString(a.Identifier) {
		if e := ix.codes[strings.ToUpper(a.Identifier)]; e != nil && e.Platform == a.Platform {
			return e
		}
	}
	return pick(byPublisher(ix.names[a.Platform+"|"+NormalizeName(a.Name, a.Version)], a.Publisher))
}

// byPublisher, adayları yayımcıya göre daraltır: birebir aynı yayımcı varsa yalnızca onlar,
// yoksa ortak sözcük taşıyanlar.
func byPublisher(list []*Entry, publisher string) []*Entry {
	want := strings.Join(pubTokens(publisher), "")
	var exact, shared []*Entry
	for _, e := range list {
		if want != "" && strings.Join(pubTokens(e.Publisher), "") == want {
			exact = append(exact, e)
		}
		if samePublisher(e.Publisher, publisher) {
			shared = append(shared, e)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return shared
}

// pickChannel, macOS'ta aynı .app adını taşıyan uzun destekli (ESR/LTS) kanalı ayırır:
// kurulu ana sürüm yalnızca o kanalın ana sürümüyle aynıysa uygulama o kanaldan güncellenir.
func pickChannel(list []*Entry, version string) *Entry {
	base := pick(list)
	if base == nil || major(base.Version) == major(version) {
		return base
	}
	for _, e := range list {
		if (strings.HasSuffix(e.ID, "@esr") || strings.HasSuffix(e.ID, "@lts")) && major(e.Version) == major(version) {
			return e
		}
	}
	return base
}

func major(v string) string {
	m, _, _ := strings.Cut(cve.NormalizeVersion(v), ".")
	return m
}

// samePart, bir .app adıyla eşleşen kaydın gerçekten o uygulamayı kurduğunu denetler.
func samePart(e *Entry, a Installed) bool {
	if len(e.BundleIDs) == 0 || a.Identifier == "" {
		return true
	}
	return slices.ContainsFunc(e.BundleIDs, func(b string) bool { return strings.EqualFold(b, a.Identifier) })
}

// pick, aynı adı taşıyan kayıtlar arasından temel kaydı seçer: tek kayıt veya kimliği
// diğerlerinin öneki olan ("Mozilla.Firefox" ↔ "Mozilla.Firefox.tr", "firefox" ↔
// "firefox@beta"). Aksi hâlde belirsizdir.
func pick(list []*Entry) *Entry {
	if len(list) == 0 {
		return nil
	}
	base := list[0]
	for _, e := range list[1:] {
		if len(e.ID) < len(base.ID) {
			base = e
		}
	}
	for _, e := range list {
		if e != base && !strings.HasPrefix(strings.ToLower(e.ID), strings.ToLower(base.ID)+".") &&
			!strings.HasPrefix(strings.ToLower(e.ID), strings.ToLower(base.ID)+"@") {
			return nil
		}
	}
	return base
}

var pubNoise = map[string]bool{"the": true, "inc": true, "llc": true, "ltd": true, "gmbh": true, "corp": true, "corporation": true,
	"co": true, "team": true, "foundation": true, "project": true, "limited": true, "software": true}

func pubTokens(s string) []string {
	return slices.DeleteFunc(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), func(t string) bool { return pubNoise[t] })
}

// samePublisher, yayımcı adlarının ortak bir sözcük taşıdığını denetler. Bilinmeyen yayımcı
// engel değildir.
func samePublisher(a, b string) bool {
	x, y := pubTokens(a), pubTokens(b)
	if len(x) == 0 || len(y) == 0 {
		return true
	}
	return slices.ContainsFunc(x, func(t string) bool { return slices.Contains(y, t) }) ||
		strings.Join(x, "") == strings.Join(y, "")
}

// Outdated, kurulu sürümün katalog sürümünden eski olduğunu döner. Sürümlerden biri
// karşılaştırılamıyorsa false döner.
func (e *Entry) Outdated(installed string) bool {
	have, want := cve.NormalizeVersion(installed), cve.NormalizeVersion(e.DetectedVersion())
	if have == "" || want == "" {
		return false
	}
	return cve.CompareVersions(have, want) < 0
}
