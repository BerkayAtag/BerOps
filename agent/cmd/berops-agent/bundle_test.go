package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/BerkayAtag/BerOps/agent/internal/config"
	"github.com/BerkayAtag/BerOps/shared/bundle"
)

func TestConfigureFromBundle(t *testing.T) {
	dir := t.TempDir()
	enc := func(server, key, ca string) string {
		s, err := bundle.Encode(bundle.Config{Server: server, Key: key, CAHash: ca})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// Genel sürüm dosyası yapılandırma yazmaz ve kurulumu düşürmez.
	if err := configureFromBundle(dir, bundle.Placeholder()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, config.FileName)); err == nil {
		t.Fatal("yer tutucu yapılandırma yazmamalı")
	}
	if err := configureFromBundle(dir, enc("https://a:52311", "berreg_1", "sha256:aa")); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(dir); c.ServerURL != "https://a:52311" || c.RegistrationKey != "berreg_1" {
		t.Fatalf("yapılandırma = %+v", c)
	}
	if err := configureFromBundle(dir, "BEROPS1:bozuk"); err == nil {
		t.Error("bozuk bilgi hata vermeli")
	}
	if err := configureFromBundle(dir, enc("http://a", "k", "sha256:aa")); err == nil {
		t.Error("https olmayan sunucu reddedilmeli")
	}
}
