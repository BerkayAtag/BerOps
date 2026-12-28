package api

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/catalog"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// useTestCatalog, katalogu ve satıcı sunucusunu taklit eder.
func (e *env) useTestCatalog(entries ...*catalog.Entry) *httptest.Server {
	e.t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/a.exe", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("yeni sürüm")) })
	mux.HandleFunc("/kb5046617.msu", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("güncelleme")) })
	srv := httptest.NewServer(mux)
	e.t.Cleanup(srv.Close)
	mux.HandleFunc("/DownloadDialog.aspx", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(strings.ToLower(r.FormValue("updateIDs")), "3b0a6f2c") {
			_, _ = w.Write([]byte("downloadInformation[0].files[0].url = '" + srv.URL + "/kb5046617.msu';"))
		}
	})
	for _, en := range entries {
		for i := range en.Installers {
			en.Installers[i].URL = srv.URL + en.Installers[i].URL
		}
	}
	e.srv.catalog.index.Store(catalog.NewIndex(&catalog.File{Schema: 1, Generated: e.clock, Entries: entries}))
	e.srv.catalog.fetcher = func(n int64) *catalog.Fetcher { return catalog.NewFetcher(n, true) }
	e.srv.catalog.msupdate = func(f *catalog.Fetcher) *catalog.MSUpdate { return &catalog.MSUpdate{Fetcher: f, BaseURL: srv.URL} }
	return srv
}

// runBuilds, kuyruktaki hazırlamaları senkron yürütür.
func (e *env) runBuilds() int {
	e.t.Helper()
	for n := 0; ; n++ {
		b, err := e.store.ClaimBuild(context.Background(), e.clock)
		if err != nil {
			return n
		}
		e.srv.runBuild(context.Background(), b)
	}
}

