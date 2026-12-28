package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"crypto/sha256"

	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// catalogService, hazır paket kataloğunu güncel tutar ve istenen paketleri satıcıdan indirip
// doğrulayarak kütüphaneye ekler. Tek sunucu örneği varsayılır.
type catalogService struct {
	index atomic.Pointer[catalog.Index]

	mu       sync.Mutex
	lastSync time.Time
	lastErr  string
	etag     string
	syncing  bool
	progress map[string]int // hazırlama işi → yüzde

	wakeBuild chan struct{}
	wakeSync  chan struct{}
	wakeFix   chan struct{}

	// fetcher ve msupdate testlerde değiştirilir.
	fetcher  func(maxBytes int64) *catalog.Fetcher
	msupdate func(*catalog.Fetcher) *catalog.MSUpdate
	needs    needsCache
}

const (
	buildWorkers = 2
	// msuPrefix, Microsoft Update Kataloğu'ndan hazırlanan güncellemelerin kimlik önekidir.
	msuPrefix = "msu:"
	// keepVersions, katalog kaydı başına kütüphanede tutulan sürüm sayısıdır.
	keepVersions = 2
)

func (s *Server) initCatalog() error {
	c := &s.catalog
	c.progress = map[string]int{}
	c.wakeBuild, c.wakeSync, c.wakeFix = make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1)
	c.fetcher = func(n int64) *catalog.Fetcher { return catalog.NewFetcher(n, s.cfg.Catalog.AllowPrivateHosts) }
	c.msupdate = func(f *catalog.Fetcher) *catalog.MSUpdate { return &catalog.MSUpdate{Fetcher: f} }
	f, err := catalog.Embedded()
	if err != nil {
		return fmt.Errorf("gömülü katalog: %w", err)
	}
	if b, err := os.ReadFile(s.catalogFile()); err == nil {
		if saved, err := catalog.Read(bytes.NewReader(b)); err == nil && saved.Generated.After(f.Generated) {
			f = saved
		}
	}
	c.index.Store(catalog.NewIndex(f))
	return nil
}

func (s *Server) catalogFile() string {
	return filepath.Join(s.cfg.DataDir, "catalog", "katalog.json.gz")
}

func poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// runCatalog, eşitleme, hazırlama ve iyileştirme döngülerini başlatır.
func (s *Server) runCatalog(ctx context.Context) {
	if err := s.store.ResetBuilds(ctx); err != nil {
		s.log.Warn("yarıda kalan paket hazırlamaları okunamadı", "hata", err)
	}
	if s.cfg.Catalog.Enabled {
		for range buildWorkers {
			go s.buildLoop(ctx)
		}
		poke(s.catalog.wakeBuild)
		go s.catalogSyncLoop(ctx)
	} else {
		s.log.Info("hazır paket kataloğu eşitlemesi kapalı (catalog.enabled: false)")
	}
	go s.remediationLoop(ctx)
}

func (s *Server) catalogSyncLoop(ctx context.Context) {
	first := time.NewTimer(30 * time.Second)
	defer first.Stop()
	tick := time.NewTicker(s.cfg.Catalog.SyncInterval.D())
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		case <-tick.C:
		case <-s.catalog.wakeSync:
		}
		if err := s.syncCatalog(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("katalog eşitlenemedi", "hata", err)
		}
	}
}

