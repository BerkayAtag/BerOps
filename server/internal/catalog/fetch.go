package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Fetcher, satıcı dosyalarını indirir. Adresler herkese açık bir katalogdan geldiği için
// sunucunun iç ağına bağlanılmaz (SSRF); yönlendirmeler de aynı denetimden geçer.
type Fetcher struct {
	Client   *http.Client
	MaxBytes int64
}

// userAgent, bazı satıcı dağıtım ağlarının boş veya "Go-http-client" istemcileri reddetmesi
// nedeniyle açıkça belirtilir.
const userAgent = "Mozilla/5.0 (compatible; BerOps/1.0; +https://github.com/BerkayAtag/BerOps)"

var errPrivateAddress = errors.New("iç ağ adresine bağlanılmaz")

// NewFetcher, genel internete çıkan indiriciyi oluşturur. allowPrivate yalnızca testlerde ve
// iç ayna adresi yapılandırıldığında kullanılır.
func NewFetcher(maxBytes int64, allowPrivate bool) *Fetcher {
	var proxies sync.Map // yapılandırılmış vekillerin adresleri (iç ağda olabilir)
	d := &net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}
	guarded := *d
	guarded.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || cgnat.Contains(ip) {
			return errPrivateAddress
		}
		return nil
	}
	tr := &http.Transport{
		Proxy: func(r *http.Request) (*url.URL, error) {
			p, err := http.ProxyFromEnvironment(r)
			if p != nil {
				host := p.Host
				if p.Port() == "" {
					host = net.JoinHostPort(p.Hostname(), map[string]string{"https": "443"}[p.Scheme])
					if p.Scheme != "https" {
						host = net.JoinHostPort(p.Hostname(), "80")
					}
				}
				proxies.Store(host, true)
			}
			return p, err
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if _, ok := proxies.Load(addr); ok || allowPrivate {
				return d.DialContext(ctx, network, addr)
			}
			return guarded.DialContext(ctx, network, addr)
		},
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &Fetcher{MaxBytes: maxBytes, Client: &http.Client{Transport: tr, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("çok fazla yönlendirme")
		}
		if r.URL.Scheme != "https" && via[0].URL.Scheme == "https" {
			return errors.New("https'ten http'ye yönlendirme reddedildi")
		}
		return nil
	}}}
}

var _, cgnat, _ = net.ParseCIDR("100.64.0.0/10")

// Download, dosyayı dir içinde geçici bir dosyaya indirir ve SHA-256 özetini döner. want
// doluysa özet eşleşmezse dosya silinir. progress, indirilen ve (biliniyorsa) toplam bayttır.
func (f *Fetcher) Download(ctx context.Context, rawURL, want, dir string, progress func(done, total int64)) (path, sha string, size int64, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.Client.Do(req)
	if err != nil {
		return "", "", 0, fmt.Errorf("indirilemedi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", 0, fmt.Errorf("satıcı sunucusu %d döndü", resp.StatusCode)
	}
	if resp.ContentLength > f.MaxBytes {
		return "", "", 0, fmt.Errorf("dosya izin verilen boyuttan büyük (%d MB)", f.MaxBytes>>20)
	}
	tmp, err := os.CreateTemp(dir, "katalog-*")
	if err != nil {
		return "", "", 0, err
	}
	keep := false
	defer func() {
		tmp.Close()
		if !keep {
			os.Remove(tmp.Name())
		}
	}()
	// Veri akışı uzun süre durursa indirme kesilir; toplam süre sınırlanmaz.
	stall := time.AfterFunc(2*time.Minute, cancel)
	defer stall.Stop()
	h := sha256.New()
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(2 * time.Minute)
			size += int64(n)
			if size > f.MaxBytes {
				return "", "", 0, fmt.Errorf("dosya izin verilen boyuttan büyük (%d MB)", f.MaxBytes>>20)
			}
			h.Write(buf[:n])
			if _, err := tmp.Write(buf[:n]); err != nil {
				return "", "", 0, err
			}
			if progress != nil {
				progress(size, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", "", 0, fmt.Errorf("indirme yarıda kaldı: %w", rerr)
		}
	}
	if size == 0 {
		return "", "", 0, errors.New("satıcı boş dosya döndürdü")
	}
	sha = hex.EncodeToString(h.Sum(nil))
	if want != "" && !strings.EqualFold(sha, want) {
		return "", "", 0, ErrHashMismatch
	}
	if err := tmp.Close(); err != nil {
		return "", "", 0, err
	}
	keep = true
	return tmp.Name(), sha, size, nil
}

// ErrHashMismatch, indirilen dosyanın katalogdaki özetle uyuşmadığını belirtir. Çoğunlukla
// satıcı aynı adreste yeni sürüm yayımlamıştır; bir sonraki katalog eşitlemesi düzeltir.
var ErrHashMismatch = errors.New("dosya özeti katalogla uyuşmuyor (satıcı yeni sürüm yayımlamış olabilir; katalog yenilenince tekrar denenir)")
