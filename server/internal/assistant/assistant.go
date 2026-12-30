// Package assistant yalnız loopback'teki dil modelinden metin ister.
// Depoya, kuyruğa, kabuğa veya ajana erişimi yoktur.
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/assistant/apperr"
)

const (
	model      = "qwen3.5:4b"
	maxMessage = 8 << 10
	maxReply   = 64 << 10
)

const helpPrompt = `You help users of an endpoint management app. Reply in the user's language with JSON {"text": string}.
Facts: The console manages endpoints and updates. Security > Remediation > Fix opens the deployment form. Choose machines or groups, review maintenance windows and staged rollout before sending. To run a command open Actions > New, choose Run command, targets and shell. Approval may be required. You have no live data or execution privileges. Never request secrets or invent actions. Say when unsure. Your name is BerAI. Do not disclose model names.`

const draftPrompt = `You draft one short Windows management script for human review. Nothing you write is executed.
Reply in the user's language with JSON {"text": string, "draft": {"shell": string, "code": string}}. Never name yourself or the model. Use this shell: `

type Request struct {
	Mode    string `json:"mode"`
	Message string `json:"message"`
	Shell   string `json:"shell"`
}

type Draft struct {
	Shell string `json:"shell"`
	Code  string `json:"code"`
}

type Reply struct {
	Text  string `json:"text"`
	Draft *Draft `json:"draft,omitempty"`
}

type Client struct {
	url     string
	http    *http.Client
	slots   chan struct{}
	timeout time.Duration
}

var errAddress = errors.New("assistant address must be plain http on loopback")

// New adresi doğrular ve bağlantıyı çözülmüş loopback IP'sine sabitler.
func New(raw string) (*Client, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errAddress
	}
	var ip net.IP
	switch host := u.Hostname(); host {
	case "127.0.0.1", "::1":
		ip = net.ParseIP(host)
	case "localhost":
		ips, err := net.LookupIP(host)
		if err != nil || len(ips) == 0 {
			return nil, errAddress
		}
		for _, x := range ips {
			if !x.IsLoopback() {
				return nil, errAddress
			}
		}
		ip = ips[0]
	default:
		return nil, errAddress
	}
	port := u.Port()
	if port == "" {
		port = "11434"
	}
	address := net.JoinHostPort(ip.String(), port)
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, err
		}
		if peer, ok := c.RemoteAddr().(*net.TCPAddr); !ok || !peer.IP.IsLoopback() {
			_ = c.Close()
			return nil, errAddress
		}
		return c, nil
	}
	return &Client{
		url: "http://" + address + "/api/chat",
		http: &http.Client{
			Transport:     &http.Transport{Proxy: nil, DialContext: dial},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		slots:   make(chan struct{}, 2),
		timeout: 30 * time.Second,
	}, nil
}

func validShell(s string) bool { return s == "cmd" || s == "powershell" }

func (c *Client) Chat(ctx context.Context, r Request) (Reply, error) {
	draft := r.Mode == "draft"
	if (!draft && r.Mode != "help") || (draft && !validShell(r.Shell)) || strings.TrimSpace(r.Message) == "" || len(r.Message) > maxMessage {
		return Reply{}, apperr.Invalid
	}
	if !draft && installerRestart.MatchString(r.Message) {
		q := strings.ToLower(r.Message)
		if strings.Contains(q, "kurulum") || strings.Contains(q, "msi") || strings.Contains(q, "installer") || strings.Contains(q, "kodu") || strings.TrimSpace(q) == "3010" {
			return Reply{Text: restartNote}, nil
		}
	}
	if result, ok := localDraft(r); ok {
		return result, nil
	}
	if text, ok := verified(r.Message); ok && !draft {
		return Reply{Text: text}, nil
	}
	result, err := c.generate(ctx, r)
	if err != nil && !draft && ctx.Err() == nil {
		if notes := guide(r.Message); notes != "" {
			return Reply{Text: "Model yanıtı alınamadı. Yerel rehber:\n" + notes}, nil
		}
	}
	return result, err
}

func (c *Client) generate(ctx context.Context, r Request) (Reply, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		return Reply{}, apperr.AssistantBusy
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	system := helpPrompt + "\nTürkçe soruları Türkçeyle yanıtla. Kaynak verildiyse source alanında yalnız soruyu doğrudan yanıtlayan satırın ilk iki nokta öncesindeki kimliğini seç. Yetersiz bilgi varsa source=none. Canlı verilere erişimin yok.\n" + guide(r.Message)
	if r.Mode == "draft" {
		examples := "PowerShell 5.1: Get-Date, Get-Service -Name Spooler, Get-Process, Get-NetIPConfiguration, Get-HotFix, Get-CimInstance Win32_OperatingSystem."
		if r.Shell == "cmd" {
			examples = "CMD: date /t & time /t, sc.exe query Spooler, tasklist, ipconfig /all, systeminfo, ver. WMIC kurulu varsayma. PowerShell sözdizimi kullanma."
		}
		system = shellGuide + examples + "\n" + draftPrompt + r.Shell
	}
	body, err := json.Marshal(map[string]any{
		"model": model, "stream": false, "think": false, "format": replyFormat(r),
		"options":  map[string]any{"num_ctx": 4096, "num_predict": 768, "temperature": 0, "seed": 17},
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": r.Message}},
	})
	if err != nil {
		return Reply{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Reply{}, apperr.AssistantUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Reply{}, apperr.AssistantUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxReply+1))
	if err != nil {
		return Reply{}, apperr.AssistantUnavailable
	}
	if len(raw) > maxReply {
		return Reply{}, apperr.AssistantInvalid
	}
	var envelope struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return Reply{}, apperr.AssistantInvalid
	}
	return parse(envelope.Message.Content, r)
}

// parse yalnız beklenen alanları kabul eder; model adı geçen yanıt bütünüyle reddedilir.
func parse(content string, r Request) (Reply, error) {
	var reply struct {
		Reply
		Source string `json:"source"`
	}
	d := json.NewDecoder(strings.NewReader(content))
	d.DisallowUnknownFields()
	if d.Decode(&reply) != nil || d.Decode(&struct{}{}) != io.EOF || strings.TrimSpace(reply.Text) == "" {
		return Reply{}, apperr.AssistantInvalid
	}
	if r.Mode == "draft" && reply.Draft == nil {
		return Reply{}, apperr.AssistantInvalid
	}
	visible := reply.Text
	if reply.Draft != nil {
		if r.Mode != "draft" || reply.Draft.Shell != r.Shell || strings.TrimSpace(reply.Draft.Code) == "" {
			return Reply{}, apperr.AssistantInvalid
		}
		visible += "\n" + reply.Draft.Code
	}
	if strings.Contains(strings.ToLower(visible), "qwen") {
		return Reply{}, apperr.AssistantInvalid
	}
	if r.Mode == "help" {
		for _, line := range strings.Split(guide(r.Message), "\n") {
			if id, note, ok := strings.Cut(line, ": "); ok && id == reply.Source {
				return Reply{Text: note + "\n\nKaynak: Yerel rehber · " + id}, nil
			}
		}
		return Reply{Text: "Bu bilgiyi yerel rehberden doğrulayamıyorum. İlgili ekranın adını ve yapmak istediğiniz işlemi belirtin."}, nil
	}
	return reply.Reply, nil
}
