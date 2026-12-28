package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/cve"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Sürekli açık kapatma: envanter katalogla karşılaştırılır, eski uygulamalar ve eksik
// güncellemeler "ihtiyaç" olarak listelenir. Etkin politikalar ihtiyaçlar için paketi
// hazırlatır ve aksiyonu oluşturur; yönetici de tek tek "Düzelt" diyebilir.

const (
	needApp   = "app"
	needPatch = "patch"

	remediationEvery = 10 * time.Minute
	needsTTL         = 2 * time.Minute
	// maxAutoFailures, aynı paketin bir makinede başarısız olduktan sonra otomatik olarak
	// yeniden gönderilmeyeceği aksiyon sayısıdır (her aksiyon kendi içinde de yeniden dener).
	maxAutoFailures = 2
	// pilotMinTargets'tan az hedefte pilot aşama uygulanmaz.
	pilotMinTargets = 10
)

// Otomatik gönderilmeme nedenleri (konsolda çevrilir).
const (
	holdUninstall = "uninstall_previous"
	holdFamily    = "installer_type"
	holdMacOS     = "macos_system"
)

// crossFamily, farklı yükleyici türüyle güncellenmesi satıcı tarafından desteklenen
// uygulamalardır (kurumsal MSI, kullanıcının indirdiği EXE kurulumunu devralır).
var crossFamily = map[string]bool{"winget:Google.Chrome": true, "winget:Microsoft.Edge": true, "winget:Microsoft.EdgeWebView2Runtime": true}

// need, filoda giderilmesi gereken bir eksiktir.
type need struct {
	Kind      string  `json:"kind"`
	ID        string  `json:"id"` // katalog kimliği veya güncelleme kimliği
	Name      string  `json:"name"`
	Publisher string  `json:"publisher"`
	Platform  string  `json:"platform"`
	Latest    string  `json:"latest"`
	KB        string  `json:"kb"`
	Severity  string  `json:"severity"`
	Machines  int     `json:"machines"`
	CVEs      int     `json:"cves"`
	MaxRisk   float32 `json:"max_risk"`
	KEV       bool    `json:"kev"`
	// Versions, makinelerdeki eski sürümlerdir (en çok 5).
	Versions []string `json:"versions"`
	// Hold doluysa politikalar bu ihtiyacı otomatik gidermez; elle dağıtılabilir.
	Hold string `json:"hold"`
	// UserInstalls, kullanıcı profiline kurulduğu için merkezden güncellenemeyen kurulumlardır.
	UserInstalls int `json:"user_installs"`
	// Build ve Active, paketin hazırlanma durumu ve süren dağıtım sayısıdır.
	Build *store.PackageBuild `json:"build"`

	names []string
	class string
}

// needsCache, tüm filo için hesaplanan listeyi kısa süre saklar.
type needsCache struct {
	mu      sync.Mutex
	list    []need
	expires time.Time
}

func (c *needsCache) invalidate() {
	c.mu.Lock()
	c.expires = time.Time{}
	c.mu.Unlock()
}

