package catalog

import (
	"context"
	"crypto/sha1" //nolint:gosec // Microsoft dosya adlarında SHA-1 kullanır; asıl doğrulama Authenticode imzasıdır.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// MSUpdate, Microsoft Update Kataloğu istemcisidir: Windows Update kimliğinden (UpdateID)
// kurulabilir dosyaların indirme adreslerini bulur.
type MSUpdate struct {
	Fetcher *Fetcher
	BaseURL string // testlerde değiştirilir
}

// MSUpdateBase, Microsoft Update Kataloğu'nun adresidir.
const MSUpdateBase = "https://www.catalog.update.microsoft.com"

var (
	msFileURL = regexp.MustCompile(`downloadInformation\[\d+\]\.files\[\d+\]\.url\s*=\s*'([^']+)'`)
	msSHA1    = regexp.MustCompile(`_([0-9a-f]{40})\.[a-z]+$`)
	guidRe    = regexp.MustCompile(`^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`)
)

// ErrNoUpdateFile, güncellemenin katalogda tek başına kurulabilir dosyası olmadığını belirtir
// (sürücü, özellik güncellemesi, yalnızca Windows Update'te yayımlananlar).
var ErrNoUpdateFile = errors.New("Microsoft Update Kataloğu'nda kurulabilir dosya yok")

// Files, güncellemenin dosya adreslerini döner.
func (m *MSUpdate) Files(ctx context.Context, updateID string) ([]string, error) {
	if !guidRe.MatchString(updateID) {
		return nil, errors.New("güncelleme kimliği geçersiz")
	}
	body, _ := json.Marshal([]map[string]any{{"size": 0, "languages": "", "uidInfo": updateID, "updateID": updateID}})
	base := m.BaseURL
	if base == "" {
		base = MSUpdateBase
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/DownloadDialog.aspx",
		strings.NewReader(url.Values{"updateIDs": {string(body)}}.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgent)
	resp, err := m.Fetcher.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Microsoft Update Kataloğu'na ulaşılamadı: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Microsoft Update Kataloğu %d döndü", resp.StatusCode)
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range msFileURL.FindAllStringSubmatch(string(page), -1) {
		u, err := url.Parse(f[1])
		if err != nil || (m.BaseURL == "" && !microsoftHost(u.Hostname())) {
			continue
		}
		if m.BaseURL == "" {
			u.Scheme = "https"
		}
		if s := u.String(); installableUpdate(u.Path) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, ErrNoUpdateFile
	}
	return out, nil
}

// installableUpdate, dosyanın sunucudan dağıtılabilen bir Windows bileşeni paketi olduğunu döner.
// Defender ve Office gibi ürünlerin .exe/.cab dosyaları ürüne özgü kurulum ister; onları doğru
// kuran Windows Update'tir.
func installableUpdate(file string) bool {
	name := strings.ToLower(path.Base(file))
	if strings.Contains(name, "express") {
		return false
	}
	return strings.HasSuffix(name, ".msu") || strings.HasPrefix(name, "windows") && strings.HasSuffix(name, ".cab")
}

func microsoftHost(h string) bool {
	h = strings.ToLower(h)
	return strings.HasSuffix(h, ".windowsupdate.com") || strings.HasSuffix(h, ".microsoft.com")
}

// CheckSHA1, dosya adında SHA-1 özeti varsa dosyayı onunla karşılaştırır (bozuk indirmeyi
// yakalar; güven için hedefte Authenticode imzası doğrulanır).
func CheckSHA1(fileURL, file string) error {
	m := msSHA1.FindStringSubmatch(strings.ToLower(fileURL))
	if m == nil {
		return nil
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha1.New() //nolint:gosec // yukarıya bakın
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != m[1] {
		return errors.New("güncelleme dosyası bozuk indi (özet uyuşmuyor)")
	}
	return nil
}
