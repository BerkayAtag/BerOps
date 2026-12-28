// Package remote, konsoldan açılan uzaktan yönetim oturumlarını yürütür: performans
// bilgisi, servis listesi ve kontrolü, Windows kayıt defteri ve canlı terminal. Her istek imzalı olmalı ve
// makinede ilgili özellik açık olmalıdır; aksi halde ajan isteği reddeder.
package remote

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/BerkayAtag/BerOps/shared/protocol"
)

// Client, uzaktan yönetim uç noktalarına erişimdir.
type Client interface {
	RemotePoll(ctx context.Context) (*protocol.SignedJob, error)
	RemoteResult(ctx context.Context, id string, r protocol.RemoteResult) error
	TerminalOutput(ctx context.Context, session string, chunk protocol.TerminalChunk) error
}

// Handler, bir işlemi yürütür (testlerde değiştirilebilir).
type Handler func(ctx context.Context, op string, params json.RawMessage) (any, error)

// Session, uzaktan oturum yöneticisidir.
type Session struct {
	Client    Client
	Log       *slog.Logger
	MachineID string
	Key       func() ed25519.PublicKey
	Handle    Handler

	terms terminals
	// seen, yürütülen isteklerin kimlikleridir; imzalı bir istek süresi dolmadan ikinci kez
	// gelirse (tekrar oynatma) yürütülmez. Yalnızca loop goroutine'i kullanır.
	seen map[string]time.Time

	mu      sync.Mutex
	flags   protocol.RemoteFlags
	until   time.Time
	running bool
	now     func() time.Time
}

// New, varsayılan işleyicilerle oturum yöneticisi üretir.
func New(c Client, log *slog.Logger, machineID string, key func() ed25519.PublicKey) *Session {
	return &Session{Client: c, Log: log, MachineID: machineID, Key: key, Handle: Dispatch, now: time.Now, seen: map[string]time.Time{}}
}

// Apply, heartbeat yanıtındaki bayrakları ve oturum süresini uygular; oturum varsa uzun
// yoklama döngüsünü başlatır.
func (s *Session) Apply(ctx context.Context, resp *protocol.HeartbeatResponse) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flags = protocol.RemoteFlags{}
	if resp.Remote != nil {
		s.flags = *resp.Remote
	}
	if !s.flags.Terminal {
		s.terms.closeAll() // yönetici özelliği kapattı: açık kabuklar hemen biter
	}
	if resp.RemoteUntil == nil || !s.flags.Any() || !resp.RemoteUntil.After(s.now()) {
		return
	}
	// Ajan saati sunucudan farklı olabileceği için süre, sunucu saatine göre kalan süre
	// olarak uygulanır.
	remaining := resp.RemoteUntil.Sub(resp.ServerTime)
	if resp.ServerTime.IsZero() {
		remaining = time.Until(*resp.RemoteUntil)
	}
	s.until = s.now().Add(min(remaining, 2*time.Hour))
	if !s.running {
		s.running = true
		go s.loop(ctx)
	}
}

func (s *Session) active() (bool, protocol.RemoteFlags) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.now().Before(s.until) {
		s.running = false
		return false, s.flags
	}
	return true, s.flags
}

