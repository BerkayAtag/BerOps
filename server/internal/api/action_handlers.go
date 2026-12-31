package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BerkayAtag/BerOps/server/internal/ad"
	"github.com/BerkayAtag/BerOps/server/internal/auth"
	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/cve"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// --- Paket deposu ---

func (s *Server) packageDir() string { return filepath.Join(s.cfg.DataDir, "packages") }

func (s *Server) packagePath(sha string) string { return filepath.Join(s.packageDir(), sha) }

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// installerRules, platform başına izin verilen yükleyici türleri, dosya uzantıları ve
// varsayılan kurulum komutlarıdır.
var installerRules = map[string]map[string]struct {
	ext     string
	command string
	shell   string
	codes   []int32
}{
	protocol.PlatformWindows: {
		protocol.InstallerMSI:  {".msi", `msiexec.exe /i "{file}" /qn /norestart`, protocol.ShellCmd, []int32{0, 1641, 3010}},
		protocol.InstallerEXE:  {".exe", "", protocol.ShellCmd, []int32{0}},
		protocol.InstallerFile: {"", "", protocol.ShellPowerShell, []int32{0}},
	},
	protocol.PlatformDarwin: {
		protocol.InstallerPKG:  {".pkg", `/usr/sbin/installer -pkg "{file}" -target /`, protocol.ShellSh, []int32{0}},
		protocol.InstallerDMG:  {".dmg", "", protocol.ShellSh, []int32{0}}, // boşsa ajan imajı bağlayıp kurar
		protocol.InstallerFile: {"", "", protocol.ShellZsh, []int32{0}},
	},
}

type packageMeta struct {
	Name           string  `json:"name"`
	Version        string  `json:"version"`
	Publisher      string  `json:"publisher"`
	Platform       string  `json:"platform"`
	Description    string  `json:"description"`
	Installer      string  `json:"installer"`
	InstallCommand string  `json:"install_command"`
	Shell          string  `json:"shell"`
	SuccessCodes   []int32 `json:"success_codes"`
	DetectName     string  `json:"detect_name"`
}

// validate, meta veriyi doğrular ve varsayılanları doldurur.
func (m *packageMeta) validate(fileName string) error {
	m.Name, m.Version = strings.TrimSpace(m.Name), strings.TrimSpace(m.Version)
	if m.Name == "" || utf8.RuneCountInString(m.Name) > 200 {
		return errors.New("paket adı 1-200 karakter olmalı")
	}
	if m.Version == "" || len(m.Version) > 100 {
		return errors.New("sürüm 1-100 karakter olmalı")
	}
	if len(m.Publisher) > 200 || len(m.Description) > 4000 || len(m.InstallCommand) > 8000 || len(m.DetectName) > 300 {
		return errors.New("alanlardan biri çok uzun")
	}
	rules, ok := installerRules[m.Platform]
	if !ok {
		return errors.New("platform windows veya darwin olmalı")
	}
	rule, ok := rules[m.Installer]
	if !ok {
		return fmt.Errorf("%s için geçersiz yükleyici türü: %s", m.Platform, m.Installer)
	}
	if rule.ext != "" && !strings.EqualFold(filepath.Ext(fileName), rule.ext) {
		return fmt.Errorf("%s paketi %s uzantılı olmalı", m.Installer, rule.ext)
	}
	m.InstallCommand = strings.TrimSpace(m.InstallCommand)
	if m.InstallCommand == "" {
		m.InstallCommand = rule.command
	}
	if m.InstallCommand == "" && m.Installer != protocol.InstallerDMG {
		return errors.New("bu yükleyici türü için kurulum komutu gerekli ({file} indirilen dosyanın yoludur)")
	}
	if m.Shell == "" {
		m.Shell = rule.shell
	}
	if !protocol.ValidShell(m.Platform, m.Shell) {
		return fmt.Errorf("%s için geçersiz kabuk: %s", m.Platform, m.Shell)
	}
	if len(m.SuccessCodes) == 0 {
		m.SuccessCodes = rule.codes
	}
	if len(m.SuccessCodes) > 20 {
		return errors.New("en fazla 20 başarı kodu")
	}
	if m.DetectName != "" {
		if _, err := regexp.Compile("(?i)" + m.DetectName); err != nil {
			return fmt.Errorf("uygulama adı kalıbı geçersiz: %w", err)
		}
	}
	return nil
}

// safeFileName, yüklenen dosyanın yalnızca adını alır ve yol/denetim karakterlerini atar.
func safeFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	if name == "." || name == ".." || name == "" {
		return ""
	}
	if len(name) > 255 {
		name = name[len(name)-255:]
	}
	return name
}

