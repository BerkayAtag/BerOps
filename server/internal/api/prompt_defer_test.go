package api

import (
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Ertelemeli kurulum yalnızca defer_install bildiren ajana gider; tekil ve toplu gönderimde aynıdır.
func TestDeferInstallCapability(t *testing.T) {
	e := newEnv(t)
	e.createUser("admin", "admin")
	_, ag := e.enroll(e.adminCreateKey(map[string]any{"name": "pilot"}), "PC-1")
	client := e.agentClient(ag.tlsCert(t))
	hr := e.heartbeat(client, nil)
	a := e.browser()
	expectStatus(t, a.login("admin", testPassword), 200, "giriş")
	r, pkg := a.upload(map[string]any{"name": "Deneme", "version": "1", "platform": "windows", "installer": "msi"},
		"deneme.msi", []byte("paket"))
	expectStatus(t, r, 201, "paket yükleme")

	capabilities := func(caps ...string) {
		t.Helper()
		host := hostInfo("PC-1")
		host.Capabilities = caps
		r, _ := e.postAgent(client, protocol.PathHeartbeat, protocol.HeartbeatRequest{Host: host})
		expectStatus(t, r, 200, "yetenek")
	}
	prompt := map[string]any{"operation": "deploy_package", "message": "Kurulum", "seconds": 60, "deferrals": 2, "defer_minutes": 15}
	single := map[string]any{"kind": "deploy_package", "package_id": pkg["id"], "machine_ids": []string{ag.id},
		"expires_hours": 24, "prompt": prompt}
	bundle := map[string]any{"kind": "bundle", "name": "Pilot", "bundle_id": "0fef5fba-a451-4af1-87b0-8542151fff12",
		"machine_ids": []string{ag.id}, "expires_hours": 24,
		"steps": []any{map[string]any{"kind": "deploy_package", "package_id": pkg["id"], "prompt": prompt}}}

	capabilities("interactive")
	for name, body := range map[string]any{"tekil": single, "toplu": bundle} {
		r, out := a.do("POST", "/api/v1/actions", body, true)
		expectStatus(t, r, 400, name+": eski ajan")
		if b, _ := json.Marshal(out); !strings.Contains(string(b), "ertelemeyi desteklemiyor") {
			t.Errorf("%s: açık hata iletisi yok: %s", name, b)
		}
	}
	prompt["deferrals"], prompt["defer_minutes"] = 0, 0
	r, _ = a.do("POST", "/api/v1/actions", bundle, true)
	expectStatus(t, r, 201, "ertelemesiz bildirim eski ajana gönderilir")

	capabilities("interactive", protocol.CapabilityDeferInstall)
	prompt["deferrals"], prompt["defer_minutes"] = 5, 240
	single["expires_hours"] = 20
	r, _ = a.do("POST", "/api/v1/actions", single, true)
	expectStatus(t, r, 400, "ertelemeler geçerliliğe sığmalı")
	single["expires_hours"] = 24
	r, _ = a.do("POST", "/api/v1/actions", single, true)
	expectStatus(t, r, 201, "ertelemeli kurulum")

	found := false
	for _, j := range e.agentJobs(client, ed25519.PublicKey(hr.ActionKey), ag.id) {
		if j.Kind == protocol.JobInteractive && j.Prompt.Deferrals == 5 && j.Prompt.DeferMinutes == 240 {
			found = true
		}
	}
	if !found {
		t.Error("ertelemeli iş ajana verilmedi")
	}
}
