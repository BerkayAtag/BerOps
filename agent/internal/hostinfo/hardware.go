package hostinfo

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

// Hardware, makinenin üretici, model ve seri numarasıdır.
type Hardware struct {
	Manufacturer string
	Model        string
	SerialNumber string
}

// clean, anakart üreticilerinin doldurmadığı yer tutucu değerleri boşaltır.
func (h Hardware) clean() Hardware {
	f := func(v string) string {
		v = strings.TrimSpace(v)
		switch strings.ToLower(v) {
		case "to be filled by o.e.m.", "default string", "system manufacturer", "system product name",
			"system serial number", "not specified", "not applicable", "none", "o.e.m.", "0", "123456789":
			return ""
		}
		return v
	}
	return Hardware{f(h.Manufacturer), f(h.Model), f(h.SerialNumber)}
}

// parseSMBIOS, ham SMBIOS tablosundan sistem bilgisi (tür 1) yapısını okur.
func parseSMBIOS(t []byte) Hardware {
	for len(t) >= 4 {
		typ, n := t[0], int(t[1])
		if n < 4 || n > len(t) {
			break
		}
		// Biçimli alandan sonra NUL ile ayrılmış metinler gelir; bölüm çift NUL ile biter.
		end := bytes.Index(t[n:], []byte{0, 0})
		if end < 0 {
			break
		}
		if typ == 1 {
			strs := strings.Split(string(t[n:n+end]), "\x00")
			str := func(off int) string {
				if off >= n || t[off] == 0 || int(t[off]) > len(strs) {
					return ""
				}
				return strs[t[off]-1]
			}
			return Hardware{str(4), str(5), str(7)}
		}
		t = t[n+end+2:]
	}
	return Hardware{}
}

// parseIOReg, "ioreg -rd1 -c IOPlatformExpertDevice" çıktısını okur (macOS).
func parseIOReg(out string) Hardware {
	var h Hardware
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, " = ")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `<>"`)
		switch strings.Trim(strings.TrimSpace(k), `"`) {
		case "manufacturer":
			h.Manufacturer = v
		case "model":
			h.Model = v
		case "IOPlatformSerialNumber":
			h.SerialNumber = v
		}
	}
	return h
}

// parseBootTime, "sysctl -n kern.boottime" çıktısını okur: "{ sec = 1700000000, usec = 0 } ...".
func parseBootTime(out string) *time.Time {
	_, rest, ok := strings.Cut(out, "sec = ")
	if !ok {
		return nil
	}
	num, _, _ := strings.Cut(rest, ",")
	sec, err := strconv.ParseInt(strings.TrimSpace(num), 10, 64)
	if err != nil || sec <= 0 {
		return nil
	}
	t := time.Unix(sec, 0).UTC()
	return &t
}

// consoleUser, /dev/console sahibinden oturum açan kullanıcıyı çıkarır; giriş penceresinde boştur.
func consoleUser(owner string) *string {
	u := strings.TrimSpace(owner)
	switch u {
	case "":
		return nil
	case "root", "loginwindow", "_mbsetupuser":
		u = ""
	}
	return &u
}
