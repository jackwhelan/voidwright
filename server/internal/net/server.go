package net

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

type Envelope struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	Seq     int64           `json:"seq"`
	TS      int64           `json:"ts"`
	Payload json.RawMessage `json:"payload"`
}

type Server struct {
	world       *sim.World
	store       store.Store
	authSvc     *auth.Service
	limiter     *auth.TokenBucket
	signIns     *auth.TokenBucket // by network address
	shardName   string
	corsOrigins string
	maxPlayers  int // online at once, or 0 for no limit
	minClient   int // the oldest ClientVersion that can play
	startedAt   time.Time
	upgrader    websocket.Upgrader
	zipUpgrader websocket.Upgrader // compresses messages, for players on mobile data
	mu          sync.RWMutex
	clients     map[*wsClient]bool
	lobby       map[string]int // connections yet to sign in, by network address
	seqCounter  atomic.Int64
	idCounter   atomic.Int64
	logger      *slog.Logger
	updates     atomic.Int64 // sent to players since the start
	updatedAt   atomic.Int64 // when the last one was, in Unix nanoseconds
	beats       beats
	trouble     atomic.Pointer[string]
}

// maxConnections is how many devices and tabs one player can have open at once.
const maxConnections = 5

const (
	maxMessage = 65536 // bytes a client may send at once
	maxLobby   = 100   // connections from one address that have yet to sign in
)

// idleTimeout closes a connection that has not even answered a ping, such as that of a phone
// that lost its signal. Browsers answer pings by themselves.
var idleTimeout = time.Minute

type wsClient struct {
	number   int64 // counts up from 1, to tell them apart and which is oldest
	conn     *websocket.Conn
	playerID string
	epoch    int    // of their sign-in, as in store.PlayerRecord
	renewed  string // a sign-in to replace the one they came with, or ""
	send     chan []byte
	server   *Server
	done     chan struct{} // closed on disconnect; send is never closed, as other goroutines may still enqueue
	closed   atomic.Bool
	feed     *sim.Feed   // for clients that ask for changes only; nil sends whole snapshots
	hasMap   bool        // makes the map itself, so it is not sent one
	ready    atomic.Bool // has been sent the welcome that changes build on
}

func NewServer(w *sim.World, st store.Store, authSvc *auth.Service, shardName, corsOrigins string, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		world:       w,
		store:       st,
		authSvc:     authSvc,
		limiter:     auth.NewTokenBucket(30, 60),
		signIns:     auth.NewTokenBucket(1.0/6, 20),
		shardName:   shardName,
		corsOrigins: corsOrigins,
		minClient:   oldestClient,
		startedAt:   time.Now(),
		clients:     make(map[*wsClient]bool),
		lobby:       make(map[string]int),
		logger:      logger,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}
	s.zipUpgrader = s.upgrader
	s.zipUpgrader.EnableCompression = true
	w.SetBroadcast(s.HandleBroadcast)
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/auth/guest", s.limitSignIns(s.handleGuestAuth))
	mux.HandleFunc("/api/auth/register", s.limitSignIns(s.handleRegister))
	mux.HandleFunc("/api/auth/login", s.limitSignIns(s.handleLogin))
	mux.HandleFunc("/api/auth/password", s.limitSignIns(s.handlePassword))
	mux.HandleFunc("/api/auth/recovery-code", s.limitSignIns(s.handleRecoveryCode))
	mux.HandleFunc("/api/auth/recover", s.limitSignIns(s.handleRecover))
	mux.HandleFunc("/api/auth/export", s.limitSignIns(s.handleExport))
	mux.HandleFunc("/api/auth/callsign", s.limitSignIns(s.handleCallsign))
	mux.HandleFunc("/api/auth/delete", s.limitSignIns(s.handleDeleteAccount))
	mux.HandleFunc("/api/admin/allowance", s.handleAdminAllowance)
	mux.HandleFunc("/api/admin/sky", s.handleAdminSky)
	mux.HandleFunc("/api/admin/credits", s.handleAdminCredits)
	mux.HandleFunc("/api/admin/economy", s.handleAdminEconomy)
	mux.HandleFunc("/api/admin/item", s.handleAdminItem)
	mux.HandleFunc("/api/admin/switch", s.handleAdminSwitch)
	mux.HandleFunc("/api/admin/reports", s.handleAdminReports)
	mux.HandleFunc("/api/admin/close-report", s.handleAdminCloseReport)
	mux.HandleFunc("/api/admin/rename", s.handleAdminRename)
	mux.HandleFunc("/api/admin/ban", s.handleAdminBan)
	mux.HandleFunc("/api/admin/chat", s.handleAdminChat)
	mux.HandleFunc("/api/admin/mute", s.handleAdminMute)
	mux.HandleFunc("/api/admin/remove-chat", s.handleAdminRemoveChat)
	mux.HandleFunc("/api/admin/export", s.handleAdminExport)
	mux.HandleFunc("/api/admin/delete-account", s.handleAdminDeleteAccount)
	mux.HandleFunc("/metrics", s.handleMetrics)
	mux.HandleFunc("/ws", s.handleWS)
	return s.withCORS(mux)
}