// syncCatalog, katalogu indirir. Daha eski veya beklenmedik ölçüde küçülmüş bir katalog kabul
// edilmez; böylece bozuk bir yayın mevcut katalogun yerine geçmez.
func (s *Server) syncCatalog(ctx context.Context) (err error) {
	c := &s.catalog
	c.mu.Lock()
	if c.syncing {
		c.mu.Unlock()
		return nil
	}
	c.syncing = true
	etag := c.etag
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.syncing, c.lastErr = false, ""
		if err != nil {
			c.lastErr = err.Error()
		} else {
			c.lastSync = s.now()
		}
		c.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.Catalog.URL, nil)
	if err != nil {
		return err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	// Katalog adresini yönetici yapılandırır; iç ayna olabilir.
	resp, err := catalog.NewFetcher(catalog.MaxFileBytes, true).Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("katalog sunucusu %d döndü", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, catalog.MaxFileBytes))
	if err != nil {
		return err
	}
	f, err := catalog.Read(bytes.NewReader(b))
	if err != nil {
		return err
	}
	cur := c.index.Load().File
	if f.Generated.Before(cur.Generated) {
		return fmt.Errorf("yayımlanan katalog mevcut olandan eski (%s); yok sayıldı", f.Generated.Format(time.DateOnly))
	}
	if len(f.Entries)*2 < len(cur.Entries) {
		return fmt.Errorf("yayımlanan katalog beklenenden küçük (%d kayıt); yok sayıldı", len(f.Entries))
	}
	if err := os.MkdirAll(filepath.Dir(s.catalogFile()), 0o700); err != nil {
		return err
	}
	tmp := s.catalogFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.catalogFile()); err != nil {
		return err
	}
	c.index.Store(catalog.NewIndex(f))
	c.needs.invalidate()
	c.mu.Lock()
	c.etag = resp.Header.Get("ETag")
	c.mu.Unlock()
	s.log.Info("hazır paket kataloğu güncellendi", "kayıt", len(f.Entries), "üretim", f.Generated)
	poke(c.wakeFix)
	return nil
}

// --- Paket hazırlama ---

// variantOf, yükleyicinin kütüphanedeki ayırt edici adıdır.
func variantOf(in catalog.Installer) string { return in.Arch + "/" + in.Family() }

func variantLabel(in catalog.Installer) string {
	t := map[string]string{catalog.TypeMSI: "MSI", catalog.TypeMSIX: "MSIX", catalog.TypeMacPKG: "pkg", catalog.TypeMacDMG: "dmg",
		catalog.TypeMacZIP: "zip"}[in.Type]
	if t == "" {
		t = "EXE"
	}
	if in.Arch == catalog.ArchAny {
		return t
	}
	return in.Arch + " " + t
}

// ensureEntryBuild, katalog kaydının verilen yükleyicisini hazırlama kuyruğuna alır.
func (s *Server) ensureEntryBuild(ctx context.Context, e *catalog.Entry, in catalog.Installer, by string, force bool) (*store.PackageBuild, error) {
	b, err := s.store.EnsureBuild(ctx, store.PackageBuild{CatalogID: e.ID, Version: e.Version, Variant: variantOf(in),
		Name: e.Name, Platform: e.Platform, RequestedBy: by}, s.now(), force)
	if err == nil && b.Status == store.BuildQueued {
		poke(s.catalog.wakeBuild)
	}
	return b, err
}

// ensurePatchBuild, Windows güncellemesini Microsoft Update Kataloğu'ndan hazırlatır.
func (s *Server) ensurePatchBuild(ctx context.Context, updateID, title, by string, force bool) (*store.PackageBuild, error) {
	b, err := s.store.EnsureBuild(ctx, store.PackageBuild{CatalogID: msuPrefix + strings.ToLower(updateID), Version: "1",
		Name: title, Platform: protocol.PlatformWindows, RequestedBy: by}, s.now(), force)
	if err == nil && b.Status == store.BuildQueued {
		poke(s.catalog.wakeBuild)
	}
	return b, err
}

func (s *Server) buildLoop(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		b, err := s.store.ClaimBuild(ctx, s.now())
		if err == nil {
			poke(s.catalog.wakeBuild) // sırada başka iş varsa diğer işçi de uyansın
			s.runBuild(ctx, b)
			continue
		}
		if !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
			s.log.Warn("paket hazırlama kuyruğu okunamadı", "hata", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.catalog.wakeBuild:
		case <-tick.C:
		}
	}
}

// buildBackoff, başarısız hazırlamanın yeniden denenme aralığıdır (1, 2, 4 … en çok 24 saat).
func buildBackoff(attempt int) time.Duration {
	return min(time.Hour<<min(max(attempt-1, 0), 5), 24*time.Hour)
}

