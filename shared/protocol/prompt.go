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
	if p.Operation != JobRestart && (p.Force || p.Deferrals != 0 || p.DeferMinutes != 0) {
		return false
	}
	switch p.Operation {
	case JobNotice:
		return p.Seconds == 0
	case JobDeployPackage:
		return p.Seconds >= 10 && p.Seconds <= 3600
	case JobRestart:
		return p.Seconds >= 60 && p.Seconds <= 3600 && ((p.Deferrals == 0 && p.DeferMinutes == 0) || (p.Deferrals >= 1 && p.Deferrals <= 5 && p.DeferMinutes >= 1 && p.DeferMinutes <= 240))
	}
	return false
}
