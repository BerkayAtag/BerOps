package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/agentpkg"
	"github.com/BerkayAtag/BerOps/server/internal/auth"
	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/bundle"
	"github.com/BerkayAtag/BerOps/shared/protocol"
	"github.com/BerkayAtag/BerOps/shared/version"
)

// agentInstallerFile, platformun ajan kurulum paketinin adıdır.
var agentInstallerFile = map[string]string{
	protocol.PlatformWindows: "BerOps-Agent-x64.msi",
	protocol.PlatformDarwin:  "BerOps-Agent.pkg",
}

const maxAgentInstaller = 256 << 20

// baseInstaller, özelleştirilmemiş ajan paketini bulur: önce yapılandırılan veya sunucuyla
// gelen klasör, sonra önbellek, en son bu sürümün GitHub yayını (SHA256SUMS ile doğrulanır).
func (s *Server) baseInstaller(ctx context.Context, platform string) ([]byte, error) {
	name := agentInstallerFile[platform]
	dirs := []string{}
	if s.cfg.Agent.InstallerDir != "" {
		dirs = append(dirs, s.cfg.Agent.InstallerDir)
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "agents"))
	}
	cache := filepath.Join(s.cfg.DataDir, "agents", version.Version)
	for _, d := range append(dirs, cache) {
		b, err := os.ReadFile(filepath.Join(d, name))
		if err == nil {
			return b, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if strings.Contains(version.Version, "dev") {
		return nil, errors.New("geliştirme sürümünde ajan paketi yok; agent.installer_dir klasörüne " + name + " koyun")
	}
	b, err := downloadInstaller(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("ajan paketi sunucuda yok ve GitHub'dan indirilemedi (%w); dosyayı %s klasörüne koyabilirsiniz", err, cache)
	}
	if err := os.MkdirAll(cache, 0o700); err == nil {
		tmp := filepath.Join(cache, name+".tmp")
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, filepath.Join(cache, name))
		}
	}
	return b, nil
}

func downloadInstaller(ctx context.Context, name string) ([]byte, error) {
	base := "https://github.com/BerkayAtag/BerOps/releases/download/v" + version.Version + "/"
	client := catalog.NewFetcher(maxAgentInstaller, false).Client
	get := func(file string, limit int64) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+file, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %d", file, resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, limit))
	}
	sums, err := get("SHA256SUMS.txt", 1<<20)
	if err != nil {
		return nil, err
	}
	b, err := get(name, maxAgentInstaller)
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(b)
	if !strings.Contains(string(sums), hex.EncodeToString(h[:])+"  "+name) {
		return nil, errors.New("indirilen paketin özeti yayındaki özetle uyuşmuyor")
	}
	return b, nil
}

type agentInstallerRequest struct {
	Platform string `json:"platform"`
	// Hostname, ajanların bağlanacağı addır; boşsa yapılandırmadaki ilk ad.
	Hostname        string `json:"hostname"`
	RequireApproval bool   `json:"require_approval"`
	ExpiresInDays   int    `json:"expires_in_days"`
	MaxUses         *int   `json:"max_uses"`
}

