package net

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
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
		refuseAdmin(w, err)
		return
	}
	if !s.confirmSaved(w) {
		return
	}
	if s.logger != nil {
		s.logger.Info("admin granted credits", "callsign", callsign, "credits", req.Credits, "balance", balance)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"callsign": callsign, "credits": balance})
}

func (s *Server) handleAdminItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Callsign string `json:"callsign"`
		ItemID   string `json:"itemId"`
		Quantity int    `json:"quantity"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := s.world.GrantItem(req.Callsign, req.ItemID, req.Quantity)
	s.finishAdmin(w, "admin gave an item", result, err)
}

func (s *Server) handleAdminSwitch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Callsign string `json:"callsign"`
		Name     string `json:"name"`
		On       bool   `json:"on"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := s.world.SetSwitch(req.Callsign, req.Name, req.On)
	s.finishAdmin(w, "admin set a switch", result, err)
}

func (s *Server) handleAdminAllowance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Percent int `json:"percent"` // 0 for automatic
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := s.world.SetAllowance(req.Percent)
	s.finishAdmin(w, "admin set the exchange allowance", result, err)
}

func (s *Server) handleAdminSky(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Do   string `json:"do"`
		Kind string `json:"kind"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := s.world.ControlSky(req.Do, req.Kind)
	s.finishAdmin(w, "admin looked after the sky", result, err)
}

func (s *Server) handleAdminReports(w http.ResponseWriter, r *http.Request) {
	if !s.readAdminRequest(w, r, &struct{}{}) {
		return
	}
	reports, err := s.world.Reports(r.Context())
	if err != nil {
		s.logger.Error("could not read the reports", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read the reports; see the server log"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

func (s *Server) handleAdminCloseReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := s.world.CloseReport(r.Context(), req.ID)
	s.finishAdmin(w, "admin closed a report", result, err)
}

// handleAdminRename takes a bad name away from a station, contract or pilot.
func (s *Server) handleAdminRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind   string `json:"kind"`
		ID     string `json:"id"` // for a pilot, the callsign
		Name   string `json:"name"`
		Reason string `json:"reason"` // the player sees it, here and below
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := "", errors.New("unknown kind of name")
	switch req.Kind {
	case store.ReportStation:
		result, err = s.world.RenameStation(req.ID, req.Name, req.Reason)
	case store.ReportContract:
		result, err = s.world.RenameContract(req.ID, req.Reason)
	case store.ReportPilot:
		result, err = s.world.RenamePilot(req.ID, req.Reason)
	}
	s.finishAdmin(w, "admin changed a name", result, err)
}

func (s *Server) handleAdminBan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Callsign string `json:"callsign"`
		Hours    int    `json:"hours"` // 0 ends it, and sim.Forever never does
		Reason   string `json:"reason"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	id, result, err := s.world.Ban(req.Callsign, req.Hours, req.Reason)
	if notice := s.world.BanNotice(id); notice != "" {
		s.disconnect(id, closeBanned, notice)
	}
	s.finishAdmin(w, "admin changed a ban", result, err)
}

func (s *Server) handleAdminChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Open bool `json:"open"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	s.finishAdmin(w, "admin opened or closed chat", s.world.SetChat(req.Open), nil)
}

func (s *Server) handleAdminMute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Callsign string `json:"callsign"`
		Hours    int    `json:"hours"`
		Reason   string `json:"reason"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := s.world.Mute(req.Callsign, req.Hours, req.Reason)
	s.finishAdmin(w, "admin changed a mute", result, err)
}

func (s *Server) handleAdminRemoveChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MessageID string `json:"messageId"`
		Reason    string `json:"reason"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	result, err := s.world.RemoveChat(req.MessageID, req.Reason)
	s.finishAdmin(w, "admin removed a message", result, err)
}

// handleAdminDeleteAccount is for players who ask the operator, such as a guest who lost their device.
func (s *Server) handleAdminDeleteAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Callsign string `json:"callsign"`
	}
	if !s.readAdminRequest(w, r, &req) {
		return
	}
	rec, err := s.store.GetPlayerByCallsign(r.Context(), strings.TrimSpace(req.Callsign))
	if errors.Is(err, store.ErrNotFound) {
		err = sim.ErrPlayerNotFound
	}
	if err == nil {
		err = s.deleteAccount(r.Context(), rec)
	}
	if err != nil {
		refuseAdmin(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "Deleted " + rec.Callsign + " and everything they had"})
}

func refuseAdmin(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, sim.ErrPlayerNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// confirmSaved makes sure that what an operator did survives a crash, before they are told it is done.
func (s *Server) confirmSaved(w http.ResponseWriter) bool {
	err := s.world.ConfirmSaves()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "done, but not saved yet, so do not repeat it: " + err.Error()})
	}
	return err == nil
}

func (s *Server) finishAdmin(w http.ResponseWriter, what, result string, err error) {
	if err != nil {
		refuseAdmin(w, err)
		return
	}
	if !s.confirmSaved(w) {
		return
	}
	if s.logger != nil {
		s.logger.Info(what, "result", result)
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": result})
}
