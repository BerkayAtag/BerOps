package assistant

import (
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

//go:embed commands.json
var commandsJSON []byte

// Kurumsal görevler ayrı dosyadadır; ikisi tek katalog olarak yüklenir.
//
//go:embed commands_enterprise.json
var enterpriseJSON []byte

// command gözden geçirilmiş tek bir görevdir. CMD boşsa PowerShell komutu sarmalanır.
type command struct {
	ID       string            `json:"id"`
	TR       string            `json:"tr"`
	EN       string            `json:"en"`
	PS       string            `json:"ps"`
	CMD      string            `json:"cmd"`
	ReadOnly bool              `json:"ro"`
	Params   map[string]string `json:"params"` // tür → komuttaki örnek değer
	Note     string            `json:"note"`
	NoteEN   string            `json:"note_en"`
}

type phrase struct {
	roots   map[string]bool
	english bool
}

// topic aranabilir bir kayıttır: komut veya rehber maddesi.
type topic struct {
	id      string
	phrases []phrase
	command *command
	guide   *guideEntry
	script  *script
}

type index struct {
	topics []topic
	idf    map[string]float64
}

func newTopic(id, tr, en string) topic {
	t := topic{id: id}
	for i, list := range []string{tr, en} {
		for _, p := range strings.Split(list, "|") {
			if strings.TrimSpace(p) != "" {
				t.phrases = append(t.phrases, phrase{analyze(p).set(), i == 1})
			}
		}
	}
	return t
}

func newIndex(topics []topic) *index {
	x := &index{topics: topics, idf: map[string]float64{}}
	for _, t := range topics {
		seen := map[string]bool{}
		for _, p := range t.phrases {
			for r := range p.roots {
				seen[r] = true
			}
		}
		for r := range seen {
			x.idf[r]++
		}
	}
	for r, n := range x.idf {
		x.idf[r] = 1 + math.Log(float64(len(topics))/n)
	}
	return x
}

var catalog = func() *index {
	var list []command
	for _, raw := range [][]byte{commandsJSON, enterpriseJSON} {
		var part []command
		if err := json.Unmarshal(raw, &part); err != nil {
			panic("komut kataloğu bozuk: " + err.Error())
		}
		list = append(list, part...)
	}
	topics := make([]topic, 0, len(list))
	for i := range list {
		t := newTopic(list[i].ID, list[i].TR, list[i].EN)
		t.command = &list[i]
		topics = append(topics, t)
	}
	return newIndex(topics)
}()

func (x *index) weight(r string) float64 {
	if w, ok := x.idf[r]; ok {
		return w
	}
	return 2
}

type hit struct {
	topic   *topic
	score   float64
	english bool
	values  map[string]string
}

// search en yakın kayıtları puan sırasıyla döner.
func (x *index) search(a analysis, min float64, limit int) []hit {
	q := a.set()
	total := 0.0
	for r := range q {
		if !weakWords[r] {
			total += x.weight(r)
		}
	}
	var hits []hit
	for i := range x.topics {
		best := hit{topic: &x.topics[i]}
		for _, p := range x.topics[i].phrases {
			all, common, strong := 0.0, 0.0, false
			for r := range p.roots {
				w := x.weight(r)
				if r == "mi?" {
					w = 0.3
				}
				all += w
				if q[r] {
					common += w
					strong = strong || !weakWords[r] && r != "mi?"
				}
			}
			if !strong {
				continue
			}
			if s := 0.55*common/all + 0.45*math.Min(1, common/math.Max(total, 1)); s > best.score {
				best.score, best.english = s, p.english
			}
		}
		if best.score >= min {
			hits = append(hits, best)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

var (
	negation    = set(`degil haric olmadan without except not dont don never asla sakin disinda`)
	negatedVerb = regexp.MustCompile(`^(sil|durdur|kapat|baslat|kaldir|temizle|degistir|sonlandir|ac|ekle|yukle|olustur|kur|kopyala|gonder|ayarla|onar|sifirla|bosalt|engelle)(il|ul|in|un|n|l)?(ma|me)(dan|den|yin|sin|z|yiniz)$`)
	barePlea    = regexp.MustCompile(`^(sil|durdur|kapat|baslat|kaldir|temizle|degistir|sonlandir|ac|ekle|yukle|olustur|kur|kopyala|gonder|ayarla|onar|sifirla|bosalt|engelle)(ma|me)$`)
	// "nasıl engellenir / önlenir" bir eylemin tersini sorar.
	preventive  = regexp.MustCompile(`\b(onle|onlen\w*|onler\w*|onleme\w*|prevent\w*|avoid\w*)\b|(ma|me)(si|sini|sinin|yi|nin)? (nasil )?(engel|onle)\w*`)
	conjunction = regexp.MustCompile(`[;&|,\n]|\s(ve|sonra|ardindan|and|then)\s`)
	actionRoots = set(`baslat durdur kapat sil kaldir temizle bosalt sonlandir yenile iptal olustur kopyala adlandir degistir sikistir sifirla onar ayarla ata engelle devre etkinlestir gonder kur yukle ekle ac`)
)

// exact, sorgudaki her içerik sözcüğü kayda (veya doğrulanmış bir parametreye) karşılık
// geliyorsa döner. Olumsuzluk, ek koşul veya zincirleme eylem varsa eşleşme sayılmaz.
func (x *index) exact(raw string, a analysis) (hit, bool) {
	q := a.set()
	actions := 0
	for r := range q {
		if actionRoots[r] {
			actions++
		}
	}
	if readVerbs.MatchString(a.text) {
		actions++
	}
	// Rehber yanıtı komut içermez; zincirleme eylem denetimi yalnız katalog içindir.
	if x.topics[0].command != nil && actions > 1 && conjunction.MatchString(fold(strings.TrimRight(raw, " ;,.\n"))) {
		return hit{}, false
	}
	var best hit
	size := 0
	for i := range x.topics {
		t := &x.topics[i]
		if c := t.command; c != nil && !c.ReadOnly && preventive.MatchString(a.text) {
			continue
		}
		// Gösterme isteğine değiştirici komutla yanıt verilmez.
		if c := t.command; c != nil && !c.ReadOnly && readVerbs.MatchString(a.text) && !strings.Contains(a.text, "komut") {
			continue
		}
		for _, p := range t.phrases {
			if len(p.roots) <= size || !subset(p.roots, q) {
				continue
			}
			if values, ok := t.fill(a, p); ok {
				best, size = hit{topic: t, score: 1, english: p.english, values: values}, len(p.roots)
			}
		}
	}
	return best, size > 0
}

func subset(a, b map[string]bool) bool {
	for r := range a {
		if !b[r] {
			return false
		}
	}
	return true
}

// fill eşleşmeyen sözcükleri parametre olarak yerleştirir; açıklanamayan sözcük kalırsa false.
func (t *topic) fill(a analysis, p phrase) (map[string]string, bool) {
	var params map[string]string
	if t.command != nil {
		params = t.command.Params
	} else if t.script != nil {
		params = t.script.params
	}
	values := map[string]string{}
	put := func(kind, v string) bool {
		if _, want := params[kind]; !want || values[kind] != "" {
			return false
		}
		values[kind] = v
		return true
	}
	for _, path := range a.paths {
		if !safePathRe.MatchString(path) || strings.Contains(path, `\..`) || !put("path", path) {
			return nil, false
		}
	}
	for i, w := range a.words {
		r := a.roots[i]
		if negation[w.fold] && !p.roots[r] || negatedVerb.MatchString(w.fold) || i > 0 && i == len(a.words)-1 && barePlea.MatchString(w.fold) && a.words[i-1].fold != "yeniden" {
			return nil, false
		}
		if r == "" || p.roots[r] || weakWords[r] || a.extra[r] && expand(w.fold) != nil && p.roots[expand(w.fold)[1]] {
			continue
		}
		kind, v, ok := parameter(params, w, i)
		if !ok || !put(kind, v) {
			return nil, false
		}
	}
	return values, true
}

var (
	kbRe   = regexp.MustCompile(`(?i)^kb\d{6,7}$`)
	portRe = regexp.MustCompile(`^\d{1,5}$`)
	hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,200}[A-Za-z0-9])?$`)
	nameRe = regexp.MustCompile(`^[\p{L}\p{N}_.+$-]{2,64}$`)
	// İzin listesi: PowerShell kıvrık tırnakları da tırnak sayar; CMD kod sayfası dönüşümü de
	// benzer karakterleri tırnağa indirebilir.
	safePathRe  = regexp.MustCompile(`^[A-Za-z]:\\[\p{L}\p{M}\p{N} _.+$@#=\[\]{}(),~\\-]*$`)
	knownNames  = set(`spooler wuauserv bits winrm w32time dnscache lanmanserver lanmanworkstation eventlog schedule termservice wsearch w3svc iisadmin themes audiosrv netlogon sshd vss cryptsvc windefend sense mpssvc wscsvc mssqlserver msiserver trustedinstaller sysmain dhcp ccmexec beropsagent beropsserver chrome firefox edge msedge office outlook excel winword teams zoom java python adobe acrobat vlc putty winrar anydesk teamviewer citrix notepad explorer 7-zip git`)
	genericKind = []string{"service", "process", "app", "task", "user"}
)

// parameter kullanıcı sözcüğünü dar bir izin listesiyle parametreye çevirir. Yalnız ad gibi
// görünen sözcükler kabul edilir; tırnak, yüzde ve kabuk karakterleri hiçbir türde geçemez.
func parameter(params map[string]string, w word, pos int) (kind, value string, ok bool) {
	numeric := portRe.MatchString(w.orig)
	if _, want := params["kb"]; want && kbRe.MatchString(w.orig) {
		return "kb", strings.ToUpper(w.orig), true
	}
	if numeric {
		n := 0
		for _, c := range w.orig {
			n = n*10 + int(c-'0')
		}
		if _, want := params["port"]; want && n > 0 && n < 65536 {
			return "port", w.orig, true
		}
		if _, want := params["pid"]; want && n > 4 {
			return "pid", w.orig, true
		}
		return "", "", false
	}
	upper := strings.IndexFunc(w.orig, unicode.IsUpper)
	named := !kbRe.MatchString(w.orig) && (upper > 0 || upper == 0 && pos > 0 || strings.ContainsAny(w.orig, "0123456789._$-") || knownNames[w.fold])
	if !named {
		return "", "", false
	}
	if _, want := params["host"]; want && hostRe.MatchString(w.orig) {
		return "host", w.orig, true
	}
	for _, k := range genericKind {
		if _, want := params[k]; want && nameRe.MatchString(w.orig) {
			v := w.orig
			if k == "process" && strings.HasSuffix(w.fold, ".exe") {
				v = v[:len(v)-4]
			}
			return k, v, true
		}
	}
	return "", "", false
}

// wrapPowerShell komutu CMD'den çağrılabilir hale getirir. Çift tırnak, yüzde ve satır sonu
// güvenle taşınamaz; sondaki ters bölü kapanış tırnağını yutar. Böyle komut sarmalanmaz.
func wrapPowerShell(ps string) (string, bool) {
	if ps == "" || strings.ContainsAny(ps, "\"%\r\n") || strings.HasSuffix(ps, `\`) || len(ps) > 7000 {
		return "", false
	}
	return `powershell.exe -NoProfile -NonInteractive -Command "` + ps + `"`, true
}

// code komutu kabuk ve doğrulanmış parametrelerle üretir.
func (c *command) code(shell string, values map[string]string) string {
	out := c.PS
	if shell == "cmd" && c.CMD != "" {
		out = c.CMD
	}
	// Tek geçiş: yerleştirilen bir değerin içi başka bir örnek değerle yeniden değiştirilmez.
	pairs := make([]string, 0, 2*len(values))
	for kind, v := range values {
		pairs = append(pairs, c.Params[kind], v)
	}
	out = strings.NewReplacer(pairs...).Replace(out)
	if shell == "cmd" && c.CMD == "" {
		out, _ = wrapPowerShell(out)
	}
	return out
}

const (
	warnTR  = "⚠ DİKKAT: Bu komut sistemde değişiklik yapar. Göndermeden önce hedefi ve değerleri denetleyin, önce tek bir test makinesinde deneyin."
	warnEN  = "⚠ WARNING: This command changes the system. Check the target and values, and try it on one test machine first."
	readTR  = "Salt okunur taslaktır; çalıştırılmadı."
	readEN  = "Read-only draft; it was not run."
	maybeTR = "⚠ DİKKAT: Bu taslak sistemde değişiklik yapabilir ve katalogda doğrulanmamıştır. Her satırı inceleyin, önce tek bir test makinesinde deneyin."
	maybeEN = "⚠ WARNING: This draft may change the system and is not from the verified catalog. Review every line and try it on one test machine first."
)

func pick(english bool, tr, en string) string {
	if english {
		return en
	}
	return tr
}

func (c *command) describe(h hit) string {
	text := pick(h.english, c.Note, c.NoteEN)
	missing := ""
	for kind, sample := range c.Params {
		if h.values[kind] == "" {
			missing = sample
			break
		}
	}
	if missing != "" && len(c.Params) > len(h.values) {
		text += pick(h.english, " Örnekteki \""+missing+"\" değerini kendi değerinizle değiştirin.", " Replace the sample value \""+missing+"\" with your own.")
	}
	return text
}

// draftReply katalog kaydını komut taslağı olarak döner.
func (h hit) draftReply(shell string) Reply {
	c := h.topic.command
	code := c.code(shell, h.values)
	if denied(code) {
		return refusal(h.english)
	}
	state := pick(h.english, readTR, readEN)
	if !c.ReadOnly {
		state = pick(h.english, warnTR, warnEN)
	}
	return Reply{Text: c.describe(h) + "\n" + state + "\n" + usageTip(code, h.english), Draft: &Draft{Shell: shell, Code: code}}
}

// helpReply aynı kaydı yardım panelinde düz metin olarak gösterir.
func (h hit) helpReply(a analysis) Reply {
	c := h.topic.command
	ps, cmd := c.code("powershell", h.values), c.code("cmd", h.values)
	if denied(ps) || denied(cmd) {
		return refusal(h.english)
	}
	q := a.set()
	var b strings.Builder
	b.WriteString(c.describe(h))
	if q["powershell"] || !q["cmd"] {
		b.WriteString("\n\nPowerShell:\n" + ps)
	}
	if q["cmd"] || !q["powershell"] {
		b.WriteString("\n\nCMD:\n" + cmd)
	}
	if c.ReadOnly {
		b.WriteString(pick(h.english, "\n\nSalt okunur; sistemde değişiklik yapmaz.", "\n\nRead-only; it does not change the system."))
	} else {
		b.WriteString("\n\n" + pick(h.english, warnTR, warnEN))
	}
	b.WriteString("\n" + usageTip(ps, h.english))
	b.WriteString(pick(h.english, "\n\nKaynak: Yerel komut kataloğu · ", "\n\nSource: Local command catalog · ") + c.ID)
	return Reply{Text: b.String()}
}

func localDraft(r Request) (Reply, bool) {
	if r.Mode != "draft" || !validShell(r.Shell) {
		return Reply{}, false
	}
	a := analyze(r.Message)
	if h, ok := catalog.exact(r.Message, a); ok {
		return h.draftReply(r.Shell), true
	}
	if h, near, ok := findScript(r.Message, a); ok {
		return h.scriptReply(r.Shell, near, isEnglish(r.Message)), true
	}
	// Şablonu olmayan betik isteği tek satırlık katalog göreviyle karşılanabilir.
	if scriptWord.MatchString(a.text) {
		if h, ok := catalog.exact(r.Message, a.without(scriptNoise)); ok {
			return h.draftReply(r.Shell), true
		}
	}
	return Reply{}, false
}