// addressOf is where a request came from. Only a reverse proxy on the same machine or private
// network is believed when it says who it forwards for.
func addressOf(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if ip = ip.Unmap(); ip.IsLoopback() || ip.IsPrivate() {
		hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if client, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1])); err == nil {
			ip = client.Unmap()
		}
	}
	if ip.Is6() { // one household has a whole /64 of these
		home, _ := ip.Prefix(64)
		return home.String()
	}
	return ip.String()
}

// limitSignIns slows down guessing passwords and making pilots in bulk.
func (s *Server) limitSignIns(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.signIns.Allow(addressOf(r)) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many attempts: wait a minute and try again"})
			return
		}
		next(w, r)
	}
}

// createPlayer adds a new pilot to the world and the database, or to neither.
func (s *Server) createPlayer(ctx context.Context, callsign, passwordHash, recoveryHash string) (pid, token string, err error) {
	pid = fmt.Sprintf("p-%d-%d", time.Now().UnixMilli(), s.idCounter.Add(1))
	if _, err := s.store.GetPlayerByCallsign(ctx, callsign); err == nil { // also if it was taken from them
		return "", "", sim.ErrCallsignTaken
	}
	stateJS, _ := s.world.RegisterNewPlayer(pid, callsign)
	s.world.SetSignIn(pid, passwordHash == "", 0)
	err = s.store.CreatePlayer(ctx, store.PlayerRecord{
		ID: pid, Callsign: callsign, PasswordHash: passwordHash, RecoveryHash: recoveryHash,
		CurrentSystemID: catalog.CoreHomeSystemID, StateJSON: stateJS,
		UpdatedAtMs: time.Now().UnixMilli(),
	})
	if err != nil {
		s.world.DropNewPlayer(pid)
	}
	return pid, s.authSvc.IssueToken(pid, callsign, 0, time.Now()), err
}

// appOrigins are what the Android and iOS apps send as their origin. No website can use them.
var appOrigins = []string{"https://localhost", "capacitor://localhost"}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := s.corsOrigins
		if origin == "" || origin == "*" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else {
			reqOrigin := r.Header.Get("Origin")
			for _, allowed := range append(strings.Split(origin, ","), appOrigins...) {
				if strings.TrimSpace(allowed) == reqOrigin {
					w.Header().Set("Access-Control-Allow-Origin", reqOrigin)
					break
				}
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status, body := http.StatusOK, map[string]interface{}{
		"ok":        true,
		"tickHz":    s.world.GetTickHz(),
		"uptimeSec": time.Since(s.startedAt).Seconds(),
	}
	if trouble := s.trouble.Load(); trouble != nil && *trouble != "" {
		status, body["ok"], body["problem"] = http.StatusServiceUnavailable, false, *trouble
	}
	writeJSON(w, status, body)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"shardName":       s.shardName,
		"worldSeed":       s.world.GetSeed(),
		"onlinePlayers":   s.world.GetOnlineCount(),
		"activeSystems":   s.world.GetActiveSystemsCount(),
		"tickHz":          s.world.GetTickHz(),
		"protocolVersion": 1,
		"maxPlayers":      s.maxPlayers,
		"clientVersion":   ClientVersion,
		"oldestClient":    s.minClient,
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	saves := s.world.SaveState()
	half, most, longest := s.beats.read()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"uptime_sec":      time.Since(s.startedAt).Seconds(),
		"online_players":  s.world.GetOnlineCount(),
		"active_systems":  s.world.GetActiveSystemsCount(),
		"ledger_tx_total": s.world.GetLedgerTxTotal(),
		"saves_waiting":   saves.Waiting,
		"saves_failing":   saves.Failing,
		"saves_refused":   saves.Refused,
		"saves_lost":      saves.Lost,
		"beat_ms_p50":     half,
		"beat_ms_p99":     most,
		"beat_ms_max":     longest,
	})
}

