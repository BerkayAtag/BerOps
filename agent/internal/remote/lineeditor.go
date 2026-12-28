package remote

import (
	"io"
	"sync"
	"unicode/utf8"
)

// lineEditor, uçbirimi olmayan bir kabuk için en basit satır düzenlemeyi yapar: yazılanı
// yankılar, geri silmeyi uygular ve satırı Enter'da kabuğa gönderir.
type lineEditor struct {
	mu   sync.Mutex
	in   io.Writer // kabuğun standart girdisi
	echo io.Writer // uçbirime dönen çıktı
	line []byte
	esc  int // kaçış dizisinin içindeyken sıfırdan büyüktür (ok tuşları yok sayılır)
}

func newLineEditor(in, echo io.Writer) *lineEditor { return &lineEditor{in: in, echo: echo} }

func (e *lineEditor) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, b := range p {
		if e.esc > 0 {
			// ESC [ … harf: ikinci bayttan sonraki ilk harfte biter.
			if e.esc > 1 && (b >= '@' && b <= '~') {
				e.esc = 0
			} else {
				e.esc++
			}
			continue
		}
		switch {
		case b == 0x1b:
			e.esc = 1
		case b == '\r' || b == '\n':
			if _, err := e.echo.Write([]byte("\r\n")); err != nil {
				return 0, err
			}
			if _, err := e.in.Write(append(e.line, '\r', '\n')); err != nil {
				return 0, err
			}
			e.line = e.line[:0]
		case b == 0x7f || b == 0x08:
			if len(e.line) > 0 {
				_, n := utf8.DecodeLastRune(e.line)
				e.line = e.line[:len(e.line)-n]
				_, _ = e.echo.Write([]byte("\b \b"))
			}
		case b == 0x03: // Ctrl+C: satır iptal edilir (çalışan komut borularla kesilemez)
			e.line = e.line[:0]
			_, _ = e.echo.Write([]byte("^C\r\n"))
		case b >= 0x20 || b == '\t':
			e.line = append(e.line, b)
			_, _ = e.echo.Write([]byte{b})
		}
	}
	return len(p), nil
}
