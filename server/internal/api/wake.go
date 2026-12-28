package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// wakeWait, ajanın uyandırma bağlantısında bekletildiği en uzun süredir (testlerde kısaltılır).
var wakeWait = 4 * time.Minute

// wakeBurst'ten fazla makine aynı anda uyandırılırken istekler wakeRate/saniye hızına yayılır;
// tüm filoya gönderilen bir aksiyon sunucuya aynı anda binlerce heartbeat getirmez.
const (
	wakeBurst = 200
	wakeRate  = 200
)

// wakeHub, heartbeat'ler arasında bekleyen ajanları uyandırır. Uyandırma bir ipucudur: iş veya
// oturum bilgisi her zaman heartbeat ile taşınır, bu yüzden kaçırılan uyandırma en fazla bir
// heartbeat aralığı gecikme yaratır.
type wakeHub struct {
	limit   int
	mu      sync.Mutex
	m       map[string]chan struct{}
	waiting map[string]int
}

func (h *wakeHub) ch(id string) chan struct{} {
	if h.m == nil {
		h.m, h.waiting = map[string]chan struct{}{}, map[string]int{}
	}
	c := h.m[id]
	if c == nil {
		c = make(chan struct{}, 1)
		h.m[id] = c
	}
	return c
}

// allowed, makinenin bekleme bağlantısı açıp açamayacağını döner. Uzaktan yönetimi açık
// makineler (priority) sınırdan bağımsız kabul edilir.
func (h *wakeHub) allowed(id string, priority bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.limit <= 0 {
		return false
	}
	return priority || h.waiting[id] > 0 || len(h.waiting) < h.limit
}

func (h *wakeHub) drain(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.m[id]; c != nil {
		select {
		case <-c:
		default:
		}
	}
}

func (h *wakeHub) one(id string) {
	h.mu.Lock()
	// Bekleyen bağlantı yoksa işaret yine bırakılır: ajan heartbeat ile bekleme arasındaysa
	// bir sonraki bekleyişte hemen uyanır.
	c := h.ch(id)
	h.mu.Unlock()
	select {
	case c <- struct{}{}:
	default:
	}
}

// signal, makineleri uyandırır; büyük gruplar arka planda zamana yayılır.
func (h *wakeHub) signal(ids ...string) {
	if h.limit <= 0 {
		return
	}
	n := min(len(ids), wakeBurst)
	for _, id := range ids[:n] {
		h.one(id)
	}
	if rest := ids[n:]; len(rest) > 0 {
		rest = append([]string(nil), rest...)
		go func() {
			t := time.NewTicker(time.Second / wakeRate)
			defer t.Stop()
			for _, id := range rest {
				<-t.C
				h.one(id)
			}
		}()
	}
}

// wait, uyandırma gelirse true, süre dolarsa false döner.
func (h *wakeHub) wait(ctx context.Context, id string, d time.Duration) bool {
	h.mu.Lock()
	c := h.ch(id)
	h.waiting[id]++
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if h.waiting[id]--; h.waiting[id] <= 0 {
			delete(h.waiting, id)
		}
		h.mu.Unlock()
	}()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-c:
		return true
	case <-t.C:
	case <-ctx.Done():
	}
	return false
}

// handleWake, ajanın uyandırma bağlantısıdır: 200 "heartbeat gönder", 204 "yeniden bekle".
func (s *Server) handleWake(w http.ResponseWriter, r *http.Request) {
	m, ok := s.agentFromTLS(w, r)
	if !ok {
		return
	}
	if m.Status != protocol.StatusActive || !s.wake.allowed(m.ID, false) {
		writeError(w, http.StatusTooManyRequests, codeConflict, "Uyandırma bağlantısı şu anda verilemiyor")
		return
	}
	// Bekleme, dinleyicinin genel okuma/yazma zaman aşımlarından uzundur.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Now().Add(wakeWait + time.Minute))
	if s.wake.wait(r.Context(), m.ID, wakeWait) {
		writeJSON(w, http.StatusOK, struct{}{})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
