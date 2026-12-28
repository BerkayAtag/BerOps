//go:build windows

package catalog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Gerçek Microsoft Update Kataloğu'ndan bir güncelleme indirip üretilen komutla bu makinede
// çalıştırır. Yalnızca "Canlı katalog denemesi" iş akışında çalışır (BER_LIVE_TEST=1).
func TestLiveMSUpdate(t *testing.T) {
	if os.Getenv("BER_LIVE_TEST") != "1" {
		t.Skip("BER_LIVE_TEST=1 değil")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	f := NewFetcher(2<<30, false)
	q := "Cumulative Update .NET Framework Microsoft server operating system version 24H2 x64"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, MSUpdateBase+"/Search.aspx?q="+url.QueryEscape(q), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.Client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	ids := regexp.MustCompile(`id=['"]([0-9a-f-]{36})_link['"]`).FindAllStringSubmatch(string(page), 10)
	if len(ids) == 0 {
		t.Fatalf("arama sonucu yok (HTTP %d)", resp.StatusCode)
	}
	for _, m := range ids {
		urls, err := (&MSUpdate{Fetcher: f}).Files(ctx, m[1])
		if errors.Is(err, ErrNoUpdateFile) || err == nil && (len(urls) != 1 || !strings.HasSuffix(strings.ToLower(urls[0]), ".msu")) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		file, sha, size, err := f.Download(ctx, urls[0], "", t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckSHA1(urls[0], file); err != nil {
			t.Fatal(err)
		}
		t.Logf("indirildi: %s (%d bayt, sha256 %s)", urls[0], size, sha)
		msu := filepath.Join(t.TempDir(), "guncelleme.msu")
		if err := os.Rename(file, msu); err != nil {
			t.Fatal(err)
		}
		cmd, err := MSUpdateCommand(".msu", "")
		if err != nil {
			t.Fatal(err)
		}
		run := func(path string) (int, string) {
			script := filepath.Join(t.TempDir(), "kur.ps1")
			// PowerShell 5.1, BOM yoksa UTF-8 dosyayı yanlış okur.
			if err := os.WriteFile(script, []byte("\ufeff"+strings.ReplaceAll(cmd.Command, "{file}", path)), 0o600); err != nil {
				t.Fatal(err)
			}
			c := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script)
			// PowerShell 7'den devralınan modül yolu Windows PowerShell'i bozar; ajan servisinde yoktur.
			for _, kv := range os.Environ() {
				if !strings.HasPrefix(strings.ToLower(kv), "psmodulepath=") {
					c.Env = append(c.Env, kv)
				}
			}
			out, _ := c.CombinedOutput()
			return c.ProcessState.ExitCode(), string(out)
		}
		code, out := run(msu)
		t.Logf("kurulum çıkış kodu %d: %s", code, out)
		if code != 0 && code != 3010 && code != 1641 {
			t.Errorf("güncelleme kurulamadı: %d", code)
		}
		// İçeriği değiştirilmiş dosya, kurulmadan reddedilmelidir.
		b, err := os.ReadFile(msu)
		if err != nil {
			t.Fatal(err)
		}
		b[len(b)/2] ^= 0xff
		bad := filepath.Join(t.TempDir(), "bozuk.msu")
		if err := os.WriteFile(bad, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if code, out := run(bad); code != 90 {
			t.Errorf("bozuk dosya reddedilmeli: %d %s", code, out)
		}
		return
	}
	t.Fatal("tek dosyalı .msu güncellemesi bulunamadı")
}
