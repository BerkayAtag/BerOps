package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// termClient, sunucuyu taklit eder: istek kuyruğu ve terminal çıktısı.
type termClient struct {
	mu      sync.Mutex
	queue   []protocol.SignedJob
	results map[string]protocol.RemoteResult
	out     bytes.Buffer
	seq     int64
	closed  bool
	code    int
}

func (c *termClient) RemotePoll(context.Context) (*protocol.SignedJob, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.queue) == 0 {
		c.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
		c.mu.Lock()
		return nil, nil
	}
	j := c.queue[0]
	c.queue = c.queue[1:]
	return &j, nil
}

func (c *termClient) RemoteResult(_ context.Context, id string, r protocol.RemoteResult) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.results[id] = r
	return nil
}

func (c *termClient) TerminalOutput(_ context.Context, _ string, ch protocol.TerminalChunk) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch.Seq != c.seq+1 {
		panic("çıktı sırası bozuk")
	}
	c.seq = ch.Seq
	c.out.Write(ch.Data)
	if ch.Closed {
		c.closed, c.code = true, ch.ExitCode
	}
	return nil
}

func (c *termClient) text() string { c.mu.Lock(); defer c.mu.Unlock(); return c.out.String() }

func (c *termClient) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s beklenirken zaman aşımı; çıktı: %q", what, c.text())
}

type termEnv struct {
	*termClient
	t    *testing.T
	priv ed25519.PrivateKey
	sess *Session
	n    int
}

func newTermEnv(t *testing.T) *termEnv {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	c := &termClient{results: map[string]protocol.RemoteResult{}}
	s := New(c, slog.New(slog.NewTextHandler(io.Discard, nil)), "m1", func() ed25519.PublicKey { return pub })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	now := time.Now()
	until := now.Add(time.Minute)
	s.Apply(ctx, &protocol.HeartbeatResponse{ServerTime: now, RemoteUntil: &until, Remote: &protocol.RemoteFlags{Terminal: true}})
	return &termEnv{termClient: c, t: t, priv: priv, sess: s}
}

func (e *termEnv) send(op string, params any) protocol.SignedJob {
	e.t.Helper()
	b, _ := json.Marshal(params)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	sj, err := protocol.SignRemote(e.priv, protocol.RemoteRequest{ID: op + string(rune('a'+e.n)), MachineID: "m1", Op: op,
		Params: b, ExpiresAt: time.Now().Add(time.Minute)})
	if err != nil {
		e.t.Fatal(err)
	}
	e.queue = append(e.queue, sj)
	return sj
}

func (e *termEnv) typeKeys(s string) protocol.SignedJob {
	return e.send(protocol.RemoteTerminalInput, protocol.TerminalInputParams{Session: "s1", Data: []byte(s)})
}

func testShells() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{protocol.ShellCmd, protocol.ShellPowerShell}
	case "darwin":
		return []string{protocol.ShellZsh, protocol.ShellSh}
	}
	return []string{protocol.ShellSh}
}

// Kabuk açık kalır: değişken bir komuttan sonrakine taşınır, çıktı anında gelir, exit kodu
// bildirilir.
func TestTerminalInteractive(t *testing.T) {
	for _, shell := range testShells() {
		t.Run(shell, func(t *testing.T) {
			e := newTermEnv(t)
			e.send(protocol.RemoteTerminalOpen, protocol.TerminalOpenParams{Session: "s1", Shell: shell, Cols: 100, Rows: 30})
			e.waitFor(t, "istem", func() bool { return e.text() != "" })
			set, get := "X=berops\r", "echo \"sonuc-$X-tamam\"\r"
			switch shell {
			case protocol.ShellCmd:
				set, get = "set X=berops\r", "echo sonuc-%X%-tamam\r"
			case protocol.ShellPowerShell:
				set = "$X='berops'\r"
			}
			e.typeKeys(set)
			e.typeKeys(get)
			e.waitFor(t, "komut çıktısı", func() bool { return strings.Contains(e.text(), "sonuc-berops-tamam") })
			e.send(protocol.RemoteTerminalResize, protocol.TerminalResizeParams{Session: "s1", Cols: 80, Rows: 24})
			e.typeKeys("exit 7\r")
			e.waitFor(t, "kapanış", func() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.closed })
			if e.code != 7 {
				t.Errorf("çıkış kodu = %d; 7 beklenirdi", e.code)
			}
			if e.sess.terms.get("s1") != nil {
				time.Sleep(200 * time.Millisecond)
				if e.sess.terms.get("s1") != nil {
					t.Error("biten oturum listeden silinmeli")
				}
			}
		})
	}
}

// Ctrl+C çalışan komutu keser, kabuk açık kalır; kapatma isteği kabuğu bitirir.
func TestTerminalInterruptAndClose(t *testing.T) {
	shell := testShells()[0]
	e := newTermEnv(t)
	e.send(protocol.RemoteTerminalOpen, protocol.TerminalOpenParams{Session: "s1", Shell: shell})
	e.waitFor(t, "istem", func() bool { return e.text() != "" })
	long, after := "sleep 300\r", "echo kesil''di\r"
	if runtime.GOOS == "windows" {
		long, after = "ping -n 300 127.0.0.1\r", "echo kesil^di\r"
	}
	e.typeKeys(long)
	time.Sleep(1500 * time.Millisecond)
	e.typeKeys("\x03")
	time.Sleep(500 * time.Millisecond)
	e.typeKeys(after)
	e.waitFor(t, "kesme sonrası komut", func() bool { return strings.Contains(e.text(), "kesildi") })
	e.send(protocol.RemoteTerminalClose, protocol.TerminalCloseParams{Session: "s1"})
	e.waitFor(t, "kapanış", func() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.closed })
}

// Relay üzerinden yeniden gönderilen imzalı girdi ikinci kez uygulanmaz.
func TestTerminalReplayRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("yankı biçimi farklı; mantık platformdan bağımsız")
	}
	e := newTermEnv(t)
	e.send(protocol.RemoteTerminalOpen, protocol.TerminalOpenParams{Session: "s1", Shell: testShells()[0]})
	e.waitFor(t, "istem", func() bool { return e.text() != "" })
	sj := e.typeKeys("echo tek''rar\r")
	e.mu.Lock()
	e.queue = append(e.queue, sj, sj)
	e.mu.Unlock()
	e.typeKeys("echo so''n\r")
	e.waitFor(t, "son komut", func() bool { return strings.Contains(e.text(), "son") })
	if n := strings.Count(e.text(), "tekrar"); n != 1 {
		t.Errorf("komut %d kez çalıştı; 1 beklenirdi", n)
	}
}

// Özellik konsoldan kapatılınca açık kabuk hemen sonlanır.
func TestTerminalClosesWhenDisabled(t *testing.T) {
	e := newTermEnv(t)
	e.send(protocol.RemoteTerminalOpen, protocol.TerminalOpenParams{Session: "s1", Shell: testShells()[0]})
	e.waitFor(t, "istem", func() bool { return e.text() != "" })
	e.sess.Apply(context.Background(), &protocol.HeartbeatResponse{Remote: &protocol.RemoteFlags{}})
	e.waitFor(t, "kapanış", func() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.closed })
}

func TestLineEditor(t *testing.T) {
	var in, echo bytes.Buffer
	e := newLineEditor(&in, &echo)
	_, _ = e.Write([]byte("dğr\x7f\x7fir\x1b[A\r"))
	if in.String() != "dir\r\n" {
		t.Errorf("kabuğa giden satır = %q", in.String())
	}
}
