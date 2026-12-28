package api

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

func TestLiveTerminal(t *testing.T) {
	oldPoll, oldRead := remotePollWait, terminalReadWait
	remotePollWait, terminalReadWait = 2*time.Second, 2*time.Second
	t.Cleanup(func() { remotePollWait, terminalReadWait = oldPoll, oldRead })

	e := newEnv(t)
	e.createUser("admin", "admin")
	e.createUser("ikinci", "admin")
	e.createUser("teknisyen", "technician")
	secret := e.adminCreateKey(map[string]any{"name": "uzak"})
	_, ag := e.enroll(secret, "PC-TERM")
	client := e.agentClient(ag.tlsCert(t))
	admin, other, tech := e.browser(), e.browser(), e.browser()
	expectStatus(t, admin.login("admin", testPassword), 200, "giriş")
	expectStatus(t, other.login("ikinci", testPassword), 200, "giriş")
	expectStatus(t, tech.login("teknisyen", testPassword), 200, "giriş")
	base := "/api/v1/machines/" + ag.id + "/terminal"
	open := map[string]any{"shell": "cmd", "cols": 100, "rows": 30}

	resp, _ := tech.do("POST", base, open, true)
	expectStatus(t, resp, 403, "teknisyen terminal açamaz")
	resp, out := admin.do("POST", base, open, true)
	if resp.StatusCode != 409 || out["code"] != codeRemoteDisabled {
		t.Fatalf("varsayılan kapalı olmalı: %d %v", resp.StatusCode, out)
	}
	resp, _ = admin.do("PUT", "/api/v1/settings/remote", map[string]any{"enabled": true, "session_minutes": 10, "terminal_all": true}, true)
	expectStatus(t, resp, 200, "terminal tüm makinelerde")
	resp, out = admin.do("POST", base, open, true)
	if resp.StatusCode != 409 || out["code"] != codeRemoteAgentOld {
		t.Fatalf("eski ajan reddedilmeli: %d %v", resp.StatusCode, out)
	}
	e.clock = time.Now()
	hb := func() protocol.HeartbeatResponse {
		t.Helper()
		r, body := e.postAgent(client, protocol.PathHeartbeat, protocol.HeartbeatRequest{Host: protocol.HostInfo{
			Hostname: "PC-TERM", OSPlatform: "windows", Capabilities: []string{protocol.CapabilityTerminal}}})
		expectStatus(t, r, 200, "heartbeat")
		var hr protocol.HeartbeatResponse
		if err := json.Unmarshal(body, &hr); err != nil {
			t.Fatal(err)
		}
		return hr
	}
	hr := hb()
	if hr.Remote == nil || !hr.Remote.Terminal || !hr.Wake {
		t.Fatalf("heartbeat terminal ve uyandırma izni taşımalı: %+v", hr)
	}
	resp, _ = admin.do("POST", base, map[string]any{"shell": "zsh"}, true)
	expectStatus(t, resp, 400, "Windows'ta zsh")

	// Ajan uyandırma bağlantısında beklerken terminal açılır: ajan hemen uyanır.
	woke := make(chan int, 1)
	go func() { r, _ := e.agentGet(client, protocol.PathWake, nil); woke <- r.StatusCode }()
	time.Sleep(200 * time.Millisecond)
	resp, out = admin.do("POST", base, open, true)
	expectStatus(t, resp, 201, "terminal aç")
	sid := out["id"].(string)
	select {
	case code := <-woke:
		if code != 200 {
			t.Errorf("uyandırma = %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ajan uyandırılmadı")
	}
	if hr = hb(); hr.RemoteUntil == nil {
		t.Fatal("terminal açılınca uzaktan oturum başlamalı")
	}
	pub := ed25519.PublicKey(hr.ActionKey)
	poll := func(op string) *protocol.RemoteRequest {
		t.Helper()
		r, body := e.agentGet(client, protocol.PathRemotePoll, nil)
		expectStatus(t, r, 200, "yoklama "+op)
		var sj protocol.SignedJob
		_ = json.Unmarshal(body, &sj)
		req, err := sj.VerifyRemote(pub, ag.id, time.Now())
		if err != nil || req.Op != op {
			t.Fatalf("istek = %+v, %v; %s beklenirdi", req, err, op)
		}
		return req
	}
	req := poll(protocol.RemoteTerminalOpen)
	r, _ := e.postAgent(client, fmt.Sprintf(protocol.PathRemoteResultFmt, req.ID), protocol.RemoteResult{OK: true})
	expectStatus(t, r, 204, "açılış sonucu")

	out2 := fmt.Sprintf(protocol.PathTerminalOutputFmt, sid)
	send := func(want int, c protocol.TerminalChunk) {
		t.Helper()
		r, _ := e.postAgent(client, out2, c)
		expectStatus(t, r, want, fmt.Sprintf("parça %d", c.Seq))
	}
	send(204, protocol.TerminalChunk{Seq: 1, Data: []byte("C:\\>")})
	send(204, protocol.TerminalChunk{Seq: 1, Data: []byte("C:\\>")}) // yeniden gönderim
	send(400, protocol.TerminalChunk{Seq: 5, Data: []byte("x")})

	read := func(after float64) map[string]any {
		t.Helper()
		resp, out := admin.do("GET", fmt.Sprintf("%s/%s/output?after=%.0f&state=open", base, sid, after), nil, false)
		expectStatus(t, resp, 200, "çıktı")
		return out
	}
	o := read(0)
	if o["data"] != "QzpcPg==" || o["state"] != "open" || o["offset"].(float64) != 4 {
		t.Fatalf("çıktı = %v", o)
	}
	resp, _ = other.do("GET", base+"/"+sid+"/output?after=0", nil, false)
	expectStatus(t, resp, 404, "başka yöneticinin oturumu okunamaz")
	resp, _ = other.do("POST", base+"/"+sid+"/input", map[string]any{"data": "ZGly"}, true)
	expectStatus(t, resp, 404, "başka yöneticinin oturumuna yazılamaz")

	resp, _ = admin.do("POST", base+"/"+sid+"/input", map[string]any{"data": "ZGlyDQ=="}, true)
	expectStatus(t, resp, 204, "girdi")
	req = poll(protocol.RemoteTerminalInput)
	var in protocol.TerminalInputParams
	_ = json.Unmarshal(req.Params, &in)
	if string(in.Data) != "dir\r" || in.Session != sid {
		t.Errorf("girdi = %q", in.Data)
	}
	// Bekleyen okuma, çıktı gelir gelmez döner.
	go func() {
		time.Sleep(100 * time.Millisecond)
		send(204, protocol.TerminalChunk{Seq: 2, Data: []byte("\x1b[32mdosya\x1b[0m")})
	}()
	start := time.Now()
	if o = read(4); time.Since(start) > time.Second || o["offset"].(float64) == 4 {
		t.Errorf("çıktı anında gelmeli: %v (%v)", o, time.Since(start))
	}
	send(204, protocol.TerminalChunk{Seq: 3, Closed: true, ExitCode: 3})
	if o = read(o["offset"].(float64)); o["state"] != "closed" || o["exit_code"].(float64) != 3 {
		t.Errorf("kapanış = %v", o)
	}
	send(404, protocol.TerminalChunk{Seq: 4, Data: []byte("x")})

	// Oturum kaydı kapanışta yazılır; uçbirim denetim dizileri ayıklanır.
	var data []byte
	for i := 0; i < 50; i++ {
		if _, data, _ = e.store.TerminalTranscript(context.Background(), sid); len(data) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := string(stripANSI(data)); got != "C:\\>dosya" {
		t.Errorf("oturum kaydı = %q", got)
	}
	resp, out = admin.do("GET", "/api/v1/terminal-sessions?machine_id="+ag.id, nil, false)
	expectStatus(t, resp, 200, "oturum listesi")
	if items := out["items"].([]any); len(items) != 1 || items[0].(map[string]any)["username"] != "admin" {
		t.Errorf("oturumlar = %v", items)
	}
	resp, _ = tech.do("GET", "/api/v1/terminal-sessions/"+sid+"/transcript", nil, false)
	expectStatus(t, resp, 403, "teknisyen kaydı okuyamaz")

	// Dört göz onayı açıkken terminal kuralı atlayamaz.
	ts := store.DefaultTransferSettings()
	ts.CommandApproval = true
	if err := e.store.SaveTransferSettings(context.Background(), ts, ""); err != nil {
		t.Fatal(err)
	}
	resp, out = admin.do("POST", base, open, true)
	if resp.StatusCode != 409 || out["code"] != codeRemoteApproval {
		t.Errorf("dört göz onayı: %d %v", resp.StatusCode, out)
	}
	resp, out = admin.do("GET", "/api/v1/audit?action=remote.terminal", nil, false)
	expectStatus(t, resp, 200, "denetim")
	if b, _ := json.Marshal(out); !strings.Contains(string(b), "remote.terminal.open") {
		t.Errorf("terminal açılışı denetim kaydında olmalı")
	}
}

func TestWakeHub(t *testing.T) {
	h := wakeHub{limit: 1}
	ctx := context.Background()
	h.signal("a") // beklemeden önce gelen uyandırma kaybolmaz
	if !h.wait(ctx, "a", time.Second) {
		t.Error("önceden gelen uyandırma beklemeyi bitirmeli")
	}
	if h.wait(ctx, "a", 10*time.Millisecond) {
		t.Error("uyandırma bir kez tüketilmeli")
	}
	done := make(chan bool)
	go func() { done <- h.wait(ctx, "a", 5*time.Second) }()
	for h.allowed("b", false) {
		time.Sleep(time.Millisecond)
	}
	if !h.allowed("b", true) || !h.allowed("a", false) {
		t.Error("öncelikli ve zaten bekleyen makine sınırdan etkilenmemeli")
	}
	h.signal("a")
	if !<-done {
		t.Error("bekleyen ajan uyandırılmalı")
	}
}
