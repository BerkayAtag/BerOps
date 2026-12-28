package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BerkayAtag/BerOps/server/internal/auth"
	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

type catalogItem struct {
	ID           string               `json:"id"`
	Platform     string               `json:"platform"`
	Name         string               `json:"name"`
	Publisher    string               `json:"publisher"`
	Version      string               `json:"version"`
	Description  string               `json:"description"`
	Homepage     string               `json:"homepage"`
	License      string               `json:"license"`
	Featured     bool                 `json:"featured"`
	Archs        []string             `json:"archs"`
	Verified     bool                 `json:"verified"` // tüm yükleyicilerin yayımlanmış SHA-256 özeti var
	Dependencies []string             `json:"dependencies"`
	Builds       []store.PackageBuild `json:"builds"`
}

func newCatalogItem(e *catalog.Entry) catalogItem {
	it := catalogItem{ID: e.ID, Platform: e.Platform, Name: e.Name, Publisher: e.Publisher, Version: e.Version, Description: e.Description,
		Homepage: e.Homepage, License: e.License, Featured: e.Featured, Verified: true, Archs: []string{},
		Dependencies: append([]string{}, e.Dependencies...), Builds: []store.PackageBuild{}}
	if !strings.HasPrefix(it.Homepage, "https://") && !strings.HasPrefix(it.Homepage, "http://") {
		it.Homepage = ""
	}
	for _, in := range e.Installers {
		if !slices.Contains(it.Archs, in.Arch) {
			it.Archs = append(it.Archs, in.Arch)
		}
		it.Verified = it.Verified && in.SHA256 != ""
	}
	return it
}

func (s *Server) withProgress(list []store.PackageBuild) []store.PackageBuild {
	s.catalog.mu.Lock()
	defer s.catalog.mu.Unlock()
	for i := range list {
		list[i].Progress = s.catalog.progress[list[i].ID]
	}
	return list
}

func (s *Server) handleListCatalog(w http.ResponseWriter, r *http.Request, _ *store.Session) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	page = max(page, 1)
	size, _ := strconv.Atoi(q.Get("page_size"))
	if size < 1 || size > 100 {
		size = 30
	}
	platform := q.Get("platform")
	if platform != "" && platform != protocol.PlatformWindows && platform != protocol.PlatformDarwin || len(q.Get("q")) > 200 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Geçersiz arama")
		return
	}
	entries, total := s.catalog.index.Load().Search(platform, q.Get("q"), size, (page-1)*size)
	items, ids := make([]catalogItem, len(entries)), make([]string, len(entries))
	for i, e := range entries {
		items[i], ids[i] = newCatalogItem(e), e.ID
	}
	builds, err := s.store.ListBuilds(r.Context(), ids, 500)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	for _, b := range s.withProgress(builds) {
		if i := slices.Index(ids, b.CatalogID); i >= 0 && b.Version == items[i].Version {
			items[i].Builds = append(items[i].Builds, b)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "page_size": size})
}

func (s *Server) handleCatalogStatus(w http.ResponseWriter, r *http.Request, _ *store.Session) {
	f := s.catalog.index.Load().File
	count := map[string]int{protocol.PlatformWindows: 0, protocol.PlatformDarwin: 0}
	for _, e := range f.Entries {
		count[e.Platform]++
	}
	builds, err := s.store.ListBuilds(r.Context(), nil, 30)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	deploys, err := s.store.ListDeployRequests(r.Context(), false, 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	builds = s.withProgress(builds)
	s.catalog.mu.Lock()
	out := map[string]any{"enabled": s.cfg.Catalog.Enabled, "generated": f.Generated, "counts": count, "syncing": s.catalog.syncing,
		"last_sync_at": nilTime(s.catalog.lastSync), "last_error": s.catalog.lastErr, "builds": builds, "deploys": deploys}
	s.catalog.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

func nilTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (s *Server) handleSyncCatalog(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	if !s.catalogOnline(w) {
		return
	}
	poke(s.catalog.wakeSync)
	s.audit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "catalog.sync", TargetType: "catalog", Result: store.ResultSuccess, SourceIP: clientIP(r)})
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) catalogOnline(w http.ResponseWriter) bool {
	if s.cfg.Catalog.Enabled {
		return true
	}
	writeError(w, http.StatusConflict, codeCatalogDisabled, "Hazır paket kataloğu sunucu yapılandırmasında kapalı (catalog.enabled)")
	return false
}

