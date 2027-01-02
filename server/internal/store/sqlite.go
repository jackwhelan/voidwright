package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

type SQLiteStore struct {
	db   *sql.DB // nil inside Atomically
	conn sqliteConn
}

// sqliteConn is the database, or one transaction on it.
type sqliteConn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func OpenSQLite(path string) (*SQLiteStore, error) {
	dsn := path
	if !strings.Contains(dsn, "?") {
		dsn += "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &SQLiteStore{db: db, conn: db}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) Atomically(ctx context.Context, fn func(Store) error) error {
	if s.db == nil {
		return fn(s)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(&SQLiteStore{conn: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS players (
			id TEXT PRIMARY KEY,
			callsign TEXT NOT NULL UNIQUE COLLATE NOCASE,
			password_hash TEXT NOT NULL DEFAULT '',
			token_hash TEXT NOT NULL DEFAULT '',
			current_system_id TEXT NOT NULL,
			state_json TEXT NOT NULL,
			in_transit_json TEXT NOT NULL DEFAULT '',
			updated_at_ms INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS ledger_entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tx_id TEXT NOT NULL,
			account TEXT NOT NULL,
			asset TEXT NOT NULL,
			debit INTEGER NOT NULL CHECK(debit >= 0),
			credit INTEGER NOT NULL CHECK(credit >= 0),
			reason TEXT NOT NULL,
			created_at_ms INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ledger_tx ON ledger_entries(tx_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ledger_time ON ledger_entries(created_at_ms)`,
		ledgerAccountIndex,
		`CREATE TABLE IF NOT EXISTS system_deltas (
			system_id TEXT PRIMARY KEY,
			delta_json TEXT NOT NULL,
			updated_at_ms INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS system_discoveries (
			system_id TEXT PRIMARY KEY,
			first_charted_by TEXT NOT NULL,
			first_charted_at_ms INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS shared_structures (
			id TEXT PRIMARY KEY,
			owner_id TEXT NOT NULL,
			owner_callsign TEXT NOT NULL,
			system_id TEXT NOT NULL,
			access_mode TEXT NOT NULL,
			toll_credits INTEGER NOT NULL DEFAULT 0,
			state_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS market_orders (
			id TEXT PRIMARY KEY,
			system_id TEXT NOT NULL,
			owner_id TEXT NOT NULL,
			owner_callsign TEXT NOT NULL,
			side TEXT NOT NULL,
			resource_id TEXT NOT NULL,
			price INTEGER NOT NULL,
			quantity INTEGER NOT NULL,
			remaining INTEGER NOT NULL,
			status TEXT NOT NULL,
			created_at_ms INTEGER NOT NULL,
			uncollected INTEGER NOT NULL DEFAULT 0
		)`,
		tradeDaysTable,
		playerPartsTable,
		worldStateTable,
		reportsTable,
		`CREATE TABLE IF NOT EXISTS contracts (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			issuer_id TEXT NOT NULL,
			issuer_callsign TEXT NOT NULL,
			assignee_id TEXT,
			assignee_callsign TEXT,
			origin_system_id TEXT NOT NULL,
			target_system_id TEXT NOT NULL,
			resource_id TEXT NOT NULL DEFAULT '',
			quantity INTEGER NOT NULL DEFAULT 0,
			reward_credits INTEGER NOT NULL,
			collateral_credits INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL,
			title TEXT NOT NULL,
			created_at_ms INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS bpcs (
			id TEXT PRIMARY KEY,
			owner_id TEXT NOT NULL,
			hash TEXT NOT NULL,
			name TEXT NOT NULL,
			creator_callsign TEXT NOT NULL,
			grid_json TEXT NOT NULL,
			runs_remaining INTEGER NOT NULL,
			max_runs INTEGER NOT NULL,
			created_at_ms INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS chat_messages (
			id TEXT PRIMARY KEY,
			channel TEXT NOT NULL,
			system_id TEXT NOT NULL,
			from_player_id TEXT NOT NULL,
			from_callsign TEXT NOT NULL,
			text TEXT NOT NULL,
			ts INTEGER NOT NULL
		)`,
		// Phase 3+ architectural stub tables
		`CREATE TABLE IF NOT EXISTS factions (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			tag TEXT NOT NULL UNIQUE,
			leader_id TEXT NOT NULL,
			treasury_credits INTEGER NOT NULL DEFAULT 0,
			created_at_ms INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS faction_members (
			faction_id TEXT NOT NULL,
			player_id TEXT NOT NULL,
			rank_name TEXT NOT NULL,
			rbac_permissions INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (faction_id, player_id)
		)`,
		`CREATE TABLE IF NOT EXISTS faction_diplomacy (
			faction_a TEXT NOT NULL,
			faction_b TEXT NOT NULL,
			stance TEXT NOT NULL CHECK(stance IN ('ALLY','TRUCE','NEUTRAL','ENEMY')),
			updated_at_ms INTEGER NOT NULL,
			PRIMARY KEY (faction_a, faction_b)
		)`,
		`CREATE TABLE IF NOT EXISTS structure_sieges (
			structure_id TEXT PRIMARY KEY,
			state TEXT NOT NULL CHECK(state IN ('Online','ShieldUnderSiege','Reinforced','FinalVulnerability','BreachedWreck')),
			raid_window_utc_hour INTEGER NOT NULL DEFAULT 20,
			vulnerability_at_ms INTEGER,
			updated_at_ms INTEGER NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.conn.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	// Columns that came later than their tables.
	for _, c := range [][3]string{
		{"market_orders", "uncollected", "INTEGER NOT NULL DEFAULT 0"},
		{"contracts", "loaded", "INTEGER NOT NULL DEFAULT 0"},
		{"contracts", "delivered", "INTEGER NOT NULL DEFAULT 0"},
		{"contracts", "due_at_ms", "INTEGER NOT NULL DEFAULT 0"},
		{"contracts", "proven_only", "BOOLEAN NOT NULL DEFAULT 0"}, // of jobs from before players chose the record they want
		{"contracts", "least_done", "INTEGER NOT NULL DEFAULT 0"},
		{"contracts", "least_kept", "INTEGER NOT NULL DEFAULT 0"},
		{"chat_reports", "kind", "TEXT NOT NULL DEFAULT 'chat'"},
		{"chat_reports", "target_id", "TEXT NOT NULL DEFAULT ''"},
		{"chat_reports", "closed_at_ms", "BIGINT NOT NULL DEFAULT 0"},
		{"players", "renamed_from", "TEXT NOT NULL DEFAULT ''"},
		{"players", "recovery_hash", "TEXT NOT NULL DEFAULT ''"},
		{"players", "epoch", "INTEGER NOT NULL DEFAULT 0"},
	} {
		var has bool
		if err := s.conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name = ?)`, c[0], c[1]).Scan(&has); err != nil {
			return err
		}
		if !has {
			if _, err := s.conn.ExecContext(ctx, "ALTER TABLE "+c[0]+" ADD COLUMN "+c[1]+" "+c[2]); err != nil {
				return err
			}
		}
	}
	if _, err := s.conn.ExecContext(ctx, `UPDATE chat_reports SET target_id = message_id WHERE target_id = ''`); err != nil {
		return err
	}
	return nil
}

func (s *SQLiteStore) CreatePlayer(ctx context.Context, p PlayerRecord) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO players (id, callsign, password_hash, recovery_hash, epoch, current_system_id, state_json, in_transit_json, updated_at_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Callsign, p.PasswordHash, p.RecoveryHash, p.Epoch, p.CurrentSystemID, p.StateJSON, p.InTransitJSON, p.UpdatedAtMs,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrAlreadyExists
	}
	return err
}

func (s *SQLiteStore) scanPlayer(row *sql.Row) (*PlayerRecord, error) {
	var p PlayerRecord
	err := row.Scan(p.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *SQLiteStore) GetPlayerByID(ctx context.Context, id string) (*PlayerRecord, error) {
	return s.scanPlayer(s.conn.QueryRowContext(ctx,
		playersSQL+` WHERE id = ?`, id))
}

func (s *SQLiteStore) GetPlayerByCallsign(ctx context.Context, callsign string) (*PlayerRecord, error) {
	return s.scanPlayer(s.conn.QueryRowContext(ctx,
		playerByCallsignSQL, callsign))
}

func (s *SQLiteStore) ChangeSignIn(ctx context.Context, p *PlayerRecord, to SignIn) error {
	res, err := s.conn.ExecContext(ctx, changeSignInSQL, changeSignInArgs(p, to)...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) ListPlayers(ctx context.Context) ([]PlayerRecord, error) {
	rows, err := s.conn.QueryContext(ctx,
		playersSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PlayerRecord, 0)
	for rows.Next() {
		var p PlayerRecord
		if err := rows.Scan(p.fields()...); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) RecordLedgerTx(ctx context.Context, txID, reason string, entries []LedgerEntry, createdAtMs int64) error {
	if err := ValidateLedgerBatch(entries); err != nil {
		return err
	}
	return s.runAll(ctx, ledgerStatements(txID, reason, entries, createdAtMs))
}

func (s *SQLiteStore) LedgerCount(ctx context.Context) (int64, error) {
	var count int64
	err := s.conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM ledger_entries`).Scan(&count)
	return count, err
}

func (s *SQLiteStore) CreditFlows(ctx context.Context, fromMs, toMs int64) ([]CreditFlow, error) {
	rows, err := s.conn.QueryContext(ctx, creditFlowsSQL, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCreditFlows(rows)
}

func (s *SQLiteStore) BigGivers(ctx context.Context, fromMs, toMs, least int64) ([]Giver, error) {
	rows, err := s.conn.QueryContext(ctx, giversSQL, fromMs, toMs, least)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGivers(rows)
}

func (s *SQLiteStore) SaveSystemDelta(ctx context.Context, systemID, deltaJSON string, updatedAtMs int64) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO system_deltas (system_id, delta_json, updated_at_ms) VALUES (?, ?, ?)
		 ON CONFLICT(system_id) DO UPDATE SET delta_json = excluded.delta_json, updated_at_ms = excluded.updated_at_ms`,
		systemID, deltaJSON, updatedAtMs,
	)
	return err
}

func (s *SQLiteStore) LoadAllSystemDeltas(ctx context.Context) (map[string]string, error) {
	rows, err := s.conn.QueryContext(ctx, `SELECT system_id, delta_json FROM system_deltas`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var id, js string
		if err := rows.Scan(&id, &js); err != nil {
			return nil, err
		}
		out[id] = js
	}
	return out, rows.Err()
}

func (s *SQLiteStore) RecordDiscovery(ctx context.Context, d catalog.SystemDiscovery) (bool, error) {
	res, err := s.conn.ExecContext(ctx,
		`INSERT OR IGNORE INTO system_discoveries (system_id, first_charted_by, first_charted_at_ms) VALUES (?, ?, ?)`,
		d.SystemID, d.FirstChartedBy, d.FirstChartedAt,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *SQLiteStore) LoadDiscoveries(ctx context.Context) (map[string]catalog.SystemDiscovery, error) {
	rows, err := s.conn.QueryContext(ctx, `SELECT system_id, first_charted_by, first_charted_at_ms FROM system_discoveries`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]catalog.SystemDiscovery)
	for rows.Next() {
		var d catalog.SystemDiscovery
		if err := rows.Scan(&d.SystemID, &d.FirstChartedBy, &d.FirstChartedAt); err != nil {
			return nil, err
		}
		out[d.SystemID] = d
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SaveSharedStructure(ctx context.Context, st catalog.SharedModularStructure, stateJSON string) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO shared_structures (id, owner_id, owner_callsign, system_id, access_mode, toll_credits, state_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET owner_id=excluded.owner_id, owner_callsign=excluded.owner_callsign, access_mode=excluded.access_mode, toll_credits=excluded.toll_credits, state_json=excluded.state_json`,
		st.ID, st.OwnerID, st.OwnerCallsign, st.SystemID, string(st.AccessMode), st.TollCredits, stateJSON,
	)
	return err
}

func (s *SQLiteStore) LoadSharedStructures(ctx context.Context) ([]catalog.SharedModularStructure, error) {
	rows, err := s.conn.QueryContext(ctx, `SELECT owner_id, owner_callsign, access_mode, toll_credits, state_json FROM shared_structures`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.SharedModularStructure, 0)
	for rows.Next() {
		var ownerID, ownerCS, mode, js string
		var toll int64
		if err := rows.Scan(&ownerID, &ownerCS, &mode, &toll, &js); err != nil {
			return nil, err
		}
		var ms catalog.ModularStructure
		if err := json.Unmarshal([]byte(js), &ms); err != nil {
			slog.Error("a saved station cannot be read and is left out", "owner", ownerID, "err", err)
			continue
		}
		out = append(out, catalog.SharedModularStructure{
			ModularStructure: ms, OwnerID: ownerID, OwnerCallsign: ownerCS,
			AccessMode: catalog.AccessMode(mode), TollCredits: toll,
		})
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteSharedStructure(ctx context.Context, id string) error {
	_, err := s.conn.ExecContext(ctx, `DELETE FROM shared_structures WHERE id = ?`, id)
	return err
}

func (s *SQLiteStore) SaveMarketOrder(ctx context.Context, o catalog.MarketOrder, status string) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO market_orders (id, system_id, owner_id, owner_callsign, side, resource_id, price, quantity, remaining, status, created_at_ms, uncollected)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET remaining=excluded.remaining, uncollected=excluded.uncollected, status=excluded.status`,
		o.ID, o.SystemID, o.OwnerID, o.OwnerCallsign, o.Side, string(o.ResourceID), o.Price, o.Quantity, o.Remaining, status, o.CreatedAtMs, o.Uncollected,
	)
	return err
}

func (s *SQLiteStore) LoadOpenMarketOrders(ctx context.Context) ([]catalog.MarketOrder, error) {
	rows, err := s.conn.QueryContext(ctx,
		`SELECT id, system_id, owner_id, owner_callsign, side, resource_id, price, quantity, remaining, created_at_ms, uncollected FROM market_orders WHERE status = 'open' AND (remaining > 0 OR uncollected > 0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.MarketOrder, 0)
	for rows.Next() {
		var o catalog.MarketOrder
		var rid string
		if err := rows.Scan(&o.ID, &o.SystemID, &o.OwnerID, &o.OwnerCallsign, &o.Side, &rid, &o.Price, &o.Quantity, &o.Remaining, &o.CreatedAtMs, &o.Uncollected); err != nil {
			return nil, err
		}
		o.ResourceID = catalog.ResourceID(rid)
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SaveContract(ctx context.Context, c catalog.ContractItem) error {
	var aid, acs interface{}
	if c.AssigneeID != nil {
		aid = *c.AssigneeID
	}
	if c.AssigneeCallsign != nil {
		acs = *c.AssigneeCallsign
	}
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO contracts (id, kind, issuer_id, issuer_callsign, assignee_id, assignee_callsign, origin_system_id, target_system_id, resource_id, quantity, reward_credits, collateral_credits, status, title, created_at_ms, loaded, delivered, due_at_ms, least_done, least_kept)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET assignee_id=excluded.assignee_id, assignee_callsign=excluded.assignee_callsign, status=excluded.status, title=excluded.title,
		 loaded=excluded.loaded, delivered=excluded.delivered, due_at_ms=excluded.due_at_ms`,
		c.ID, c.Kind, c.IssuerID, c.IssuerCallsign, aid, acs, c.OriginSystemID, c.TargetSystemID, string(c.ResourceID), c.Quantity, c.RewardCredits, c.CollateralCredits, c.Status, c.Title, c.CreatedAtMs, c.Loaded, c.Delivered, c.DueAtMs, c.LeastDone, c.LeastKept,
	)
	return err
}

func (s *SQLiteStore) LoadContracts(ctx context.Context) ([]catalog.ContractItem, error) {
	rows, err := s.conn.QueryContext(ctx,
		`SELECT id, kind, issuer_id, issuer_callsign, assignee_id, assignee_callsign, origin_system_id, target_system_id, resource_id, quantity, reward_credits, collateral_credits, status, title, created_at_ms, loaded, delivered, due_at_ms, CASE WHEN proven_only THEN 5 ELSE least_done END, CASE WHEN proven_only THEN 90 ELSE least_kept END FROM contracts WHERE status IN ('open', 'accepted') ORDER BY created_at_ms, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.ContractItem, 0)
	for rows.Next() {
		var c catalog.ContractItem
		var aid, acs sql.NullString
		var rid string
		if err := rows.Scan(&c.ID, &c.Kind, &c.IssuerID, &c.IssuerCallsign, &aid, &acs, &c.OriginSystemID, &c.TargetSystemID, &rid, &c.Quantity, &c.RewardCredits, &c.CollateralCredits, &c.Status, &c.Title, &c.CreatedAtMs, &c.Loaded, &c.Delivered, &c.DueAtMs, &c.LeastDone, &c.LeastKept); err != nil {
			return nil, err
		}
		if aid.Valid {
			v := aid.String
			c.AssigneeID = &v
		}
		if acs.Valid {
			v := acs.String
			c.AssigneeCallsign = &v
		}
		c.ResourceID = catalog.ResourceID(rid)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SaveBPC(ctx context.Context, ownerID string, b catalog.BlueprintCopy, gridJSON string, createdAtMs int64) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO bpcs (id, owner_id, hash, name, creator_callsign, grid_json, runs_remaining, max_runs, created_at_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET owner_id=excluded.owner_id, runs_remaining=excluded.runs_remaining`,
		b.ID, ownerID, b.Hash, b.Name, b.CreatorCallsign, gridJSON, b.RunsRemaining, b.MaxRuns, createdAtMs,
	)
	return err
}

func (s *SQLiteStore) LoadBPCs(ctx context.Context) (map[string][]catalog.BlueprintCopy, error) {
	rows, err := s.conn.QueryContext(ctx,
		`SELECT id, owner_id, hash, name, creator_callsign, grid_json, runs_remaining, max_runs FROM bpcs WHERE runs_remaining > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]catalog.BlueprintCopy)
	for rows.Next() {
		var ownerID, js string
		var b catalog.BlueprintCopy
		if err := rows.Scan(&b.ID, &ownerID, &b.Hash, &b.Name, &b.CreatorCallsign, &js, &b.RunsRemaining, &b.MaxRuns); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(js), &b.Grid)
		out[ownerID] = append(out[ownerID], b)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) AppendChat(ctx context.Context, m catalog.ChatMessage) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO chat_messages (id, channel, system_id, from_player_id, from_callsign, text, ts) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Channel, m.SystemID, m.FromPlayerID, m.FromCallsign, m.Text, m.TS,
	)
	return err
}

func (s *SQLiteStore) LoadRecentChat(ctx context.Context, limit int) ([]catalog.ChatMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.conn.QueryContext(ctx,
		`SELECT id, channel, system_id, from_player_id, from_callsign, text, ts FROM chat_messages WHERE channel <> 'wing' ORDER BY ts DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rev := make([]catalog.ChatMessage, 0)
	for rows.Next() {
		var m catalog.ChatMessage
		if err := rows.Scan(&m.ID, &m.Channel, &m.SystemID, &m.FromPlayerID, &m.FromCallsign, &m.Text, &m.TS); err != nil {
			return nil, err
		}
		rev = append(rev, m)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev, rows.Err()
}

func (s *SQLiteStore) SaveTradeDay(ctx context.Context, r TradeDayRow) error {
	_, err := s.conn.ExecContext(ctx, saveTradeDaySQL, r.SystemID, r.ResourceID, r.DayMs, r.Units, r.Value)
	return err
}

func (s *SQLiteStore) LoadTradeDays(ctx context.Context, sinceMs int64) ([]TradeDayRow, error) {
	rows, err := s.conn.QueryContext(ctx, loadTradeDaysSQL, sinceMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTradeDays(rows)
}

func (s *SQLiteStore) SaveWorldState(ctx context.Context, key, valueJSON string) error {
	_, err := s.conn.ExecContext(ctx, saveWorldStateSQL, key, valueJSON)
	return err
}

func (s *SQLiteStore) LoadWorldState(ctx context.Context, key string) (string, error) {
	var v string
	err := s.conn.QueryRowContext(ctx, loadWorldStateSQL, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *SQLiteStore) ClearWorld(ctx context.Context) error {
	var list []statement
	for _, table := range strings.Fields(clearedTables) {
		list = append(list, statement{"DELETE FROM " + table, nil})
	}
	return s.runAll(ctx, list)
}
