package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Canlı terminal: kabuk bir sözde uçbirimde (Windows ConPTY, macOS/Linux pty) çalışır ve
// çıktısı oluştukça sunucuya gönderilir. Böylece ilerleme çubukları, renkler, Ctrl+C ve soru
// soran komutlar yerel uçbirimdeki gibi çalışır.

const (
	maxTerminals = 4
	// terminalFlush, art arda gelen küçük çıktıların tek parçada birleştirilme süresidir.
	terminalFlush = 15 * time.Millisecond
	// terminalBuffer dolduğunda okuma durur; komut, ağ yetişene kadar bekletilir.
	terminalBuffer = 1 << 20
	// terminalSendRetry, çıktı gönderilemezse oturumun kapatılmasına kadar geçen süredir.
	terminalSendRetry = 45 * time.Second
	terminalInputCap  = 256
)

// ptyProcess, sözde uçbirimde çalışan kabuktur.
type ptyProcess interface {
	io.ReadWriter
	Resize(cols, rows int) error
	// Wait, kabuk bitene kadar bekler ve çıkış kodunu döner.
	Wait() int
	// Close, kabuğu ve alt süreçlerini sonlandırır; tekrar çağrılabilir.
	Close() error
}

type terminal struct {
	id     string
	pty    ptyProcess
	input  chan []byte
	cancel context.CancelFunc
}

type terminals struct {
	mu sync.Mutex
	m  map[string]*terminal
}

func (t *terminals) add(x *terminal) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]*terminal{}
	}
	if t.m[x.id] != nil {
		return errors.New("bu terminal oturumu zaten açık")
	}
	if len(t.m) >= maxTerminals {
		return fmt.Errorf("bir makinede en fazla %d terminal açılabilir", maxTerminals)
	}
	t.m[x.id] = x
	return nil
}

func (t *terminals) get(id string) *terminal {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[id]
}

func (t *terminals) remove(id string) {
	t.mu.Lock()
	delete(t.m, id)
	t.mu.Unlock()
}

func (t *terminals) closeAll() {
	t.mu.Lock()
	list := make([]*terminal, 0, len(t.m))
	for _, x := range t.m {
		list = append(list, x)
	}
	t.mu.Unlock()
	for _, x := range list {
		_ = x.pty.Close()
	}
}

var errNoTerminal = errors.New("terminal oturumu bulunamadı veya kapandı")

func clampSize(cols, rows int) (int, int) {
	if cols < 1 {
		cols = 120
	}
	if rows < 1 {
		rows = 30
	}
	return min(cols, protocol.MaxTerminalCols), min(rows, protocol.MaxTerminalRows)
}

// validTerminalShell, kabuğun bu platformda açılabilir olup olmadığını döner. Linux yalnızca
// geliştirme ve testler içindir.
func validTerminalShell(shell string) bool {
	if runtime.GOOS == "linux" {
		return shell == protocol.ShellSh
	}
	return protocol.ValidShell(runtime.GOOS, shell)
}

func (s *Session) terminalOp(ctx context.Context, op string, params json.RawMessage) (any, error) {
	switch op {
	case protocol.RemoteTerminalOpen:
		var p protocol.TerminalOpenParams
		if err := json.Unmarshal(params, &p); err != nil || p.Session == "" {
			return nil, errors.New("terminal isteği geçersiz")
		}
		return nil, s.openTerminal(ctx, p)
	case protocol.RemoteTerminalInput:
		var p protocol.TerminalInputParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		t := s.terms.get(p.Session)
		if t == nil {
			return nil, errNoTerminal
		}
		select {
		case t.input <- p.Data:
			return nil, nil
		default:
			return nil, errors.New("terminal girdiyi işlemiyor")
		}
	case protocol.RemoteTerminalResize:
		var p protocol.TerminalResizeParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		t := s.terms.get(p.Session)
		if t == nil {
			return nil, errNoTerminal
		}
		return nil, t.pty.Resize(clampSize(p.Cols, p.Rows))
	case protocol.RemoteTerminalClose:
		var p protocol.TerminalCloseParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if t := s.terms.get(p.Session); t != nil {
			_ = t.pty.Close()
		}
		return nil, nil
	}
	return nil, fmt.Errorf("bilinmeyen işlem: %s", op)
}