func (s *Server) handleGuestAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Callsign      string `json:"callsign"`
		RulesAccepted int    `json:"rulesAccepted"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	cs, err := auth.SanitizeCallsign(body.Callsign)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	// A guest callsign can only be resumed by presenting that player's own token
	if existing, err := s.store.GetPlayerByCallsign(r.Context(), cs); err == nil && existing != nil {
		if existing.PasswordHash != "" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "callsign already registered"})
			return
		}
		if pid, ok := s.signedIn(r); !ok || pid != existing.ID {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "callsign already in use"})
			return
		}
		if s.refuseBanned(w, existing.ID) {
			return
		}
		tok := s.authSvc.IssueToken(existing.ID, existing.Callsign, existing.Epoch, time.Now())
		writeJSON(w, http.StatusCreated, map[string]string{"playerId": existing.ID, "callsign": existing.Callsign, "token": tok})
		return
	}

	if problem := s.world.CallsignProblem(cs); problem != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": problem})
		return
	}
	if s.refuseFull(w) {
		return
	}
	pid, tok, err := s.createPlayer(r.Context(), cs, "", "")
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "callsign unavailable"})
		return
	}
	s.world.AcceptRules(pid, body.RulesAccepted)
	writeJSON(w, http.StatusCreated, map[string]string{"playerId": pid, "callsign": cs, "token": tok})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Callsign      string `json:"callsign"`
		Password      string `json:"password"`
		RulesAccepted int    `json:"rulesAccepted"` // their version, once the player ticked that they accept them
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	cs, err := auth.SanitizeCallsign(body.Callsign)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	pwHash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	code, codeHash := auth.NewRecoveryCode()

	// Upgrade guest if Bearer token matches existing player. The callsign stays the one the guest already has.
	if claims, verr := s.authSvc.VerifyToken(bearer(r)); verr == nil && (strings.EqualFold(claims.Callsign, cs) || strings.EqualFold(s.world.CallsignOf(claims.PlayerID), cs)) {
		if s.refuseBanned(w, claims.PlayerID) {
			return
		}
		// Whoever holds a session of a pilot with a password must not be able to change it.
		rec, err := s.store.GetPlayerByID(r.Context(), claims.PlayerID)
		if err != nil || rec.PasswordHash != "" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "callsign already registered"})
			return
		}
		if tok, err := s.changePassword(r.Context(), rec, pwHash, codeHash); err == nil {
			s.world.AcceptRules(rec.ID, body.RulesAccepted)
			writeJSON(w, http.StatusCreated, map[string]string{"playerId": rec.ID, "callsign": rec.Callsign, "token": tok, "recoveryCode": code})
			return
		}
	}

	if problem := s.world.CallsignProblem(cs); problem != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": problem})
		return
	}
	if s.refuseFull(w) {
		return
	}
	pid, tok, err := s.createPlayer(r.Context(), cs, pwHash, codeHash)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "callsign unavailable"})
		return
	}
	s.world.AcceptRules(pid, body.RulesAccepted)
	writeJSON(w, http.StatusCreated, map[string]string{"playerId": pid, "callsign": cs, "token": tok, "recoveryCode": code})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Callsign string `json:"callsign"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	rec, err := s.store.GetPlayerByCallsign(r.Context(), strings.TrimSpace(body.Callsign))
	if err != nil || !auth.CheckPassword(rec.PasswordHash, body.Password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}
	if s.refuseBanned(w, rec.ID) {
		return
	}
	tok := s.authSvc.IssueToken(rec.ID, rec.Callsign, rec.Epoch, time.Now())
	writeJSON(w, http.StatusOK, map[string]string{"playerId": rec.ID, "callsign": rec.Callsign, "token": tok})
}