// fleetNeeds, kapsamdaki ihtiyaçları önceliğe göre sıralı döner.
func (s *Server) fleetNeeds(ctx context.Context, scope []string) ([]need, error) {
	c := &s.catalog.needs
	if scope != nil {
		return s.computeNeeds(ctx, scope)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.now().Before(c.expires) {
		return slices.Clone(c.list), nil
	}
	list, err := s.computeNeeds(ctx, nil)
	if err != nil {
		return nil, err
	}
	c.list, c.expires = list, s.now().Add(needsTTL)
	return slices.Clone(list), nil
}

func (s *Server) computeNeeds(ctx context.Context, scope []string) ([]need, error) {
	groups, err := s.store.AppGroups(ctx, scope)
	if err != nil {
		return nil, err
	}
	risks, err := s.store.AppRisks(ctx)
	if err != nil {
		return nil, err
	}
	ix := s.catalog.index.Load()
	byID := map[string]*need{}
	for _, g := range groups {
		e := ix.Match(catalog.Installed{Platform: g.Platform, Name: g.Name, Version: g.Version, Publisher: g.Publisher,
			Identifier: g.Identifier, Source: g.Source})
		if e == nil || !e.Outdated(g.Version) {
			continue
		}
		n := byID[e.ID]
		if n == nil {
			n = &need{Kind: needApp, ID: e.ID, Name: e.Name, Publisher: e.Publisher, Platform: e.Platform, Latest: e.Version,
				Versions: []string{}, Hold: e.ManualOnly}
			byID[e.ID] = n
		}
		if g.User {
			n.UserInstalls += g.Machines
			continue
		}
		n.Machines += g.Machines
		if !slices.Contains(n.names, g.Name) {
			n.names = append(n.names, g.Name)
		}
		if !slices.Contains(n.Versions, g.Version) {
			n.Versions = append(n.Versions, g.Version)
		}
		if n.Hold == "" && !crossFamily[e.ID] && e.Platform == protocol.PlatformWindows && !hasFamily(e, familyOf(g.Source)) {
			n.Hold = holdFamily
		}
		if r, ok := risks[strings.TrimSpace(g.Name+" "+g.Version)]; ok {
			n.CVEs = max(n.CVEs, r.CVEs)
			n.MaxRisk = max(n.MaxRisk, r.MaxRisk)
			n.KEV = n.KEV || r.KEV
		}
	}
	out := make([]need, 0, len(byID))
	for _, n := range byID {
		slices.SortFunc(n.Versions, func(a, b string) int { return cve.CompareVersions(cve.NormalizeVersion(a), cve.NormalizeVersion(b)) })
		n.Versions = n.Versions[:min(5, len(n.Versions))]
		out = append(out, *n)
	}
	patches, err := s.store.FleetMissingPatches(ctx, "", "", "", scope)
	if err != nil {
		return nil, err
	}
	for _, p := range patches {
		n := need{Kind: needPatch, ID: p.UpdateID, Name: p.Title, Platform: p.Platform, KB: p.KB, Severity: p.Severity,
			Machines: p.Machines, CVEs: p.CVECount, Versions: []string{}, class: p.Classification}
		if p.Platform == protocol.PlatformDarwin && strings.HasPrefix(strings.ToLower(p.Title), "macos") {
			// Apple Silicon'da sistem güncellemesi birim sahibinin kimliğini ister.
			n.Hold = holdMacOS
		}
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b need) int {
		return cmp.Or(boolCmp(b.KEV, a.KEV), boolCmp(b.vulnerable(0), a.vulnerable(0)), cmp.Compare(b.priority(), a.priority()),
			cmp.Compare(b.Machines, a.Machines), strings.Compare(a.Name, b.Name))
	})
	return out, nil
}