func (s *Session) loop(ctx context.Context) {
	s.Log.Info("uzaktan yönetim oturumu başladı")
	// Oturum biterse (süre doldu, özellik kapatıldı, ajan duruyor) açık kabuklar sonlandırılır.
	defer s.terms.closeAll()
	failures := 0
	for {
		ok, _ := s.active()
		if !ok || ctx.Err() != nil {
			s.Log.Info("uzaktan yönetim oturumu bitti")
			return
		}
		sj, err := s.Client.RemotePoll(ctx)
		if err != nil {
			failures++
			if failures > 5 {
				s.mu.Lock()
				s.until, s.running = time.Time{}, false
				s.mu.Unlock()
				s.Log.Warn("uzaktan yönetim yoklaması durdu", "hata", err)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(failures) * 2 * time.Second):
			}
			continue
		}
		failures = 0
		if sj == nil {
			continue // istek yok (uzun yoklama zaman aşımı)
		}
		req, err := sj.VerifyRemote(s.Key(), s.MachineID, s.now())
		if err != nil {
			// İmzası doğrulanamayan isteğin kimliğine güvenilemez; yanıt verilmez.
			s.Log.Error("uzaktan istek reddedildi", "hata", err)
			continue
		}
		if s.replayed(req) {
			s.Log.Error("uzaktan istek reddedildi", "hata", "istek daha önce yürütüldü", "istek", req.ID)
			continue
		}
		if req.Op == protocol.RemoteTerminalInput || req.Op == protocol.RemoteTerminalResize {
			// Tuş vuruşları geliş sırasıyla ve yanıt beklemeden uygulanır.
			if _, flags := s.active(); flags.Allows(req.Op) {
				if _, err := s.terminalOp(ctx, req.Op, req.Params); err != nil {
					s.Log.Debug("terminal girdisi uygulanamadı", "hata", err)
				}
			}
			continue
		}
		go s.serve(ctx, req)
	}
}

// replayed, isteği görülmüş olarak işaretler; daha önce görüldüyse true döner.
func (s *Session) replayed(req *protocol.RemoteRequest) bool {
	now := s.now()
	for id, exp := range s.seen {
		if exp.Before(now) {
			delete(s.seen, id)
		}
	}
	if _, ok := s.seen[req.ID]; ok {
		return true
	}
	s.seen[req.ID] = req.ExpiresAt.Add(time.Minute)
	return false
}

func (s *Session) serve(ctx context.Context, req *protocol.RemoteRequest) {
	_, flags := s.active()
	res := protocol.RemoteResult{OK: true}
	if !flags.Allows(req.Op) {
		res = protocol.RemoteResult{Error: "bu özellik makinede kapalı"}
	} else if req.Op == protocol.RemoteTerminalOpen || req.Op == protocol.RemoteTerminalClose {
		// Kabuk oturum boyunca yaşar; istek zaman aşımına değil ajanın bağlamına bağlıdır.
		data, err := s.terminalOp(ctx, req.Op, req.Params)
		if err != nil {
			res = protocol.RemoteResult{Error: err.Error()}
		} else if res.Data, err = json.Marshal(data); err != nil {
			res = protocol.RemoteResult{Error: err.Error()}
		}
	} else {
		cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		data, err := s.Handle(cctx, req.Op, req.Params)
		cancel()
		if err != nil {
			res = protocol.RemoteResult{Error: err.Error()}
		} else if res.Data, err = json.Marshal(data); err != nil {
			res = protocol.RemoteResult{Error: err.Error()}
		}
	}
	if err := s.Client.RemoteResult(context.WithoutCancel(ctx), req.ID, res); err != nil {
		s.Log.Warn("uzaktan sonuç gönderilemedi", "istek", req.ID, "hata", err)
	}
}

// ErrUnsupported, işlem bu platformda desteklenmiyorsa döner.
var ErrUnsupported = errors.New("bu işlem bu platformda desteklenmiyor")

// Dispatch, işlemi platform uygulamasına yönlendirir.
func Dispatch(ctx context.Context, op string, params json.RawMessage) (any, error) {
	switch op {
	case protocol.RemotePerformance:
		return Performance(ctx)
	case protocol.RemoteServicesList:
		return ListServices(ctx)
	case protocol.RemoteServicesControl:
		var p protocol.ServiceControlParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if p.Action != "start" && p.Action != "stop" && p.Action != "restart" {
			return nil, fmt.Errorf("geçersiz servis işlemi: %s", p.Action)
		}
		return nil, ControlService(ctx, p.Name, p.Action)
	case protocol.RemoteRegistryList:
		var p protocol.RegistryPathParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return RegistryList(p.Path)
	case protocol.RemoteRegistrySet:
		var p protocol.RegistrySetParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return RegistrySet(p.Path, p.Value)
	case protocol.RemoteRegistryDelete:
		var p protocol.RegistryDeleteParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return RegistryDelete(p.Path, p.Name)
	}
	return nil, fmt.Errorf("bilinmeyen işlem: %s", op)
}
