package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

var (
	ErrNotFound         = errors.New("store: not found")
	ErrAlreadyExists    = errors.New("store: already exists")
	ErrUnbalancedLedger = errors.New("store: ledger transaction is unbalanced (SUM(debit) != SUM(credit))")
	ErrInvalidLedger    = errors.New("store: invalid ledger entry amount")
)

type PlayerRecord struct {
	ID           string `json:"id"`
	Callsign     string `json:"callsign"`
	PasswordHash string `json:"-"`
	RecoveryHash string `json:"-"` // of the code that replaces a lost password, or ""
	// Epoch counts the player's passwords. Only sign-ins from the present one count, so that a new
	// password ends all older ones.
	Epoch           int    `json:"-"`
	CurrentSystemID string `json:"currentSystemId"`
	StateJSON       string `json:"stateJson"`
	InTransitJSON   string `json:"inTransitJson"`
	UpdatedAtMs     int64  `json:"updatedAtMs"`
}

const ledgerAccountIndex = `CREATE INDEX IF NOT EXISTS idx_ledger_account ON ledger_entries(account)`

const playersSQL = `SELECT id, callsign, password_hash, recovery_hash, epoch, current_system_id, state_json, in_transit_json, updated_at_ms FROM players`

func (p *PlayerRecord) fields() []any {
	return []any{&p.ID, &p.Callsign, &p.PasswordHash, &p.RecoveryHash, &p.Epoch, &p.CurrentSystemID, &p.StateJSON, &p.InTransitJSON, &p.UpdatedAtMs}
}

// SignIn is what a player signs in with.
type SignIn struct {
	PasswordHash string
	RecoveryHash string
	Epoch        int
}

// The old hashes are in the condition, so that of two changes at once only one counts.
const changeSignInSQL = `UPDATE players SET password_hash = $1, recovery_hash = $2, epoch = $3
	WHERE id = $4 AND password_hash = $5 AND recovery_hash = $6`

func changeSignInArgs(p *PlayerRecord, to SignIn) []any {
	return []any{to.PasswordHash, to.RecoveryHash, to.Epoch, p.ID, p.PasswordHash, p.RecoveryHash}
}

const playerByCallsignSQL = playersSQL + ` WHERE LOWER(callsign) = LOWER($1) OR renamed_from <> '' AND LOWER(renamed_from) = LOWER($1)
	ORDER BY CASE WHEN LOWER(callsign) = LOWER($1) THEN 0 ELSE 1 END LIMIT 1`

type LedgerEntry struct {
	Account string
	Asset   string // e.g., "credits", "ferrite", "helion3", "relic"
	Debit   int64
	Credit  int64
}

// ValidateLedgerBatch enforces strict double-entry balance per asset (SUM(debit) == SUM(credit)).
func ValidateLedgerBatch(entries []LedgerEntry) error {
	if len(entries) == 0 {
		return ErrInvalidLedger
	}
	net := make(map[string]int64)
	for _, e := range entries {
		if e.Account == "" || e.Asset == "" {
			return ErrInvalidLedger
		}
		if e.Debit < 0 || e.Credit < 0 || (e.Debit == 0 && e.Credit == 0) {
			return ErrInvalidLedger
		}
		net[e.Asset] += e.Debit - e.Credit
	}
	for asset, diff := range net {
		if diff != 0 {
			return fmt.Errorf("%w: asset %s diff=%d", ErrUnbalancedLedger, asset, diff)
		}
	}
	return nil
}