// handlePrepareCatalog, uygulamanın tüm yükleyicilerini (veya yalnızca x64/universal olanı)
// kütüphaneye hazırlatır.
func (s *Server) handlePrepareCatalog(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if !decodeJSON(w, r, &req, 64<<10) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 200 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "1-200 uygulama seçilmeli")
		return
	}
	if !s.catalogOnline(w) {
		return
	}
	ix := s.catalog.index.Load()
	out := []store.PackageBuild{}
	for _, id := range req.IDs {
		e := ix.Get(id)
		if e == nil {
			writeError(w, http.StatusNotFound, codeNotFound, "Katalogda bulunamadı: "+id)
			return
		}
		goarchs := []string{"amd64"}
		if e.Platform == protocol.PlatformDarwin {
			goarchs = []string{"arm64", "amd64"}
		}
		seen := map[string]bool{}
		for _, a := range goarchs {
			in, _, ok := e.Choose(catalog.Target{GOARCH: a})
			if !ok || seen[variantOf(in)] {
				continue
			}
			seen[variantOf(in)] = true
			b, err := s.ensureEntryBuild(r.Context(), e, in, sess.User.Username, true)
			if err != nil {
				writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
				return
			}
			out = append(out, *b)
		}
	}
	s.audit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "catalog.prepare", TargetType: "catalog", Result: store.ResultSuccess, SourceIP: clientIP(r), Params: map[string]any{"ids": req.IDs}})
	writeJSON(w, http.StatusAccepted, map[string]any{"builds": out})
}

type catalogDeployRequest struct {
	// ID, katalog kimliği (winget:…, cask:…) veya Windows güncellemesi (msu:<UpdateID>).
	ID         string   `json:"id"`
	MachineIDs []string `json:"machine_ids"`
	GroupIDs   []string `json:"group_ids"`
	// AllMachines, Update ile birlikte "eski sürümü olan tüm makineler" demektir.
	AllMachines    bool           `json:"all_machines"`
	Update         bool           `json:"update"`
	RespectWindows bool           `json:"respect_windows"`
	Rollout        *store.Rollout `json:"rollout"`
}

