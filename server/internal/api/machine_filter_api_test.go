package api

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

func TestMachineFilters(t *testing.T) {
	e := newEnv(t)
	e.createUser("admin", "admin")
	secret := e.adminCreateKey(map[string]any{"name": "filtre", "max_uses": 3})
	admin := e.browser()
	expectStatus(t, admin.login("admin", testPassword), 200, "giriş")

	beat := func(name string, mod func(*protocol.HostInfo)) string {
		t.Helper()
		resp, ag := e.enroll(secret, name)
		expectStatus(t, resp, 201, "kayıt")
		h := hostInfo(name)
		mod(&h)
		r, body := e.postAgent(e.agentClient(ag.tlsCert(t)), protocol.PathHeartbeat, protocol.HeartbeatRequest{Host: h})
		if r.StatusCode != 200 {
			t.Fatalf("heartbeat %d: %s", r.StatusCode, body)
		}
		return ag.id
	}
	user, none := "CORP\\ay\x00şe\u202e", ""
	boot := e.clock.Add(-time.Hour)
	full := beat("PC-A", func(h *protocol.HostInfo) {
		h.LoggedInUser, h.LastBootAt = &user, &boot
		h.Manufacturer, h.Model, h.SerialNumber = "Dell Inc.", "Latitude 5440", strings.Repeat("S", 100)
	})
	beat("PC-B", func(h *protocol.HostInfo) { h.LoggedInUser, h.Manufacturer, h.Model = &none, "LENOVO", "T14" })
	beat("PC-C", func(*protocol.HostInfo) {}) // eski ajan
	resp, _ := admin.do("PUT", "/api/v1/machines/"+full+"/tags", map[string]any{"tags": []string{"sunucu"}}, true)
	expectStatus(t, resp, 200, "etiket")

	list := func(query string) []string {
		t.Helper()
		resp, out := admin.do("GET", "/api/v1/machines?"+query, nil, false)
		expectStatus(t, resp, 200, query)
		names := []string{}
		for _, it := range out["items"].([]any) {
			names = append(names, it.(map[string]any)["hostname"].(string))
		}
		return names
	}
	for query, want := range map[string]string{
		"logged_in=true":                     "PC-A",
		"logged_in=false":                    "PC-B",
		"user=" + url.QueryEscape("ayşe"):    "PC-A",
		"q=latitude":                         "PC-A",
		"q=lenovo":                           "PC-B",
		"q=sss":                              "PC-A",
		"q=corp":                             "PC-A",
		"manufacturer=dell+inc.":             "PC-A",
		"model=t14":                          "PC-B",
		"model=t1":                           "",
		"os=windows+11+pro":                  "PC-A PC-B PC-C",
		"agent_version=9.9":                  "",
		"seen_within=5":                      "PC-A PC-B PC-C",
		"not_seen_for=5":                     "",
		"reboot_pending=true":                "",
		"reboot_pending=false":               "PC-A PC-B PC-C",
		"tag=sunucu&online=true":             "PC-A",
		"logged_in=true&model=t14":           "",
		"sort=model":                         "PC-A PC-B PC-C",
		"sort=model&desc=true":               "PC-B PC-A PC-C",
		"sort=user":                          "PC-A PC-B PC-C",
		"sort=manufacturer":                  "PC-A PC-B PC-C",
		"sort=serial_number":                 "PC-A PC-B PC-C",
		"sort=last_boot_at&platform=windows": "PC-A PC-B PC-C",
	} {
		if got := strings.Join(list(query), " "); got != want {
			t.Errorf("%s: %q, beklenen %q", query, got, want)
		}
	}
	for _, bad := range []string{"logged_in=evet", "reboot_pending=1", "seen_within=0", "not_seen_for=x", "model=%00"} {
		resp, _ := admin.do("GET", "/api/v1/machines?"+bad, nil, false)
		expectStatus(t, resp, 400, bad)
	}

	_, out := admin.do("GET", "/api/v1/machines?sort=hostname", nil, false)
	items := out["items"].([]any)
	a, b, c := items[0].(map[string]any), items[1].(map[string]any), items[2].(map[string]any)
	if a["logged_in_user"] != `CORP\ayşe` || len(a["serial_number"].(string)) != 64 || a["last_boot_at"] == nil ||
		a["online"] != true || a["reboot_pending"] != false {
		t.Errorf("PC-A alanları: %v", a)
	}
	if b["logged_in_user"] != "" || c["logged_in_user"] != nil {
		t.Errorf("kimse yok / bilinmiyor ayrımı: %v / %v", b["logged_in_user"], c["logged_in_user"])
	}

	e.clock = e.clock.Add(time.Hour)
	expectStatus(t, admin.login("admin", testPassword), 200, "yeniden giriş")
	if got := list("not_seen_for=30"); len(got) != 3 {
		t.Errorf("not_seen_for: %v", got)
	}
	if got := list("seen_within=30"); len(got) != 0 {
		t.Errorf("seen_within: %v", got)
	}

	resp, out = admin.do("GET", "/api/v1/machines/facets", nil, false)
	expectStatus(t, resp, 200, "seçenekler")
	one := func(v string, n float64) map[string]any { return map[string]any{"value": v, "count": n} }
	want := map[string]any{
		"models":        []any{one("Latitude 5440", 1), one("T14", 1)},
		"manufacturers": []any{one("Dell Inc.", 1), one("LENOVO", 1)},
		"os":            []any{one("Windows 11 Pro", 3)},
		"tags":          []any{one("sunucu", 1)},
	}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("seçenekler: %v", out)
	}

	// Kapsam: başka OU'daki makineler seçeneklerde sayılmaz.
	scoped, err := e.store.GetMachineFacets(context.Background(), []string{"OU=Yok,DC=x"})
	if err != nil || len(scoped.Models)+len(scoped.OS)+len(scoped.Tags)+len(scoped.Manufacturers) != 0 {
		t.Errorf("kapsam dışı seçenekler: %+v %v", scoped, err)
	}
}