// refuseBanned answers a banned player, and returns false for everyone else.
func (s *Server) refuseBanned(w http.ResponseWriter, pid string) bool {
	notice := s.world.BanNotice(pid)
	if notice != "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": notice})
	}
	return notice != ""
}

// handleCallsign lets a pilot whose callsign the operator took away choose another one.
func (s *Server) handleCallsign(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Callsign string `json:"callsign"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	pid, ok := s.signedIn(r)
	if !ok || !s.world.HasPlayer(pid) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in again"})
		return
	}
	if s.refuseBanned(w, pid) {
		return
	}
	cs, err := auth.SanitizeCallsign(body.Callsign)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if problem := s.world.CallsignProblem(cs); problem != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": problem})
		return
	}
	_, err = s.store.GetPlayerByCallsign(r.Context(), cs)
	if err == nil {
		err = sim.ErrCallsignTaken
	} else if errors.Is(err, store.ErrNotFound) {
		err = s.world.ChooseCallsign(pid, cs)
	}
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"playerId": pid, "callsign": cs, "token": s.freshToken(pid)})
}

// handleDeleteAccount erases a pilot for good. An account needs its password, even from a device that
// is signed in. A guest has none, so their token is what proves who they are.
func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Callsign string `json:"callsign"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	rec, err := s.store.GetPlayerByCallsign(r.Context(), strings.TrimSpace(body.Callsign))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete the account: try again later"})
		return
	}
	if err != nil || rec.PasswordHash != "" && !auth.CheckPassword(rec.PasswordHash, body.Password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}
	if rec.PasswordHash == "" {
		if pid, ok := s.signedIn(r); !ok || pid != rec.ID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "guest on another device"})
			return
		}
	}
	if err := s.deleteAccount(r.Context(), rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not delete the account: try again later"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) deleteAccount(ctx context.Context, rec *store.PlayerRecord) error {
	if err := s.world.DeletePlayer(ctx, rec.ID, rec.Callsign); err != nil {
		s.logger.Error("could not delete an account", "player", rec.ID, "err", err)
		return err
	}
	s.logger.Info("deleted an account", "player", rec.ID)
	s.disconnect(rec.ID, closeSignInAgain, "account deleted")
	return nil
}

// disconnect closes everything a player has open, and tells their client why.
func (s *Server) disconnect(pid string, code int, reason string) {
	s.mu.RLock()
	var open []*wsClient
	for c := range s.clients {
		if c.playerID == pid {
			open = append(open, c)
		}
	}
	s.mu.RUnlock()
	for _, c := range open {
		_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, clip(reason)), time.Now().Add(time.Second))
		s.removeClient(c)
	}
}

// closeSignInAgain tells the client its saved login no longer works, so it should ask the player to sign in.
const closeSignInAgain = 4001

// clip shortens a text to what fits into a message that closes a connection.
func clip(text string) string {
	for len(text) > 120 {
		_, n := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-n]
	}
	return text
}

// closeBanned comes with the notice for the player.
const closeBanned = 4003

// closeFull tells the client to wait for a place, and closeUpdate that it is too old for this server.
const (
	closeFull   = 4004
	closeUpdate = 4005
)

const (
	// ClientVersion is what clients of today send as p when they connect. Raise it here and in
	// src/client-view/transport.ts when commands or messages change so that an older client would fail.
	ClientVersion = 2
	// oldestClient is the oldest that can still play. Clients from before there was a version count as 0.
	oldestClient = 2
)

const (
	fullNotice   = "The server is full. Try again in a few minutes, or play offline."
	updateNotice = "Update the game to play online: get the newest app, or load the website again."
)