// handleDeployCatalog, paketi hazırlatır ve hazır olunca seçilen makinelere gönderir.
func (s *Server) handleDeployCatalog(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	var req catalogDeployRequest
	if !decodeJSON(w, r, &req, 2<<20) {
		return
	}
	patch := strings.HasPrefix(req.ID, msuPrefix)
	perm := auth.PermActionsDeployPackage
	if patch {
		perm = auth.PermActionsDeployPatch
	}
	// Kütüphanede olmayan bir paketi eklemek yükleme iznidir; teknisyen yalnızca hazır paketi gönderir.
	if !s.requirePerm(w, r, sess, perm) || !s.requirePerm(w, r, sess, auth.PermPackagesUpload) {
		return
	}
	if !s.catalogOnline(w) {
		return
	}
	if err := validateRollout(req.Rollout); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	if len(req.GroupIDs) > 50 || len(req.MachineIDs) > 10000 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "En fazla 50 grup ve 10000 makine seçilebilir")
		return
	}
	scope := sess.User.Scope()
	inScope, err := s.store.ActiveMachineIDs(r.Context(), scope)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	known := make(map[string]bool, len(inScope))
	for _, id := range inScope {
		known[id] = true
	}
	var ids []string
	add := func(list []string) {
		for _, id := range list {
			if id = strings.ToLower(id); known[id] {
				ids = append(ids, id)
				delete(known, id)
			}
		}
	}
	for _, id := range req.MachineIDs {
		if !known[strings.ToLower(id)] {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "Seçilen makinelerden bazıları aktif değil veya yetki kapsamınızın dışında")
			return
		}
	}
	add(req.MachineIDs)
	for _, gid := range req.GroupIDs {
		g, ok := s.groupFromID(w, r, gid)
		if !ok {
			return
		}
		list, err := s.store.GroupMachineIDs(r.Context(), g, scope)
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		add(list)
	}
	if req.AllMachines {
		add(inScope)
	}

	spec := deploySpec{MachineIDs: ids, Update: req.Update, RespectWindows: req.RespectWindows, Rollout: req.Rollout}
	var name string
	if patch {
		title, _, platform, err := s.store.MissingPatchInfo(r.Context(), req.ID[len(msuPrefix):])
		if errors.Is(err, store.ErrNotFound) || (err == nil && platform != protocol.PlatformWindows) {
			writeError(w, http.StatusNotFound, codeNotFound, "Bu güncelleme hiçbir Windows makinesinde eksik değil")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		list, err := s.store.PatchMachines(r.Context(), req.ID[len(msuPrefix):], scope)
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		missing := map[string]bool{}
		for _, m := range list {
			missing[m.ID] = true
		}
		spec.MachineIDs = slices.DeleteFunc(spec.MachineIDs, func(id string) bool { return !missing[id] })
		spec.Update, name = false, title
	} else {
		e := s.catalog.index.Load().Get(req.ID)
		if e == nil {
			writeError(w, http.StatusNotFound, codeNotFound, "Katalogda bulunamadı")
			return
		}
		name = e.Name + " " + e.Version
		var targets []fixTarget
		if req.Update {
			needs, err := s.fleetNeeds(r.Context(), scope)
			if err != nil {
				writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
				return
			}
			if i := slices.IndexFunc(needs, func(n need) bool { return n.ID == e.ID }); i >= 0 {
				spec.Names = needs[i].names
			}
			targets, err = s.outdatedTargets(r.Context(), e, spec.Names, scope, false)
			if err != nil {
				writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
				return
			}
		} else if targets, err = s.installTargets(r.Context(), e, ids); err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		sel := map[string]bool{}
		for _, id := range ids {
			sel[id] = true
		}
		spec.MachineIDs = nil
		for _, t := range targets {
			if sel[t.MachineID] {
				spec.MachineIDs = append(spec.MachineIDs, t.MachineID)
			}
		}
	}
	if len(spec.MachineIDs) == 0 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Seçilenler arasında bu paketin gönderilebileceği makine yok")
		return
	}
	d := store.DeployRequest{CatalogID: req.ID, Name: name, Request: rawJSON(spec), Username: sess.User.Username, SourceIP: clientIP(r), CreatedAt: s.now()}
	if sess.User.ID != "" {
		uid := sess.User.ID
		d.UserID = &uid
	}
	out, err := s.store.CreateDeployRequest(r.Context(), d)
	if err != nil {
		s.log.Error("katalog dağıtımı kaydedilemedi", "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	s.audit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "catalog.deploy", TargetType: "catalog", TargetID: req.ID, Result: store.ResultSuccess, SourceIP: clientIP(r),
		Params: map[string]any{"name": name, "machines": len(spec.MachineIDs), "update": req.Update, "request": out.ID}})
	poke(s.catalog.wakeFix)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": out.ID, "name": name, "machines": len(spec.MachineIDs)})
}

// --- Otomatik iyileştirme ---

