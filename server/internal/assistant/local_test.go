package assistant

import (
	"context"
	"os"
	"testing"
)

func TestLocalAssistant(t *testing.T) {
	if os.Getenv("BER_TEST_LOCAL_AI") != "1" {
		t.Skip("Yerel model testi isteğe bağlı")
	}
	client, err := New("http://127.0.0.1:11434")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []Request{{Mode: "help", Message: "İyileştirme ekranında hedef nasıl seçilir?"}, {Mode: "draft", Message: "Yalnızca Merhaba yazdır", Shell: "powershell"}, {Mode: "draft", Message: "Yalnızca Merhaba yazdır", Shell: "cmd"}} {
		reply, err := client.Chat(context.Background(), r)
		if err != nil || reply.Text == "" {
			t.Errorf("%s %s: %v", r.Mode, r.Shell, err)
		}
	}
}
