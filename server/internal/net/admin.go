package net

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/sim"
)

// handleAdminCredits serves the give-credits command, which signs its request with AUTH_SECRET.
func (s *Server) handleAdminCredits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if s.authSvc.VerifyAdminToken(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), time.Now()) != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	var req struct {
		Callsign string `json:"callsign"`
		Credits  int64  `json:"credits"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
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
	if s.logger != nil {
		s.logger.Info("admin granted credits", "callsign", callsign, "credits", req.Credits, "balance", balance)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"callsign": callsign, "credits": balance})
}