func (s *Server) handleListNeeds(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	list, err := s.fleetNeeds(r.Context(), sess.User.Scope())
	if err != nil {
		s.log.Error("ihtiyaçlar hesaplanamadı", "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	ids := make([]string, len(list))
	ix := s.catalog.index.Load()
	vulnerable := 0
	for i, n := range list {
		ids[i] = n.ID
		if n.Kind == needPatch {
			ids[i] = msuPrefix + strings.ToLower(n.ID)
		}
		if n.vulnerable(0) {
			vulnerable++
		}
	}
	builds, err := s.store.ListBuilds(r.Context(), ids, 5000)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	byID := map[string]store.PackageBuild{}
	for _, b := range s.withProgress(builds) {
		if e := ix.Get(b.CatalogID); e != nil && e.Version != b.Version {
			continue
		}
		if _, ok := byID[b.CatalogID]; !ok {
			byID[b.CatalogID] = b
		}
	}
	for i := range list {
		if b, ok := byID[ids[i]]; ok {
			list[i].Build = &b
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "vulnerable": vulnerable})
}

func (s *Server) handleListPolicies(w http.ResponseWriter, r *http.Request, _ *store.Session) {
	list, err := s.store.ListPolicies(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) validatePolicy(r *http.Request, p *store.RemediationPolicy) error {
	p.Name = strings.TrimSpace(p.Name)
	ru := &p.Rules
	if n := utf8.RuneCountInString(p.Name); n < 1 || n > 100 {
		return errors.New("ad 1-100 karakter olmalı")
	}
	if ru.Mode != "auto" && ru.Mode != "approval" {
		return errors.New("çalışma biçimi auto veya approval olmalı")
	}
	if ru.Trigger != "vulnerable" && ru.Trigger != "outdated" {
		return errors.New("tetikleyici vulnerable veya outdated olmalı")
	}
	if !ru.Apps && !ru.OSPatches {
		return errors.New("uygulamalar veya işletim sistemi güncellemeleri seçilmeli")
	}
	if len(ru.Platforms) == 0 {
		return errors.New("en az bir platform seçilmeli")
	}
	for _, pl := range ru.Platforms {
		if pl != protocol.PlatformWindows && pl != protocol.PlatformDarwin {
			return errors.New("platform geçersiz")
		}
	}
	if ru.MinRisk < 0 || ru.MinRisk > 100 || ru.PilotPercent < 0 || ru.PilotPercent > 99 || ru.PilotHours < 0 || ru.PilotHours > 168 ||
		ru.MinSuccessPercent < 0 || ru.MinSuccessPercent > 100 {
		return errors.New("risk, pilot veya başarı değerleri geçersiz")
	}
	if len(ru.GroupIDs) > 50 || len(ru.Exclude) > 1000 {
		return errors.New("en fazla 50 grup ve 1000 istisna")
	}
	for _, id := range ru.GroupIDs {
		if !validUUID(id) {
			return errors.New("grup bulunamadı")
		}
		if _, err := s.store.GetGroup(r.Context(), id); err != nil {
			return errors.New("grup bulunamadı")
		}
	}
	for _, x := range ru.Exclude {
		if x == "" || len(x) > 250 {
			return errors.New("istisna geçersiz")
		}
	}
	if ru.GroupIDs == nil {
		ru.GroupIDs = []string{}
	}
	if ru.Exclude == nil {
		ru.Exclude = []string{}
	}
	return nil
}

func (s *Server) handleSavePolicy(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	var req struct {
		Name    string                 `json:"name"`
		Enabled bool                   `json:"enabled"`
		Rules   store.RemediationRules `json:"rules"`
	}
	if !decodeJSON(w, r, &req, 256<<10) {
		return
	}
	// Politikalar tüm filoda çalışır; kapsamı kısıtlı kullanıcı yönetemez.
	if sess.User.Scope() != nil {
		s.requirePermDenied(r, sess, "kapsamlı kullanıcı filo politikası yönetemez")
		writeError(w, http.StatusForbidden, codeForbidden, "Yetki kapsamınız politikaları yönetmeye uygun değil")
		return
	}
	p := store.RemediationPolicy{ID: r.PathValue("id"), Name: req.Name, Enabled: req.Enabled, Rules: req.Rules}
	if p.ID != "" && !validUUID(p.ID) {
		writeError(w, http.StatusNotFound, codeNotFound, "Politika bulunamadı")
		return
	}
	if err := s.validatePolicy(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	// Kritik ayar: denetim kaydı yazılamazsa politika değişmez.
	if err := s.store.AppendAudit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "remediation.policy.save", TargetType: "remediation_policy", TargetID: p.ID, Result: store.ResultSuccess,
		SourceIP: clientIP(r), OccurredAt: s.now(), Params: map[string]any{"name": p.Name, "enabled": p.Enabled, "rules": p.Rules}}); err != nil {
		writeError(w, http.StatusServiceUnavailable, codeInternal, "Denetim kaydı yazılamadığı için politika kaydedilmedi")
		return
	}
	id, err := s.store.SavePolicy(r.Context(), p, sess.User.ID)
	switch {
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, codeConflict, "Bu adda bir politika zaten var")
		return
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "Politika bulunamadı")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	if p.Enabled {
		poke(s.catalog.wakeFix)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) handleDeletePolicy(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	id := r.PathValue("id")
	if sess.User.Scope() != nil || !validUUID(id) {
		writeError(w, http.StatusNotFound, codeNotFound, "Politika bulunamadı")
		return
	}
	if err := s.store.DeletePolicy(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Politika bulunamadı")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	s.audit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "remediation.policy.delete", TargetType: "remediation_policy", TargetID: id, Result: store.ResultSuccess, SourceIP: clientIP(r)})
	w.WriteHeader(http.StatusNoContent)
}

// handleRunRemediation, politikaları beklemeden çalıştırır.
func (s *Server) handleRunRemediation(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	s.catalog.needs.invalidate()
	poke(s.catalog.wakeFix)
	s.audit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "remediation.run", Result: store.ResultSuccess, SourceIP: clientIP(r)})
	w.WriteHeader(http.StatusAccepted)
}
