package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BerkayAtag/BerOps/shared/bundle"
)

// İndirilen paketteki bilgiyle ajan başka bir şey girmeden kaydolabilmelidir.
func TestAgentInstallerEnrolls(t *testing.T) {
	e := newEnv(t)
	e.createUser("admin", "admin")
	e.createUser("tekniker", "technician")
	dir := t.TempDir()
	e.srv.cfg.Agent.InstallerDir = dir
	if err := os.WriteFile(filepath.Join(dir, "BerOps-Agent.pkg"), []byte("xar!paket"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "BerOps-Agent-x64.msi"), []byte("eski"), 0o600); err != nil {
		t.Fatal(err)
	}
	admin, tech := e.browser(), e.browser()
	expectStatus(t, admin.login("admin", testPassword), 200, "giriş")
	expectStatus(t, tech.login("tekniker", testPassword), 200, "giriş")
	resp, _ := tech.do("POST", "/api/v1/agent-installers", map[string]any{"platform": "darwin"}, true)
	expectStatus(t, resp, 403, "teknisyen ajan paketi üretemez")
	resp, _ = admin.do("POST", "/api/v1/agent-installers", map[string]any{"platform": "darwin", "hostname": "baska.sunucu"}, true)
	expectStatus(t, resp, 400, "sertifikada olmayan ad")
	resp, _ = admin.do("POST", "/api/v1/agent-installers", map[string]any{"platform": "windows"}, true)
	expectStatus(t, resp, 503, "özelleştirilemeyen paket")

	body, _ := json.Marshal(map[string]any{"platform": "darwin", "max_uses": 1})
	req, _ := http.NewRequest("POST", e.console.URL+"/api/v1/agent-installers", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(CSRFHeader, admin.csrf)
	r, err := admin.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	data, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Disposition"), "BerOps-Agent.pkg") {
		t.Fatalf("indirme = %d %s", r.StatusCode, data)
	}
	c, err := bundle.Decode(string(data[bytes.Index(data, []byte(bundle.Prefix)):]))
	if err != nil || c.CAHash != e.ca.Fingerprint() || c.Server != "https://localhost:52311" {
		t.Fatalf("gömülü bilgi = %+v, %v", c, err)
	}
	r2, ag := e.enroll(c.Key, "PC-PAKET")
	expectStatus(t, r2, 201, "gömülü anahtarla kayıt")
	if ag.id == "" {
		t.Error("ajan kimliği boş")
	}
	resp, out := admin.do("POST", "/api/v1/agent-installers/library", map[string]any{"platform": "darwin"}, true)
	expectStatus(t, resp, 201, "kütüphaneye ekle")
	resp, again := admin.do("POST", "/api/v1/agent-installers/library", map[string]any{"platform": "darwin"}, true)
	expectStatus(t, resp, 200, "ikinci kez")
	if out["id"] != again["id"] {
		t.Error("aynı paket ikinci kez eklenmemeli")
	}
}