func boolCmp(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func familyOf(source string) string {
	if source == protocol.AppSourceMSI {
		return catalog.FamilyMSI
	}
	return catalog.FamilyOther
}

func hasFamily(e *catalog.Entry, family string) bool {
	return slices.ContainsFunc(e.Installers, func(in catalog.Installer) bool { return in.Family() == family })
}

func (n need) priority() float32 {
	if n.Kind == needPatch {
		return map[string]float32{"Critical": 90, "Important": 65, "Moderate": 40, "Low": 20}[n.Severity]
	}
	return n.MaxRisk
}

// vulnerable, ihtiyacın bilinen bir açığı kapattığını döner.
func (n need) vulnerable(minRisk int) bool {
	if n.Kind == needPatch {
		return n.Severity == "Critical" || n.Severity == "Important" || n.CVEs > 0 || n.class == "Security Updates"
	}
	return n.CVEs > 0 && (n.KEV || n.MaxRisk >= float32(minRisk))
}

// fixTarget, ihtiyacın giderileceği makine ve uygun yükleyicidir.
type fixTarget struct {
	MachineID string
	Installer catalog.Installer
}

// newestInstances, uygulamanın her makinedeki en yeni kurulumunu makine adına göre sıralı döner.
// Ad çakışan başka uygulamaların kurulumları yayımcı ve kimlikle ayıklanır.
func (s *Server) newestInstances(ctx context.Context, e *catalog.Entry, names, scope []string) ([]store.AppInstance, error) {
	list, err := s.store.AppInstances(ctx, e.Platform, names, scope)
	if err != nil {
		return nil, err
	}
	ix := s.catalog.index.Load()
	var out []store.AppInstance
	at := map[string]int{}
	for _, a := range list {
		if m := ix.Match(catalog.Installed{Platform: e.Platform, Name: a.Name, Version: a.Version, Publisher: a.Publisher,
			Identifier: a.Identifier, Source: a.Source}); m == nil || m.ID != e.ID {
			continue
		}
		i, ok := at[a.MachineID]
		if !ok {
			at[a.MachineID] = len(out)
			out = append(out, a)
		} else if cve.CompareVersions(cve.NormalizeVersion(a.Version), cve.NormalizeVersion(out[i].Version)) > 0 {
			out[i] = a
		}
	}
	return out, nil
}

// outdatedTargets, uygulamanın eski sürümünü çalıştıran makineleri ve her biri için uygun
// yükleyiciyi döner. Makinede güncel bir kurulum da varsa eski kopya yok sayılır.
func (s *Server) outdatedTargets(ctx context.Context, e *catalog.Entry, names, scope []string, auto bool) ([]fixTarget, error) {
	list, err := s.newestInstances(ctx, e, names, scope)
	if err != nil {
		return nil, err
	}
	var out []fixTarget
	for _, a := range list {
		if !e.Outdated(a.Version) {
			continue
		}
		t := catalog.Target{GOARCH: a.GOARCH, AppArch: a.AppArch}
		if e.Platform == protocol.PlatformWindows {
			t.Family = familyOf(a.Source)
		}
		in, same, ok := e.Choose(t)
		if !ok || (auto && !same && !crossFamily[e.ID]) {
			continue
		}
		out = append(out, fixTarget{a.MachineID, in})
	}
	return out, nil
}

// installTargets, seçilen makineler için uygun yükleyicileri döner (yeni kurulum).
func (s *Server) installTargets(ctx context.Context, e *catalog.Entry, ids []string) ([]fixTarget, error) {
	archs, err := s.store.MachineArchs(ctx, e.Platform, ids)
	if err != nil {
		return nil, err
	}
	var out []fixTarget
	for _, id := range ids {
		if arch, ok := archs[id]; ok {
			if in, _, ok := e.Choose(catalog.Target{GOARCH: arch}); ok {
				out = append(out, fixTarget{id, in})
			}
		}
	}
	return out, nil
}

// --- Döngü ---

func (s *Server) remediationLoop(ctx context.Context) {
	tick := time.NewTicker(remediationEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.catalog.wakeFix:
		}
		s.processDeployRequests(ctx)
		s.runPolicies(ctx)
	}
}

// runPolicies, etkin politikaları çalıştırır.
func (s *Server) runPolicies(ctx context.Context) {
	list, err := s.store.ListPolicies(ctx)
	if err != nil {
		s.log.Warn("iyileştirme politikaları okunamadı", "hata", err)
		return
	}
	for _, p := range list {
		if !p.Enabled || ctx.Err() != nil {
			continue
		}
		res, err := s.runPolicy(ctx, p)
		if err != nil {
			s.log.Error("iyileştirme politikası çalışmadı", "politika", p.Name, "hata", err)
			res = "Hata: " + err.Error()
		}
		if err := s.store.PolicyRan(ctx, p.ID, res, s.now()); err != nil {
			s.log.Warn("politika sonucu yazılamadı", "hata", err)
		}
	}
}

// runPolicy, politikanın kapsadığı ihtiyaçlar için paketleri hazırlatır ve hazır olanları
// gönderir. Özet metin döner.
func (s *Server) runPolicy(ctx context.Context, p store.RemediationPolicy) (string, error) {
	r := p.Rules
	var allowed map[string]bool // nil: tüm makineler
	if len(r.GroupIDs) > 0 {
		allowed = map[string]bool{}
		for _, gid := range r.GroupIDs {
			g, err := s.store.GetGroup(ctx, gid)
			if errors.Is(err, store.ErrNotFound) {
				continue // silinen grup kapsamı genişletmez
			}
			if err != nil {
				return "", err
			}
			ids, err := s.store.GroupMachineIDs(ctx, g, nil)
			if err != nil {
				return "", err
			}
			for _, id := range ids {
				allowed[id] = true
			}
		}
	}
	needs, err := s.fleetNeeds(ctx, nil)
	if err != nil {
		return "", err
	}
	var actions, machines, preparing, failed int
	for _, n := range needs {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if n.Machines == 0 || n.Hold != "" || !slices.Contains(r.Platforms, n.Platform) || slices.Contains(r.Exclude, n.ID) ||
			(n.Kind == needApp && !r.Apps) || (n.Kind == needPatch && !r.OSPatches) {
			continue
		}
		if r.Trigger == "vulnerable" && !n.vulnerable(r.MinRisk) {
			continue
		}
		if n.Kind == needPatch && (n.class == "Drivers" || n.class == "Upgrades") {
			continue // sürücüler ve özellik güncellemeleri politikayla gönderilmez
		}
		var a, m, pr, f int
		if n.Kind == needApp {
			a, m, pr, f, err = s.fixApp(ctx, p, n, allowed)
		} else {
			a, m, pr, f, err = s.fixPatch(ctx, p, n, allowed)
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w", n.Name, err)
		}
		actions, machines, preparing, failed = actions+a, machines+m, preparing+pr, failed+f
	}
	return fmt.Sprintf("%d aksiyon, %d makine; %d paket hazırlanıyor, %d paket hazırlanamadı", actions, machines, preparing, failed), nil
}