// SetMaxPlayers limits how many can be online at once. 0 is no limit.
func (s *Server) SetMaxPlayers(n int) { s.maxPlayers = n }

// refuse closes a connection and tells the client why.
func refuse(conn *websocket.Conn, code int, reason string) {
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, clip(reason)), time.Now().Add(time.Second))
	_ = conn.Close()
}

// refuseFull answers someone who wants to start a new pilot on a full server.
func (s *Server) refuseFull(w http.ResponseWriter) bool {
	full := s.world.Full(s.maxPlayers)
	if full {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": fullNotice})
	}
	return full
}

// If the pilot does exist, their save could not be read at start-up. The client must then keep the
// login, which is all a guest has, and try again later.
func (s *Server) rejectLogin(conn *websocket.Conn, pid string) {
	if _, err := s.store.GetPlayerByID(context.Background(), pid); err == nil && !s.world.HasPlayer(pid) {
		refuse(conn, websocket.CloseTryAgainLater, "save unavailable")
		return
	}
	refuse(conn, closeSignInAgain, "sign in again")
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	upgrader := &s.upgrader
	if r.URL.Query().Get("z") == "1" {
		upgrader = &s.zipUpgrader
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(maxMessage)
	client := &wsClient{conn: conn, send: make(chan []byte, 64), done: make(chan struct{}), server: s}

	if version, _ := strconv.Atoi(r.URL.Query().Get("p")); version < s.minClient {
		code := closeUpdate
		if version == 0 { // knows no such code, but shows the reason of this one
			code = closeBanned
		}
		refuse(conn, code, updateNotice)
		return
	}
	from := addressOf(r)
	if !s.enterLobby(from) {
		_ = conn.Close()
		return
	}
	in := s.signInOver(conn, client, r.URL.Query().Get("token"))
	s.leaveLobby(from)
	if !in {
		return
	}

	if notice := s.world.BanNotice(client.playerID); notice != "" {
		refuse(conn, closeBanned, notice)
		return
	}
	client.hasMap = r.URL.Query().Get("map") == strconv.Itoa(universe.MapVersion)
	if r.URL.Query().Get("d") == "1" {
		client.feed = &sim.Feed{PlayerID: client.playerID}
	}
	if !s.world.Enter(client.playerID, s.maxPlayers) {
		refuse(conn, closeFull, fullNotice)
		return
	}
	s.addClient(client)
	if notice := s.world.BanNotice(client.playerID); notice != "" { // it came in this very moment
		s.disconnect(client.playerID, closeBanned, notice)
	}
	if _, epoch, _ := s.world.SignInOf(client.playerID); epoch != client.epoch { // and so did a new password
		s.disconnect(client.playerID, closeSignInAgain, "sign in again")
	}

	go client.writeLoop()
	s.sendWelcome(client)
	client.ready.Store(true)
	client.readLoop()
}

// enterLobby counts connections from one address that have not signed in, and refuses too many.
func (s *Server) enterLobby(from string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lobby[from] >= maxLobby {
		return false
	}
	s.lobby[from]++
	return true
}

func (s *Server) leaveLobby(from string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lobby[from]--; s.lobby[from] <= 0 {
		delete(s.lobby, from)
	}
}

// readMessage limits a message by its real size. The connection's own limit counts it compressed,
// and a few KB can unpack into gigabytes.
func readMessage(conn *websocket.Conn) ([]byte, error) {
	_, r, err := conn.NextReader()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(r, maxMessage+1))
	if err == nil && len(data) > maxMessage {
		err = websocket.ErrReadLimit
	}
	return data, err
}

// signInOver finds out who a connection belongs to, and closes it if that is nobody.
func (s *Server) signInOver(conn *websocket.Conn, client *wsClient, token string) bool {
	if token != "" {
		return s.admit(conn, client, token)
	} else {
		// Wait for first-frame auth envelope
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		data, rerr := readMessage(conn)
		if rerr != nil {
			_ = conn.Close()
			return false
		}
		var env Envelope
		if json.Unmarshal(data, &env) != nil || env.Type != "auth" {
			_ = conn.Close()
			return false
		}
		var payload struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(env.Payload, &payload)
		if !s.admit(conn, client, payload.Token) {
			return false
		}

		_ = conn.SetReadDeadline(time.Time{})
	}
	return true
}