// handleUploadPackage, multipart isteği akış halinde işler: önce "metadata" (JSON), sonra
// "file" parçası. Dosya diske yazılırken SHA-256 hesaplanır; dosya içerik adresli saklanır.
func (s *Server) handleUploadPackage(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, codeUnsupportedMedia, "İçerik türü multipart/form-data olmalı")
		return
	}
	set, err := s.store.GetTransferSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	// Büyük yüklemeler genel okuma/yazma zaman aşımına takılmaz.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(6 * time.Hour))
	_ = rc.SetWriteDeadline(time.Now().Add(6 * time.Hour))
	maxBytes := int64(set.MaxUploadMB) << 20
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Çok parçalı gövde okunamadı")
		return
	}

	var meta *packageMeta
	var sha, fileName string
	var size int64
	tmpDir := filepath.Join(s.packageDir(), ".tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "Çok parçalı gövde okunamadı")
			return
		}
		switch part.FormName() {
		case "metadata":
			var m packageMeta
			dec := json.NewDecoder(io.LimitReader(part, 64<<10))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&m); err != nil {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, "Paket bilgisi geçersiz: "+err.Error())
				return
			}
			meta = &m
		case "file":
			if meta == nil {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, "metadata parçası dosyadan önce gönderilmeli")
				return
			}
			fileName = safeFileName(part.FileName())
			if fileName == "" {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, "Dosya adı geçersiz")
				return
			}
			if err := meta.validate(fileName); err != nil {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
				return
			}
			tmp, err := os.CreateTemp(tmpDir, "yukleme-*")
			if err != nil {
				writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
				return
			}
			h := sha256.New()
			n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(part, maxBytes+1))
			closeErr := tmp.Close()
			if err != nil || closeErr != nil {
				os.Remove(tmp.Name())
				writeError(w, http.StatusBadRequest, codeInvalidRequest, "Dosya yüklenemedi")
				return
			}
			if n > maxBytes {
				os.Remove(tmp.Name())
				writeError(w, http.StatusRequestEntityTooLarge, codeInvalidRequest,
					fmt.Sprintf("Dosya en fazla %d MB olabilir", set.MaxUploadMB))
				return
			}
			sha, size = hex.EncodeToString(h.Sum(nil)), n
			if _, err := os.Stat(s.packagePath(sha)); err == nil {
				os.Remove(tmp.Name()) // aynı içerik zaten var
			} else if err := os.Rename(tmp.Name(), s.packagePath(sha)); err != nil {
				os.Remove(tmp.Name())
				writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
				return
			}
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
		}
	}
	if meta == nil || sha == "" {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "metadata ve file parçaları gerekli")
		return
	}
	uid := sess.User.ID
	p, err := s.store.CreatePackage(r.Context(), store.Package{
		Name: meta.Name, Version: meta.Version, Publisher: strings.TrimSpace(meta.Publisher), Platform: meta.Platform,
		Description: meta.Description, Installer: meta.Installer, InstallCommand: meta.InstallCommand, Shell: meta.Shell,
		SuccessCodes: meta.SuccessCodes, DetectName: meta.DetectName, FileName: fileName, FileSize: size,
		FileSHA256: sha, CreatedBy: &uid,
	})
	if errors.Is(err, store.ErrConflict) {
		s.removeUnusedPackageFile(r, sha)
		writeError(w, http.StatusConflict, codeConflict, "Bu platformda aynı ad ve sürümde bir paket zaten var")
		return
	}
	if err != nil {
		s.log.Error("paket kaydedilemedi", "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	s.audit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "package.upload",
		TargetType: "package", TargetID: p.ID, Result: store.ResultSuccess, SourceIP: clientIP(r),
		Params: map[string]any{"name": p.Name, "version": p.Version, "platform": p.Platform, "sha256": p.FileSHA256, "size": p.FileSize},
	})
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) removeUnusedPackageFile(r *http.Request, sha string) {
	if used, err := s.store.PackageFileReferenced(r.Context(), sha); err == nil && !used && sha256Hex.MatchString(sha) {
		_ = os.Remove(s.packagePath(sha))
	}
}

func (s *Server) handleListPackages(w http.ResponseWriter, r *http.Request, _ *store.Session) {
	q := r.URL.Query()
	items, err := s.store.ListPackages(r.Context(), q.Get("platform"), q.Get("q"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) packageFromPath(w http.ResponseWriter, r *http.Request) (*store.Package, bool) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, http.StatusNotFound, codeNotFound, "Paket bulunamadı")
		return nil, false
	}
	p, err := s.store.GetPackage(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Paket bulunamadı")
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return nil, false
	}
	return p, true
}

type packageDetail struct {
	store.Package
	// Outdated, uygulamanın paketten eski sürümünü çalıştıran makinelerdir.
	Outdated []store.AppInstall `json:"outdated"`
	UpToDate int                `json:"up_to_date"`
}

// outdatedInstalls, paketin tespit kalıbına uyan ve sürümü paketten eski olan kurulumları bulur.
func (s *Server) outdatedInstalls(r *http.Request, p *store.Package, scope []string) ([]store.AppInstall, int, error) {
	out := []store.AppInstall{}
	if e := s.catalog.index.Load().Get(p.CatalogID); p.CatalogID != "" && e != nil {
		return s.outdatedForEntry(r, e, p.Version, scope)
	}
	if p.DetectName == "" {
		return out, 0, nil
	}
	re, err := regexp.Compile("(?i)" + p.DetectName)
	if err != nil {
		return out, 0, nil
	}
	names, err := s.store.DistinctAppNames(r.Context(), p.Platform)
	if err != nil {
		return nil, 0, err
	}
	var hits []string
	for _, n := range names {
		if re.MatchString(n) {
			hits = append(hits, n)
		}
	}
	if len(hits) == 0 {
		return out, 0, nil
	}
	installs, err := s.store.AppInstalls(r.Context(), p.Platform, hits, scope)
	if err != nil {
		return nil, 0, err
	}
	// Makine başına en yeni kurulu sürüm esas alınır.
	newest := map[string]store.AppInstall{}
	var order []string
	for _, a := range installs {
		cur, ok := newest[a.MachineID]
		if !ok {
			order = append(order, a.MachineID)
		}
		if !ok || cve.CompareVersions(cve.NormalizeVersion(a.Version), cve.NormalizeVersion(cur.Version)) > 0 {
			newest[a.MachineID] = a
		}
	}
	upToDate := 0
	pv := cve.NormalizeVersion(p.Version)
	for _, id := range order {
		a := newest[id]
		if cve.CompareVersions(cve.NormalizeVersion(a.Version), pv) < 0 {
			out = append(out, a)
		} else {
			upToDate++
		}
	}
	return out, upToDate, nil
}