// eligible, otomatik gönderimde daha önce denenen makineleri eler: süren veya başarılı
// dağıtım, onaylanmayan (iptal edilen) dağıtım ve üst üste başarısız olanlar yeniden gönderilmez.
func eligible(ids []string, allowed map[string]bool, hist map[string]store.TargetHistory) []string {
	var out []string
	for _, id := range ids {
		h := hist[id]
		if (allowed != nil && !allowed[id]) || h.Open > 0 || h.Succeeded > 0 || h.Cancelled > 0 || h.Failed >= maxAutoFailures {
			continue
		}
		out = append(out, id)
	}
	return out
}

func (s *Server) fixApp(ctx context.Context, p store.RemediationPolicy, n need, allowed map[string]bool) (actions, machines, preparing, failed int, err error) {
	e := s.catalog.index.Load().Get(n.ID)
	if e == nil {
		return
	}
	targets, err := s.outdatedTargets(ctx, e, n.names, nil, true)
	if err != nil {
		return
	}
	byVariant := map[string][]string{}
	installers := map[string]catalog.Installer{}
	for _, t := range targets {
		if allowed == nil || allowed[t.MachineID] {
			v := variantOf(t.Installer)
			byVariant[v] = append(byVariant[v], t.MachineID)
			installers[v] = t.Installer
		}
	}
	for v, ids := range byVariant {
		b, berr := s.ensureEntryBuild(ctx, e, installers[v], "politika: "+p.Name, false)
		if berr != nil {
			err = berr
			return
		}
		switch b.Status {
		case store.BuildQueued, store.BuildRunning:
			preparing++
			continue
		case store.BuildFailed:
			failed++
			continue
		}
		hist, herr := s.store.PackageHistory(ctx, *b.PackageID)
		if herr != nil {
			err = herr
			return
		}
		if ids = eligible(ids, allowed, hist); len(ids) == 0 {
			continue
		}
		if err = s.deployBuilt(ctx, *b.PackageID, ids, policyDraft(p)); err != nil {
			return
		}
		actions, machines = actions+1, machines+len(ids)
	}
	return
}

func (s *Server) fixPatch(ctx context.Context, p store.RemediationPolicy, n need, allowed map[string]bool) (actions, machines, preparing, failed int, err error) {
	list, err := s.store.PatchMachines(ctx, n.ID, nil)
	if err != nil {
		return
	}
	ids := make([]string, len(list))
	for i, m := range list {
		ids[i] = m.ID
	}
	// Ajan üzerinden (Windows Update / softwareupdate) gönderilmiş olanlar da geçmişe katılır.
	hist, err := s.store.PatchHistory(ctx, n.ID)
	if err != nil {
		return
	}
	if ids = eligible(ids, allowed, hist); len(ids) == 0 {
		return
	}
	if n.Platform == protocol.PlatformWindows {
		b, berr := s.ensurePatchBuild(ctx, n.ID, n.Name, "politika: "+p.Name, false)
		if berr != nil {
			err = berr
			return
		}
		switch b.Status {
		case store.BuildQueued, store.BuildRunning:
			preparing++
			return
		case store.BuildReady:
			if hist, err = s.store.PackageHistory(ctx, *b.PackageID); err != nil {
				return
			}
			if ids = eligible(ids, allowed, hist); len(ids) == 0 {
				return
			}
			if err = s.deployBuilt(ctx, *b.PackageID, ids, policyDraft(p)); err == nil {
				actions, machines = 1, len(ids)
			}
			return
		case store.BuildFailed:
			if !b.Permanent {
				failed++
				return
			}
			// Katalogda dosyası yok: makine kendi güncelleme kaynağından (WSUS / Windows Update) kurar.
		}
	}
	if _, err = s.deployPatchViaAgent(ctx, n, ids, policyDraft(p)); err == nil {
		actions, machines = 1, len(ids)
	}
	return
}

