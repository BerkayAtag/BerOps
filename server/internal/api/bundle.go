package api

import (
	"errors"
	"fmt"
	"github.com/BerkayAtag/BerOps/server/internal/store"
	"github.com/BerkayAtag/BerOps/shared/protocol"
	"net/http"
	"strings"
	"unicode/utf8"
)

type bundleStep struct {
	Kind            string   `json:"kind"`
	PackageID       string   `json:"package_id"`
	Shell           string   `json:"shell"`
	Command         string   `json:"command"`
	Patches         []string `json:"patches"`
	ContinueOnError bool     `json:"continue_on_error"`
}

// createBundle, tekil gönderim ile aynı kapsam ve izin denetimlerini her adıma uygular.
func (s *Server) createBundle(w http.ResponseWriter, r *http.Request, sess *store.Session, req createActionRequest) {
	req.Name = strings.TrimSpace(req.Name)
	if !validUUID(req.BundleID) || len(req.Steps) < 1 || len(req.Steps) > 20 || req.Name == "" || utf8.RuneCountInString(req.Name) > 120 {
		writeError(w, 400, codeInvalidRequest, "Toplu paket adı (1-120 karakter), kimlik ve 1-20 adım gerekli")
		return
	}
	drafts := make([]actionDraft, 0, len(req.Steps))
	for i, step := range req.Steps {
		q := req
		q.Steps = nil
		q.Kind = step.Kind
		q.Name = fmt.Sprintf("%s [%d/%d] · %s", req.Name, i+1, len(req.Steps), step.Kind)
		q.PackageID, q.Shell, q.Command, q.Patches = "", "", "", nil
		switch step.Kind {
		case protocol.JobDeployPackage:
			q.PackageID = step.PackageID
		case protocol.JobDeployPatch:
			q.Patches = step.Patches
		case protocol.JobRunCommand:
			q.Shell = step.Shell
			q.Command = step.Command
		default:
			writeError(w, 400, codeInvalidRequest, "Geçersiz toplu paket adımı")
			return
		}
		if i > 0 {
			q.MachineIDs = drafts[0].MachineIDs
			q.GroupIDs = nil
			q.AllMachines = false
		}
		s.prepareAction(w, r, sess, q, func(d actionDraft) {
			d.Audit["bundle_id"] = req.BundleID
			d.Audit["position"] = i + 1
			d.Audit["continue_on_error"] = step.ContinueOnError
			drafts = append(drafts, d)
		})
		if len(drafts) != i+1 {
			return
		}
		if len(drafts[0].MachineIDs)*len(req.Steps) > 20000 {
			writeError(w, 400, codeInvalidRequest, "Tek gönderimde en fazla 20000 hedef adımı desteklenir")
			return
		}
	}
	a, err := s.submitActions(r.Context(), drafts, req.BundleID, req.Steps)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, 409, codeConflict, "Bu toplu gönderim daha önce kaydedildi")
		return
	}
	if err != nil {
		writeError(w, 503, codeInternal, "Toplu paket kaydedilemedi")
		return
	}
	writeJSON(w, 201, a)
}
