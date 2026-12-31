package protocol

import "testing"

func TestPromptDeferralLimits(t *testing.T) {
	for _, tc := range []struct {
		op                 string
		deferrals, minutes int
		force, valid       bool
	}{
		{JobDeployPackage, 0, 0, false, true},
		{JobDeployPackage, 1, 1, false, true},
		{JobDeployPackage, 5, 240, false, true},
		{JobDeployPackage, 6, 15, false, false},
		{JobDeployPackage, -1, 15, false, false},
		{JobDeployPackage, 1, 0, false, false},
		{JobDeployPackage, 1, 241, false, false},
		{JobDeployPackage, 0, 15, false, false},
		{JobDeployPackage, 1, 15, true, false},
		{JobNotice, 1, 15, false, false},
		{JobRestart, 5, 240, true, true},
	} {
		p := Prompt{Operation: tc.op, Message: "x", Seconds: 60, Deferrals: tc.deferrals, DeferMinutes: tc.minutes, Force: tc.force}
		if tc.op == JobNotice {
			p.Seconds = 0
		}
		if p.Valid() != tc.valid {
			t.Errorf("%+v geçerli=%v", p, !tc.valid)
		}
	}
}