func policyDraft(p store.RemediationPolicy) actionDraft {
	d := actionDraft{Actor: actor{Type: store.ActorSystem, Name: "politika: " + p.Name}, Status: store.ActionActive,
		RespectWindows: p.Rules.RespectWindows, RetryCount: 1, RetryDelayMinutes: 60, RemediationID: p.ID,
		Audit: map[string]any{"policy_id": p.ID, "policy": p.Name}}
	if p.Rules.Mode == "approval" {
		d.Status = store.ActionPendingApproval
	}
	if pc := p.Rules.PilotPercent; pc > 0 && pc < 100 {
		d.Rollout = &store.Rollout{MinSuccessPercent: p.Rules.MinSuccessPercent,
			Stages: []store.RolloutStage{{Percent: pc}, {Percent: 100 - pc, DelayHours: p.Rules.PilotHours}}}
	}
	return d
}

// remediationExpiry, otomatik oluşturulan aksiyonların geçerliliğidir: kapalı makineler ve
// haftalık bakım pencereleri için yeterince uzundur.
const remediationExpiry = 14 * 24 * time.Hour

func (s *Server) finishDraft(ctx context.Context, d actionDraft, ids []string) (actionDraft, error) {
	set, err := s.store.GetTransferSettings(ctx)
	if err != nil {
		return d, err
	}
	d.BandwidthKbps = set.PerClientKbps
	d.MachineIDs = ids
	if len(ids) < pilotMinTargets {
		d.Rollout = nil
	}
	d.Job.IssuedAt = s.now().UTC()
	if d.Job.ExpiresAt.IsZero() {
		d.Job.ExpiresAt = s.now().Add(remediationExpiry).UTC()
	}
	d.Job.RescanAfter = true
	return d, nil
}

// deployBuilt, hazırlanmış paketi gönderir.
func (s *Server) deployBuilt(ctx context.Context, packageID string, ids []string, d actionDraft) error {
	_, err := s.submitBuilt(ctx, packageID, ids, d)
	return err
}

func (s *Server) submitBuilt(ctx context.Context, packageID string, ids []string, d actionDraft) (*store.Action, error) {
	pkg, err := s.store.GetPackage(ctx, packageID)
	if err != nil {
		return nil, err
	}
	d.Job.Kind, d.Job.TimeoutSeconds = protocol.JobDeployPackage, 3600
	if strings.HasPrefix(pkg.CatalogID, msuPrefix) {
		d.Job.TimeoutSeconds, d.Job.FullRescan = 7200, true
	}
	packageJob(&d.Job, pkg)
	d.PackageID, d.Name = pkg.ID, cmp.Or(d.Name, pkg.Name+" "+pkg.Version)
	if d, err = s.finishDraft(ctx, d, ids); err != nil {
		return nil, err
	}
	return s.submitAction(ctx, d)
}

// deployPatchViaAgent, güncellemeyi makinenin kendi güncelleme kaynağından kurdurur.
func (s *Server) deployPatchViaAgent(ctx context.Context, n need, ids []string, d actionDraft) (*store.Action, error) {
	shell, command, codes, err := patchJob(n.Platform, []string{n.ID})
	if err != nil {
		return nil, err
	}
	d.Job.Kind, d.Job.TimeoutSeconds = protocol.JobDeployPatch, 7200
	d.Job.Shell, d.Job.Command, d.Job.SuccessCodes, d.Job.Patches = shell, command, codes, []string{n.ID}
	d.Name = cmp.Or(d.Name, n.Name)
	if d, err = s.finishDraft(ctx, d, ids); err != nil {
		return nil, err
	}
	return s.submitAction(ctx, d)
}

// --- Elle başlatılan katalog dağıtımları ---

