package net

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/sim"
)

// readAdminRequest decodes a request from one of the server's own commands, which sign
// theirs with AUTH_SECRET. It answers anything else itself and returns false.
func (s *Server) readAdminRequest(w http.ResponseWriter, r *http.Request, into interface{}) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return false
	}
	if s.authSvc.VerifyAdminToken(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), time.Now()) != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return false
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(into) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return false
	}
	return true
}

func (s *Server) handleAdminEconomy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days int `json:"days"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	report, err := s.world.EconomyReport(r.Context(), req.Days, time.Now())
	if errors.Is(err, sim.ErrInvalidReportDays) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		if s.logger != nil {
			s.logger.Error("economy report failed", "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read the ledger; see the server log"})
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleAdminCredits(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Callsign string `json:"callsign"`
		Credits  int64  `json:"credits"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	callsign, balance, err := s.world.GrantCredits(req.Callsign, req.Credits)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, sim.ErrPlayerNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	s.world.WaitForSaves() // the operator is told it is done, so it must survive a crash
	if s.logger != nil {
		s.logger.Info("admin granted credits", "callsign", callsign, "credits", req.Credits, "balance", balance)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"callsign": callsign, "credits": balance})
}
