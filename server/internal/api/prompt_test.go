package api

import (
	"crypto/ed25519"
	"encoding/json"
	"github.com/BerkayAtag/BerOps/shared/protocol"
	"testing"
	"time"
)

func TestInteractiveBundle(t *testing.T) {
	e := newEnv(t)
	e.createUser("admin", "admin")
	_, ag := e.enroll(e.adminCreateKey(map[string]any{"name": "pilot"}), "PC-1")
	client := e.agentClient(ag.tlsCert(t))
	hr := e.heartbeat(client, nil)
	a := e.browser()
	expectStatus(t, a.login("admin", testPassword), 200, "giriş")
	note := map[string]any{"operation": "notice", "message": "Bakım"}
	restart := map[string]any{"operation": "restart", "message": "Kaydedin", "seconds": 90, "deferrals": 2, "defer_minutes": 10, "force": true}
	body := map[string]any{"kind": "bundle", "name": "Pilot", "bundle_id": "0fef5fba-a451-4af1-87b0-8542151fff11", "machine_ids": []string{ag.id}, "steps": []any{map[string]any{"kind": "notice", "prompt": note}, map[string]any{"kind": "restart", "prompt": restart}}}
	r, _ := a.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 400, "eski ajan")
	host := hostInfo("PC-1")
	host.Capabilities = []string{"interactive"}
	r, _ = e.postAgent(client, protocol.PathHeartbeat, protocol.HeartbeatRequest{Host: host})
	expectStatus(t, r, 200, "yetenek")
	note["force"] = true
	r, _ = a.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 400, "zorlayıcı not reddedilmeli")
	delete(note, "force")
	body["expires_hours"] = 1
	restart["defer_minutes"] = 30
	r, _ = a.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 400, "erteleme ve geri sayımlar geçerliliğe sığmalı")
	restart["defer_minutes"] = 10
	r, out := a.do("POST", "/api/v1/actions", body, true)
	expectStatus(t, r, 201, "bildirim ve yeniden başlatma")
	r, b := a.do("GET", "/api/v1/actions/"+out["id"].(string)+"/baseline", nil, true)
	expectStatus(t, r, 200, "tekrar")
	if b["steps"].([]any)[1].(map[string]any)["prompt"].(map[string]any)["seconds"] != float64(90) {
		t.Fatal(b)
	}
	_, raw := e.agentGet(client, protocol.PathJobs, nil)
	var jobs protocol.JobsResponse
	if json.Unmarshal(raw, &jobs) != nil || len(jobs.Jobs) != 1 {
		t.Fatal("ilk adım")
	}
	j, err := jobs.Jobs[0].Verify(ed25519.PublicKey(hr.ActionKey), ag.id, time.Now())
	if err != nil || j.Kind != "interactive" || j.Prompt.Operation != "notice" || j.Command != "" {
		t.Fatal(j, err)
	}
}
