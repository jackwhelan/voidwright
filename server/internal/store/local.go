package store

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// LocalStore keeps one pilot's world on their own device, for solo. It holds everything as
// key and JSON value, and TakeChanges hands over what to write to the device.
// There is nobody to talk with, so it keeps no ledger, contracts, chat or history of trades.
type LocalStore struct {
	mu      sync.Mutex
	values  map[string]string
	changes map[string]*string // nil deletes the key
}

const (
	localPlayer    = "player/"
	localSystem    = "system/"
	localDiscovery = "discovery/"
	localWorld     = "world/"
	localStation   = "station/"
	localOrder     = "order/"
	localPart      = "part/" // then the owner, the kind and the ID
)

// NewLocalStore opens a save from what TakeChanges has given before.
func NewLocalStore(values map[string]string) *LocalStore {
	if values == nil {
		values = map[string]string{}
	}
	return &LocalStore{values: values, changes: map[string]*string{}}
}

// TakeChanges returns what was written since the last call. A nil value means the key is gone.
func (s *LocalStore) TakeChanges() map[string]*string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.changes
	s.changes = map[string]*string{}
	return out
}

func (s *LocalStore) set(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setLocked(key, value)
}

func (s *LocalStore) setLocked(key, value string) {
	if old, ok := s.values[key]; ok && old == value {
		return
	}
	s.values[key], s.changes[key] = value, &value
}

func (s *LocalStore) put(key string, value any) error {
	js, err := json.Marshal(value)
	if err == nil {
		s.set(key, string(js))
	}
	return err
}

func (s *LocalStore) remove(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(key)
}

func (s *LocalStore) removeLocked(key string) {
	delete(s.values, key)
	s.changes[key] = nil
}

// load reads every value under a prefix. One that cannot be read stops it, so that nothing is saved over it.
func load[T any](s *LocalStore, prefix string) (map[string]T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]T{}
	for key, js := range s.values {
		id, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}
		var v T
		if err := json.Unmarshal([]byte(js), &v); err != nil {
			return nil, fmt.Errorf("saved %s: %w", key, err)
		}
		out[id] = v
	}
	return out, nil
}

func (s *LocalStore) Close() error { return nil }

// Atomically undoes nothing: these writes go to memory and do not fail halfway, and solo takes the
// changes only once the queue is empty.
func (s *LocalStore) Atomically(_ context.Context, fn func(Store) error) error { return fn(s) }

func (s *LocalStore) CreatePlayer(ctx context.Context, p PlayerRecord) error {
	if _, err := s.GetPlayerByID(ctx, p.ID); err == nil {
		return ErrAlreadyExists
	}
	return s.put(localPlayer+p.ID, p)
}

func (s *LocalStore) GetPlayerByID(_ context.Context, id string) (*PlayerRecord, error) {
	return s.findPlayer(func(p PlayerRecord) bool { return p.ID == id })
}

func (s *LocalStore) GetPlayerByCallsign(_ context.Context, callsign string) (*PlayerRecord, error) {
	return s.findPlayer(func(p PlayerRecord) bool { return p.Callsign == callsign })
}

func (s *LocalStore) findPlayer(match func(PlayerRecord) bool) (*PlayerRecord, error) {
	all, err := load[PlayerRecord](s, localPlayer)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if match(p) {
			return &p, nil
		}
	}
	return nil, ErrNotFound
}

// ChangeSignIn does nothing: there is nobody to sign in to.
func (s *LocalStore) ChangeSignIn(context.Context, *PlayerRecord, SignIn) error { return nil }

func (s *LocalStore) ExportPlayer(context.Context, string, string) (map[string][]ExportRow, error) {
	return nil, nil
}

func (s *LocalStore) ListPlayers(context.Context) ([]PlayerRecord, error) {
	all, err := load[PlayerRecord](s, localPlayer)
	out := make([]PlayerRecord, 0, len(all))
	for _, p := range all {
		out = append(out, p)
	}
	return out, err
}

func (s *LocalStore) DeletePlayer(_ context.Context, id, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(localPlayer + id)
	for key := range s.values {
		if strings.HasPrefix(key, localPart+id+"/") {
			s.removeLocked(key)
		}
	}
	return nil
}

func (s *LocalStore) RecordLedgerTx(context.Context, string, string, []LedgerEntry, int64) error {
	return nil
}
func (s *LocalStore) LedgerCount(context.Context) (int64, error) { return 0, nil }
func (s *LocalStore) CreditFlows(context.Context, int64, int64) ([]CreditFlow, error) {
	return nil, nil
}

func (s *LocalStore) BigGivers(context.Context, int64, int64, int64) ([]Giver, error) {
	return nil, nil
}

func (s *LocalStore) SaveSystemDelta(_ context.Context, systemID, deltaJSON string, _ int64) error {
	s.set(localSystem+systemID, deltaJSON)
	return nil
}

