package sim

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	chatDays       = 30 // how long messages and reports are kept
	maxBlocked     = 200
	reportBurst    = 5 // reports in a row, then one every reportEverySec
	reportEverySec = 60.0
	// MaxMuteHours is a year.
	MaxMuteHours = 24 * 365
	// Forever is for bans that do not end.
	Forever      = -1
	foreverMs    = math.MaxInt64
	maxBanReason = 60 // so that the whole notice fits into the message that closes a connection
)

var (
	reportReasons     = []string{"abuse", "spam", "other", store.ReasonDanger}
	ErrInvalidMute    = fmt.Errorf("hours must be between 1 and %d", MaxMuteHours)
	ErrReportNotFound = errors.New("no report has that ID: run reports to see them")
	ErrCallsignTaken  = errors.New("callsign unavailable")
	errNoAnswer       = errors.New("the database does not answer")
	ErrChatNotFound   = errors.New("no message with that ID is shown to players any more")
)

func hoursLeft(ms int64) string {
	if h := int64(math.Ceil(float64(ms) / 3_600_000)); h > 1 {
		return fmt.Sprintf("%d hours", h)
	}
	return "hour"
}

// blocks reports whether a player has blocked another.
func (ps *PlayerSession) blocks(id string) bool {
	return slices.ContainsFunc(ps.Blocked, func(b catalog.BlockedPilot) bool { return b.PlayerID == id })
}

