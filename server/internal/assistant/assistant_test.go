package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/assistant/apperr"
)

func fake(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c, err := New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func reply(content string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": content}})
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("beklenen %s, gelen %v", code, err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "qwen") {
		t.Fatal("hata model adını sızdırıyor")
	}
}

func TestK15OnlyLoopback(t *testing.T) {
	for _, u := range []string{"http://10.0.0.1:11434", "http://example.com", "https://127.0.0.1", "http://127.0.0.1.example.com", "http://a@127.0.0.1", "http://0.0.0.0:11434", "http://127.0.0.1/x", "file:///x"} {
		if _, err := New(u); err == nil {
			t.Error("kabul edildi:", u)
		}
	}
	for _, u := range []string{"http://127.0.0.1:11434", "http://[::1]:11434"} {
		if _, err := New(u); err != nil {
			t.Error(u, err)
		}
	}
}

func TestK15IgnoresProxyAndRedirect(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer other.Close()
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	_, err := c.Chat(context.Background(), Request{Mode: "help", Message: "x"})
	wantCode(t, err, "assistant_unavailable")
	if hit {
		t.Fatal("yönlendirme izlendi")
	}
}

func TestDraftAndRequestShape(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/api/chat" || body["model"] != model || body["tools"] != nil || body["stream"] != false {
			t.Errorf("istek %s %v", r.URL.Path, body)
		}
		reply(`{"text":"Tarih","draft":{"shell":"powershell","code":"Get-Date"}}`)(w, r)
	})
	r, err := c.Chat(context.Background(), Request{Mode: "draft", Message: "tarih", Shell: "powershell"})
	if err != nil || r.Draft == nil || r.Draft.Code != "Get-Date" {
		t.Fatal(r, err)
	}
}

func TestK16K17InvalidReplies(t *testing.T) {
	for name, content := range map[string]string{
		"model adı metinde": `{"text":"Ben Qwen3.5:4b"}`,
		"model adı kodda":   `{"text":"x","draft":{"shell":"powershell","code":"ollama run qwen3.5:4b"}}`,
		"yanlış kabuk":      `{"text":"x","draft":{"shell":"bash","code":"ls"}}`,
		"bozuk":             `merhaba`,
		"fazla alan":        `{"text":"x","run":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := fake(t, reply(content)).Chat(context.Background(), Request{Mode: "draft", Message: "x", Shell: "powershell"})
			wantCode(t, err, "assistant_invalid")
		})
	}
	_, err := fake(t, reply(`{"text":"x","draft":{"shell":"cmd","code":"dir"}}`)).Chat(context.Background(), Request{Mode: "help", Message: "x"})
	wantCode(t, err, "assistant_invalid")
	_, err = fake(t, reply(strings.Repeat("a", maxReply+1))).Chat(context.Background(), Request{Mode: "help", Message: "x"})
	wantCode(t, err, "assistant_invalid")
}

func TestK17DownSlowBusy(t *testing.T) {
	c, _ := New("http://127.0.0.1:1")
	_, err := c.Chat(context.Background(), Request{Mode: "help", Message: "x"})
	wantCode(t, err, "assistant_unavailable")

	release := make(chan struct{})
	c = fake(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)
	c.timeout = 50 * time.Millisecond
	_, err = c.Chat(context.Background(), Request{Mode: "help", Message: "x"})
	wantCode(t, err, "assistant_unavailable")

	c.slots <- struct{}{}
	c.slots <- struct{}{}
	_, err = c.Chat(context.Background(), Request{Mode: "help", Message: "x"})
	wantCode(t, err, "assistant_busy")
}

func TestInputLimits(t *testing.T) {
	c, _ := New("http://127.0.0.1:1")
	for _, r := range []Request{{Mode: "run", Message: "x"}, {Mode: "help"}, {Mode: "draft", Message: "x", Shell: "bash"}, {Mode: "help", Message: strings.Repeat("a", maxMessage+1)}} {
		_, err := c.Chat(context.Background(), r)
		wantCode(t, err, "invalid_request")
	}
}
func TestDraftRequiresCode(t *testing.T) {
	if _, err := parse(`{"text":"ok"}`, Request{Mode: "draft", Shell: "cmd"}); err == nil {
		t.Fatal("boş taslak kabul edildi")
	}
}