func (s *LocalStore) LoadAllSystemDeltas(context.Context) (map[string]string, error) {
	raw, err := load[json.RawMessage](s, localSystem)
	out := make(map[string]string, len(raw))
	for id, js := range raw {
		out[id] = string(js)
	}
	return out, err
}

func (s *LocalStore) RecordDiscovery(_ context.Context, d catalog.SystemDiscovery) (bool, error) {
	s.mu.Lock()
	_, known := s.values[localDiscovery+d.SystemID]
	s.mu.Unlock()
	if known {
		return false, nil
	}
	return true, s.put(localDiscovery+d.SystemID, d)
}

func (s *LocalStore) LoadDiscoveries(context.Context) (map[string]catalog.SystemDiscovery, error) {
	return load[catalog.SystemDiscovery](s, localDiscovery)
}

func (s *LocalStore) SaveWorldState(_ context.Context, key, valueJSON string) error {
	s.set(localWorld+key, valueJSON)
	return nil
}

func (s *LocalStore) LoadWorldState(_ context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values[localWorld+key], nil
}

func (s *LocalStore) ClearWorld(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.values {
		s.changes[key] = nil
	}
	clear(s.values)
	return nil
}

// localStationRow is a station with its owner beside it, as the databases keep it.
type localStationRow struct {
	OwnerID       string                   `json:"ownerId"`
	OwnerCallsign string                   `json:"ownerCallsign"`
	AccessMode    catalog.AccessMode       `json:"accessMode"`
	TollCredits   int64                    `json:"tollCredits"`
	State         catalog.ModularStructure `json:"state"`
}

func (s *LocalStore) SaveSharedStructure(_ context.Context, st catalog.SharedModularStructure, stateJSON string) error {
	row := localStationRow{OwnerID: st.OwnerID, OwnerCallsign: st.OwnerCallsign, AccessMode: st.AccessMode, TollCredits: st.TollCredits}
	if err := json.Unmarshal([]byte(stateJSON), &row.State); err != nil {
		return err
	}
	return s.put(localStation+st.ID, row)
}

func (s *LocalStore) LoadSharedStructures(context.Context) ([]catalog.SharedModularStructure, error) {
	rows, err := load[localStationRow](s, localStation)
	out := make([]catalog.SharedModularStructure, 0, len(rows))
	for _, r := range rows {
		out = append(out, catalog.SharedModularStructure{ModularStructure: r.State, OwnerID: r.OwnerID,
			OwnerCallsign: r.OwnerCallsign, AccessMode: r.AccessMode, TollCredits: r.TollCredits})
	}
	return out, err
}

func (s *LocalStore) DeleteSharedStructure(_ context.Context, id string) error {
	s.remove(localStation + id)
	return nil
}

func (s *LocalStore) SaveMarketOrder(_ context.Context, o catalog.MarketOrder, status string) error {
	if status != "open" {
		s.remove(localOrder + o.ID)
		return nil
	}
	return s.put(localOrder+o.ID, o)
}

func (s *LocalStore) LoadOpenMarketOrders(context.Context) ([]catalog.MarketOrder, error) {
	rows, err := load[catalog.MarketOrder](s, localOrder)
	out := slices.Collect(maps.Values(rows))
	slices.SortFunc(out, func(a, b catalog.MarketOrder) int {
		return cmp.Or(cmp.Compare(a.CreatedAtMs, b.CreatedAtMs), cmp.Compare(a.ID, b.ID))
	})
	return out, err
}

// The rest is between players, and solo has no commands for it.

func (s *LocalStore) SaveTradeDay(context.Context, TradeDayRow) error             { return nil }
func (s *LocalStore) LoadTradeDays(context.Context, int64) ([]TradeDayRow, error) { return nil, nil }
func (s *LocalStore) SaveContract(context.Context, catalog.ContractItem) error    { return nil }
func (s *LocalStore) LoadContracts(context.Context) ([]catalog.ContractItem, error) {
	return nil, nil
}
func (s *LocalStore) SaveBPC(context.Context, string, catalog.BlueprintCopy, string, int64) error {
	return nil
}
func (s *LocalStore) LoadBPCs(context.Context) (map[string][]catalog.BlueprintCopy, error) {
	return map[string][]catalog.BlueprintCopy{}, nil
}
func (s *LocalStore) AppendChat(context.Context, catalog.ChatMessage) error { return nil }
func (s *LocalStore) PruneChat(context.Context, int64) error                { return nil }
func (s *LocalStore) LoadRecentChat(context.Context, int) ([]catalog.ChatMessage, error) {
	return nil, nil
}
func (s *LocalStore) DeleteChat(context.Context, string) error                           { return nil }
func (s *LocalStore) SaveReport(context.Context, Report) error                           { return nil }
func (s *LocalStore) LoadReports(context.Context) ([]Report, error)                      { return nil, nil }
func (s *LocalStore) CloseReports(context.Context, string, string, int64) error          { return nil }
func (s *LocalStore) RenamePlayer(context.Context, string, string, string, string) error { return nil }
