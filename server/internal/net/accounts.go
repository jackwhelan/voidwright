package net

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	// signInLife is how long a device stays signed in without playing. Guests stay for good, as they
	// have no other way back.
	signInLife = 90 * 24 * time.Hour
	// renewAfter is how old a sign-in is when a device that connects gets a new one.
	renewAfter = 24 * time.Hour
)

func bearer(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token
}

// stillCounts reports whether a sign-in is from the player's present password and has not expired.
// For someone this world does not know it cannot tell, and says yes.
func (s *Server) stillCounts(c auth.Claims, now time.Time) bool {
	guest, epoch, known := s.world.SignInOf(c.PlayerID)
	return !known || c.Epoch == epoch && (guest || now.Sub(c.IssuedAt) < signInLife)
}

// signedIn returns who sent a request.
func (s *Server) signedIn(r *http.Request) (pid string, ok bool) {
	c, err := s.authSvc.VerifyToken(bearer(r))
	return c.PlayerID, err == nil && s.stillCounts(c, time.Now())
}

func (s *Server) freshToken(pid string) string {
	_, epoch, _ := s.world.SignInOf(pid)
	return s.authSvc.IssueToken(pid, s.world.CallsignOf(pid), epoch, time.Now())
}

// admit lets a connection in with a sign-in, or closes it.
func (s *Server) admit(conn *websocket.Conn, client *wsClient, token string) bool {
	c, err := s.authSvc.VerifyToken(token)
	now := time.Now()
	if err != nil || !s.world.HasPlayer(c.PlayerID) || !s.stillCounts(c, now) {
		s.rejectLogin(conn, c.PlayerID)
		return false
	}
	client.playerID, client.epoch = c.PlayerID, c.Epoch
	if guest, _, _ := s.world.SignInOf(c.PlayerID); !guest && now.Sub(c.IssuedAt) > renewAfter {
		client.renewed = s.authSvc.IssueToken(c.PlayerID, c.Callsign, c.Epoch, now)
	}
	return true
}

// changePassword also ends every sign-in from before, and returns a new one.
func (s *Server) changePassword(ctx context.Context, rec *store.PlayerRecord, passwordHash, recoveryHash string) (token string, err error) {
	epoch := rec.Epoch + 1
	if err := s.store.ChangeSignIn(ctx, rec, store.SignIn{PasswordHash: passwordHash, RecoveryHash: recoveryHash, Epoch: epoch}); err != nil {
		return "", err
	}
	s.world.SetSignIn(rec.ID, false, epoch)
	s.disconnect(rec.ID, closeSignInAgain, "sign in again")
	return s.authSvc.IssueToken(rec.ID, rec.Callsign, epoch, time.Now()), nil
}

// readPost decodes a small request, or answers it itself and returns false.
func readPost(w http.ResponseWriter, r *http.Request, into any) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return false
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(into) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return false
	}
	return true
}

// accountOf finds the account that a request proves it owns. It answers any other request itself.
func (s *Server) accountOf(w http.ResponseWriter, r *http.Request, callsign string, proven func(*store.PlayerRecord) bool) *store.PlayerRecord {
	rec, err := s.store.GetPlayerByCallsign(r.Context(), strings.TrimSpace(callsign))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "try again later"})
		return nil
	}
	if err != nil || !proven(rec) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return nil
	}
	if s.refuseBanned(w, rec.ID) {
		return nil
	}
	return rec
}

// handlePassword changes a password. It needs the present one, even from a device that is signed in.
func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Callsign    string `json:"callsign"`
		Password    string `json:"password"`
		NewPassword string `json:"newPassword"`
	}
	if !readPost(w, r, &body) {
		return
	}
	s.setPassword(w, r, body.Callsign, body.NewPassword, func(rec *store.PlayerRecord) bool {
		return auth.CheckPassword(rec.PasswordHash, body.Password)
	})
}

// handleRecover changes a password that was lost. The code works once.
func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Callsign    string `json:"callsign"`
		Code        string `json:"code"`
		NewPassword string `json:"newPassword"`
	}
	if !readPost(w, r, &body) {
		return
	}
	s.setPassword(w, r, body.Callsign, body.NewPassword, func(rec *store.PlayerRecord) bool {
		return auth.CheckRecoveryCode(rec.RecoveryHash, body.Code)
	})
}

