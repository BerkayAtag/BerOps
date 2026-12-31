package assistant

import (
	"strings"
	"testing"
)

// Yorum satırı komut sayılmaz; yorum gibi başlayan satır da çalışan kodu gizleyemez.
func TestCommentLines(t *testing.T) {
	for code, want := range map[string]bool{
		"# Ayar: eşik (yüzde)\nGet-Service":          false,
		"  # (yüzde)\r\nGet-Service":                 false,
		"# eşik\nRemove-Item C:\\a":                  true,
		"# eşik\rRemove-Item C:\\a":                  true,
		"<#\n#> Remove-Item C:\\a":                   true,
		"<#\n# not #> Remove-Item C:\\a":             true,
		"\"\n# $(Remove-Item C:\\a)\"":               true,
		"$x = \"a\n# b\"; Remove-Item C:\\a":         true,
		"$x = \"a\n# b\u201d; Remove-Item C:\\a":     true,
		"Get-Service # not\nRestart-Service Spooler": true,
	} {
		if got := mutates("powershell", code); got != want {
			t.Errorf("%q: %v", code, got)
		}
	}
}

// Model değerlendirmesinde yanlış kalan sorular yerel kayıttan yanıtlanır.
func TestEvaluationMissesAreDeterministic(t *testing.T) {
	for message, want := range map[string]string{
		"Entra katılım durumu":            "dsregcmd",
		"son 24 saatte çöken hizmetler":   "AddHours(-24)",
		"disk %90 üstü uyarı betiği":      "$Esik = 90",
		"disk yüzde 90 üstü uyarı betiği": "$Esik = 90",
	} {
		reply, ok := localDraft(Request{Mode: "draft", Shell: "powershell", Message: message})
		if !ok || reply.Draft == nil || !strings.Contains(reply.Draft.Code, want) {
			t.Errorf("%q: %v %+v", message, ok, reply.Draft)
		}
	}
}