func (s *Server) runBuild(ctx context.Context, b *store.PackageBuild) {
	start := time.Now()
	var p *store.Package
	var err error
	if strings.HasPrefix(b.CatalogID, msuPrefix) {
		p, err = s.buildPatch(ctx, b)
	} else {
		p, err = s.buildEntry(ctx, b)
	}
	s.setProgress(b.ID, -1)
	if ctx.Err() != nil {
		return // sunucu kapanıyor; iş açılışta yeniden kuyruğa alınır
	}
	entry := store.AuditEntry{ActorType: store.ActorSystem, ActorName: "paket hazırlama", Action: "package.prepare", TargetType: "package",
		Result: store.ResultSuccess, Params: map[string]any{"catalog_id": b.CatalogID, "name": b.Name, "version": b.Version,
			"variant": b.Variant, "requested_by": b.RequestedBy}}
	if err != nil {
		permanent := errors.Is(err, catalog.ErrNoUpdateFile) || errors.Is(err, errGone)
		next := s.now().Add(buildBackoff(b.Attempts))
		if ferr := s.store.FinishBuild(ctx, b.ID, "", err.Error(), permanent, &next, s.now()); ferr != nil {
			s.log.Error("hazırlama sonucu yazılamadı", "hata", ferr)
		}
		s.log.Warn("paket hazırlanamadı", "katalog", b.CatalogID, "sürüm", b.Version, "hata", err)
		entry.Result, entry.Detail = store.ResultFailure, err.Error()
		s.audit(ctx, entry)
		poke(s.catalog.wakeFix)
		return
	}
	entry.TargetID = p.ID
	entry.Params["sha256"], entry.Params["source_url"] = p.FileSHA256, p.SourceURL
	s.audit(ctx, entry)
	if err := s.store.FinishBuild(ctx, b.ID, p.ID, "", false, nil, s.now()); err != nil {
		s.log.Error("hazırlama sonucu yazılamadı", "hata", err)
		return
	}
	s.log.Info("paket hazır", "katalog", b.CatalogID, "sürüm", b.Version, "boyut", p.FileSize, "süre", time.Since(start).Round(time.Second).String())
	s.pruneCatalogPackages(ctx, b.CatalogID, b.Variant)
	poke(s.catalog.wakeFix)
}

var errGone = errors.New("katalogda artık bu sürüm yok; yeni sürüm için yeniden isteyin")

func (s *Server) setProgress(id string, pct int) {
	s.catalog.mu.Lock()
	defer s.catalog.mu.Unlock()
	if pct < 0 {
		delete(s.catalog.progress, id)
		return
	}
	s.catalog.progress[id] = pct
}

func (s *Server) progressFunc(id string, part, parts int) func(done, total int64) {
	last := -1
	return func(done, total int64) {
		if total <= 0 {
			return
		}
		if pct := int((float64(part) + float64(done)/float64(total)) * 100 / float64(parts)); pct != last {
			last = pct
			s.setProgress(id, min(pct, 99))
		}
	}
}

func (s *Server) buildDir() (string, error) {
	dir := filepath.Join(s.packageDir(), ".tmp")
	return dir, os.MkdirAll(dir, 0o700)
}

func (s *Server) buildFetcher(ctx context.Context) (*catalog.Fetcher, error) {
	set, err := s.store.GetTransferSettings(ctx)
	if err != nil {
		return nil, err
	}
	return s.catalog.fetcher(int64(set.MaxUploadMB) << 20), nil
}

func (s *Server) buildEntry(ctx context.Context, b *store.PackageBuild) (*store.Package, error) {
	e := s.catalog.index.Load().Get(b.CatalogID)
	if e == nil || e.Version != b.Version {
		return nil, errGone
	}
	var in *catalog.Installer
	for i := range e.Installers {
		if variantOf(e.Installers[i]) == b.Variant {
			in = &e.Installers[i]
			break
		}
	}
	if in == nil {
		return nil, errGone
	}
	cmd, err := in.InstallCommand()
	if err != nil {
		return nil, err
	}
	dir, err := s.buildDir()
	if err != nil {
		return nil, err
	}
	f, err := s.buildFetcher(ctx)
	if err != nil {
		return nil, err
	}
	tmp, sha, size, err := f.Download(ctx, in.URL, in.SHA256, dir, s.progressFunc(b.ID, 0, 1))
	if err != nil {
		return nil, err
	}
	name := e.Name
	if len(e.Installers) > 1 {
		name += " (" + variantLabel(*in) + ")"
	}
	return s.addBuiltPackage(ctx, tmp, store.Package{
		Name: name, Version: e.Version, Publisher: e.Publisher, Platform: e.Platform, Description: e.Description,
		Installer: cmd.Installer, InstallCommand: cmd.Command, Shell: cmd.Shell, SuccessCodes: cmd.SuccessCodes,
		FileName: installerFileName(e, *in), FileSize: size, FileSHA256: sha, CatalogID: e.ID, CatalogVariant: b.Variant, SourceURL: in.URL,
	})
}

