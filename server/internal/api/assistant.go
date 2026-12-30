package api

import (
	"errors"
	"github.com/BerkayAtag/BerOps/server/internal/assistant"
	"github.com/BerkayAtag/BerOps/server/internal/assistant/apperr"
	"github.com/BerkayAtag/BerOps/server/internal/auth"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"net/http"
)

var localAI, localErr = assistant.New("http://127.0.0.1:11434")

func (s *Server) handleAssistant(w http.ResponseWriter, r *http.Request, sess *store.Session) {
	w.Header().Set("Cache-Control", "no-store")
	var req assistant.Request
	if !decodeJSON(w, r, &req, 32<<10) {
		return
	}
	if req.Mode == "draft" && !s.requirePerm(w, r, sess, auth.PermActionsRunCommand) {
		return
	}
	if localErr != nil {
		writeError(w, 503, "assistant_unavailable", "Yerel asistan kullanılamıyor")
		return
	}
	reply, err := localAI.Chat(r.Context(), req)
	if err != nil {
		var reason *apperr.Error
		if !errors.As(err, &reason) {
			reason = apperr.AssistantUnavailable
		}
		writeError(w, reason.Status, reason.Code, "Yanıt alınamadı")
		return
	}
	s.audit(r.Context(), store.AuditEntry{ActorType: store.ActorUser, ActorID: sess.User.ID, ActorName: sess.User.Username, Action: "assistant." + req.Mode, TargetType: "assistant", Result: store.ResultSuccess, SourceIP: clientIP(r)})
	writeJSON(w, 200, reply)
}