// handleAgentInstaller, kayıt anahtarı üretip içine gömülmüş ajan paketini indirir. Dosya
// istemcide parametresiz kurulur.
func (s *Server) handleAgentInstaller(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	var req agentInstallerRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	name, ok := agentInstallerFile[req.Platform]
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Platform windows veya darwin olmalı")
		return
	}
	if req.Hostname == "" {
		req.Hostname = s.cfg.Agent.Hostnames[0]
	}
	// Ajan, sunucu sertifikasındaki adı doğrular; sertifikada olmayan ad çalışmaz.
	if !slices.Contains(s.cfg.Agent.Hostnames, req.Hostname) {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Bu ad sunucunun ajan sertifikasında yok (agent.hostnames)")
		return
	}
	if req.ExpiresInDays == 0 {
		req.ExpiresInDays = 30
	}
	if req.ExpiresInDays < 1 || req.ExpiresInDays > 365 || (req.MaxUses != nil && *req.MaxUses < 1) {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Geçerlilik 1-365 gün, kullanım sayısı pozitif olmalı")
		return
	}
	base, err := s.baseInstaller(r.Context(), req.Platform)
	if err != nil {
		s.log.Warn("ajan paketi hazırlanamadı", "hata", err)
		writeError(w, http.StatusServiceUnavailable, codeInstallerMissing, err.Error())
		return
	}
	secret, prefix, err := auth.NewRegistrationKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	cfg := bundle.Config{Server: s.agentURLFor(req.Hostname), Key: secret, CAHash: s.ca.Fingerprint()}
	var file []byte
	if req.Platform == protocol.PlatformWindows {
		file, err = agentpkg.MSI(base, cfg)
	} else {
		file, err = agentpkg.PKG(base, cfg)
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, codeInstallerMissing, err.Error())
		return
	}
	expires := s.now().Add(time.Duration(req.ExpiresInDays) * 24 * time.Hour)
	key, err := s.store.CreateRegistrationKey(r.Context(), store.NewRegistrationKey{
		Name: "Ajan paketi " + s.now().Local().Format("02.01.2006 15:04") + " (" + sess.User.Username + ")", KeyHash: auth.HashToken(secret),
		KeyPrefix: prefix, RequireApproval: req.RequireApproval, MaxUses: req.MaxUses, ExpiresAt: &expires, CreatedBy: sess.User.ID,
	})
	if err != nil {
		s.log.Error("kayıt anahtarı oluşturulamadı", "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	s.audit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "agent.installer.download",
		TargetType: "registration_key", TargetID: key.ID, Result: store.ResultSuccess, SourceIP: clientIP(r),
		Params: map[string]any{"platform": req.Platform, "hostname": req.Hostname, "require_approval": req.RequireApproval,
			"expires_at": expires, "max_uses": req.MaxUses},
	})
	noWriteDeadline(w)
	fileDownloadHeaders(w, "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(file)
}

// handleAgentInstallerToLibrary, bu sürümün ajan paketini kütüphaneye ekler (varsa mevcut
// olanı döner); ajan güncellemesi dosya yüklemeden başlatılabilir.
func (s *Server) handleAgentInstallerToLibrary(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	var req struct {
		Platform string `json:"platform"`
	}
	if !decodeJSON(w, r, &req, 4<<10) {
		return
	}
	name, ok := agentInstallerFile[req.Platform]
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Platform windows veya darwin olmalı")
		return
	}
	base, err := s.baseInstaller(r.Context(), req.Platform)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, codeInstallerMissing, err.Error())
		return
	}
	h := sha256.Sum256(base)
	sha := hex.EncodeToString(h[:])
	list, err := s.store.ListPackages(r.Context(), req.Platform, "BerOps Agent")
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	for _, p := range list {
		if p.FileSHA256 == sha {
			writeJSON(w, http.StatusOK, p)
			return
		}
	}
	meta := packageMeta{Name: "BerOps Agent", Version: version.Version, Platform: req.Platform, Installer: protocol.AgentUpdateInstaller(req.Platform)}
	if err := meta.validate(name); err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	dir, err := s.buildDir()
	if err == nil {
		tmp := filepath.Join(dir, "ajan-"+sha[:16])
		if err = os.WriteFile(tmp, bytes.Clone(base), 0o600); err == nil {
			err = os.Rename(tmp, s.packagePath(sha))
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Paket dosyası yazılamadı")
		return
	}
	np := store.Package{Name: meta.Name, Version: meta.Version, Publisher: "BerOps", Platform: meta.Platform, Installer: meta.Installer,
		InstallCommand: meta.InstallCommand, Shell: meta.Shell, SuccessCodes: meta.SuccessCodes, FileName: name, FileSize: int64(len(base)), FileSHA256: sha}
	if sess.User.ID != "" {
		uid := sess.User.ID
		np.CreatedBy = &uid
	}
	p, err := s.store.CreatePackage(r.Context(), np)
	if errors.Is(err, store.ErrConflict) {
		np.Version += "+" + sha[:8]
		p, err = s.store.CreatePackage(r.Context(), np)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	s.audit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username,
		Action: "package.upload", TargetType: "package", TargetID: p.ID, Result: store.ResultSuccess, SourceIP: clientIP(r),
		Params: map[string]any{"name": p.Name, "version": p.Version, "platform": p.Platform, "sha256": sha}})
	writeJSON(w, http.StatusCreated, p)
}