// outdatedForEntry, katalogdan hazırlanan paket için aynı listeyi katalog eşleştirmesiyle bulur.
func (s *Server) outdatedForEntry(r *http.Request, e *catalog.Entry, version string, scope []string) ([]store.AppInstall, int, error) {
	out, upToDate := []store.AppInstall{}, 0
	groups, err := s.store.AppGroups(r.Context(), scope)
	if err != nil {
		return nil, 0, err
	}
	ix := s.catalog.index.Load()
	var names []string
	for _, g := range groups {
		if m := ix.Match(catalog.Installed{Platform: g.Platform, Name: g.Name, Version: g.Version, Publisher: g.Publisher,
			Identifier: g.Identifier, Source: g.Source}); m == e && !g.User && !slices.Contains(names, g.Name) {
			names = append(names, g.Name)
		}
	}
	list, err := s.newestInstances(r.Context(), e, names, scope)
	if err != nil {
		return nil, 0, err
	}
	for _, a := range list {
		if cve.CompareVersions(cve.NormalizeVersion(a.Version), cve.NormalizeVersion(version)) < 0 && e.Outdated(a.Version) {
			out = append(out, store.AppInstall{MachineID: a.MachineID, Hostname: a.Hostname, Name: a.Name, Version: a.Version})
		} else {
			upToDate++
		}
	}
	return out, upToDate, nil
}

func (s *Server) handleGetPackage(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	p, ok := s.packageFromPath(w, r)
	if !ok {
		return
	}
	outdated, upToDate, err := s.outdatedInstalls(r, p, sess.User.Scope())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusOK, packageDetail{Package: *p, Outdated: outdated, UpToDate: upToDate})
}

func (s *Server) handleDeletePackage(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	p, ok := s.packageFromPath(w, r)
	if !ok {
		return
	}
	sha, inUse, err := s.store.DeletePackage(r.Context(), p.ID, s.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	if !inUse && sha256Hex.MatchString(sha) {
		_ = os.Remove(s.packagePath(sha))
	}
	s.audit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "package.delete",
		TargetType: "package", TargetID: p.ID, Result: store.ResultSuccess, SourceIP: clientIP(r),
		Params: map[string]any{"name": p.Name, "version": p.Version},
	})
	w.WriteHeader(http.StatusNoContent)
}

// --- Aktarım ayarları ---

func (s *Server) handleGetTransferSettings(w http.ResponseWriter, r *http.Request, _ *store.Session) {
	t, err := s.store.GetTransferSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func validateProfiles(list []store.RateProfile) error {
	if len(list) > 10 {
		return errors.New("en fazla 10 hız profili tanımlanabilir")
	}
	for i, p := range list {
		if strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 60 {
			return fmt.Errorf("profil %d: ad 1-60 karakter olmalı", i+1)
		}
		if len(p.Weekdays) == 0 {
			return fmt.Errorf("profil %d: en az bir gün seçilmeli", i+1)
		}
		for _, d := range p.Weekdays {
			if d < 0 || d > 6 {
				return fmt.Errorf("profil %d: gün 0-6 olmalı", i+1)
			}
		}
		if p.StartMinute < 0 || p.StartMinute > 1439 || p.EndMinute < 0 || p.EndMinute > 1439 || p.StartMinute == p.EndMinute {
			return fmt.Errorf("profil %d: saat aralığı geçersiz", i+1)
		}
		if p.Kbps < 64 || p.Kbps > 10_000_000 {
			return fmt.Errorf("profil %d: hız 64 kbps - 10 Gbps olmalı", i+1)
		}
	}
	return nil
}

func (s *Server) handlePutTransferSettings(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	var t store.TransferSettings
	if !decodeJSON(w, r, &t, 4<<10) {
		return
	}
	if err := validateProfiles(t.Profiles); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	switch {
	case t.PerClientKbps < 64 || t.PerClientKbps > 10_000_000:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "İstemci başına hız 64 kbps - 10 Gbps arasında olmalı")
		return
	case t.TotalKbps != 0 && (t.TotalKbps < 64 || t.TotalKbps > 100_000_000):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Toplam sınır 0 (sınırsız) veya 64 kbps - 100 Gbps olmalı")
		return
	case t.MaxUploadMB < 1 || t.MaxUploadMB > 102_400:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Yükleme sınırı 1 MB - 100 GB arasında olmalı")
		return
	case t.DefaultExpiryHours < 1 || t.DefaultExpiryHours > 720:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Aksiyon süresi 1-720 saat arasında olmalı")
		return
	}
	old, _ := s.store.GetTransferSettings(r.Context())
	if err := s.store.SaveTransferSettings(r.Context(), t, sess.User.ID); err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	s.audit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "settings.transfer.update",
		TargetType: "settings", TargetID: "transfer", Result: store.ResultSuccess, SourceIP: clientIP(r),
		Params: map[string]any{"old": old, "new": t},
	})
	writeJSON(w, http.StatusOK, t)
}

// --- Aksiyonlar ---