func shaOf(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func (e *env) agentJobs(c *http.Client, key ed25519.PublicKey, machine string) []protocol.Job {
	e.t.Helper()
	r, body := e.agentGet(c, protocol.PathJobs, nil)
	expectStatus(e.t, r, 200, "işler")
	var out protocol.JobsResponse
	_ = json.Unmarshal(body, &out)
	var jobs []protocol.Job
	for _, sj := range out.Jobs {
		j, err := sj.Verify(key, machine, time.Now())
		if err != nil {
			e.t.Fatal(err)
		}
		jobs = append(jobs, *j)
	}
	return jobs
}

func TestAutomaticRemediation(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createUser("admin", "admin")
	e.createUser("tekniker", "technician")
	secret := e.adminCreateKey(map[string]any{"name": "k"})
	_, ag := e.enroll(secret, "PC-001")
	client := e.agentClient(ag.tlsCert(t))
	e.useTestCatalog(
		&catalog.Entry{ID: "winget:Ornek.Uygulama", Platform: "windows", Name: "Örnek Uygulama", Publisher: "Örnek", Version: "2.0",
			Installers: []catalog.Installer{{Arch: "x64", Type: catalog.TypeNSIS, URL: "/a.exe", SHA256: shaOf("yeni sürüm"), Machine: true}}},
		&catalog.Entry{ID: "winget:Bozuk.Uygulama", Platform: "windows", Name: "Bozuk Uygulama", Version: "9.0",
			Installers: []catalog.Installer{{Arch: "x64", Type: catalog.TypeNSIS, URL: "/a.exe", SHA256: shaOf("başka"), Machine: true}}})

	const updateID = "3B0A6F2C-1D4E-4F5A-9B8C-7D6E5F4A3B2C"
	rep := sampleReport(e.clock)
	rep.Apps = []protocol.App{
		{Name: "Örnek Uygulama 1.5.0", Version: "1.5.0", Publisher: "Örnek", Source: "registry", Arch: "x64", Scope: "machine"},
		{Name: "Bozuk Uygulama", Version: "1.0", Source: "registry", Arch: "x64", Scope: "machine"},
	}
	rep.MissingPatches = []protocol.MissingPatch{{ID: updateID, KB: "KB5046617", Title: "2024-11 Toplu Güncelleştirme (KB5046617)",
		Classification: "Security Updates", Severity: "Critical"}}
	rep.Hashes["missing_patches"], rep.Hashes["apps"] = protocol.HashSection(rep.MissingPatches), protocol.HashSection(rep.Apps)
	expectStatus(t, e.postInventory(client, rep, false), 204, "envanter")
	key := ed25519.PublicKey(e.heartbeat(client, nil).ActionKey)

	admin, tech := e.browser(), e.browser()
	expectStatus(t, admin.login("admin", testPassword), 200, "giriş")
	expectStatus(t, tech.login("tekniker", testPassword), 200, "giriş")

	resp, out := admin.do("GET", "/api/v1/remediation/needs", nil, false)
	expectStatus(t, resp, 200, "ihtiyaçlar")
	if items := out["items"].([]any); len(items) != 3 || out["vulnerable"].(float64) != 1 || items[0].(map[string]any)["kind"] != "patch" {
		t.Fatalf("ihtiyaçlar = %v", out)
	}

	// Hazır politika kapalı gelir: hiçbir şey indirilmez ve gönderilmez.
	e.srv.runPolicies(ctx)
	if n := e.runBuilds(); n != 0 {
		t.Fatalf("kapalı politika paket hazırlatmamalı: %d", n)
	}
	resp, out = admin.do("GET", "/api/v1/remediation/policies", nil, false)
	expectStatus(t, resp, 200, "politikalar")
	pol := out["items"].([]any)[0].(map[string]any)
	if pol["enabled"] != false {
		t.Fatal("hazır politika kapalı gelmeli")
	}
	rules := pol["rules"].(map[string]any)
	rules["trigger"], rules["respect_windows"] = "outdated", false
	path := "/api/v1/remediation/policies/" + pol["id"].(string)
	body := map[string]any{"name": pol["name"], "enabled": true, "rules": rules}
	resp, _ = tech.do("PUT", path, body, true)
	expectStatus(t, resp, 403, "teknisyen politika yönetemez")
	resp, _ = admin.do("PUT", path, body, true)
	expectStatus(t, resp, 200, "politikayı aç")

	// İlk tur paketleri hazırlatır, hazır olunca sonraki tur gönderir.
	e.srv.runPolicies(ctx)
	if jobs := e.agentJobs(client, key, ag.id); len(jobs) != 0 {
		t.Fatalf("paket hazır olmadan iş verilmemeli: %v", jobs)
	}
	if n := e.runBuilds(); n != 3 {
		t.Fatalf("3 paket hazırlanmalı: %d", n)
	}
	e.srv.runPolicies(ctx)
	jobs := e.agentJobs(client, key, ag.id)
	if len(jobs) != 2 {
		t.Fatalf("işler = %+v", jobs)
	}
	byName := map[string]protocol.Job{}
	for _, j := range jobs {
		byName[j.Package.Name] = j
	}
	app, patch := byName["Örnek Uygulama"], byName["2024-11 Toplu Güncelleştirme (KB5046617)"]
	if app.Package == nil || app.Package.SHA256 != shaOf("yeni sürüm") || !strings.Contains(app.Command, "/S") {
		t.Errorf("uygulama işi = %+v", app)
	}
	if patch.Package == nil || !patch.FullRescan || patch.Package.FileName != "kb5046617.msu" || !strings.Contains(patch.Command, "Test-MicrosoftSignature") {
		t.Errorf("güncelleme işi = %+v", patch)
	}
	// Ajan paketi sunucudan indirir.
	r, data := e.agentGet(client, "/agent/v1/packages/"+app.Package.ID+"/file?action="+app.ID, nil)
	if r.StatusCode != 200 || string(data) != "yeni sürüm" {
		t.Errorf("paket indirme = %d %q", r.StatusCode, data)
	}
	// Özeti tutmayan paket hazırlanmaz ve hata görünür.
	list, _ := e.store.ListBuilds(ctx, []string{"winget:Bozuk.Uygulama"}, 5)
	if len(list) != 1 || list[0].Status != store.BuildFailed || list[0].Error != catalog.ErrHashMismatch.Error() {
		t.Errorf("özet uyuşmazlığı = %+v", list)
	}

	// Aynı ihtiyaç ikinci kez gönderilmez; başarılı kurulumdan sonra da tekrarlanmaz.
	e.srv.runPolicies(ctx)
	for _, j := range jobs {
		code := 0
		r, _ := e.postAgent(client, "/agent/v1/jobs/"+j.ID+"/status", protocol.JobStatusRequest{Status: protocol.TargetSucceeded, ExitCode: &code})
		expectStatus(t, r, 204, "sonuç")
	}
	e.srv.runPolicies(ctx)
	if left := e.agentJobs(client, key, ag.id); len(left) != 0 {
		t.Errorf("aynı paket yeniden gönderilmemeli: %+v", left)
	}
	resp, out = admin.do("GET", "/api/v1/remediation/policies", nil, false)
	expectStatus(t, resp, 200, "politikalar")
	if p := out["items"].([]any)[0].(map[string]any); p["actions_30d"].(float64) != 2 || p["last_result"] == "" {
		t.Errorf("politika özeti = %v", p)
	}
}

func TestCatalogDeploy(t *testing.T) {
	e := newEnv(t)
	e.createUser("admin", "admin")
	e.createUser("tekniker", "technician")
	secret := e.adminCreateKey(map[string]any{"name": "k"})
	_, ag := e.enroll(secret, "PC-001")
	client := e.agentClient(ag.tlsCert(t))
	key := ed25519.PublicKey(e.heartbeat(client, nil).ActionKey)
	e.useTestCatalog(&catalog.Entry{ID: "winget:Ornek.Uygulama", Platform: "windows", Name: "Örnek Uygulama", Version: "2.0", Featured: true,
		Installers: []catalog.Installer{{Arch: "x64", Type: catalog.TypeNSIS, URL: "/a.exe", SHA256: shaOf("yeni sürüm"), Machine: true}}})
	admin, tech := e.browser(), e.browser()
	expectStatus(t, admin.login("admin", testPassword), 200, "giriş")
	expectStatus(t, tech.login("tekniker", testPassword), 200, "giriş")

	resp, out := tech.do("GET", "/api/v1/catalog?q=örnek", nil, false)
	expectStatus(t, resp, 200, "katalog")
	if out["total"].(float64) != 1 {
		t.Fatalf("katalog = %v", out)
	}
	body := map[string]any{"id": "winget:Ornek.Uygulama", "machine_ids": []string{ag.id}}
	resp, _ = tech.do("POST", "/api/v1/catalog/deploy", body, true)
	expectStatus(t, resp, 403, "teknisyen kütüphanede olmayan paketi ekleyemez")
	resp, out = admin.do("POST", "/api/v1/catalog/deploy", body, true)
	expectStatus(t, resp, 202, "katalogdan dağıt")
	if out["machines"].(float64) != 1 {
		t.Errorf("hedef = %v", out)
	}
	resp, _ = admin.do("POST", "/api/v1/catalog/deploy", map[string]any{"id": "winget:Ornek.Uygulama", "all_machines": true, "update": true}, true)
	expectStatus(t, resp, 400, "eski sürüm yokken güncelleme")

	e.srv.processDeployRequests(context.Background())
	e.runBuilds()
	e.srv.processDeployRequests(context.Background())
	jobs := e.agentJobs(client, key, ag.id)
	if len(jobs) != 1 || jobs[0].Package.Name != "Örnek Uygulama" {
		t.Fatalf("işler = %+v", jobs)
	}
	resp, out = admin.do("GET", "/api/v1/catalog/status", nil, false)
	expectStatus(t, resp, 200, "durum")
	d := out["deploys"].([]any)[0].(map[string]any)
	if d["status"] != "done" || len(d["action_ids"].([]any)) != 1 {
		t.Errorf("dağıtım = %v", d)
	}
}

// Paket yalnızca kendi platformundaki makinelere gider; adı çakışan uygulamalar yayımcıyla ayrılır
// ve makinedeki en yeni kurulum esas alınır.
func TestCatalogTargetSelection(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createUser("admin", "admin")
	entry := func(id, publisher string) *catalog.Entry {
		return &catalog.Entry{ID: id, Platform: "windows", Name: "Git", Publisher: publisher, Version: "2.0",
			Installers: []catalog.Installer{{Arch: "x64", Type: catalog.TypeNSIS, URL: "/a.exe", SHA256: shaOf("a"), Machine: true}}}
	}
	git := entry("winget:Git.Git", "The Git Development Community")
	e.useTestCatalog(git, entry("winget:Microsoft.Git", "Microsoft Corporation"))
	secret := e.adminCreateKey(map[string]any{"name": "k"})
	add := func(host string, versions ...string) string {
		_, ag := e.enroll(secret, host)
		rep := sampleReport(e.clock)
		rep.Apps = nil
		for i, v := range versions {
			rep.Apps = append(rep.Apps, protocol.App{Name: "Git", Version: v, Publisher: git.Publisher, Source: "registry",
				Arch: []string{"x86", "x64"}[i%2], Scope: "machine"})
		}
		rep.Hashes["apps"] = protocol.HashSection(rep.Apps)
		expectStatus(t, e.postInventory(e.agentClient(ag.tlsCert(t)), rep, false), 204, "envanter")
		return ag.id
	}
	old, both := add("PC-ESKI", "1.0"), add("PC-IKISI", "1.0", "2.0")
	targets, err := e.srv.outdatedTargets(ctx, git, []string{"Git"}, nil, false)
	if err != nil || len(targets) != 1 || targets[0].MachineID != old {
		t.Errorf("eski kurulumlar = %+v, %v", targets, err)
	}
	// İki makine de Windows'tur: aynı mimarideki macOS paketi hiçbirine gitmemelidir.
	mac := *git
	mac.Platform = "darwin"
	for _, c := range []struct {
		entry *catalog.Entry
		want  int
	}{{git, 2}, {&mac, 0}} {
		if targets, err := e.srv.installTargets(ctx, c.entry, []string{old, both}); err != nil || len(targets) != c.want {
			t.Errorf("%s kurulum hedefleri = %+v, %v", c.entry.Platform, targets, err)
		}
	}
}