// installerFileName, hedefte kullanılacak dosya adıdır: adresteki ad veya kimlikten türetilen
// ad; uzantı yükleyici türüne uyar.
func installerFileName(e *catalog.Entry, in catalog.Installer) string {
	ext := map[string]string{catalog.TypeMSI: ".msi", catalog.TypeMSIX: ".msix", catalog.TypeMacPKG: ".pkg", catalog.TypeMacDMG: ".dmg",
		catalog.TypeMacZIP: ".zip"}[in.Type]
	if ext == "" {
		ext = ".exe"
	}
	if req, err := http.NewRequest(http.MethodGet, in.URL, nil); err == nil {
		if n := safeFileName(path.Base(req.URL.Path)); strings.EqualFold(filepath.Ext(n), ext) && isPlainASCII(n) {
			return n
		}
	}
	id := e.ID[strings.IndexByte(e.ID, ':')+1:]
	return safeFileName(id + "-" + e.Version + ext)
}

// isPlainASCII, dosya adının kabuk betiklerinde sorun çıkarmayacak karakterlerden oluştuğunu döner.
func isPlainASCII(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._- +()", r)) {
			return false
		}
	}
	return len(s) <= 120
}

func (s *Server) buildPatch(ctx context.Context, b *store.PackageBuild) (*store.Package, error) {
	f, err := s.buildFetcher(ctx)
	if err != nil {
		return nil, err
	}
	urls, err := s.catalog.msupdate(f).Files(ctx, strings.TrimPrefix(b.CatalogID, msuPrefix))
	if err != nil {
		return nil, err
	}
	dir, err := s.buildDir()
	if err != nil {
		return nil, err
	}
	var files []string
	defer func() {
		for _, p := range files {
			_ = os.Remove(p)
		}
	}()
	var sha string
	var size int64
	for i, u := range urls {
		tmp, h, n, err := f.Download(ctx, u, "", dir, s.progressFunc(b.ID, i, len(urls)))
		if err != nil {
			return nil, err
		}
		files = append(files, tmp)
		if err := catalog.CheckSHA1(u, tmp); err != nil {
			return nil, err
		}
		sha, size = h, n
	}
	name, target := safeFileName(path.Base(urls[0])), ""
	file := files[0]
	if len(files) > 1 {
		// Denetim noktası gerektiren toplu güncelleme: dosyalar tek arşivde gönderilir. Asıl
		// güncelleme, adında KB numarası geçen veya listedeki ilk dosyadır.
		for i, u := range urls {
			if kb := kbIn(b.Name); kb != "" && strings.Contains(strings.ToLower(u), kb) {
				name = safeFileName(path.Base(urls[i]))
				break
			}
		}
		target = name
		if file, sha, size, err = zipFiles(dir, urls, files); err != nil {
			return nil, err
		}
		files = append(files, file)
		name = strings.TrimSuffix(name, filepath.Ext(name)) + ".zip"
	}
	cmd, err := catalog.MSUpdateCommand(filepath.Ext(name), target)
	if err != nil {
		return nil, err
	}
	version := kbIn(b.Name)
	if version == "" {
		version = b.CatalogID[len(msuPrefix):][:8]
	}
	return s.addBuiltPackage(ctx, file, store.Package{
		Name: b.Name, Version: strings.ToUpper(version), Publisher: "Microsoft", Platform: protocol.PlatformWindows,
		Installer: cmd.Installer, InstallCommand: cmd.Command, Shell: cmd.Shell, SuccessCodes: cmd.SuccessCodes,
		FileName: name, FileSize: size, FileSHA256: sha, CatalogID: b.CatalogID, SourceURL: urls[0],
	})
}

