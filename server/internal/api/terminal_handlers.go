package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/BerkayAtag/BerOps/server/internal/ad"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Canlı terminal: konsoldaki tuş vuruşları imzalı isteklerle ajana gider, ajanın gönderdiği
// çıktı bellekte tutulur ve konsol uzun yoklamayla okur. Oturum kaydı veritabanına yazılır.

var (
	terminalReadWait    = 25 * time.Second  // konsolun çıktı beklediği en uzun süre
	terminalConnectWait = 100 * time.Second // ajanın bağlanması için tanınan süre (heartbeat + pay)
	terminalOrphanAfter = 2 * time.Minute   // konsol sekmesi bu kadar okumazsa oturum kapatılır
)

const (
	terminalBacklog       = 1 << 20 // konsol yeniden bağlanırsa gösterilecek son çıktı
	terminalTranscriptMax = 4 << 20
	terminalMaxOpen       = 200
	terminalKeepClosed    = 5 * time.Minute
	terminalRetention     = 180 * 24 * time.Hour
	terminalFlushEvery    = time.Minute
)

type terminalHub struct {
	mu sync.Mutex
	m  map[string]*termSession
}

type termSession struct {
	rec store.TerminalSession

	mu         sync.Mutex
	changed    chan struct{} // her değişiklikte kapatılıp yenilenir
	open       bool
	closed     bool
	exitCode   int
	err        string
	seq        int64
	base       int64 // buf[0]'ın mutlak konumu
	buf        []byte
	transcript []byte
	truncated  bool
	dirty      bool
	lastIO     time.Time
	lastRead   time.Time
	closedAt   time.Time
}

func (t *termSession) notify() {
	close(t.changed)
	t.changed = make(chan struct{})
}

func (t *termSession) append(b []byte) {
	t.buf = append(t.buf, b...)
	if over := len(t.buf) - terminalBacklog; over > 0 {
		t.buf = append([]byte(nil), t.buf[over:]...)
		t.base += int64(over)
	}
	if room := terminalTranscriptMax - len(t.transcript); room > 0 {
		t.transcript = append(t.transcript, b[:min(room, len(b))]...)
		t.truncated = t.truncated || len(b) > room
	} else if len(b) > 0 {
		t.truncated = true
	}
	t.dirty = true
}

func (h *terminalHub) get(id string) *termSession {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.m[id]
}

func (h *terminalHub) add(t *termSession) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.m == nil {
		h.m = map[string]*termSession{}
	}
	open := 0
	for _, x := range h.m {
		x.mu.Lock()
		if !x.closed {
			open++
		}
		x.mu.Unlock()
	}
	if open >= terminalMaxOpen {
		return false
	}
	h.m[t.rec.ID] = t
	return true
}

func (h *terminalHub) remove(id string) {
	h.mu.Lock()
	delete(h.m, id)
	h.mu.Unlock()
}

