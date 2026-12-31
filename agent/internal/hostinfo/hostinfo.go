// Package hostinfo, heartbeat'te gönderilen hafif makine bilgisini toplar. İşletim sistemi
// bilgisi pahalı olabildiği için önbelleğe alınır; hostname ve IP'ler her seferinde okunur.
package hostinfo

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
	"github.com/BerkayAtag/BerOps/shared/version"
)

// OSInfo, işletim sistemi adı, sürümü ve yama seviyesidir.
type OSInfo struct {
	Name    string
	Version string
	// Build, yama seviyesidir: Windows'ta 10.0.22631.4460, macOS'ta 24B83 gibi.
	Build string
}

const osInfoTTL = time.Hour

// Collector, makine bilgisini toplar.
type Collector struct {
	mu       sync.Mutex
	os       OSInfo
	osAt     time.Time
	readOS   func() OSInfo
	platform string

	// Okuyucular nil olabilir (testler); ilgili alanlar o zaman gönderilmez.
	readUser func() *string
	readHW   func() Hardware
	readBoot func() *time.Time
	hw       Hardware
	hwAt     time.Time
}

// New, çalışılan platform için toplayıcı döner.
func New() *Collector {
	return &Collector{readOS: readOSInfo, platform: runtime.GOOS,
		readUser: readLoggedInUser, readHW: readHardware, readBoot: readBootTime}
}

// safely, isteğe bağlı bir okuyucuyu çalıştırır; panik heartbeat'i bozmaz, sıfır değer döner.
func safely[T any](read func() T) (v T) {
	defer func() { _ = recover() }()
	return read()
}

// Collect, güncel makine bilgisini döner.
func (c *Collector) Collect() protocol.HostInfo {
	c.mu.Lock()
	if c.osAt.IsZero() || time.Since(c.osAt) > osInfoTTL {
		c.os = c.readOS()
		c.osAt = time.Now()
	}
	osi := c.os
	// Donanım değişmez: bir kez okunur; okunamadıysa saatte bir yeniden denenir.
	if c.readHW != nil && c.hw == (Hardware{}) && (c.hwAt.IsZero() || time.Since(c.hwAt) > osInfoTTL) {
		c.hw = safely(c.readHW).clean()
		c.hwAt = time.Now()
	}
	hw := c.hw
	c.mu.Unlock()

	var user *string
	if c.readUser != nil {
		user = safely(c.readUser)
	}
	var boot *time.Time
	if c.readBoot != nil {
		boot = safely(c.readBoot)
	}

	hostname, _ := os.Hostname()
	caps := []string{protocol.CapabilityTerminal}
	if c.platform == "windows" {
		if exe, err := os.Executable(); err == nil {
			if f, err := os.Stat(filepath.Join(filepath.Dir(exe), "BerOps-Prompt.exe")); err == nil && f.Mode().IsRegular() {
				caps = append(caps, protocol.JobInteractive, protocol.CapabilityDeferInstall)
			}
		}
	}
	if protocol.AgentUpdateInstaller(c.platform) != "" {
		caps = append(caps, protocol.CapabilityUpdateAgent)
	}
	return protocol.HostInfo{
		Hostname:     hostname,
		OSPlatform:   c.platform,
		OSName:       osi.Name,
		OSVersion:    osi.Version,
		OSBuild:      osi.Build,
		Arch:         runtime.GOARCH,
		IPAddresses:  IPAddresses(),
		AgentVersion: version.Version,
		Capabilities: caps,
		LoggedInUser: user,
		Manufacturer: hw.Manufacturer,
		Model:        hw.Model,
		SerialNumber: hw.SerialNumber,
		LastBootAt:   boot,
	}
}

// IPAddresses, etkin arayüzlerdeki geri döngü ve bağlantı-yerel olmayan adreslerdir.
func IPAddresses() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.IsLoopback() || ipn.IP.IsLinkLocalUnicast() || ipn.IP.IsLinkLocalMulticast() {
				continue
			}
			out = append(out, ipn.IP.String())
		}
	}
	sort.Strings(out)
	if len(out) > 16 {
		out = out[:16]
	}
	return out
}

// ReadOSInfo, işletim sistemi bilgisini önbelleğe almadan okur (envanter taraması için).
func ReadOSInfo() OSInfo { return readOSInfo() }
