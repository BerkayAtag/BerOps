package jobs

import (
	"testing"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Pencereyi kapatmak zorunlu işlemi iptal edememeli.
func TestDismissCannotCancelMandatory(t *testing.T) {
	forced := protocol.Prompt{Operation: protocol.JobRestart, Force: true}
	install := protocol.Prompt{Operation: protocol.JobDeployPackage}
	optional := protocol.Prompt{Operation: protocol.JobRestart}
	notice := protocol.Prompt{Operation: protocol.JobNotice}
	for _, code := range []int{0, 1, -1, 12} {
		if !dismissedMandatory(forced, code) || !dismissedMandatory(install, code) {
			t.Fatalf("zorunlu işlem iptal edilebiliyor: %d", code)
		}
		if dismissedMandatory(optional, code) || dismissedMandatory(notice, code) {
			t.Fatalf("isteğe bağlı işlem zorlanıyor: %d", code)
		}
	}
	if !dismissedMandatory(forced, 11) || !dismissedMandatory(install, 11) {
		t.Fatal("hak yokken erteleme kodu zorunlu işlemi iptal etmemeli")
	}
	forced.Deferrals = 1
	if dismissedMandatory(forced, 11) {
		t.Fatal("hak varken erteleme kapatma sayılmamalı")
	}
}