func ledgerStatements(txID, reason string, entries []LedgerEntry, createdAtMs int64) []statement {
	out := make([]statement, len(entries))
	for i, e := range entries {
		out[i] = statement{`INSERT INTO ledger_entries (tx_id, account, asset, debit, credit, reason, created_at_ms) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			[]any{txID, e.Account, e.Asset, e.Debit, e.Credit, reason, createdAtMs}}
	}
	return out
}

// Phase 3+ architectural stub types (zero Phase 2 runtime overhead)
type DiplomacyStance string

const (
	StanceAlly    DiplomacyStance = "ALLY"
	StanceTruce   DiplomacyStance = "TRUCE"
	StanceNeutral DiplomacyStance = "NEUTRAL"
	StanceEnemy   DiplomacyStance = "ENEMY"
)

type FactionPermission uint64

const (
	PermAccessHangarT1 FactionPermission = 1 << 0
	PermPilotCapitals  FactionPermission = 1 << 1
	PermSetRelayTolls  FactionPermission = 1 << 2
	PermDeclareWar     FactionPermission = 1 << 3
	PermManageRaidWin  FactionPermission = 1 << 4
)

type SiegeState string

const (
	SiegeOnline             SiegeState = "Online"
	SiegeShieldUnderSiege   SiegeState = "ShieldUnderSiege"
	SiegeReinforced         SiegeState = "Reinforced"
	SiegeFinalVulnerability SiegeState = "FinalVulnerability"
	SiegeBreachedWreck      SiegeState = "BreachedWreck"
)

// CreditFlow sums one reason's credit movements. "npc:" accounts are the game itself,
// so what they pay out is new money and what they receive leaves circulation.
type CreditFlow struct {
	Reason    string
	Created   int64
	Destroyed int64
	ToPlayers int64 // received by players, whoever paid
}

const creditFlowsSQL = `SELECT reason,
	CAST(SUM(CASE WHEN account LIKE 'npc:%' THEN debit ELSE 0 END) AS BIGINT),
	CAST(SUM(CASE WHEN account LIKE 'npc:%' THEN credit ELSE 0 END) AS BIGINT),
	CAST(SUM(CASE WHEN account LIKE 'player:%' THEN credit ELSE 0 END) AS BIGINT)
	FROM ledger_entries WHERE asset = 'credits' AND created_at_ms >= $1 AND created_at_ms < $2
	GROUP BY reason ORDER BY reason`

// Giver is a player who gave credits to others, and what they earned in the same time. Gifts they
// got, and credits that were only returned to them, do not count as earned.
type Giver struct {
	PlayerID string
	Gave     int64
	Earned   int64
}

const giversSQL = `SELECT account, gave, earned FROM (SELECT account,
	CAST(SUM(CASE WHEN reason = 'p2p_transfer' THEN debit ELSE 0 END) AS BIGINT) AS gave,
	CAST(SUM(CASE WHEN reason IN ('p2p_transfer', 'contract_forfeit', 'contract_collateral_return', 'contract_refund', 'order_cancel_buy') THEN 0 ELSE credit END) AS BIGINT) AS earned
	FROM ledger_entries WHERE asset = 'credits' AND account LIKE 'player:%' AND created_at_ms >= $1 AND created_at_ms < $2
	GROUP BY account) AS sums WHERE gave >= $3 AND gave * 2 > earned ORDER BY gave DESC LIMIT 20`

type Store interface {
	Close() error

	// Atomically does everything fn does with the store it is given, or none of it.
	// fn must use only that store.
	Atomically(ctx context.Context, fn func(Store) error) error

	// Players & auth
	CreatePlayer(ctx context.Context, p PlayerRecord) error
	GetPlayerByID(ctx context.Context, id string) (*PlayerRecord, error)
	// GetPlayerByCallsign ignores case. It also finds a player whom the operator renamed by their old callsign.
	GetPlayerByCallsign(ctx context.Context, callsign string) (*PlayerRecord, error)
	// ChangeSignIn replaces what was read into p. If that has changed since, it returns ErrNotFound.
	ChangeSignIn(ctx context.Context, p *PlayerRecord, to SignIn) error
	// SavePlayerState saves the player and the parts that changed, all or nothing.
	SavePlayerState(ctx context.Context, id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64, parts ...PlayerPart) error
	// LoadPlayerParts returns those of every player.
	LoadPlayerParts(ctx context.Context) ([]PlayerPart, error)
	ListPlayers(ctx context.Context) ([]PlayerRecord, error)
	RenamePlayer(ctx context.Context, id, from, to, formerly string) error
	// DeletePlayer erases a player for good. What others still use, such as stations, stays without their name.
	DeletePlayer(ctx context.Context, id, callsign string) error

	// ExportPlayer returns everything in the database that is about one player, by kind.
	ExportPlayer(ctx context.Context, id, callsign string) (map[string][]ExportRow, error)

	// Double-entry ACID ledger
	RecordLedgerTx(ctx context.Context, txID, reason string, entries []LedgerEntry, createdAtMs int64) error
	LedgerCount(ctx context.Context) (int64, error)
	// CreditFlows totals credit movements by reason for fromMs <= time < toMs.
	CreditFlows(ctx context.Context, fromMs, toMs int64) ([]CreditFlow, error)

	// BigGivers lists players who gave away at least least credits, and more than half of what they
	// earned, for fromMs <= time < toMs. Most first.
	BigGivers(ctx context.Context, fromMs, toMs, least int64) ([]Giver, error)

	// Sparse deltas & shared archipelago discoveries
	SaveSystemDelta(ctx context.Context, systemID, deltaJSON string, updatedAtMs int64) error
	LoadAllSystemDeltas(ctx context.Context) (map[string]string, error)
	RecordDiscovery(ctx context.Context, d catalog.SystemDiscovery) (bool, error)
	LoadDiscoveries(ctx context.Context) (map[string]catalog.SystemDiscovery, error)

	// SaveWorldState keeps one value for the whole world. LoadWorldState returns "" if there is none.
	SaveWorldState(ctx context.Context, key, valueJSON string) error
	LoadWorldState(ctx context.Context, key string) (string, error)

	// ClearWorld deletes everything, accounts included.
	ClearWorld(ctx context.Context) error

	// Shared structures, order books, contracts, BPCs, chat
	SaveSharedStructure(ctx context.Context, s catalog.SharedModularStructure, stateJSON string) error
	LoadSharedStructures(ctx context.Context) ([]catalog.SharedModularStructure, error)
	DeleteSharedStructure(ctx context.Context, id string) error

	SaveMarketOrder(ctx context.Context, o catalog.MarketOrder, status string) error
	LoadOpenMarketOrders(ctx context.Context) ([]catalog.MarketOrder, error)

	// Daily totals of trade between players, for price history.
	SaveTradeDay(ctx context.Context, r TradeDayRow) error
	LoadTradeDays(ctx context.Context, sinceMs int64) ([]TradeDayRow, error)

	SaveContract(ctx context.Context, c catalog.ContractItem) error
	// LoadContracts returns those that are still open or accepted.
	LoadContracts(ctx context.Context) ([]catalog.ContractItem, error)

	SaveBPC(ctx context.Context, ownerID string, b catalog.BlueprintCopy, gridJSON string, createdAtMs int64) error
	LoadBPCs(ctx context.Context) (map[string][]catalog.BlueprintCopy, error)

	AppendChat(ctx context.Context, m catalog.ChatMessage) error
	// PruneChat deletes messages and reports from before a time.
	PruneChat(ctx context.Context, beforeMs int64) error
	LoadRecentChat(ctx context.Context, limit int) ([]catalog.ChatMessage, error)
	DeleteChat(ctx context.Context, id string) error
	// SaveReport ignores a second report of a text by the same player.
	SaveReport(ctx context.Context, r Report) error
	// LoadReports returns all of them, newest first.
	LoadReports(ctx context.Context) ([]Report, error)
	// CloseReports marks the open ones about one thing as dealt with.
	CloseReports(ctx context.Context, kind, targetID string, atMs int64) error
}

type TradeDayRow struct {
	SystemID   string
	ResourceID string
	catalog.TradeDay
}

const (
	tradeDaysTable = `CREATE TABLE IF NOT EXISTS market_days (
		system_id TEXT NOT NULL,
		resource_id TEXT NOT NULL,
		day_ms BIGINT NOT NULL,
		units BIGINT NOT NULL,
		value BIGINT NOT NULL,
		PRIMARY KEY (system_id, resource_id, day_ms)
	)`
	saveTradeDaySQL = `INSERT INTO market_days (system_id, resource_id, day_ms, units, value) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (system_id, resource_id, day_ms) DO UPDATE SET units = excluded.units, value = excluded.value`
	loadTradeDaysSQL = `SELECT system_id, resource_id, day_ms, units, value FROM market_days WHERE day_ms >= $1 ORDER BY day_ms`
)

const (
	worldStateTable = `CREATE TABLE IF NOT EXISTS world_state (
		key TEXT PRIMARY KEY,
		value_json TEXT NOT NULL
	)`
	// Every table there is. ClearWorld empties them.
	clearedTables = "players player_parts ledger_entries system_deltas system_discoveries shared_structures market_orders contracts bpcs chat_messages " +
		"factions faction_members faction_diplomacy structure_sieges market_days world_state chat_reports"
	saveWorldStateSQL = `INSERT INTO world_state (key, value_json) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value_json = excluded.value_json`
	loadWorldStateSQL = `SELECT value_json FROM world_state WHERE key = $1`
)

func scanTradeDays(rows rowScanner) ([]TradeDayRow, error) {
	var out []TradeDayRow
	for rows.Next() {
		var r TradeDayRow
		if err := rows.Scan(&r.SystemID, &r.ResourceID, &r.DayMs, &r.Units, &r.Value); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanGivers(rows rowScanner) ([]Giver, error) {
	var out []Giver
	for rows.Next() {
		var g Giver
		if err := rows.Scan(&g.PlayerID, &g.Gave, &g.Earned); err != nil {
			return nil, err
		}
		g.PlayerID = strings.TrimPrefix(g.PlayerID, "player:")
		out = append(out, g)
	}
	return out, rows.Err()
}

func scanCreditFlows(rows rowScanner) ([]CreditFlow, error) {
	out := make([]CreditFlow, 0)
	for rows.Next() {
		var f CreditFlow
		if err := rows.Scan(&f.Reason, &f.Created, &f.Destroyed, &f.ToPlayers); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