// setPassword comes with a new recovery code, as someone else may have seen the old one.
func (s *Server) setPassword(w http.ResponseWriter, r *http.Request, callsign, password string, proven func(*store.PlayerRecord) bool) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rec := s.accountOf(w, r, callsign, proven)
	if rec == nil {
		return
	}
	code, codeHash := auth.NewRecoveryCode()
	token, err := s.changePassword(r.Context(), rec, hash, codeHash)
	if err != nil {
		s.failSignIn(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"playerId": rec.ID, "callsign": rec.Callsign, "token": token, "recoveryCode": code})
}

// handleRecoveryCode replaces a recovery code. Only a hash of it is kept, so nobody can look it up.
func (s *Server) handleRecoveryCode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Callsign string `json:"callsign"`
		Password string `json:"password"`
	}
	if !readPost(w, r, &body) {
		return
	}
	rec := s.accountOf(w, r, body.Callsign, func(rec *store.PlayerRecord) bool { return auth.CheckPassword(rec.PasswordHash, body.Password) })
	if rec == nil {
		return
	}
	code, hash := auth.NewRecoveryCode()
	if err := s.store.ChangeSignIn(r.Context(), rec, store.SignIn{PasswordHash: rec.PasswordHash, RecoveryHash: hash, Epoch: rec.Epoch}); err != nil {
		s.failSignIn(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"recoveryCode": code})
}

func (s *Server) failSignIn(w http.ResponseWriter, err error) {
	s.logger.Error("could not change a sign-in", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "nothing was changed: try again later"})
}

// handleExport gives players what the server keeps about them. A POST from their own device returns an
// address that works for a few minutes, because a browser cannot send a sign-in when it downloads a file.
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		pid, err := s.authSvc.VerifyExportTicket(r.URL.Query().Get("ticket"), time.Now())
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "this link has expired: ask for a new one in the game's settings"})
			return
		}
		export, err := s.exportPlayer(r.Context(), pid, false)
		if err != nil {
			s.logger.Error("could not export a player's data", "player", pid, "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read your data: try again later"})
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="voidwright-data.json"`)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, export)
		return
	}
	if !readPost(w, r, &struct{}{}) {
		return
	}
	pid, ok := s.signedIn(r)
	if !ok || !s.world.HasPlayer(pid) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in again"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": "/api/auth/export?ticket=" + s.authSvc.IssueExportTicket(pid, time.Now())})
}

// handleAdminExport is for players who ask the operator.
func (s *Server) handleAdminExport(w http.ResponseWriter, r *http.Request) {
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
	var export map[string]any
	if err == nil {
		export, err = s.exportPlayer(r.Context(), rec.ID, true)
	}
	if err != nil {
		refuseAdmin(w, err)
		return
	}
	writeJSON(w, http.StatusOK, export)
}

// exportPlayer collects everything kept about a player. Whether others reported them is only for the
// operator to see: it could give away who did.
func (s *Server) exportPlayer(ctx context.Context, pid string, operator bool) (map[string]any, error) {
	pilot, deeds, err := s.world.ExportPilot(pid)
	if err != nil {
		return nil, err
	}
	if err := s.world.ConfirmSaves(); err != nil {
		return nil, err
	}
	rec, err := s.store.GetPlayerByID(ctx, pid)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ExportPlayer(ctx, pid, rec.Callsign)
	if err != nil {
		return nil, err
	}
	about := []string{
		"This is what the Voidwright server keeps about you. The privacy policy says why, and for how long.",
		"Your password and recovery code are kept only in a scrambled form, which is left out here.",
		"Times are in UTC. Fields that end in Ms count milliseconds since 1970.",
		"\"movements\" are your credits and goods coming in and going out.",
	}
	if !operator {
		delete(rows, store.ReportsAbout)
		about = append(about, "Reports that other players made about you are left out, to protect them. You can ask us about those.")
	}
	return map[string]any{
		"about":  about,
		"server": s.shardName,
		"madeAt": time.Now().UTC().Format(time.RFC3339),
		"account": map[string]any{
			"playerId": pid, "callsign": rec.Callsign,
			"hasPassword": rec.PasswordHash != "", "hasRecoveryCode": rec.RecoveryHash != "",
		},
		"pilot": pilot, "sharedGalaxy": deeds, "records": rows,
	}, nil
}
