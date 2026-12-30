package api

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"github.com/BerkayAtag/BerOps/shared/protocol"
	"testing"
	"time"
)

func TestBundleOrder(t *testing.T) {
	e := newEnv(t)
	e.createUser("admin", "admin")
	e.createUser("tech", "technician")
	_, ag := e.enroll(e.adminCreateKey(map[string]any{"name": "pilot"}), "PC-1")
	client := e.agentClient(ag.tlsCert(t))
	hr := e.heartbeat(client, nil)
	admin := e.browser()
	expectStatus(t, admin.login("admin", testPassword), 200, "giriş")
	tech := e.browser()
	expectStatus(t, tech.login("tech", testPassword), 200, "giriş")
	first := map[string]any{"kind": "deploy_patch", "patches": []string{"3B0A6F2C-1D4E-4F5A-9B8C-7D6E5F4A3B2C"}}
	second := map[string]any{"kind": "deploy_patch", "patches": []string{"bad"}}
	body := map[string]any{"name": "Pilot", "kind": "bundle", "bundle_id": "0fef5fba-a451-4af1-87b0-8542151fff11", "steps": []any{first, second}, "machine_ids": []string{ag.id}}
	jobs := func() []protocol.SignedJob {
		r, raw := e.agentGet(client, protocol.PathJobs, nil)
		expectStatus(t, r, 200, "işler")
		var j protocol.JobsResponse
		if err := json.Unmarshal(raw, &j); err != nil {
			t.Fatal(err)
		}
		return j.Jobs
	}
	r, _ := admin.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 400, "geçersiz adım")
	if len(jobs()) != 0 {
		t.Fatal("kısmi gönderim")
	}
	second["patches"] = []string{"6B0A6F2C-1D4E-4F5A-9B8C-7D6E5F4A3B2C"}
	r, _ = tech.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 403, "yetki")
	r, out := admin.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 201, "toplu paket")
	path := fmt.Sprintf("/api/v1/actions/%s/baseline", out["id"])
	r, snapshot := admin.do("GET", path, nil, true)
	expectStatus(t, r, 200, "hedefsiz şablon")
	steps, ok := snapshot["steps"].([]any)
	if !ok || len(steps) != 2 || snapshot["machine_ids"] != nil || snapshot["bundle_id"] != nil || snapshot["name"] != "Pilot" {
		t.Fatal("şablon kapsamı veya adı")
	}
	for i, original := range []map[string]any{first, second} {
		if steps[i].(map[string]any)["patches"].([]any)[0] != original["patches"].([]string)[0] {
			t.Fatal("adım sırası")
		}
	}
	r, _ = tech.do("GET", path, nil, true)
	expectStatus(t, r, 403, "şablon yetkisi")
	r, _ = admin.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 409, "mükerrer istek")
	for i, step := range []map[string]any{first, second} {
		list := jobs()
		if len(list) != 1 {
			t.Fatalf("adım %d iş sayısı %d", i, len(list))
		}
		j, err := list[0].Verify(ed25519.PublicKey(hr.ActionKey), ag.id, time.Now())
		if err != nil || j.Patches[0] != step["patches"].([]string)[0] || i == 0 && j.ID != out["id"] {
			t.Fatalf("sıra veya imza: %v", err)
		}
		for _, status := range []string{"running", "succeeded"} {
			res, _ := e.postAgent(client, fmt.Sprintf(protocol.PathJobStatusFmt, j.ID), protocol.JobStatusRequest{Status: status})
			expectStatus(t, res, 204, status)
		}
	}
	if len(jobs()) != 0 {
		t.Fatal("artık iş")
	}
}
