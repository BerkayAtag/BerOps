package hostinfo

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

func TestParsers(t *testing.T) {
	// Tür 0 yapısı atlanır, tür 1 okunur.
	table := []byte{0, 4, 0, 0, 'b', 0, 0,
		1, 8, 1, 0, 1, 2, 0, 3}
	table = append(table, "Dell Inc.\x00Latitude 5440\x00ABC123\x00\x00"...)
	want := Hardware{"Dell Inc.", "Latitude 5440", "ABC123"}
	if got := parseSMBIOS(table); got != want {
		t.Errorf("SMBIOS = %+v", got)
	}
	for i := range table { // Kesik tablo panik üretmemeli.
		parseSMBIOS(table[:i])
	}
	io := "    \"manufacturer\" = <\"Apple Inc.\">\n    \"model\" = <\"Mac14,2\">\n    \"IOPlatformSerialNumber\" = \"C02XYZ\"\n"
	if got := parseIOReg(io); got != (Hardware{"Apple Inc.", "Mac14,2", "C02XYZ"}) {
		t.Errorf("ioreg = %+v", got)
	}
	if b := parseBootTime("{ sec = 1700000000, usec = 5 } Tue"); b == nil || b.Unix() != 1700000000 {
		t.Errorf("boottime = %v", b)
	}
	if u := consoleUser("root\n"); u == nil || *u != "" {
		t.Errorf("giriş penceresinde kullanıcı boş olmalı: %v", u)
	}
	if u := consoleUser("ayse\n"); u == nil || *u != "ayse" {
		t.Errorf("kullanıcı = %v", u)
	}
	if got := (Hardware{"To Be Filled By O.E.M.", " X ", "Default string"}).clean(); got != (Hardware{Model: "X"}) {
		t.Errorf("yer tutucular temizlenmeli: %+v", got)
	}
}

func TestCollectUserAndHardware(t *testing.T) {
	calls, user := 0, ""
	c := &Collector{platform: runtime.GOOS, readOS: func() OSInfo { return OSInfo{Name: "x"} },
		readUser: func() *string { return &user },
		readHW:   func() Hardware { calls++; return Hardware{Model: "M"} },
	}
	b, _ := json.Marshal(c.Collect())
	c.Collect()
	if calls != 1 || !strings.Contains(string(b), `"logged_in_user":""`) || !strings.Contains(string(b), `"model":"M"`) {
		t.Errorf("çağrı=%d json=%s", calls, b)
	}
	c.readUser = func() *string { panic("x") }
	b, _ = json.Marshal(c.Collect())
	if strings.Contains(string(b), "logged_in_user") {
		t.Errorf("okunamayan kullanıcı gönderilmemeli: %s", b)
	}
}

func TestReadSessionOnThisPlatform(t *testing.T) {
	// Değerler kişisel veri içerebildiği için yalnızca doluluk bilgisi yazılır.
	u, h, b := readLoggedInUser(), readHardware(), readBootTime()
	t.Logf("kullanıcı okundu=%v dolu=%v üretici=%v model=%v seri=%v açılış=%v",
		u != nil, u != nil && *u != "", h.Manufacturer != "", h.Model != "", h.SerialNumber != "", b != nil)
}