func (s *Session) openTerminal(ctx context.Context, p protocol.TerminalOpenParams) error {
	if !validTerminalShell(p.Shell) {
		return fmt.Errorf("bu platformda desteklenmeyen kabuk: %s", p.Shell)
	}
	cols, rows := clampSize(p.Cols, p.Rows)
	pty, err := startPTY(p.Shell, cols, rows)
	if err != nil {
		return fmt.Errorf("kabuk başlatılamadı: %w", err)
	}
	tctx, cancel := context.WithCancel(ctx)
	t := &terminal{id: p.Session, pty: pty, input: make(chan []byte, terminalInputCap), cancel: cancel}
	if err := s.terms.add(t); err != nil {
		cancel()
		_ = pty.Close()
		return err
	}
	s.Log.Info("terminal açıldı", "oturum", t.id, "kabuk", p.Shell)
	go t.writeLoop(tctx)
	go func() {
		defer cancel()
		defer s.terms.remove(t.id)
		code := t.pump(tctx, s.Client, s.Log)
		s.Log.Info("terminal kapandı", "oturum", t.id, "çıkış_kodu", code)
	}()
	return nil
}

func (t *terminal) writeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			_ = t.pty.Close()
			return
		case b := <-t.input:
			if _, err := t.pty.Write(b); err != nil {
				return
			}
		}
	}
}

// outBuffer, okuyucu ile gönderici arasındaki sınırlı arabellektir.
type outBuffer struct {
	mu   sync.Mutex
	cond *sync.Cond
	buf  []byte
	eof  bool
	stop bool
}

func newOutBuffer() *outBuffer {
	b := &outBuffer{}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *outBuffer) write(p []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.buf) >= terminalBuffer && !b.stop {
		b.cond.Wait()
	}
	if !b.stop {
		b.buf = append(b.buf, p...)
	}
	b.cond.Broadcast()
}

func (b *outBuffer) finish(stop bool) {
	b.mu.Lock()
	b.eof, b.stop = true, b.stop || stop
	b.cond.Broadcast()
	b.mu.Unlock()
}

// next, en fazla max bayt çıktı bekler; çıktı bitti ve arabellek boşsa nil döner.
func (b *outBuffer) next(max int) []byte {
	b.mu.Lock()
	for len(b.buf) == 0 && !b.eof {
		b.cond.Wait()
	}
	if len(b.buf) > 0 && len(b.buf) < max && !b.eof {
		b.mu.Unlock()
		time.Sleep(terminalFlush)
		b.mu.Lock()
	}
	defer b.mu.Unlock()
	n := min(len(b.buf), max)
	if n == 0 {
		return nil
	}
	out := append([]byte(nil), b.buf[:n]...)
	b.buf = b.buf[n:]
	b.cond.Broadcast()
	return out
}

// pump, kabuk bitene kadar çıktıyı sırayla gönderir ve kapanışı bildirir.
func (t *terminal) pump(ctx context.Context, c Client, log *slog.Logger) int {
	out := newOutBuffer()
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 32<<10)
		for {
			n, err := t.pty.Read(buf)
			if n > 0 {
				out.write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	exit := make(chan int, 1)
	go func() {
		code := t.pty.Wait()
		// Kabuk bitti ama uçbirimi açık tutan bir alt süreç kalmış olabilir; kalan çıktı
		// kısa süre beklenir, sonra uçbirim kapatılır.
		select {
		case <-readDone:
		case <-time.After(500 * time.Millisecond):
		}
		_ = t.pty.Close()
		select {
		case <-readDone:
		case <-time.After(3 * time.Second):
		}
		out.finish(false)
		exit <- code
	}()

	var seq int64
	for {
		data := out.next(protocol.MaxTerminalChunk)
		if data == nil {
			break
		}
		seq++
		if err := sendChunk(ctx, c, t.id, protocol.TerminalChunk{Seq: seq, Data: data}); err != nil {
			log.Warn("terminal çıktısı gönderilemedi; oturum kapatılıyor", "oturum", t.id, "hata", err)
			out.finish(true)
			_ = t.pty.Close()
			return <-exit
		}
	}
	code := <-exit
	// Kapanış bildirimi, ajan durduruluyor olsa bile denenir.
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_ = sendChunk(cctx, c, t.id, protocol.TerminalChunk{Seq: seq + 1, Closed: true, ExitCode: code})
	return code
}

// sendChunk, geçici ağ hatalarında aynı parçayı yeniden gönderir. Sunucu oturumu tanımıyorsa
// (konsol kapatmış veya sunucu yeniden başlamış) beklemeden vazgeçer.
func sendChunk(ctx context.Context, c Client, session string, chunk protocol.TerminalChunk) error {
	deadline := time.Now().Add(terminalSendRetry)
	for wait := 200 * time.Millisecond; ; wait = min(wait*2, 5*time.Second) {
		err := c.TerminalOutput(ctx, session, chunk)
		if err == nil {
			return nil
		}
		var status interface{ StatusCode() int }
		if errors.As(err, &status) && status.StatusCode() >= 400 && status.StatusCode() < 500 &&
			status.StatusCode() != http.StatusTooManyRequests {
			return err
		}
		if time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}
