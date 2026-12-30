package jobs

import (
	"github.com/BerkayAtag/BerOps/shared/protocol"
	"testing"
	"time"
)

func TestPromptChoice(t *testing.T) {
	p := protocol.Prompt{Operation: protocol.JobRestart, Message: "test", Seconds: 60}
	if acceptChoice(p, 12, time.Minute) || acceptChoice(p, 0, time.Minute) || !acceptChoice(p, 10, 0) {
		t.Fatal("isteğe bağlı")
	}
	p.Force = true
	if !acceptChoice(p, 12, time.Minute) || acceptChoice(p, 12, time.Second) || acceptChoice(p, 11, time.Minute) {
		t.Fatal("zorunlu")
	}
	p = protocol.Prompt{Operation: protocol.JobNotice, Message: "not"}
	if acceptChoice(p, 12, time.Minute) || !acceptChoice(p, 10, 0) {
		t.Fatal("not")
	}
	p = protocol.Prompt{Operation: protocol.JobDeployPackage, Seconds: 10, Message: "kur"}
	if !acceptChoice(p, 12, 10*time.Second) || !acceptChoice(p, 10, 0) {
		t.Fatal("paket")
	}
}