func (s *Server) encodeEnvelope(msgType string, payload interface{}) []byte {
	raw, _ := json.Marshal(payload)
	env := Envelope{
		V: 1, Type: msgType, Seq: s.seqCounter.Add(1),
		TS: time.Now().UnixMilli(), Payload: raw,
	}
	out, _ := json.Marshal(env)
	return out
}

// snapshotJSON encodes a player's snapshot inside the world lock, because it shares live state.
func (s *Server) snapshotJSON(playerID string, includeStatic bool) (json.RawMessage, error) {
	var raw json.RawMessage
	var encErr error
	err := s.world.WithSnapshot(playerID, includeStatic, func(snap *catalog.SimStateSnapshot) {
		raw, encErr = json.Marshal(snap)
	})
	if err != nil {
		return nil, err
	}
	return raw, encErr
}

func (s *Server) sendWelcome(c *wsClient) {
	snap, err := s.snapshotJSON(c.playerID, !c.hasMap)
	if err != nil {
		return
	}
	welcome := map[string]interface{}{
		"protocolVersion": 1,
		"worldSeed":       s.world.GetSeed(),
		"playerId":        c.playerID,
		"callsign":        s.world.CallsignOf(c.playerID),
		"tickHz":          s.world.GetTickHz(),
		"serverTimeMs":    time.Now().UnixMilli(),
		"snapshot":        snap,
	}
	if c.renewed != "" {
		welcome["token"] = c.renewed
	}
	c.enqueue(s.encodeEnvelope("welcome", welcome))
}

func (s *Server) BroadcastSnapshots() {
	s.mu.RLock()
	clients := make([]*wsClient, 0, len(s.clients))
	for c := range s.clients {
		clients = append(clients, c)
	}
	s.mu.RUnlock()

	now := time.Now().UnixMilli()
	tick := s.seqCounter.Load()
	s.world.BeginFrame()
	for _, c := range clients {
		if !c.ready.Load() {
			continue
		}
		if c.feed != nil {
			frame := s.world.EncodeFrame(c.feed)
			if frame == nil {
				continue
			}
			// Written by hand: encoding an envelope checks and copies its payload again.
			msg := make([]byte, 0, len(frame)+80)
			msg = fmt.Appendf(msg, `{"v":1,"type":"delta","seq":%d,"ts":%d,"payload":`, s.seqCounter.Add(1), now)
			msg = append(append(msg, frame...), '}')
			if !c.enqueue(msg) {
				c.feed.Reset()
			}
			continue
		}
		snap, err := s.snapshotJSON(c.playerID, false)
		if err != nil {
			continue
		}
		c.enqueue(s.encodeEnvelope("snapshot", map[string]interface{}{
			"tick": tick, "serverTimeMs": now, "snapshot": snap,
		}))
	}
}

// HandleBroadcast runs with the world lock held: it must not call into s.world.
func (s *Server) HandleBroadcast(ev sim.BroadcastEvent) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw := s.encodeEnvelope(ev.Type, ev.Payload)
	for c := range s.clients {
		if ev.Recipients != nil && !ev.Recipients[c.playerID] || ev.Conn != 0 && ev.Conn != c.number {
			continue
		}
		if !c.enqueue(raw) && ev.Missed != nil {
			ev.Missed()
		}
	}
}

// addClient starts sending a player's updates to a connection. Past maxConnections, their oldest one closes.
func (s *Server) addClient(c *wsClient) {
	s.mu.Lock()
	c.number = s.idCounter.Add(1)
	s.clients[c] = true
	n, oldest := 0, c
	for other := range s.clients {
		if other.playerID == c.playerID {
			n++
			if other.number < oldest.number {
				oldest = other
			}
		}
	}
	s.mu.Unlock()
	if n > maxConnections {
		s.removeClient(oldest)
	}
}

func (s *Server) removeClient(c *wsClient) {
	if c.closed.Swap(true) {
		return
	}
	s.mu.Lock()
	delete(s.clients, c)
	s.mu.Unlock()
	close(c.done)
	_ = c.conn.Close()
	s.world.SetPlayerOnline(c.playerID, false)
}