// kbIn, güncelleme başlığındaki KB numarasını küçük harfle döner ("kb5034441").
func kbIn(title string) string {
	t := strings.ToLower(title)
	i := strings.Index(t, "kb")
	for i >= 0 {
		j := i + 2
		for j < len(t) && t[j] >= '0' && t[j] <= '9' {
			j++
		}
		if j-i >= 8 {
			return t[i:j]
		}
		n := strings.Index(t[i+2:], "kb")
		if n < 0 {
			break
		}
		i += 2 + n
	}
	return ""
}

func zipFiles(dir string, urls, files []string) (string, string, int64, error) {
	out, err := os.CreateTemp(dir, "msu-*")
	if err != nil {
		return "", "", 0, err
	}
	defer out.Close()
	h := sha256.New()
	zw := zip.NewWriter(io.MultiWriter(out, h))
	for i, p := range files {
		// Güncelleme dosyaları zaten sıkıştırılmıştır.
		w, err := zw.CreateHeader(&zip.FileHeader{Name: safeFileName(path.Base(urls[i])), Method: zip.Store})
		if err != nil {
			return out.Name(), "", 0, err
		}
		in, err := os.Open(p)
		if err != nil {
			return out.Name(), "", 0, err
		}
		_, err = io.Copy(w, in)
		in.Close()
		if err != nil {
			return out.Name(), "", 0, err
		}
	}
	if err := zw.Close(); err != nil {
		return out.Name(), "", 0, err
	}
	st, err := out.Stat()
	if err != nil {
		return out.Name(), "", 0, err
	}
	return out.Name(), hex.EncodeToString(h.Sum(nil)), st.Size(), nil
}

// addBuiltPackage, indirilen dosyayı içerik adresli depoya taşır ve paketi kaydeder.
func (s *Server) addBuiltPackage(ctx context.Context, tmp string, p store.Package) (*store.Package, error) {
	dest := s.packagePath(p.FileSHA256)
	if _, err := os.Stat(dest); err == nil {
		_ = os.Remove(tmp)
	} else if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	if r := []rune(p.Name); len(r) > 180 {
		p.Name = string(r[:180])
	}
	out, err := s.store.CreatePackage(ctx, p)
	if errors.Is(err, store.ErrConflict) {
		// Aynı ad ve sürüm elle yüklenmiş veya bu hazırlamanın önceki denemesinden kalmış olabilir.
		if have, herr := s.store.CatalogPackages(ctx, p.CatalogID, p.CatalogVariant); herr == nil {
			for i := range have {
				if have[i].Version == p.Version && have[i].FileSHA256 == p.FileSHA256 {
					return &have[i], nil
				}
			}
		}
		p.Name += " [" + p.CatalogID[:strings.IndexByte(p.CatalogID, ':')] + " " + p.FileSHA256[:8] + "]"
		out, err = s.store.CreatePackage(ctx, p)
	}
	return out, err
}

// pruneCatalogPackages, eski sürümleri siler; açık aksiyonda kullanılanlara dokunmaz.
func (s *Server) pruneCatalogPackages(ctx context.Context, catalogID, variant string) {
	if strings.HasPrefix(catalogID, msuPrefix) {
		return
	}
	list, err := s.store.CatalogPackages(ctx, catalogID, variant)
	if err != nil {
		return
	}
	for i, p := range list {
		if i < keepVersions {
			continue
		}
		if used, err := s.store.PackageInOpenAction(ctx, p.ID); err != nil || used {
			continue
		}
		sha, inUse, err := s.store.DeletePackage(ctx, p.ID, s.now())
		if err != nil {
			continue
		}
		if !inUse && sha256Hex.MatchString(sha) {
			_ = os.Remove(s.packagePath(sha))
		}
		s.audit(ctx, store.AuditEntry{ActorType: store.ActorSystem, ActorName: "paket hazırlama", Action: "package.delete",
			TargetType: "package", TargetID: p.ID, Result: store.ResultSuccess, Detail: "eski sürüm",
			Params: map[string]any{"name": p.Name, "version": p.Version}})
	}
}

func rawJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
