//go:build windows

package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Dizindeki mevcut dosyaların açık izinleri silinmeli ve yalnızca dizinden miras alınmalıdır.
func TestSecureResetsChildren(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("yönetici yetkisi gerekir")
	}
	dir := filepath.Join(t.TempDir(), "veri")
	if err := os.MkdirAll(filepath.Join(dir, "alt"), 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "alt", "yerlestirilen.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	open, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := open.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(file, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	if err := Secure(dir); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(file, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	got := sd.String()
	if strings.Contains(got, ";;;WD)") || !strings.Contains(got, ";;;SY)") || !strings.Contains(got, ";;;BA)") {
		t.Errorf("izinler = %s", got)
	}
}
