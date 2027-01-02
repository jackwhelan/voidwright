// Package solo runs the server's world for one player on their own device. It speaks the
// same messages as the server, so the client needs only another way to carry them.
package solo

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	pilotID  = "solo"
	callsign = "Pilot"
	tickHz   = 20
	step     = 1.0 / tickHz
	sleepSec = 600.0 // without a Tick or a command, after which the pilot counts as having been away
	maxTick  = 1.0   // seconds of game that one call may play
	saveSec  = 10    // between full saves
)

// notInSolo are commands that need other players. Offers on the exchange don't, as NPC colonies accept them.
var notInSolo = []string{"SEND_CHAT", "REPORT_CHAT", "REPORT", "ACCEPT_RULES", "DISMISS_NOTICES", "BLOCK_PLAYER",
	"ASK_FRIEND", "ANSWER_FRIEND", "DROP_FRIEND", "HIDE_WHERE",
	"SET_MARKET_TAX", "CREATE_CONTRACT", "ACCEPT_CONTRACT", "COMPLETE_CONTRACT", "CANCEL_CONTRACT",
	"MINT_BPC", "BUILD_FROM_BPC", "SET_RELAY_ACCESS"}

// Shown to the player, who can then start again.
var (
	errOldMap     = errors.New("The galaxy has been redrawn, so your offline game can't continue.")
	errUnreadable = errors.New("Your offline save can't be opened.")
)

// Game is one running solo game. It is not safe for use by several goroutines.
type Game struct {
	world     *sim.World
	store     *store.LocalStore
	feed      sim.Feed
	owed      float64 // time not yet played
	sinceSave float64
	ticked    time.Time // when Tick last ran, or a command came
	seq       int64
	out       []string
}

// Open starts a new game, or continues the one in save.
func Open(seed uint32, save map[string]string) (*Game, error) {
	g := &Game{store: store.NewLocalStore(save), feed: sim.Feed{PlayerID: pilotID}}
	var err error
	if g.world, err = sim.NewWorld(seed, tickHz, g.store); err == nil {
		g.world.PlaceNPCs()
		err = g.world.EnterSolo(pilotID, callsign)
	}
	if errors.Is(err, sim.ErrOldMap) {
		return nil, errOldMap
	}
	if err != nil {
		slog.Error("the offline save cannot be opened", "err", err)
		return nil, errUnreadable
	}
	g.world.SetBroadcast(func(ev sim.BroadcastEvent) { g.send(ev.Type, ev.Payload) })
	var snap json.RawMessage
	var bad error
	err = g.world.WithSnapshot(pilotID, false, func(s *catalog.SimStateSnapshot) { snap, bad = json.Marshal(s) })
	if err = errors.Join(err, bad); err != nil {
		return nil, err
	}
	g.send("welcome", map[string]any{"protocolVersion": 1, "worldSeed": seed, "playerId": pilotID,
		"callsign": callsign, "tickHz": tickHz, "serverTimeMs": time.Now().UnixMilli(), "snapshot": snap})
	g.frame()
	g.Save()
	return g, nil
}

func (g *Game) send(kind string, payload any) {
	js, err := json.Marshal(payload)
	if err == nil {
		g.sendRaw(kind, js)
	}
}

func (g *Game) sendRaw(kind string, payload []byte) {
	g.seq++
	g.out = append(g.out, fmt.Sprintf(`{"v":1,"type":%q,"seq":%d,"ts":%d,"payload":%s}`, kind, g.seq, time.Now().UnixMilli(), payload))
}

func (g *Game) frame() {
	g.world.BeginFrame()
	if js := g.world.EncodeFrame(&g.feed); js != nil {
		g.sendRaw("delta", js)
	}
}

// Message handles what the client sent. The answer includes a frame, so that commands work while paused.
func (g *Game) Message(raw string) {
	var env struct {
		V       int             `json:"v"`
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if json.Unmarshal([]byte(raw), &env) != nil || env.V != 1 || env.Type != "cmd" {
		return
	}
	var p struct {
		ClientSeq int64           `json:"clientSeq"`
		Command   json.RawMessage `json:"command"`
	}
	var cmd struct {
		Type string `json:"type"`
		Tool string `json:"tool"`
	}
	if json.Unmarshal(env.Payload, &p) != nil || json.Unmarshal(p.Command, &cmd) != nil || slices.Contains(notInSolo, cmd.Type) {
		return
	}
	g.catchUp() // first, or what this starts would get the time before it too
	var err *sim.CmdError
	if cmd.Type == "TEST_TOOL" { // only here, never on a server
		err = g.world.UseTestTool(pilotID, cmd.Tool)
	} else {
		err = g.world.Dispatch(pilotID, p.Command)
	}
	if err != nil {
		g.send("cmd_error", map[string]any{"clientSeq": p.ClientSeq, "code": err.Code, "message": err.Message})
	}
	g.frame()
}

// catchUp plays the time since the last tick or command, if it was long enough to count as being away.
func (g *Game) catchUp() {
	now := time.Now().Round(0) // the wall clock, as others stop while a device sleeps
	if gap := now.Sub(g.ticked).Seconds(); !g.ticked.IsZero() && gap >= sleepSec {
		g.world.ResumeSolo(pilotID, gap)
	}
	g.ticked = now
}

// Tick plays some seconds of game.
func (g *Game) Tick(sec float64) {
	if !(sec > 0) {
		return
	}
	g.catchUp()
	g.owed += min(sec, maxTick)
	played := false
	for ; g.owed >= step; g.owed -= step {
		g.world.Step(step)
		played = true
	}
	if !played {
		return
	}
	g.frame()
	if g.sinceSave += sec; g.sinceSave >= saveSec {
		g.Save()
	}
}

// Save makes TakeChanges return everything that is needed to continue from here.
func (g *Game) Save() {
	g.sinceSave = 0
	g.world.SaveSolo(pilotID)
}

// TakeMessages returns what the client should get.
func (g *Game) TakeMessages() []string {
	out := g.out
	g.out = nil
	return out
}

// TakeChanges returns what to write to the device, all at once. A nil value deletes its key.
func (g *Game) TakeChanges() map[string]*string {
	g.world.WaitForSaves()
	return g.store.TakeChanges()
}
