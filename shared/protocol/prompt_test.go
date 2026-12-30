package protocol

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"testing"
	"time"
)

func TestPromptContract(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	for _, tc := range []struct {
		kind, body string
		valid      bool
	}{
		{"interactive", `{"operation":"notice","message":"Bakım"}`, true},
		{"interactive", `{"operation":"notice","message":" "}`, false},
		{"interactive", `{"operation":"notice","message":"Bakım","force":true}`, false},
		{"interactive", `{"operation":"restart","message":"Kaydedin","seconds":60,"force":true,"deferrals":2,"defer_minutes":15}`, true},
		{"interactive", `{"operation":"restart","message":"Kaydedin","seconds":-1}`, false},
		{"interactive", `{"operation":"restart","message":"Kaydedin","seconds":60,"deferrals":1}`, false},
		{"interactive", `{"operation":"deploy_package","message":"Başla","seconds":60}`, false},
		{"interactive", `{"operation":"run_command","message":"Başla"}`, false},
		{"restart", `{"operation":"notice","message":"x"}`, false},
	} {
		var j Job
		if err := json.Unmarshal([]byte(`{"prompt":`+tc.body+`}`), &j); err != nil {
			t.Fatal(err)
		}
		j.ID = "a1"
		j.MachineID = "m"
		j.Kind = tc.kind
		j.IssuedAt = now
		j.ExpiresAt = now.Add(time.Hour)
		j.TimeoutSeconds = 3600
		if tc.kind == "restart" {
			j.Command = "invalid"
		}
		signed, err := SignJob(key, j)
		if err != nil {
			t.Fatal(err)
		}
		_, err = signed.Verify(pub, "m", now)
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.body, err)
		}
	}
}