// enqueue reports whether the message will be sent. A client that falls behind misses some.
func (c *wsClient) enqueue(data []byte) bool {
	if c.closed.Load() {
		return false
	}
	select {
	case c.send <- data:
		return true
	default:
		return false
	}
}

func (c *wsClient) writeLoop() {
	defer c.server.removeClient(c)
	ping := time.NewTicker(idleTimeout / 3)
	defer ping.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ping.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				return
			}
		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}
}

func (c *wsClient) readLoop() {
	defer c.server.world.CloseView(c.playerID, c.number)
	defer c.server.removeClient(c)
	heard := func(string) error { return c.conn.SetReadDeadline(time.Now().Add(idleTimeout)) }
	c.conn.SetPongHandler(heard)
	_ = heard("")
	for {
		data, err := readMessage(c.conn)
		if err != nil {
			return
		}
		_ = heard("")
		if !c.server.limiter.Allow(c.playerID) {
			c.enqueue(c.server.encodeEnvelope("cmd_error", map[string]interface{}{
				"code": "RATE_LIMITED", "message": "Too many commands per second.",
			}))
			continue
		}
		var env Envelope
		if json.Unmarshal(data, &env) != nil || env.V != 1 {
			continue
		}
		switch env.Type {
		case "ping":
			var p struct {
				ClientTimeMs int64 `json:"clientTimeMs"`
			}
			_ = json.Unmarshal(env.Payload, &p)
			c.enqueue(c.server.encodeEnvelope("pong", map[string]int64{
				"clientTimeMs": p.ClientTimeMs, "serverTimeMs": time.Now().UnixMilli(),
			}))
		case "cmd":
			var p struct {
				ClientSeq int64           `json:"clientSeq"`
				Command   json.RawMessage `json:"command"`
			}
			if json.Unmarshal(env.Payload, &p) != nil {
				continue
			}
			if cerr := c.server.world.DispatchFrom(c.playerID, c.number, p.Command); cerr != nil {
				c.enqueue(c.server.encodeEnvelope("cmd_error", map[string]interface{}{
					"clientSeq": p.ClientSeq, "code": cerr.Code, "message": cerr.Message,
				}))
			}
		case "query":
			var q struct {
				Topic    string `json:"topic"`
				SystemID string `json:"systemId"`
			}
			_ = json.Unmarshal(env.Payload, &q)
			var res json.RawMessage
			err := c.server.world.WithSnapshot(c.playerID, false, func(snap *catalog.SimStateSnapshot) {
				var data interface{}
				switch q.Topic {
				case "market_orders":
					data = snap.Orders
				case "contracts":
					data = snap.Multiplayer.Contracts
				case "discoveries":
					data = snap.Multiplayer.Discoveries
				case "bpcs":
					data = snap.Multiplayer.BPCs
				}
				res, _ = json.Marshal(data)
			})
			if err != nil {
				continue
			}
			c.enqueue(c.server.encodeEnvelope("query_result", map[string]interface{}{
				"topic": q.Topic, "data": res,
			}))
		}
	}
}

// maxCatchUp is the most steps the world takes between two updates to players.
const maxCatchUp = 5

func (s *Server) StartTickLoop(ctx context.Context) {
	hz := s.world.GetTickHz()
	interval := time.Second / time.Duration(hz)
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		dt := interval.Seconds()
		next := time.Now().Add(interval)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				from := time.Now()
				// The ticker skips beats when the server is busy. Extra steps keep game time right,
				// up to a limit that lets an overloaded server recover.
				for n := 0; n < maxCatchUp && !time.Now().Before(next.Add(-interval/2)); n++ {
					s.world.Step(dt)
					next = next.Add(interval)
				}
				if behind := time.Since(next); behind > interval {
					next = time.Now()
				}
				s.BroadcastSnapshots()
				s.beats.add(time.Since(from))
				s.updates.Add(1)
				s.updatedAt.Store(time.Now().UnixNano())
			}
		}
	}()
}