type createActionRequest struct {
	Prompt    *protocol.Prompt `json:"prompt,omitempty"`
	BundleID  string           `json:"bundle_id"`
	Steps     []bundleStep     `json:"steps"`
	Name      string           `json:"name"`
	Kind      string           `json:"kind"`
	PackageID string           `json:"package_id"`
	Shell     string           `json:"shell"`
	Command   string           `json:"command"`
	// Patches, deploy_patch için kurulacak güncellemelerdir (Windows UpdateID / macOS etiketi).
	Patches []string `json:"patches"`
	// RestartMessage ve RestartDelayMinutes, restart aksiyonunda kullanıcıya gösterilen ileti ve
	// yeniden başlatmaya kalan süredir.
	RestartMessage      string `json:"restart_message"`
	RestartDelayMinutes int    `json:"restart_delay_minutes"`
	// NotBefore doluysa işler bu zamandan önce ajana verilmez (zamanlanmış başlatma).
	NotBefore      *time.Time `json:"not_before"`
	MachineIDs     []string   `json:"machine_ids"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	BandwidthKbps  int        `json:"bandwidth_kbps"`
	ExpiresHours   int        `json:"expires_hours"`
	RespectWindows bool       `json:"respect_windows"`
	// Rollout doluysa hedefler aşamalara bölünür (pilot halka → geri kalanlar).
	Rollout *store.Rollout `json:"rollout"`
	// GroupIDs ve AllMachines, makine listesine eklenen hedeflerdir (kullanıcı kapsamı uygulanır).
	GroupIDs    []string `json:"group_ids"`
	AllMachines bool     `json:"all_machines"`
	// RetryCount ve RetryDelayMinutes, başarısız hedeflerin otomatik yeniden denenmesidir.
	RetryCount        int `json:"retry_count"`
	RetryDelayMinutes int `json:"retry_delay_minutes"`
}

// requirePermDenied, kapsam reddini denetim kaydına yazar.
func (s *Server) requirePermDenied(r *http.Request, sess *store.Session, detail string) {
	s.audit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "authz.denied", Result: store.ResultDenied, SourceIP: clientIP(r), Detail: detail,
		Params: map[string]any{"method": r.Method, "path": r.URL.Path},
	})
}

// requirePerm, izni denetler; yoksa reddi denetim kaydına yazıp 403 döner.
func (s *Server) requirePerm(w http.ResponseWriter, r *http.Request, sess *store.Session, perm auth.Permission) bool {
	if auth.HasPermission(auth.Role(sess.User.Role), perm) {
		return true
	}
	s.audit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "authz.denied", Result: store.ResultDenied, SourceIP: clientIP(r),
		Params: map[string]any{"method": r.Method, "path": r.URL.Path, "permission": string(perm)},
	})
	writeError(w, http.StatusForbidden, codeForbidden, "Bu işlem için yetkiniz yok")
	return false
}

func kindPermission(kind string) auth.Permission {
	switch kind {
	case protocol.JobRunCommand:
		return auth.PermActionsRunCommand
	case protocol.JobDeployPatch, protocol.JobRestart:
		return auth.PermActionsDeployPatch
	case protocol.JobCollectLogs, protocol.JobNotice:
		return auth.PermMachinesManage
	case protocol.JobUpdateAgent:
		return auth.PermAgentsManage
	}
	return auth.PermActionsDeployPackage
}

func (s *Server) handleCreateAction(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	var req createActionRequest
	if !decodeJSON(w, r, &req, 2<<20) {
		return
	}
	if req.Kind == "bundle" {
		s.createBundle(w, r, sess, req)
		return
	}
	s.prepareAction(w, r, sess, req, nil)
}

func (s *Server) prepareAction(w http.ResponseWriter, r *http.Request, sess *store.Session, req createActionRequest, collect func(actionDraft)) {
	switch req.Kind {
	case protocol.JobDeployPackage, protocol.JobRunCommand, protocol.JobDeployPatch, protocol.JobRestart, protocol.JobCollectLogs, protocol.JobNotice,
		protocol.JobUpdateAgent:
	default:
		writeError(w, http.StatusBadRequest, codeInvalidRequest,
			"Aksiyon türü deploy_package, deploy_patch, run_command, restart, collect_logs, notice veya update_agent olmalı")
		return
	}
	// Teknisyen yalnızca kütüphanedeki paketleri gönderebilir; serbest komut ayrı izindir.
	if !s.requirePerm(w, r, sess, kindPermission(req.Kind)) {
		return
	}
	set, err := s.store.GetTransferSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	if req.TimeoutSeconds == 0 {
		req.TimeoutSeconds = 3600
	}
	if req.BandwidthKbps == 0 || req.BandwidthKbps > set.PerClientKbps {
		req.BandwidthKbps = set.PerClientKbps
	}
	if req.ExpiresHours == 0 {
		req.ExpiresHours = set.DefaultExpiryHours
	}
	// Grup ve tüm filo hedefleri makine kimliklerine çözülür.
	if len(req.GroupIDs) > 50 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "En fazla 50 grup seçilebilir")
		return
	}
	for _, gid := range req.GroupIDs {
		g, ok := s.groupFromID(w, r, gid)
		if !ok {
			return
		}
		ids, err := s.store.GroupMachineIDs(r.Context(), g, sess.User.Scope())
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		req.MachineIDs = append(req.MachineIDs, ids...)
	}
	if req.AllMachines {
		ids, err := s.store.ActiveMachineIDs(r.Context(), sess.User.Scope())
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		req.MachineIDs = append(req.MachineIDs, ids...)
	}
	if req.RetryDelayMinutes == 0 {
		req.RetryDelayMinutes = 30
	}
	switch {
	case req.RetryCount < 0 || req.RetryCount > 5 || req.RetryDelayMinutes < 1 || req.RetryDelayMinutes > 1440:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Yeniden deneme 0-5 kez, aralık 1-1440 dakika olmalı")
		return
	case req.TimeoutSeconds < 30 || req.TimeoutSeconds > 86400:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Zaman aşımı 30 sn - 24 saat arasında olmalı")
		return
	case req.BandwidthKbps < 64:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Hız sınırı en az 64 kbps olmalı")
		return
	case req.ExpiresHours < 1 || req.ExpiresHours > 720:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Geçerlilik 1-720 saat arasında olmalı")
		return
	case len(req.MachineIDs) == 0 || len(req.MachineIDs) > 10000:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "1-10000 makine seçilmeli")
		return
	case utf8.RuneCountInString(req.Name) > 200:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Aksiyon adı en fazla 200 karakter olabilir")
		return
	}
	if err := validateRollout(req.Rollout); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}
	ids := make([]string, 0, len(req.MachineIDs))
	for _, id := range req.MachineIDs {
		id = strings.ToLower(id)
		if !validUUID(id) {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "Geçersiz makine kimliği: "+id)
			return
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	platforms, err := s.store.ActiveMachines(r.Context(), ids)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	if missing := len(ids) - len(platforms); missing > 0 {
		writeError(w, http.StatusBadRequest, codeInvalidRequest,
			fmt.Sprintf("%d makine bulunamadı veya aktif değil (onay bekleyen makinelere iş gönderilmez)", missing))
		return
	}
	if scope := sess.User.Scope(); scope != nil {
		for _, t := range platforms {
			if !ad.InScope(t.OU, scope) {
				s.requirePermDenied(r, sess, "kapsam dışı makine")
				writeError(w, http.StatusForbidden, codeForbidden, "Seçilen makinelerden bazıları yetki kapsamınızın dışında")
				return
			}
		}
	}

	now := s.now()
	// Zamanlanmış başlatmada geçerlilik süresi başlangıç zamanından itibaren sayılır.
	start := now
	if req.NotBefore != nil {
		if req.NotBefore.Before(now.Add(-5*time.Minute)) || req.NotBefore.After(now.Add(30*24*time.Hour)) {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "Başlangıç zamanı şimdi ile 30 gün sonrası arasında olmalı")
			return
		}
		if req.NotBefore.After(now) {
			start = *req.NotBefore
		} else {
			req.NotBefore = nil
		}
	}
	if req.Prompt != nil || req.Kind == protocol.JobNotice {
		if !req.Prompt.Valid() || req.Prompt.Operation != req.Kind || req.RestartDelayMinutes != 0 || req.RestartMessage != "" || req.Command != "" || req.Shell != "" || len(req.Patches) != 0 || (req.Kind != protocol.JobDeployPackage && req.PackageID != "") || req.RetryCount != 0 {
			writeError(w, 400, codeInvalidRequest, "Bildirim ayarları geçersiz; otomatik yeniden deneme kapalı olmalı")
			return
		}
		if req.Prompt.Window() >= time.Duration(req.ExpiresHours)*time.Hour {
			writeError(w, 400, codeInvalidRequest, "Geri sayımlar ve ertelemeler için aksiyonun geçerlilik süresini artırın")
			return
		}
		if req.Prompt.Force && !s.requirePerm(w, r, sess, auth.PermMachinesManage) {
			return
		}
		for _, p := range platforms {
			if p.Platform != protocol.PlatformWindows || !slices.Contains(p.Capabilities, protocol.JobInteractive) {
				writeError(w, 400, codeInvalidRequest, "Bildirim için güncel Windows ajanı gerekli")
				return
			}
		}
		if req.Kind == protocol.JobDeployPackage && req.Prompt.Deferrals > 0 {
			old := 0
			for _, p := range platforms {
				if !slices.Contains(p.Capabilities, protocol.CapabilityDeferInstall) {
					old++
				}
			}
			if old > 0 {
				writeError(w, 400, codeInvalidRequest, fmt.Sprintf(
					"%d makinenin ajanı kurulum ertelemeyi desteklemiyor (BerOps 1.8.0 veya öncesi); "+
						"önce ajanı güncelleyin veya erteleme hakkını 0 yapın", old))
				return
			}
		}
	}
	job := protocol.Job{
		Prompt: req.Prompt,
		Kind:   req.Kind, IssuedAt: now.UTC(), ExpiresAt: start.Add(time.Duration(req.ExpiresHours) * time.Hour).UTC(),
		TimeoutSeconds: req.TimeoutSeconds,
		RescanAfter:    req.Kind == protocol.JobDeployPackage || req.Kind == protocol.JobDeployPatch,
	}
	var pkg *store.Package
	switch req.Kind {
	case protocol.JobDeployPackage, protocol.JobUpdateAgent:
		if !validUUID(req.PackageID) {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "Paket seçilmeli")
			return
		}
		pkg, err = s.store.GetPackage(r.Context(), req.PackageID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "Paket bulunamadı")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		for _, p := range platforms {
			if p.Platform != pkg.Platform {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, "Paket yalnızca "+pkg.Platform+" makinelerine gönderilebilir")
				return
			}
		}
		packageJob(&job, pkg)
		if req.Kind == protocol.JobUpdateAgent {
			// Ajan kendi yükleyicisini bilir: komut gönderilmez, yalnızca MSI (Windows) / PKG (macOS) kabul edilir.
			if pkg.Installer != protocol.AgentUpdateInstaller(pkg.Platform) {
				writeError(w, http.StatusBadRequest, codeInvalidRequest,
					"Ajan güncellemesi için Windows'ta MSI, macOS'ta PKG paketi seçilmeli (BerOps-Agent-x64.msi / BerOps-Agent.pkg)")
				return
			}
			old := 0
			for _, p := range platforms {
				if !slices.Contains(p.Capabilities, protocol.CapabilityUpdateAgent) {
					old++
				}
			}
			if old > 0 {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, fmt.Sprintf(
					"%d makinenin ajanı uzaktan güncellemeyi desteklemiyor (BerOps 1.3 öncesi); bu makineleri bir kez "+
						"kurulum paketiyle (GPO/MDM veya elle) yükseltin", old))
				return
			}
			job.Shell, job.Command, job.SuccessCodes = "", "", []int{0, 3010, 1641}
			if req.Name == "" {
				req.Name = "Ajan güncellemesi: " + pkg.Name + " " + pkg.Version
			}
			break
		}
		if req.Name == "" {
			req.Name = pkg.Name + " " + pkg.Version
		}
	case protocol.JobRunCommand:
		req.Command = strings.TrimSpace(req.Command)
		if req.Command == "" || len(req.Command) > 32<<10 {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "Komut 1 bayt - 32 KB olmalı")
			return
		}
		for _, p := range platforms {
			if !protocol.ValidShell(p.Platform, req.Shell) {
				writeError(w, http.StatusBadRequest, codeInvalidRequest,
					fmt.Sprintf("%s kabuğu %s makinelerinde kullanılamaz; platformları ayrı aksiyonlarla hedefleyin", req.Shell, p.Platform))
				return
			}
		}
		job.Shell, job.Command, job.SuccessCodes = req.Shell, req.Command, []int{0}
		if req.Name == "" {
			req.Name = firstLineOf(req.Command, 80)
		}
	case protocol.JobDeployPatch:
		platform := platforms[ids[0]].Platform
		for _, p := range platforms {
			if p.Platform != platform {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, "Yamalar tek platforma gönderilebilir; Windows ve macOS'u ayrı aksiyonlarla hedefleyin")
				return
			}
		}
		job.Shell, job.Command, job.SuccessCodes, err = patchJob(platform, req.Patches)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
			return
		}
		job.Patches = req.Patches
		// Yama kurulumu uzun sürebilir: varsayılan zaman aşımı 2 saat.
		if req.TimeoutSeconds == 3600 {
			job.TimeoutSeconds = 7200
		}
		if req.Name == "" {
			req.Name = fmt.Sprintf("Yama dağıtımı (%d güncelleme)", len(req.Patches))
		}
	case protocol.JobNotice:
		if req.Name == "" {
			req.Name = "Bilgilendirme"
		}
	case protocol.JobRestart:
		if req.Prompt != nil {
			if req.Name == "" {
				req.Name = "Geri sayımlı yeniden başlatma"
			}
			break
		}
		platform := platforms[ids[0]].Platform
		for _, p := range platforms {
			if p.Platform != platform {
				writeError(w, http.StatusBadRequest, codeInvalidRequest, "Yeniden başlatma tek platforma gönderilebilir; Windows ve macOS'u ayrı aksiyonlarla hedefleyin")
				return
			}
		}
		job.Shell, job.Command, err = restartJob(platform, req.RestartMessage, req.RestartDelayMinutes)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
			return
		}
		job.SuccessCodes = []int{0}
		if req.Name == "" {
			req.Name = fmt.Sprintf("Yeniden başlatma (%d dk sonra)", req.RestartDelayMinutes)
		}
	case protocol.JobCollectLogs:
		job.Shell, job.Command = "", ""
		if req.Name == "" {
			req.Name = "Ajan günlüklerini getir"
		}
	}

	status := store.ActionActive
	if req.Kind == protocol.JobRunCommand && set.CommandApproval {
		status = store.ActionPendingApproval
	}
	draft := actionDraft{
		Actor: actor{Type: store.ActorUser, ID: sess.User.ID, Name: sess.User.Username, IP: clientIP(r)},
		Name:  req.Name, Job: job, PackageID: req.PackageID, MachineIDs: ids, BandwidthKbps: req.BandwidthKbps, Status: status,
		RespectWindows: req.RespectWindows, Rollout: req.Rollout, NotBefore: req.NotBefore,
		RetryCount: req.RetryCount, RetryDelayMinutes: req.RetryDelayMinutes,
		Audit: map[string]any{"group_ids": req.GroupIDs, "all_machines": req.AllMachines},
	}
	if collect != nil {
		collect(draft)
		return
	}
	a, err := s.submitAction(r.Context(), draft)
	if errors.Is(err, errAuditUnavailable) {
		writeError(w, http.StatusServiceUnavailable, codeInternal, "Denetim kaydı yazılamadığı için aksiyon oluşturulmadı")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

// actor, aksiyonu oluşturan kullanıcı veya sistem bileşenidir.
type actor struct{ Type, ID, Name, IP string }

// actionDraft, doğrulanmış ve imzalanmaya hazır aksiyondur.
type actionDraft struct {
	Actor             actor
	Name              string
	Job               protocol.Job // Kind, komut, paket ve süreler; ID ve MachineID burada atanır
	PackageID         string
	MachineIDs        []string
	BandwidthKbps     int
	Status            string
	RespectWindows    bool
	Rollout           *store.Rollout
	NotBefore         *time.Time
	RetryCount        int
	RetryDelayMinutes int
	RemediationID     string
	Audit             map[string]any // denetim kaydına eklenecek alanlar
}

var errAuditUnavailable = errors.New("denetim kaydı yazılamadı")

// submitAction, işi her hedef için imzalar, denetim kaydını yazar ve aksiyonu oluşturur.
// Hedefler bekliyorsa uyandırılır.
func (s *Server) submitAction(ctx context.Context, d actionDraft) (*store.Action, error) {
	return s.submitActions(ctx, []actionDraft{d}, "", nil)
}

func (s *Server) submitActions(ctx context.Context, drafts []actionDraft, bundleID string, steps []bundleStep) (*store.Action, error) {
	batch := make([]store.NewAction, 0, len(drafts))
	var wake []string
	for i, d := range drafts {
		actionID, err := newUUID()
		if err != nil {
			return nil, err
		}
		now, job := s.now(), d.Job
		job.ID = actionID
		seed := actionID
		if bundleID != "" {
			seed = bundleID
		}
		stages := assignStages(seed, d.MachineIDs, d.Rollout)
		targets := make([]store.NewTarget, 0, len(d.MachineIDs))
		first := make([]string, 0, len(d.MachineIDs))
		for _, id := range d.MachineIDs {
			job.MachineID = id
			wire := job
			if job.Prompt != nil {
				wire.Kind = protocol.JobInteractive
			}
			sj, err := protocol.SignJob(s.signKey, wire)
			if err != nil {
				return nil, err
			}
			targets = append(targets, store.NewTarget{MachineID: id, Payload: sj.Payload, Signature: sj.Signature, Stage: stages[id]})
			if stages[id] == 0 {
				first = append(first, id)
			}
		}
		// Kritik aksiyon: denetim kaydı yazılamazsa aksiyon oluşturulmaz (fail-closed).
		entry := store.AuditEntry{
			ActorType: d.Actor.Type, ActorID: d.Actor.ID, ActorName: d.Actor.Name, Action: "action.create",
			TargetType: "action", TargetID: actionID, Result: store.ResultSuccess, SourceIP: d.Actor.IP, OccurredAt: now,
			Params: map[string]any{
				"kind": job.Kind, "name": d.Name, "package_id": d.PackageID, "shell": job.Shell, "command": job.Command,
				"machine_ids": d.MachineIDs, "timeout_seconds": job.TimeoutSeconds, "bandwidth_kbps": d.BandwidthKbps, "status": d.Status,
				"respect_windows": d.RespectWindows, "rollout": d.Rollout, "retry_count": d.RetryCount,
				"retry_delay_minutes": d.RetryDelayMinutes, "not_before": d.NotBefore, "prompt": job.Prompt,
			},
		}
		for k, v := range d.Audit {
			entry.Params[k] = v
		}
		if err := s.store.AppendAudit(ctx, entry); err != nil {
			s.log.Error("aksiyon denetim kaydı yazılamadı; aksiyon reddedildi", "hata", err)
			return nil, errAuditUnavailable
		}
		item := store.NewAction{
			Prompt: job.Prompt,
			ID:     actionID, Name: d.Name, Kind: job.Kind, PackageID: d.PackageID, Shell: job.Shell, Command: job.Command,
			TimeoutSeconds: job.TimeoutSeconds, BandwidthKbps: d.BandwidthKbps, Status: d.Status, CreatedBy: d.Actor.ID,
			CreatedByName: d.Actor.Name, CreatedAt: now, ExpiresAt: job.ExpiresAt, Targets: targets,
			RespectWindows: d.RespectWindows, Rollout: d.Rollout, Patches: job.Patches, NotBefore: d.NotBefore,
			RetryCount: d.RetryCount, RetryDelayMinutes: d.RetryDelayMinutes, RemediationID: d.RemediationID,
		}
		if bundleID != "" {
			item.BundleID = bundleID
			item.Position = i + 1
			item.ContinueOnError = steps[i].ContinueOnError
		}
		batch = append(batch, item)
		if i == 0 && d.Status == store.ActionActive && d.NotBefore == nil {
			wake = first
		}
	}
	err := s.store.CreateActions(ctx, batch)
	if err != nil {
		s.log.Error("aksiyon kaydedilemedi", "hata", err)
		for i, item := range batch {
			actor := drafts[i].Actor
			s.audit(ctx, store.AuditEntry{ActorType: actor.Type, ActorID: actor.ID, ActorName: actor.Name, SourceIP: actor.IP, Action: "action.create", TargetType: "action", TargetID: item.ID, Result: store.ResultFailure, Detail: "veritabanı hatası"})
		}
		return nil, err
	}
	if len(wake) > 0 {
		s.wake.signal(wake...)
	}
	return s.store.GetAction(ctx, batch[0].ID)
}

// packageJob, paketin dağıtım işine karşılık gelen alanlarını doldurur.
func packageJob(job *protocol.Job, pkg *store.Package) {
	job.Package = &protocol.JobPackage{
		ID: pkg.ID, Name: pkg.Name, Version: pkg.Version, FileName: pkg.FileName, Size: pkg.FileSize,
		SHA256: pkg.FileSHA256, Installer: pkg.Installer,
	}
	job.Shell, job.Command = pkg.Shell, pkg.InstallCommand
	job.SuccessCodes = nil
	for _, c := range pkg.SuccessCodes {
		job.SuccessCodes = append(job.SuccessCodes, int(c))
	}
}

// wakeAction, aksiyonun açık hedeflerini uyandırır (onay veya aşama açılışından sonra).
func (s *Server) wakeAction(ctx context.Context, actionID string) {
	if ids, err := s.store.ReleasedTargets(ctx, actionID); err == nil {
		s.wake.signal(ids...)
	}
}

func firstLineOf(s string, n int) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > n {
		s = string(r[:n]) + "…"
	}
	return s
}

func (s *Server) handleListActions(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(q.Get("page_size"))
	if size < 1 || size > 200 {
		size = 50
	}
	f := store.ActionFilter{Status: q.Get("status"), Kind: q.Get("kind"), MachineID: q.Get("machine_id"), Limit: size,
		Offset: (page - 1) * size, Scope: sess.User.Scope(), ViewerID: sess.User.ID}
	if f.MachineID != "" && !validUUID(f.MachineID) {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Geçersiz makine kimliği")
		return
	}
	items, total, err := s.store.ListActions(r.Context(), f)
	if err != nil {
		s.log.Error("aksiyonlar okunamadı", "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "page_size": size})
}

func (s *Server) actionFromPath(w http.ResponseWriter, r *http.Request) (*store.Action, bool) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, http.StatusNotFound, codeNotFound, "Aksiyon bulunamadı")
		return nil, false
	}
	a, err := s.store.GetAction(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Aksiyon bulunamadı")
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return nil, false
	}
	return a, true
}

func (s *Server) handleGetAction(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	a, ok := s.actionFromPath(w, r)
	if !ok {
		return
	}
	targets, ok := s.visibleActionTargets(w, r, sess, a)
	if ok {
		writeJSON(w, http.StatusOK, map[string]any{"action": a, "targets": targets})
	}
}

func (s *Server) visibleActionTargets(w http.ResponseWriter, r *http.Request, sess *store.Session, a *store.Action) ([]store.ActionTarget, bool) {
	targets, err := s.store.ListActionTargets(r.Context(), a.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return nil, false
	}
	// Kapsamlı kullanıcı yalnızca kapsamındaki hedefleri görür; hiçbiri yoksa ve aksiyonu
	// kendisi oluşturmadıysa aksiyon "bulunamadı" sayılır.
	if scope := sess.User.Scope(); scope != nil {
		visible := targets[:0]
		for _, t := range targets {
			if ad.InScope(t.OU, scope) {
				visible = append(visible, t)
			}
		}
		mine := a.CreatedBy != nil && *a.CreatedBy == sess.User.ID
		if len(visible) == 0 && !mine {
			writeError(w, http.StatusNotFound, codeNotFound, "Aksiyon bulunamadı")
			return nil, false
		}
		targets = visible
	}
	return targets, true
}

// handleActionTransition, onay, red ve iptal işlemleridir.
func (s *Server) handleActionTransition(op string) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, sess *store.Session) {
		a, ok := s.actionFromPath(w, r)
		if !ok {
			return
		}
		var to string
		var from []string
		switch op {
		case "approve", "reject":
			if !s.requirePerm(w, r, sess, auth.PermActionsApprove) {
				return
			}
			// Dört göz ilkesi: aksiyonu oluşturan kişi kendi aksiyonunu onaylayamaz.
			if a.CreatedBy != nil && *a.CreatedBy == sess.User.ID {
				writeError(w, http.StatusForbidden, codeForbidden, "Kendi oluşturduğunuz aksiyonu onaylayamazsınız")
				return
			}
			to, from = store.ActionActive, []string{store.ActionPendingApproval}
			if op == "reject" {
				to = store.ActionRejected
			}
		case "cancel":
			if !s.requirePerm(w, r, sess, kindPermission(a.Kind)) {
				return
			}
			to, from = store.ActionCancelled, []string{store.ActionPendingApproval, store.ActionActive}
		}
		err := s.store.SetActionStatus(r.Context(), a.ID, to, from, sess.User.ID, s.now())
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, codeConflict, "Aksiyon bu işleme uygun durumda değil")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
			return
		}
		s.audit(r.Context(), store.AuditEntry{
			ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "action." + op,
			TargetType: "action", TargetID: a.ID, Result: store.ResultSuccess, SourceIP: clientIP(r),
		})
		if op == "approve" {
			s.wakeAction(r.Context(), a.ID)
		}
		a, _ = s.store.GetAction(r.Context(), a.ID)
		writeJSON(w, http.StatusOK, a)
	}
}

// --- Ajan uç noktaları ---

func (s *Server) handleAgentJobs(w http.ResponseWriter, r *http.Request) {
	m, ok := s.agentFromTLS(w, r)
	if !ok {
		return
	}
	if m.Status != protocol.StatusActive {
		writeJSON(w, http.StatusOK, protocol.JobsResponse{Jobs: []protocol.SignedJob{}})
		return
	}
	jobs, err := s.machineJobs(r.Context(), m)
	if err != nil {
		s.log.Error("işler okunamadı", "ajan", m.ID, "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusOK, protocol.JobsResponse{Jobs: jobs})
}

func (s *Server) handleAgentJobStatus(w http.ResponseWriter, r *http.Request) {
	m, ok := s.agentFromTLS(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, http.StatusNotFound, codeNotFound, "İş bulunamadı")
		return
	}
	var req protocol.JobStatusRequest
	if !decodeJSON(w, r, &req, 512<<10) {
		return
	}
	switch req.Status {
	case protocol.TargetDownloading, protocol.TargetRunning, protocol.TargetSucceeded, protocol.TargetFailed:
	default:
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Geçersiz durum")
		return
	}
	retry, err := s.store.UpdateTargetStatus(r.Context(), id, m.ID, req, s.now())
	if err == nil && retry != nil {
		// Aynı iş, ajan günlüğü yeniden çalıştırmayı engellemesin diye deneme numarasıyla yeniden imzalanır.
		err = s.resignForRetry(r, id, m.ID, retry)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "İş bulunamadı")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, codeConflict, "İş zaten sonuçlanmış veya iptal edilmiş")
	case err != nil:
		s.log.Error("iş durumu kaydedilemedi", "ajan", m.ID, "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
	default:
		if protocol.FinalTargetStatus(req.Status) {
			s.log.Info("iş sonuçlandı", "ajan", m.ID, "aksiyon", id, "durum", req.Status)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) resignForRetry(r *http.Request, actionID, machineID string, retry *store.Retry) error {
	var job protocol.Job
	if err := json.Unmarshal(retry.Payload, &job); err != nil {
		return err
	}
	job.Attempt = retry.Attempt
	sj, err := protocol.SignJob(s.signKey, job)
	if err != nil {
		return err
	}
	if err := s.store.SetTargetJob(r.Context(), actionID, machineID, sj.Payload, sj.Signature); err != nil {
		return err
	}
	s.log.Info("iş yeniden denenecek", "ajan", machineID, "aksiyon", actionID, "deneme", retry.Attempt)
	return nil
}

// clientRate, istemci başına uygulanacak hızdır: aksiyonun hızı ile o saatte geçerli genel
// sınırın (saat bazlı profil veya varsayılan) küçüğü. Toplam sınır da burada güncellenir.
func (s *Server) clientRate(r *http.Request, actionKbps int) int {
	kbps := actionKbps
	if set, err := s.store.GetTransferSettings(r.Context()); err == nil {
		if limit := set.ClientKbps(s.now().Local()); kbps <= 0 || limit < kbps {
			kbps = limit
		}
		s.totalLimit.setKbps(set.TotalKbps)
	}
	return max(kbps, 64)
}

// throttled, yanıtı istemci başına sınır ve toplam sunucu sınırıyla yazar.
func (s *Server) throttled(r *http.Request, w http.ResponseWriter, kbps int) *throttledWriter {
	t := newThrottledWriter(r.Context(), w, kbps)
	t.global = &s.totalLimit
	return t
}

func (s *Server) handlePackageDownload(w http.ResponseWriter, r *http.Request) {
	m, ok := s.agentFromTLS(w, r)
	if !ok {
		return
	}
	pkgID, actionID := r.PathValue("id"), r.URL.Query().Get("action")
	if !validUUID(pkgID) || !validUUID(actionID) || m.Status != protocol.StatusActive {
		writeError(w, http.StatusNotFound, codeNotFound, "Paket bulunamadı")
		return
	}
	g, err := s.store.GrantDownload(r.Context(), actionID, m.ID, pkgID, s.now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "Bu makine için açık bir dağıtım yok")
		return
	}
	if err != nil || !sha256Hex.MatchString(g.SHA256) {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	f, err := os.Open(s.packagePath(g.SHA256))
	if err != nil {
		s.log.Error("paket dosyası açılamadı", "paket", pkgID, "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Paket dosyası sunucuda bulunamadı")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	if isRelayRequest(r) && r.Header.Get(HeaderRelayProbe) != "" {
		relayProbeResponse(w, g.SHA256, info.Size(), s.clientRate(r, g.BandwidthKbps))
		return
	}
	noWriteDeadline(w)
	fileDownloadHeaders(w, "application/octet-stream")
	w.Header().Set("ETag", `"`+g.SHA256+`"`)
	w.Header().Set("X-Ber-Rate-Kbps", strconv.Itoa(s.clientRate(r, g.BandwidthKbps)))
	http.ServeContent(s.throttled(r, w, s.clientRate(r, g.BandwidthKbps)), r, g.FileName, info.ModTime(), f)
}