// deploySpec, deploy_requests.request içeriğidir. Hedefler istek anında kullanıcının
// kapsamına göre çözülmüştür.
type deploySpec struct {
	MachineIDs     []string       `json:"machine_ids"`
	Update         bool           `json:"update"` // yalnızca eski sürümü olanlar; yükleyici kurulu uygulamaya göre seçilir
	Names          []string       `json:"names,omitempty"`
	RespectWindows bool           `json:"respect_windows"`
	Rollout        *store.Rollout `json:"rollout,omitempty"`
}

func (s *Server) processDeployRequests(ctx context.Context) {
	list, err := s.store.ListDeployRequests(ctx, true, 100)
	if err != nil {
		s.log.Warn("bekleyen katalog dağıtımları okunamadı", "hata", err)
		return
	}
	for _, d := range list {
		if ctx.Err() != nil {
			return
		}
		done, ids, msg := s.processDeploy(ctx, d)
		if !done {
			continue
		}
		if err := s.store.FinishDeployRequest(ctx, d.ID, ids, msg, s.now()); err != nil {
			s.log.Error("katalog dağıtımı kapatılamadı", "hata", err)
		}
	}
}

// processDeploy, isteğin paketleri hazırsa aksiyonları oluşturur. done false ise beklemeye
// devam edilir.
func (s *Server) processDeploy(ctx context.Context, d store.DeployRequest) (done bool, actions []string, msg string) {
	var spec deploySpec
	if err := json.Unmarshal(d.Request, &spec); err != nil {
		return true, nil, "istek okunamadı"
	}
	draft := actionDraft{Actor: actor{Type: store.ActorUser, Name: d.Username, IP: d.SourceIP}, Status: store.ActionActive,
		RespectWindows: spec.RespectWindows, Rollout: spec.Rollout, RetryCount: 1, RetryDelayMinutes: 30,
		Audit: map[string]any{"deploy_request": d.ID}}
	if d.UserID != nil {
		draft.Actor.ID = *d.UserID
	}
	type part struct {
		build *store.PackageBuild
		ids   []string
	}
	var parts []part
	if strings.HasPrefix(d.CatalogID, msuPrefix) {
		b, err := s.ensurePatchBuild(ctx, d.CatalogID[len(msuPrefix):], d.Name, d.Username, false)
		if err != nil {
			return false, nil, ""
		}
		parts = append(parts, part{b, spec.MachineIDs})
	} else {
		e := s.catalog.index.Load().Get(d.CatalogID)
		if e == nil {
			return true, nil, "uygulama katalogdan kaldırılmış"
		}
		var targets []fixTarget
		var err error
		if spec.Update {
			targets, err = s.outdatedTargets(ctx, e, spec.Names, nil, false)
			targets = slices.DeleteFunc(targets, func(t fixTarget) bool { return !slices.Contains(spec.MachineIDs, t.MachineID) })
		} else {
			targets, err = s.installTargets(ctx, e, spec.MachineIDs)
		}
		if err != nil {
			return false, nil, ""
		}
		idx := map[string]int{}
		for _, t := range targets {
			v := variantOf(t.Installer)
			i, ok := idx[v]
			if !ok {
				b, err := s.ensureEntryBuild(ctx, e, t.Installer, d.Username, false)
				if err != nil {
					return false, nil, ""
				}
				i = len(parts)
				idx[v] = i
				parts = append(parts, part{build: b})
			}
			parts[i].ids = append(parts[i].ids, t.MachineID)
		}
	}
	if len(parts) == 0 {
		return true, nil, "uygun makine kalmadı"
	}
	for _, p := range parts {
		if p.build.Status == store.BuildQueued || p.build.Status == store.BuildRunning {
			return false, nil, ""
		}
	}
	var errs []string
	for _, p := range parts {
		if p.build.Status == store.BuildFailed && p.build.Permanent && strings.HasPrefix(d.CatalogID, msuPrefix) {
			// Tek başına kurulabilir dosyası yok: makine kendi güncelleme kaynağından kurar.
			a, err := s.deployPatchViaAgent(ctx, need{ID: d.CatalogID[len(msuPrefix):], Name: d.Name, Platform: protocol.PlatformWindows}, p.ids, draft)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			actions = append(actions, a.ID)
			continue
		}
		if p.build.Status == store.BuildFailed {
			errs = append(errs, p.build.Error)
			continue
		}
		a, err := s.submitBuilt(ctx, *p.build.PackageID, p.ids, draft)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		actions = append(actions, a.ID)
	}
	return true, actions, strings.Join(errs, "; ")
}
