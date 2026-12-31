package protocol

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Eski ajanlar bu zarfı tanımaz; kullanıcıya sormadan içteki işi çalıştıramazlar.
const JobInteractive = "interactive"
const JobNotice = "notice"

// CapabilityDeferInstall, ajanın ertelemeli kurulum bildirimini desteklediğini bildirir. 1.8.0 ve
// öncesi böyle bir işi geçersiz sayıp çalıştırmaz; sunucu yalnızca bunu bildiren ajana gönderir.
const CapabilityDeferInstall = "defer_install"

// NoticeLimit, bilgilendirme penceresinin açık kalabileceği en uzun süredir.
const NoticeLimit = 15 * time.Minute

type Prompt struct {
	Operation    string `json:"operation"`
	Message      string `json:"message"`
	Seconds      int    `json:"seconds,omitempty"`
	Deferrals    int    `json:"deferrals,omitempty"`
	DeferMinutes int    `json:"defer_minutes,omitempty"`
	Force        bool   `json:"force,omitempty"`
}

// Window her ertelemeden sonra yeni geri sayımı ve pencere açılış payını kapsar.
func (p Prompt) Window() time.Duration {
	if p.Operation == JobNotice {
		return NoticeLimit + 30*time.Second
	}
	return time.Duration((p.Seconds+30)*(1+p.Deferrals)+60*p.Deferrals*p.DeferMinutes) * time.Second
}

func (p *Prompt) Valid() bool {
	if p == nil || strings.TrimSpace(p.Message) == "" || !utf8.ValidString(p.Message) || utf8.RuneCountInString(p.Message) > 500 {
		return false
	}
	for _, r := range p.Message {
		if (unicode.IsControl(r) && r != '\n' && r != '\r') || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	if p.Force && p.Operation != JobRestart {
		return false
	}
	deferOK := (p.Deferrals == 0 && p.DeferMinutes == 0) ||
		(p.Deferrals >= 1 && p.Deferrals <= 5 && p.DeferMinutes >= 1 && p.DeferMinutes <= 240)
	switch p.Operation {
	case JobNotice:
		return p.Seconds == 0 && p.Deferrals == 0 && p.DeferMinutes == 0
	case JobDeployPackage:
		return p.Seconds >= 10 && p.Seconds <= 3600 && deferOK
	case JobRestart:
		return p.Seconds >= 60 && p.Seconds <= 3600 && deferOK
	}
	return false
}