type openTerminalRequest struct {
	Shell string `json:"shell"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
}

func validTermSize(cols, rows int) bool {
	return cols >= 1 && cols <= protocol.MaxTerminalCols && rows >= 1 && rows <= protocol.MaxTerminalRows
}

// terminalAllowed, terminalin makinede şu anda kullanılabilir olduğunu denetler.
func (s *Server) terminalAllowed(w http.ResponseWriter, r *http.Request, m *store.Machine) (store.RemoteSettings, bool) {
	set, err := s.store.GetRemoteSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return set, false
	}
	flags, err := s.remoteFlags(r.Context(), m.ID, set)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return set, false
	}
	if !set.Enabled || !flags.Terminal || m.Status != protocol.StatusActive {
		writeError(w, http.StatusConflict, codeRemoteDisabled, "Bu makinede canlı terminal kapalı")
		return set, false
	}
	tr, err := s.store.GetTransferSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return set, false
	}
	if tr.CommandApproval {
		// Canlı terminal, komutların ikinci bir kişi tarafından onaylanması kuralını deler.
		writeError(w, http.StatusConflict, codeRemoteApproval,
			"Komutlar için dört göz onayı açık; canlı terminal bu kuralı atlayacağı için kullanılamaz")
		return set, false
	}
	return set, true
}

func (s *Server) handleOpenTerminal(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	m, ok := s.machineFromPath(w, r)
	if !ok {
		return
	}
	var req openTerminalRequest
	if !decodeJSON(w, r, &req, 4<<10) {
		return
	}
	if !protocol.ValidShell(m.OSPlatform, req.Shell) {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Bu platformda desteklenmeyen kabuk: "+req.Shell)
		return
	}
	if !validTermSize(req.Cols, req.Rows) {
		req.Cols, req.Rows = 120, 30
	}
	set, ok := s.terminalAllowed(w, r, m)
	if !ok {
		return
	}
	target, err := s.store.ActiveMachines(r.Context(), []string{m.ID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	if !slices.Contains(target[m.ID].Capabilities, protocol.CapabilityTerminal) {
		writeError(w, http.StatusConflict, codeRemoteAgentOld,
			"Bu makinedeki ajan canlı terminali desteklemiyor (BerOps 1.4 öncesi); önce ajanı güncelleyin")
		return
	}
	id, err := newUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	now := s.now()
	t := &termSession{changed: make(chan struct{}), lastIO: now, lastRead: now, rec: store.TerminalSession{
		ID: id, MachineID: m.ID, Hostname: m.Hostname, UserID: sess.User.ID, Username: sess.User.Username, Shell: req.Shell, StartedAt: now}}
	// Terminal açılışı kritik işlemdir: denetim ve oturum kaydı yazılamazsa açılmaz.
	if err := s.store.AppendAudit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "remote.terminal.open",
		TargetType: "machine", TargetID: m.ID, Result: store.ResultSuccess, SourceIP: clientIP(r), OccurredAt: now,
		Params: map[string]any{"hostname": m.Hostname, "shell": req.Shell, "session": id},
	}); err != nil {
		writeError(w, http.StatusServiceUnavailable, codeInternal, "Denetim kaydı yazılamadığı için terminal açılmadı")
		return
	}
	if err := s.store.CreateTerminalSession(r.Context(), t.rec); err != nil {
		s.log.Error("terminal oturumu kaydedilemedi", "hata", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	if !s.terms.add(t) {
		writeError(w, http.StatusTooManyRequests, codeConflict, fmt.Sprintf("Aynı anda en fazla %d terminal açılabilir", terminalMaxOpen))
		return
	}
	idle := max(time.Duration(set.SessionMinutes)*time.Minute, 3*time.Minute)
	s.remote.want(m.ID, now.Add(idle))
	open := s.terminalCall(t, protocol.RemoteTerminalOpen,
		protocol.TerminalOpenParams{Session: id, Shell: req.Shell, Cols: req.Cols, Rows: req.Rows}, true)
	s.remote.enqueue(m.ID, open)
	s.wake.signal(m.ID)
	go s.superviseTerminal(t, open, idle)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "shell": req.Shell, "started_at": now})
}

// terminalCall, ajana verileceği anda imzalanan bir terminal isteği üretir.
func (s *Server) terminalCall(t *termSession, op string, params any, wait bool) *remoteCall {
	id, _ := newUUID()
	c := &remoteCall{id: id}
	c.sign = func() (protocol.SignedJob, error) {
		b, err := json.Marshal(params)
		if err != nil {
			return protocol.SignedJob{}, err
		}
		return protocol.SignRemote(s.signKey, protocol.RemoteRequest{
			ID: id, MachineID: t.rec.MachineID, Op: op, Params: b, ExpiresAt: s.now().Add(remoteCallWait).UTC()})
	}
	if wait {
		c.result = make(chan protocol.RemoteResult, 1)
	}
	return c
}

func (s *Server) finishTerminal(t *termSession, exit int, errMsg string) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed, t.exitCode, t.err, t.closedAt = true, exit, errMsg, s.now()
	t.notify()
	t.mu.Unlock()
}

// superviseTerminal, oturumun ömrünü yönetir: ajanın kabuğu açmasını bekler, boşta kalan veya
// konsolu kapanan oturumu sonlandırır, kaydı düzenli aralıkla ve kapanışta yazar.
func (s *Server) superviseTerminal(t *termSession, open *remoteCall, idle time.Duration) {
	timer := time.NewTimer(terminalConnectWait)
	defer timer.Stop()
	t.mu.Lock()
	changed := t.changed
	t.mu.Unlock()
	for opened := false; !opened; {
		select {
		case res := <-open.result:
			if !res.OK {
				s.finishTerminal(t, -1, res.Error)
			}
			t.mu.Lock()
			t.open = res.OK
			t.notify()
			t.mu.Unlock()
			opened = true
		case <-timer.C:
			s.remote.cancel(t.rec.MachineID, open.id)
			s.finishTerminal(t, -1, "Ajan bağlanmadı; makine kapalı veya ağa bağlı olmayabilir")
			opened = true
		case <-changed: // çıktı açılış yanıtından önce gelebilir veya kullanıcı vazgeçebilir
			t.mu.Lock()
			opened, changed = t.closed, t.changed
			t.mu.Unlock()
			if opened {
				s.remote.cancel(t.rec.MachineID, open.id)
			}
		}
	}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	lastFlush := time.Now()
	for {
		t.mu.Lock()
		closed, changed := t.closed, t.changed
		now := s.now()
		quiet, orphan := now.Sub(t.lastIO) > idle, now.Sub(t.lastRead) > terminalOrphanAfter
		until := t.lastIO.Add(idle)
		t.mu.Unlock()
		if closed {
			break
		}
		if quiet || orphan {
			msg := "Oturum uzun süre kullanılmadığı için kapatıldı"
			if orphan {
				msg = "Konsol bağlantısı kesildiği için kapatıldı"
			}
			s.remote.enqueue(t.rec.MachineID, s.terminalCall(t, protocol.RemoteTerminalClose, protocol.TerminalCloseParams{Session: t.rec.ID}, false))
			s.finishTerminal(t, -1, msg)
			break
		}
		// Kullanılan oturum ajanın yoklama süresini uzatır.
		s.remote.want(t.rec.MachineID, until)
		if time.Since(lastFlush) > terminalFlushEvery {
			s.saveTerminal(t)
			lastFlush = time.Now()
		}
		select {
		case <-changed:
			time.Sleep(200 * time.Millisecond) // yoğun çıktıda döngü sıkışmasın
		case <-tick.C:
		}
	}
	s.saveTerminal(t)
	t.mu.Lock()
	params := map[string]any{"hostname": t.rec.Hostname, "session": t.rec.ID, "exit_code": t.exitCode,
		"seconds": int(t.closedAt.Sub(t.rec.StartedAt).Seconds())}
	detail := t.err
	t.mu.Unlock()
	s.audit(context.Background(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: t.rec.UserID, ActorName: t.rec.Username, Action: "remote.terminal.close",
		TargetType: "machine", TargetID: t.rec.MachineID, Result: store.ResultSuccess, Detail: detail, Params: params})
	// Konsolun son çıktıyı okuyabilmesi için oturum kısa süre daha bellekte kalır.
	time.AfterFunc(terminalKeepClosed, func() { s.terms.remove(t.rec.ID) })
}

func (s *Server) saveTerminal(t *termSession) {
	t.mu.Lock()
	rec, dirty := t.rec, t.dirty || t.closed
	rec.Truncated, rec.Error = t.truncated, t.err
	if t.closed {
		at, code := t.closedAt, int32(t.exitCode)
		rec.EndedAt, rec.ExitCode = &at, &code
	}
	data := append([]byte(nil), t.transcript...)
	t.dirty = false
	t.mu.Unlock()
	if !dirty {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.store.SaveTerminalTranscript(ctx, rec, data); err != nil {
		s.log.Error("terminal kaydı yazılamadı", "oturum", rec.ID, "hata", err)
	}
}

// terminalFromPath, yalnızca oturumu açan kullanıcıya oturumu verir.
func (s *Server) terminalFromPath(w http.ResponseWriter, r *http.Request, sess *store.Session) (*termSession, bool) {
	t := s.terms.get(r.PathValue("sid"))
	if t == nil || t.rec.MachineID != r.PathValue("id") || t.rec.UserID != sess.User.ID || t.rec.Username != sess.User.Username {
		writeError(w, http.StatusNotFound, codeNotFound, "Terminal oturumu bulunamadı")
		return nil, false
	}
	return t, true
}

type terminalOutputResponse struct {
	Offset   int64  `json:"offset"`
	Data     []byte `json:"data"`
	State    string `json:"state"` // connecting, open, closed
	ExitCode int    `json:"exit_code"`
	Error    string `json:"error"`
}

// handleReadTerminal, after konumundan sonraki çıktıyı döner; yoksa kısa süre bekler.
func (s *Server) handleReadTerminal(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	t, ok := s.terminalFromPath(w, r, sess)
	if !ok {
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	known := r.URL.Query().Get("state")
	deadline := time.NewTimer(terminalReadWait)
	defer deadline.Stop()
	for expired := false; ; {
		t.mu.Lock()
		t.lastRead = s.now()
		end := t.base + int64(len(t.buf))
		from := min(max(after, t.base), end)
		resp := terminalOutputResponse{Offset: end, State: "connecting", ExitCode: t.exitCode, Error: t.err}
		if t.open || t.seq > 0 {
			resp.State = "open"
		}
		if t.closed {
			resp.State = "closed"
		}
		if end > from || resp.State == "closed" || resp.State != known || expired {
			resp.Data = append([]byte{}, t.buf[from-t.base:]...)
			t.mu.Unlock()
			writeJSON(w, http.StatusOK, resp)
			return
		}
		changed := t.changed
		t.mu.Unlock()
		select {
		case <-changed:
		case <-deadline.C:
			expired = true
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) handleTerminalInput(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	t, ok := s.terminalFromPath(w, r, sess)
	if !ok {
		return
	}
	var req struct {
		Data []byte `json:"data"`
	}
	if !decodeJSON(w, r, &req, 128<<10) {
		return
	}
	if len(req.Data) == 0 || len(req.Data) > protocol.MaxTerminalInput {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Girdi 1 bayt - 64 KB olmalı")
		return
	}
	if !s.touchTerminal(w, t) {
		return
	}
	s.remote.enqueue(t.rec.MachineID, s.terminalCall(t, protocol.RemoteTerminalInput,
		protocol.TerminalInputParams{Session: t.rec.ID, Data: req.Data}, false))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) touchTerminal(w http.ResponseWriter, t *termSession) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		writeError(w, http.StatusConflict, codeRemoteNoSession, "Terminal kapandı")
		return false
	}
	t.lastIO = s.now()
	return true
}

func (s *Server) handleTerminalResize(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	t, ok := s.terminalFromPath(w, r, sess)
	if !ok {
		return
	}
	var req struct {
		Cols int `json:"cols"`
		Rows int `json:"rows"`
	}
	if !decodeJSON(w, r, &req, 4<<10) {
		return
	}
	if !validTermSize(req.Cols, req.Rows) {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Pencere boyutu geçersiz")
		return
	}
	if !s.touchTerminal(w, t) {
		return
	}
	s.remote.enqueue(t.rec.MachineID, s.terminalCall(t, protocol.RemoteTerminalResize,
		protocol.TerminalResizeParams{Session: t.rec.ID, Cols: req.Cols, Rows: req.Rows}, false))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCloseTerminal(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	t, ok := s.terminalFromPath(w, r, sess)
	if !ok {
		return
	}
	s.remote.enqueue(t.rec.MachineID, s.terminalCall(t, protocol.RemoteTerminalClose, protocol.TerminalCloseParams{Session: t.rec.ID}, false))
	s.finishTerminal(t, 0, "")
	w.WriteHeader(http.StatusNoContent)
}

// handleTerminalOutput, ajanın gönderdiği çıktı parçasını sıraya göre işler.
func (s *Server) handleTerminalOutput(w http.ResponseWriter, r *http.Request) {
	m, ok := s.agentFromTLS(w, r)
	if !ok {
		return
	}
	var c protocol.TerminalChunk
	if !decodeJSON(w, r, &c, 256<<10) {
		return
	}
	t := s.terms.get(r.PathValue("sid"))
	if t == nil || t.rec.MachineID != m.ID {
		writeError(w, http.StatusNotFound, codeNotFound, "Terminal oturumu bulunamadı")
		return
	}
	t.mu.Lock()
	switch {
	case t.closed:
		t.mu.Unlock()
		writeError(w, http.StatusNotFound, codeNotFound, "Terminal oturumu kapandı")
		return
	case c.Seq <= t.seq: // yeniden gönderilen parça zaten işlendi
		t.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	case c.Seq != t.seq+1:
		t.mu.Unlock()
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Çıktı parçası sırasız")
		return
	}
	t.seq = c.Seq
	if len(c.Data) > 0 {
		t.append(c.Data)
		t.lastIO = s.now()
	}
	t.notify()
	t.mu.Unlock()
	if c.Closed {
		s.finishTerminal(t, c.ExitCode, c.Error)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListTerminalSessions(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	id := r.URL.Query().Get("machine_id")
	if id != "" && !validUUID(id) {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "Geçersiz makine kimliği")
		return
	}
	items, err := s.store.ListTerminalSessions(r.Context(), id, sess.User.Scope(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// handleTerminalTranscript, oturum kaydını düz metin olarak indirir; erişim denetlenir.
func (s *Server) handleTerminalTranscript(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	id := r.PathValue("sid")
	if !validUUID(id) {
		writeError(w, http.StatusNotFound, codeNotFound, "Oturum kaydı bulunamadı")
		return
	}
	rec, data, err := s.store.TerminalTranscript(r.Context(), id)
	if scope := sess.User.Scope(); errors.Is(err, store.ErrNotFound) || (err == nil && scope != nil && !ad.InScope(rec.OU, scope)) {
		writeError(w, http.StatusNotFound, codeNotFound, "Oturum kaydı bulunamadı")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "Sunucu hatası")
		return
	}
	s.audit(r.Context(), store.AuditEntry{
		ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "remote.terminal.transcript",
		TargetType: "machine", TargetID: rec.MachineID, Result: store.ResultSuccess, SourceIP: clientIP(r),
		Params: map[string]any{"hostname": rec.Hostname, "session": rec.ID}})
	fileDownloadHeaders(w, "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="terminal-%s.txt"`, rec.StartedAt.UTC().Format("20060102-150405")))
	_, _ = w.Write(stripANSI(data))
}
