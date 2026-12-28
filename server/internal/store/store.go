package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

var (
	ErrNotFound         = errors.New("store: not found")
	ErrAlreadyExists    = errors.New("store: already exists")
	ErrUnbalancedLedger = errors.New("store: ledger transaction is unbalanced (SUM(debit) != SUM(credit))")
	ErrInvalidLedger    = errors.New("store: invalid ledger entry amount")
)

type PlayerRecord struct {
	ID              string `json:"id"`
	Callsign        string `json:"callsign"`
	PasswordHash    string `json:"-"`
	TokenHash       string `json:"-"`
	CurrentSystemID string `json:"currentSystemId"`
	StateJSON       string `json:"stateJson"`
	InTransitJSON   string `json:"inTransitJson"`
	UpdatedAtMs     int64  `json:"updatedAtMs"`
}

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
	PermAccessHangarT1  FactionPermission = 1 << 0
	PermPilotCapitals   FactionPermission = 1 << 1
	PermSetRelayTolls   FactionPermission = 1 << 2
	PermDeclareWar      FactionPermission = 1 << 3
	PermManageRaidWin   FactionPermission = 1 << 4
)

type SiegeState string

const (
	SiegeOnline             SiegeState = "Online"
	SiegeShieldUnderSiege   SiegeState = "ShieldUnderSiege"
	SiegeReinforced         SiegeState = "Reinforced"
	SiegeFinalVulnerability SiegeState = "FinalVulnerability"
	SiegeBreachedWreck      SiegeState = "BreachedWreck"
)

type Store interface {
	Close() error

	// Players & auth
	CreatePlayer(ctx context.Context, p PlayerRecord) error
	GetPlayerByID(ctx context.Context, id string) (*PlayerRecord, error)
	GetPlayerByCallsign(ctx context.Context, callsign string) (*PlayerRecord, error)
	UpdatePlayerAuth(ctx context.Context, id, passwordHash, tokenHash string) error
	SavePlayerState(ctx context.Context, id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64) error
	ListPlayers(ctx context.Context) ([]PlayerRecord, error)

	// Double-entry ACID ledger
	RecordLedgerTx(ctx context.Context, txID, reason string, entries []LedgerEntry, createdAtMs int64) error
	LedgerCount(ctx context.Context) (int64, error)

	// Sparse deltas & shared archipelago discoveries
	SaveSystemDelta(ctx context.Context, systemID, deltaJSON string, updatedAtMs int64) error
	LoadAllSystemDeltas(ctx context.Context) (map[string]string, error)
	RecordDiscovery(ctx context.Context, d catalog.SystemDiscovery) (bool, error)
	LoadDiscoveries(ctx context.Context) (map[string]catalog.SystemDiscovery, error)

	// Shared structures, order books, contracts, BPCs, chat
	SaveSharedStructure(ctx context.Context, s catalog.SharedModularStructure, stateJSON string) error
	LoadSharedStructures(ctx context.Context) ([]catalog.SharedModularStructure, error)
	DeleteSharedStructure(ctx context.Context, id string) error

	SaveMarketOrder(ctx context.Context, o catalog.MarketOrder, status string) error
	LoadOpenMarketOrders(ctx context.Context) ([]catalog.MarketOrder, error)

	SaveContract(ctx context.Context, c catalog.ContractItem) error
	LoadContracts(ctx context.Context) ([]catalog.ContractItem, error)

	SaveBPC(ctx context.Context, ownerID string, b catalog.BlueprintCopy, gridJSON string, createdAtMs int64) error
	LoadBPCs(ctx context.Context) (map[string][]catalog.BlueprintCopy, error)

	AppendChat(ctx context.Context, m catalog.ChatMessage) error
	LoadRecentChat(ctx context.Context, limit int) ([]catalog.ChatMessage, error)
}
