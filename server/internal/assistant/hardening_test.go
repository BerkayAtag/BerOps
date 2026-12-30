package assistant

import (
	"strings"
	"testing"
)

func TestUnsafePathsDoNotMatch(t *testing.T) {
	for _, p := range []string{
		"\"C:\\a\u2019; calc; \u2019\"", "\"C:\\a\u2018b\"", "\"C:\\a\u201ab\"", "\"C:\\a\u201eb\"",
		"\"C:\\a\uff02b\"", "\"C:\\a\rcalc\"", `"C:\Temp\..\Windows"`,
	} {
		q := p + " klasörünü sil"
		if r, ok := localDraft(Request{Mode: "draft", Shell: "powershell", Message: q}); ok {
			t.Errorf("%q: kesin eşleşti: %+v", q, r.Draft)
		}
	}
}

func TestInvertedQuestionsGetNoMutatingCommand(t *testing.T) {
	for _, q := range []string{
		"servisi durdurma nasıl engellenir", "hizmeti durdurmayı engelle", "dosya silinmesin", "port açma", "how to prevent stop service",
	} {
		a := analyze(q)
		if h, ok := catalog.exact(q, a); ok && !h.topic.command.ReadOnly {
			t.Errorf("%s: kesin eşleşme %s", q, h.topic.id)
		}
		if q == "port açma" {
			continue // ad olarak da okunur; yalnız kesin eşleşme reddedilir
		}
		for _, h := range candidates(a) {
			if h.topic.command != nil && !h.topic.command.ReadOnly {
				t.Errorf("%s: değiştirici aday %s", q, h.topic.id)
			}
		}
	}
}

func TestHiddenMutationsAreDetected(t *testing.T) {
	for _, code := range []string{
		`& 'C:\x.exe'`, `.\fix.ps1`, `. .\fix.ps1`, `Write-Output "$(Remove-Item C:\x)"`,
		`sp HKLM:\SOFTWARE\X -Name a -Value 0`, `[IO.Directory]::CreateDirectory('C:\x')`,
	} {
		if !mutates("powershell", code) {
			t.Errorf("salt okunur sayıldı: %s", code)
		}
	}
	if !denied("powershell.exe -en " + strings.Repeat("A", 24)) {
		t.Error("kodlanmış komut geçti")
	}
}

func TestParameterReplacementIsSinglePass(t *testing.T) {
	c := command{PS: "x 'SUNUCU01' 443", Params: map[string]string{"host": "SUNUCU01", "port": "443"}}
	for range 20 {
		if got := c.code("powershell", map[string]string{"host": "web443", "port": "8080"}); got != "x 'web443' 8080" {
			t.Fatal(got)
		}
	}
}