// reportChatLocked files a complaint about a message the player can read, for the operator.
func (w *World) reportChatLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage, now int64) *CmdError {
	var c struct {
		MessageID string `json:"messageId"`
		Reason    string `json:"reason"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid report."}
	}
	m, ok := w.partyMessageLocked(ps, c.MessageID)
	if !ok {
		i := slices.IndexFunc(w.chat, func(m catalog.ChatMessage) bool {
			return m.ID == c.MessageID && (m.Channel == "global" || m.SystemID == ps.CurrentSystemID) && !w.hiddenLocked(m.ID)
		})
		if i < 0 {
			return &CmdError{Code: "NOT_FOUND", Message: "That message is gone."}
		}
		m = w.chat[i]
	}
	return w.fileReportLocked(ctx, ps, store.Report{
		Kind: store.ReportChat, TargetID: m.ID, MessageID: m.ID, Channel: m.Channel, Text: m.Text, SentAtMs: m.TS,
		ReportedID: m.FromPlayerID, ReportedCallsign: m.FromCallsign, Reason: c.Reason, CreatedAtMs: now,
	})
}

// reportNameLocked files a complaint about what a player called a station, a contract or themselves.
func (w *World) reportNameLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage, now int64) *CmdError {
	var c struct {
		Kind   string `json:"kind"`
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid report."}
	}
	r := store.Report{Kind: c.Kind, TargetID: c.ID, Reason: c.Reason, CreatedAtMs: now, SentAtMs: now}
	switch c.Kind {
	case store.ReportStation:
		for i := range w.sharedStructures {
			if st := &w.sharedStructures[i]; st.ID == c.ID && w.mayUseLocked(st, ps.ID) && !isNPC(st.OwnerID) {
				r.Text, r.ReportedID, r.ReportedCallsign = st.Name, st.OwnerID, st.OwnerCallsign
			}
		}
	case store.ReportContract:
		for i := range w.contracts {
			if ct := &w.contracts[i]; ct.ID == c.ID {
				r.Text, r.SentAtMs, r.ReportedID, r.ReportedCallsign = ct.Title, ct.CreatedAtMs, ct.IssuerID, ct.IssuerCallsign
			}
		}
	case store.ReportPilot:
		if other := w.players[c.ID]; other != nil {
			r.Text, r.ReportedID, r.ReportedCallsign = other.Callsign, other.ID, other.Callsign
		}
	}
	if r.ReportedID == "" {
		return &CmdError{Code: "NOT_FOUND", Message: "There is nothing to report there any more."}
	}
	// Another name can be reported again, and the same one cannot.
	sum := sha256.Sum256([]byte(r.Text))
	r.MessageID = fmt.Sprintf("%s:%s:%x", r.Kind, r.TargetID, sum[:8])
	return w.fileReportLocked(ctx, ps, r)
}

func (w *World) fileReportLocked(ctx context.Context, ps *PlayerSession, r store.Report) *CmdError {
	if !slices.Contains(reportReasons, r.Reason) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid report."}
	}
	if r.ReportedID == ps.ID {
		return &CmdError{Code: "INVALID_INPUT", Message: "You cannot report yourself."}
	}
	free := math.Max(ps.reportFreeAt, w.simTime)
	if free > w.simTime+(reportBurst-1)*reportEverySec {
		return &CmdError{Code: "RATE_LIMITED", Message: "You are reporting too fast. Wait a minute."}
	}
	ps.reportFreeAt = free + reportEverySec
	r.ID, r.ReporterID, r.ReporterCallsign = w.genID("report"), ps.ID, ps.Callsign
	if w.store != nil {
		w.saved("report", w.store.SaveReport(ctx, r))
	}
	slog.Info("a player reported something: see reports", "kind", r.Kind, "id", r.ID)
	w.noteReportLocked(r)
	hidden := r.Kind == store.ReportChat && w.hiddenLocked(r.TargetID)
	if author := w.players[r.ReportedID]; hidden && author != nil {
		w.noticeLocked(author, "warn", fmt.Sprintf("Your chat message %q is hidden until we look at it, because of a report. The game did this by itself.", r.Text))
	}
	said := "Report sent. "
	if hidden {
		said += "The message is hidden until we look at it. "
	}
	said += "Chat will tell you what came of it."
	if r.Reason == store.ReasonDanger {
		said += " If someone is in danger now, call 112 or your local emergency number."
	}
	w.pushEvent(ps, "success", said)
	return nil
}

// mayWriteLocked says why a player may not write or name something, or returns nil.
func (w *World) mayWriteLocked(ps *PlayerSession, text string, use TextUse) *CmdError {
	if w.solo {
		return nil
	}
	if ps.Guest {
		return &CmdError{Code: "FORBIDDEN", Message: "Guests can read, but not write. Open settings and set a password first."}
	}
	if !ps.acceptedRules() {
		return &CmdError{Code: "FORBIDDEN", Message: "Read and accept the rules first. Open Chat to see them, or update the game."}
	}
	if w.textRule != nil {
		if problem := w.textRule(text, use); problem != "" {
			return &CmdError{Code: "FORBIDDEN", Message: problem}
		}
	}
	return nil
}

// mayNameLocked reports whether a player may give names. For others the game picks a plain one.
func (w *World) mayNameLocked(ps *PlayerSession) bool {
	return w.solo || !ps.Guest && ps.acceptedRules()
}

func (ps *PlayerSession) acceptedRules() bool {
	return ps.ConductVersion >= catalog.Rules.ConductVersion
}

// AcceptRules records that a player is 13 or older and accepts the rules of conduct. It ignores a
// version that is not the one in force.
func (w *World) AcceptRules(id string, version int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if ps := w.players[id]; ps != nil && w.acceptRulesLocked(ps, version) {
		w.savePlayerLocked(context.Background(), ps)
		ps.commands++
	}
}

func (w *World) acceptRulesLocked(ps *PlayerSession, version int) bool {
	if version != catalog.Rules.ConductVersion {
		return false
	}
	ps.ConductVersion, ps.ConductAtMs = version, w.now().UnixMilli()
	return true
}

// TextUse is what a text is for.
type TextUse int

const (
	TextChat TextUse = iota
	TextName
	TextCallsign
)

// SetTextRule sets what decides whether players may write a text. It returns why not, or "".
func (w *World) SetTextRule(rule func(text string, use TextUse) string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.textRule = rule
}

// CallsignProblem says why nobody may take a callsign, or returns "".
func (w *World) CallsignProblem(callsign string) string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.textRule == nil {
		return ""
	}
	return w.textRule(callsign, TextCallsign)
}

// SetSignIn records whether a player has no password, and how many they have had. Guests write and
// name nothing that others see.
func (w *World) SetSignIn(id string, guest bool, epoch int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if ps := w.players[id]; ps != nil {
		ps.Guest, ps.SignInEpoch = guest, epoch
		ps.commands++ // so that they hear at once
	}
}

// SignInOf returns what SetSignIn recorded, and whether this world knows the player.
func (w *World) SignInOf(id string) (guest bool, epoch int, known bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	ps := w.players[id]
	if ps == nil {
		return false, 0, false
	}
	return ps.Guest, ps.SignInEpoch, true
}

// plainName is what something is called when its owner may not name it, or named it badly.
func plainName(id string) string { return fmt.Sprintf("Station %d", 1000+hashShipID(id)%9000) }

func plainTitle(kind string) string {
	if kind == "haul" {
		kind = "supply" // as players know it
	}
	return strings.ToUpper(kind) + " Contract"
}

func (w *World) blockPlayerLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		PlayerID string `json:"playerId"`
		On       bool   `json:"on"`
	}
	if json.Unmarshal(raw, &c) != nil || c.PlayerID == ps.ID {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid pilot to block."}
	}
	if !c.On {
		ps.Blocked = slices.DeleteFunc(ps.Blocked, func(b catalog.BlockedPilot) bool { return b.PlayerID == c.PlayerID })
		return nil
	}
	other := w.players[c.PlayerID]
	if other == nil {
		return &CmdError{Code: "NOT_FOUND", Message: "That pilot no longer exists."}
	}
	if ps.blocks(other.ID) {
		return nil
	}
	if len(ps.Blocked) >= maxBlocked {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can block %d pilots. Unblock one first.", maxBlocked)}
	}
	ps.Blocked = append(ps.Blocked, catalog.BlockedPilot{PlayerID: other.ID, Callsign: other.Callsign})
	w.blockFriendLocked(context.Background(), ps, other)
	w.blockPartyLocked(ps, other)
	ps.Player.Invited = slices.DeleteFunc(slices.Clone(ps.Player.Invited), func(id string) bool { return id == other.ID })
	return nil
}

// Reports returns those of the last chatDays days, newest first.
func (w *World) Reports(ctx context.Context) ([]store.Report, error) {
	if w.store == nil {
		return nil, nil
	}
	w.WaitForSaves()
	return w.savedReports(ctx)
}

func (w *World) savedReports(ctx context.Context) ([]store.Report, error) {
	all, err := w.store.LoadReports(ctx)
	oldest := w.now().AddDate(0, 0, -chatDays).UnixMilli()
	return slices.DeleteFunc(all, func(r store.Report) bool { return r.CreatedAtMs < oldest }), err
}

// OpenReports returns those that the operator has not dealt with. Unlike Reports, it does not wait
// for what is still being saved, or for the world.
func (w *World) OpenReports(ctx context.Context) ([]store.Report, error) {
	if w.store == nil {
		return nil, nil
	}
	all, err := w.savedReports(ctx)
	return slices.DeleteFunc(all, func(r store.Report) bool { return r.ClosedAtMs > 0 }), err
}

// reportKey is what a report is about.
type reportKey struct{ kind, targetID string }

// openReport holds the reports about one thing that the operator has not dealt with.
type openReport struct {
	reporters []string // who waits for an answer
	danger    []string // those of them who say that it cannot wait
	authorID  string
	atMs      int64 // when the newest was made
}

const (
	hideReporters  = 3 // pilots who must report a message before it hides, unless it is about danger
	pauseMessages  = 3 // hidden messages of one pilot before they cannot write
	pauseReporters = 2 // pilots who must have reported those, so that nobody can silence another alone
	// PromiseHours is how soon players are told that reports are looked at. See rules.html.
	PromiseHours = 72
)

func (w *World) noteReportLocked(r store.Report) {
	k := reportKey{r.Kind, r.TargetID}
	o := w.openReports[k]
	if o == nil {
		o = &openReport{authorID: r.ReportedID}
		w.openReports[k] = o
	}
	o.reporters, o.atMs = appendNew(o.reporters, r.ReporterID), max(o.atMs, r.CreatedAtMs)
	if r.Reason == store.ReasonDanger {
		o.danger = appendNew(o.danger, r.ReporterID)
	}
}

// countingLocked leaves out guests, as anyone can make many.
func (w *World) countingLocked(ids []string) (n int) {
	for _, id := range ids {
		if ps := w.players[id]; ps != nil && !ps.Guest {
			n++
		}
	}
	return n
}

// hiddenLocked reports whether a chat message is kept from everyone until the operator looks at it.
func (w *World) hiddenLocked(id string) bool {
	o := w.openReports[reportKey{store.ReportChat, id}]
	return o != nil && !w.cleared[id] && (w.countingLocked(o.danger) > 0 || w.countingLocked(o.reporters) >= hideReporters)
}

// pausedLocked reports whether so much of what a pilot wrote is hidden that they cannot write more.
// It ends when the operator looks, and at the latest when they have promised to.
func (w *World) pausedLocked(ps *PlayerSession, now int64) bool {
	messages, reporters := 0, []string{}
	for k, o := range w.openReports {
		if k.kind == store.ReportChat && o.authorID == ps.ID && now-o.atMs < PromiseHours*3_600_000 && w.hiddenLocked(k.targetID) {
			messages++
			for _, id := range o.reporters {
				reporters = appendNew(reporters, id)
			}
		}
	}
	return messages >= pauseMessages && w.countingLocked(reporters) >= pauseReporters
}

func appendNew(ids []string, id string) []string {
	if slices.Contains(ids, id) {
		return ids
	}
	return append(ids, id)
}

// loadOpenReports finds out who waits for an answer, and what the operator has looked at.
func (w *World) loadOpenReports(ctx context.Context) error {
	all, err := w.savedReports(ctx)
	for _, r := range all {
		if r.ClosedAtMs == 0 {
			w.noteReportLocked(r)
		} else if r.Kind == store.ReportChat {
			w.cleared[r.TargetID] = true
		}
	}
	return err
}

const (
	maxNotices   = 10
	maxWhy       = 200 // letters in the reason an operator gives
	outcomeTaken = "We looked at it and took it away. Thank you."
	outcomeStays = "We looked at it and left it as it is. Thank you for telling us."
)

// noticeLocked keeps a message from the operator for a player, until they have read it.
func (w *World) noticeLocked(ps *PlayerSession, severity, text string) {
	atMs := w.now().UnixMilli()
	if n := len(ps.Notices); n > 0 {
		atMs = max(atMs, ps.Notices[n-1].AtMs+1) // so that each has its own
	}
	ps.Notices = append(ps.Notices, catalog.Notice{AtMs: atMs, Text: text})
	if len(ps.Notices) > maxNotices {
		ps.Notices = slices.Delete(ps.Notices, 0, len(ps.Notices)-maxNotices)
	}
	w.pushEvent(ps, severity, text)
	w.savePlayerLocked(context.Background(), ps)
	ps.commands++
}

// dismissNoticesLocked forgets those a player has read.
func (ps *PlayerSession) dismissNoticesLocked(throughMs int64) {
	ps.Notices = slices.DeleteFunc(ps.Notices, func(n catalog.Notice) bool { return n.AtMs <= throughMs })
}

// why puts the operator's reason into words for the player it concerns.
func why(reason string) (string, error) {
	if reason = strings.TrimSpace(reason); reason == "" {
		return " because it broke the rules.", nil
	}
	if utf8.RuneCountInString(reason) > maxWhy {
		return "", fmt.Errorf("a reason has up to %d characters", maxWhy)
	}
	return ". Reason: " + reason, nil
}

// closeReportsLocked also tells those who reported it what came of it.
func (w *World) closeReportsLocked(kind, targetID, outcome string) {
	k := reportKey{kind, targetID}
	what := map[string]string{store.ReportChat: "chat message", store.ReportStation: "station's name", store.ReportContract: "contract's title", store.ReportPilot: "callsign"}[kind]
	var waiting []string
	if o := w.openReports[k]; o != nil {
		waiting = o.reporters
	}
	for _, id := range waiting {
		if ps := w.players[id]; ps != nil {
			w.noticeLocked(ps, "info", "You reported a "+what+". "+outcome)
		}
	}
	delete(w.openReports, k)
	if w.store != nil {
		w.saved("closed reports", w.store.CloseReports(context.Background(), kind, targetID, w.now().UnixMilli()))
	}
}

// CloseReport marks a report as dealt with, and all others about the same thing.
func (w *World) CloseReport(ctx context.Context, id string) (string, error) {
	all, err := w.Reports(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(all, func(r store.Report) bool { return r.ID == id })
	if i < 0 {
		return "", ErrReportNotFound
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	r := all[i]
	hidden := r.Kind == store.ReportChat && w.hiddenLocked(r.TargetID)
	w.closeReportsLocked(r.Kind, r.TargetID, outcomeStays)
	if r.Kind == store.ReportChat {
		w.cleared[r.TargetID] = true
	}
	if author := w.players[r.ReportedID]; hidden && author != nil {
		w.noticeLocked(author, "info", fmt.Sprintf("We looked at your chat message %q. Everyone can read it again.", r.Text))
	}
	return "Closed the reports about what " + all[i].ReportedCallsign + " wrote", nil
}

// PruneChat deletes messages and reports that are too old to keep.
func (w *World) PruneChat(ctx context.Context) error {
	oldest := w.now().AddDate(0, 0, -chatDays).UnixMilli()
	w.mu.Lock()
	w.chat = slices.DeleteFunc(w.chat, func(m catalog.ChatMessage) bool { return m.TS < oldest })
	for _, ps := range w.players {
		if len(ps.Notices) > 0 && ps.Notices[0].AtMs < oldest {
			ps.dismissNoticesLocked(oldest)
			w.savePlayerLocked(ctx, ps)
		}
	}
	w.mu.Unlock()
	if w.store == nil {
		return nil
	}
	return w.store.PruneChat(ctx, oldest)
}

const chatClosedKey = "chatClosed"

// SetChat opens or closes chat for everyone.
func (w *World) SetChat(open bool) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.chatClosed = !open
	if w.store != nil {
		w.saved("chat switch", w.store.SaveWorldState(context.Background(), chatClosedKey, strconv.FormatBool(!open)))
	}
	for _, ps := range w.players {
		ps.commands++
	}
	if open {
		return "Chat is open"
	}
	return "Chat is closed for everyone. They can still read it"
}

// RenameStation gives a player's station another name, or a plain one if name is "".
func (w *World) RenameStation(id, name, reason string) (string, error) {
	because, err := why(reason)
	if err != nil {
		return "", err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = plainName(id)
	}
	if utf8.RuneCountInString(name) > maxStructureName {
		return "", fmt.Errorf("a station's name has up to %d characters", maxStructureName)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.ID != id || isNPC(st.OwnerID) {
			continue
		}
		was := st.Name
		st.Name = name
		w.saveStationLocked(st)
		if ps := w.players[st.OwnerID]; ps != nil {
			w.noticeLocked(ps, "warn", fmt.Sprintf("We changed the name of your station %q to %q%s", was, name, because))
		}
		w.closeReportsLocked(store.ReportStation, id, outcomeTaken)
		return st.OwnerCallsign + "'s station is now called " + name, nil
	}
	return "", errors.New("no player has a station with that ID")
}

// RenameContract gives a contract the title it would have had without one.
func (w *World) RenameContract(id, reason string) (string, error) {
	because, err := why(reason)
	if err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := range w.contracts {
		ct := &w.contracts[i]
		if ct.ID != id {
			continue
		}
		if ct.Kind == "move" {
			return "", errors.New("the game made that title, not the player")
		}
		was := ct.Title
		ct.Title = plainTitle(ct.Kind)
		w.saveContractLocked(context.Background(), ct)
		if ps := w.players[ct.IssuerID]; ps != nil {
			w.noticeLocked(ps, "warn", fmt.Sprintf("We removed the title of your contract %q%s", was, because))
		}
		w.closeReportsLocked(store.ReportContract, id, outcomeTaken)
		return ct.IssuerCallsign + "'s contract is now called " + ct.Title, nil
	}
	return "", errors.New("no contract has that ID any more")
}

// RenamePilot takes a callsign away. The player gets a plain one and may choose another once. Until
// then they can also sign in with the old one, which is all they may know.
func (w *World) RenamePilot(callsign, reason string) (string, error) {
	because, err := why(reason)
	if err != nil {
		return "", err
	}
	w.mu.Lock()
	ps := w.playerNamedLocked(callsign)
	if ps == nil {
		w.mu.Unlock()
		return "", ErrPlayerNotFound
	}
	to := ""
	for n := 1000 + hashShipID(ps.ID)%9000; to == "" || w.playerNamedLocked(to) != nil; n++ {
		to = fmt.Sprintf("Pilot-%d", n)
	}
	from := ps.Callsign
	if err := w.renameLocked(ps, to, from); err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.noticeLocked(ps, "warn", fmt.Sprintf("We took away your callsign %q%s You are now %s, and can choose another one in settings.", from, strings.TrimRight(because, ".")+".", to))
	w.closeReportsLocked(store.ReportPilot, ps.ID, outcomeTaken)
	return from + " is now called " + to + ", and can choose another callsign once", nil
}

// ChooseCallsign lets a player replace the plain callsign that RenamePilot gave them.
func (w *World) ChooseCallsign(id, callsign string) error {
	w.mu.Lock()
	ps := w.players[id]
	switch {
	case ps == nil:
		w.mu.Unlock()
		return ErrPlayerNotFound
	case !ps.MustRename:
		w.mu.Unlock()
		return errors.New("your callsign cannot be changed")
	case w.playerNamedLocked(callsign) != nil:
		w.mu.Unlock()
		return ErrCallsignTaken
	}
	return w.renameLocked(ps, callsign, "")
}

// renameLocked is called with the lock held, and lets go of it to wait for the database. The new name
// must be free. With formerly, the player may choose another name later.
func (w *World) renameLocked(ps *PlayerSession, to, formerly string) error {
	ctx, from, could := context.Background(), ps.Callsign, ps.MustRename
	change := func(from, to string, may bool) {
		ps.Callsign, ps.MustRename = to, may
		w.replaceCallsignLocked(ctx, ps, from, to)
	}
	change(from, to, formerly != "")
	w.savePlayerLocked(ctx, ps)
	ps.commands++
	if w.store == nil {
		w.mu.Unlock()
		return nil
	}
	saved, result := w.store.RenamePlayerSoon(ps.ID, from, to, formerly), make(chan error, 1)
	w.mu.Unlock()
	go func() {
		err := <-saved
		if err != nil { // most likely someone took the name in the same moment
			w.mu.Lock()
			change(to, from, could)
			w.savePlayerLocked(ctx, ps)
			w.mu.Unlock()
			err = ErrCallsignTaken
		}
		result <- err
	}()
	select {
	case err := <-result:
		return err
	case <-time.After(20 * time.Second): // it still happens once the database is back
		return errNoAnswer
	}
}

// replaceCallsignLocked changes a player's callsign wherever the world shows it, except in the rows
// that store.RenamePlayer and store.DeletePlayer change by themselves in the database.
func (w *World) replaceCallsignLocked(ctx context.Context, ps *PlayerSession, from, to string) {
	id := ps.ID
	for sysID, d := range w.discoveries {
		if d.FirstChartedBy == from {
			d.FirstChartedBy = to
			w.discoveries[sysID] = d
		}
	}
	helped := false
	for _, r := range w.landmarkState.Relays {
		for i := range r.Helpers {
			if h := &r.Helpers[i]; h.ID == id {
				h.Name, helped = to, true
			}
		}
	}
	if helped {
		w.saveLandmarksLocked()
	}
	w.renameSkyLocked(id, id, to)
	w.renameProjectHelperLocked(id, id, to)
	w.renameYardHelperLocked(id, id, to)
	for _, t := range w.towns {
		for i := range t.Founders {
			for j := range t.Founders[i].By {
				if f := &t.Founders[i].By[j]; f.ID == id {
					f.Name, w.townsDirty = to, true
				}
			}
		}
	}
	w.saveTownsLocked()
	for sysID, inst := range w.systems {
		renamed := false
		for i := range inst.State.Wrecks {
			if wr := &inst.State.Wrecks[i]; wr.Name == playerWreckName(from) {
				wr.Name, renamed = playerWreckName(to), true
			}
		}
		if renamed {
			w.saveSystemDeltaLocked(ctx, sysID)
		}
	}
	for i := range w.chat {
		if w.chat[i].FromPlayerID == id {
			w.chat[i].FromCallsign = to
		}
	}
	for _, g := range w.parties {
		for i := range g.chat {
			if g.chat[i].FromPlayerID == id {
				g.chat[i].FromCallsign = to
			}
		}
	}
	for i := range w.orders {
		if w.orders[i].OwnerID == id {
			w.orders[i].OwnerCallsign = to
			w.offersChanged = true
		}
	}
	for i := range w.contracts {
		ct := &w.contracts[i]
		if ct.IssuerID == id {
			ct.IssuerCallsign = to
		}
		if ct.AssigneeID != nil && *ct.AssigneeID == id {
			ct.AssigneeCallsign = &to
		}
	}
	for i := range w.sharedStructures {
		if w.sharedStructures[i].OwnerID == id {
			w.sharedStructures[i].OwnerCallsign = to
		}
	}
	for i := range w.bpcs[id] {
		w.bpcs[id][i].CreatorCallsign = to
	}
	for _, other := range w.players {
		for i := range other.Blocked {
			if b := &other.Blocked[i]; b.PlayerID == id {
				b.Callsign = to
				w.savePlayerLocked(ctx, other)
			}
		}
	}
}

// Ban keeps a player out of the game for some hours, or until 0 lets them back in. With Forever it
// does not end. It returns the player's ID, so that their connections can be closed.
func (w *World) Ban(callsign string, hours int, reason string) (id, result string, err error) {
	reason = strings.TrimSpace(reason)
	switch {
	case hours != Forever && (hours < 0 || hours > MaxMuteHours):
		return "", "", ErrInvalidMute
	case utf8.RuneCountInString(reason) > maxBanReason:
		return "", "", fmt.Errorf("a reason has up to %d characters", maxBanReason)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.playerNamedLocked(callsign)
	if ps == nil {
		return "", "", ErrPlayerNotFound
	}
	ps.BannedUntilMs, ps.BanReason = 0, ""
	switch {
	case hours == Forever:
		ps.BannedUntilMs, ps.BanReason = foreverMs, reason
		result = ps.Callsign + " is banned for good"
	case hours > 0:
		ps.BannedUntilMs, ps.BanReason = w.now().Add(time.Duration(hours)*time.Hour).UnixMilli(), reason
		result = fmt.Sprintf("%s is banned for %s", ps.Callsign, plainHours(hours))
	default:
		result = ps.Callsign + " can play again"
	}
	w.savePlayerLocked(context.Background(), ps)
	return ps.ID, result, nil
}

// BanNotice tells a banned player for how long and why, or is "" for everyone else.
func (w *World) BanNotice(id string) string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	ps := w.players[id]
	if ps == nil {
		return ""
	}
	left := ps.BannedUntilMs - w.now().UnixMilli()
	if left <= 0 {
		return ""
	}
	notice := "This pilot is banned"
	if ps.BannedUntilMs != foreverMs {
		notice += " for another " + hoursLeft(left)
	}
	if notice += "."; ps.BanReason != "" {
		notice += " Reason: " + ps.BanReason
	}
	return notice
}

// CallsignOf returns a player's callsign now, which can differ from the one in their login.
func (w *World) CallsignOf(id string) string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if ps := w.players[id]; ps != nil {
		return ps.Callsign
	}
	return ""
}

// Mute keeps a player out of chat for some hours. 0 lets them back in.
func (w *World) Mute(callsign string, hours int, reason string) (string, error) {
	because, err := why(reason)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(reason) == "" {
		because = " because of what you wrote."
	}
	if hours < 0 || hours > MaxMuteHours {
		return "", ErrInvalidMute
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.playerNamedLocked(callsign)
	if ps == nil {
		return "", ErrPlayerNotFound
	}
	result := ps.Callsign + " can chat again"
	ps.MutedUntilMs = 0
	if hours > 0 {
		ps.MutedUntilMs = w.now().Add(time.Duration(hours) * time.Hour).UnixMilli()
		result = fmt.Sprintf("%s cannot chat for %s", ps.Callsign, plainHours(hours))
		w.noticeLocked(ps, "warn", "You cannot write in chat for "+plainHours(hours)+because)
	} else {
		w.noticeLocked(ps, "info", "You can write in chat again.")
	}
	w.savePlayerLocked(context.Background(), ps)
	return result, nil
}

func plainHours(n int) string {
	if n == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", n)
}

// RemoveChat takes a message away from everyone. Reports keep their copy of it.
func (w *World) RemoveChat(id, reason string) (string, error) {
	because, err := why(reason)
	if err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	lists := []*[]catalog.ChatMessage{&w.chat}
	for _, g := range w.parties {
		lists = append(lists, &g.chat)
	}
	var m catalog.ChatMessage
	for _, list := range lists {
		if i := slices.IndexFunc(*list, func(m catalog.ChatMessage) bool { return m.ID == id }); i >= 0 {
			m = (*list)[i]
			*list = slices.Delete(*list, i, i+1)
		}
	}
	if m.ID == "" {
		return "", ErrChatNotFound
	}
	if w.store != nil {
		w.saved("chat removal", w.store.DeleteChat(context.Background(), id))
	}
	if ps := w.players[m.FromPlayerID]; ps != nil {
		w.noticeLocked(ps, "warn", fmt.Sprintf("We removed your chat message %q%s", m.Text, because))
	}
	w.closeReportsLocked(store.ReportChat, id, outcomeTaken)
	return "Removed the message from " + m.FromCallsign, nil
}

// DeletePlayer erases a player for good and returns once that is in the database. Their open
// business with others is settled first, as if they had cancelled it. Their stations pass to
// the Free Settlers. If the database fails, it can be called again.
func (w *World) DeletePlayer(ctx context.Context, id, callsign string) error {
	w.mu.Lock()
	w.settleDeletedLocked(ctx, id, callsign)
	var result <-chan error
	if w.store != nil {
		result = w.store.DeletePlayerSoon(id, callsign)
	}
	w.mu.Unlock()
	if result == nil {
		return nil
	}
	select {
	case err := <-result:
		return err
	case <-time.After(20 * time.Second): // it still happens once the database is back
		return errNoAnswer
	}
}

func (w *World) settleDeletedLocked(ctx context.Context, id, callsign string) {
	ps := w.players[id]
	if ps == nil { // their save could not be read, or deleting them failed before
		ps = w.newDefaultSession(id, callsign)
		ps.Player.Credits = 0
		w.players[id] = ps
	}
	for i := len(w.orders) - 1; i >= 0; i-- {
		if w.orders[i].OwnerID == id {
			w.closeOrderLocked(ctx, i)
		}
	}
	w.expireHaulsLocked(ctx)
	for _, ct := range slices.Clone(w.contracts) {
		if ct.Kind == "move" {
			w.leaveMoveLocked(ctx, id, ct.ID)
		} else if ct.IssuerID == id || ct.AssigneeID != nil && *ct.AssigneeID == id {
			raw, _ := json.Marshal(map[string]string{"contractId": ct.ID})
			w.cancelContractLocked(ctx, ps, raw)
		}
	}
	w.recordLedger(ctx, "account_deleted", moveEntries("player:"+id, "npc:deleted", "credits", ps.Player.Credits))
	if ps.CareFund > 0 {
		w.recordLedger(ctx, "account_deleted", moveEntries(careEscrow, "npc:deleted", "credits", ps.CareFund))
	}

	w.dropRaidLocked(ps)
	w.forgetProjectHelperLocked(id)
	w.forgetSkyLocked(id)
	w.renameYardHelperLocked(id, "", store.FormerPilot)
	w.releaseHoldingsLocked(id)
	w.forgetFormerLocked(id)
	for _, o := range w.openReports {
		isGone := func(reporter string) bool { return reporter == id }
		o.reporters, o.danger = slices.DeleteFunc(o.reporters, isGone), slices.DeleteFunc(o.danger, isGone)
	}
	w.replaceCallsignLocked(ctx, ps, callsign, store.FormerPilot)
	helped := false
	for _, r := range w.landmarkState.Relays {
		for i := range r.Helpers {
			if h := &r.Helpers[i]; h.ID == id {
				h.ID, helped = "", true
			}
		}
	}
	if helped {
		w.saveLandmarksLocked()
	}
	w.chat = slices.DeleteFunc(w.chat, func(m catalog.ChatMessage) bool { return m.FromPlayerID == id })
	delete(w.bpcs, id)
	w.unsettleLocked(ps)
	w.forgetFriendLocked(ctx, id)
	w.forgetPartyLocked(ps)
	delete(w.players, id)
	w.fleetsSeen = nil
	for _, other := range w.players {
		if other.blocks(id) {
			other.Blocked = slices.DeleteFunc(other.Blocked, func(b catalog.BlockedPilot) bool { return b.PlayerID == id })
			w.savePlayerLocked(ctx, other)
		}
	}
}

// releaseHoldingsLocked decides what becomes of what a deleted player built. Stations and relays, which
// others use, pass to the Free Settlers, and so do colonies with enough people. The rest goes with the player.
func (w *World) releaseHoldingsLocked(id string) {
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.OwnerID != id {
			continue
		}
		w.giveToSettlersLocked(st)
	}
	ps := w.players[id]
	for at := len(ps.Outposts) - 1; at >= 0; at-- {
		if op := &ps.Outposts[at]; op.Hex != nil && op.Population > catalog.NPCs.Growth.ClosesAt {
			w.releaseAsLocked(ps, at, "", false, 0)
		}
	}
}

func playerWreckName(callsign string) string { return callsign + " Wreck" }
