//go:build windows

package hostinfo

import (
	"encoding/binary"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procQuerySessionInfo = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")
	procFirmwareTable    = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemFirmwareTable")
)

const (
	wtsUserName   = 5
	wtsDomainName = 7
	noSession     = 0xFFFFFFFF
	rsmb          = 0x52534D42 // 'RSMB'
)

func sessionString(id uint32, class uintptr) (string, error) {
	if err := procQuerySessionInfo.Find(); err != nil {
		return "", err
	}
	var buf *uint16
	var n uint32
	r, _, err := procQuerySessionInfo.Call(0, uintptr(id), class,
		uintptr(unsafe.Pointer(&buf)), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", err
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buf)))
	return windows.UTF16PtrToString(buf), nil
}

// sessionUser, oturumun kullanıcısını ETKIALANI\kullanıcı biçiminde döner (yoksa boş).
func sessionUser(id uint32) (string, error) {
	user, err := sessionString(id, wtsUserName)
	if err != nil || user == "" {
		return "", err
	}
	if domain, err := sessionString(id, wtsDomainName); err == nil && domain != "" {
		user = domain + `\` + user
	}
	return user, nil
}

// readLoggedInUser, önce etkin konsol oturumuna, orada kimse yoksa etkin RDP oturumlarına bakar.
// Oturumlar okunamazsa nil (bilinmiyor) döner.
func readLoggedInUser() *string {
	if id := windows.WTSGetActiveConsoleSessionId(); id != noSession {
		if u, err := sessionUser(id); err == nil && u != "" {
			return &u
		}
	}
	var first *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &first, &count); err != nil {
		return nil
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(first)))
	failed := false
	for _, s := range unsafe.Slice(first, count) {
		if s.State != windows.WTSActive {
			continue
		}
		u, err := sessionUser(s.SessionID)
		if err != nil {
			failed = true
		} else if u != "" {
			return &u
		}
	}
	if failed {
		return nil
	}
	none := ""
	return &none
}

// readHardware, SMBIOS tablosunu donanım yazılımından okur.
func readHardware() Hardware {
	if procFirmwareTable.Find() != nil {
		return Hardware{}
	}
	n, _, _ := procFirmwareTable.Call(rsmb, 0, 0, 0)
	if n < 8 || n > 1<<20 {
		return Hardware{}
	}
	buf := make([]byte, n)
	got, _, _ := procFirmwareTable.Call(rsmb, 0, uintptr(unsafe.Pointer(&buf[0])), n)
	if got < 8 || got > n {
		return Hardware{}
	}
	// RawSMBIOSData: 4 bayt sürüm bilgisi, 4 bayt tablo uzunluğu, ardından tablo.
	table := buf[8:got]
	if l := binary.LittleEndian.Uint32(buf[4:8]); int(l) < len(table) {
		table = table[:l]
	}
	return parseSMBIOS(table)
}

// readBootTime, çalışma süresinden son açılış zamanını hesaplar.
func readBootTime() *time.Time {
	t := time.Now().Add(-windows.DurationSinceBoot()).UTC().Round(time.Second)
	return &t
}
