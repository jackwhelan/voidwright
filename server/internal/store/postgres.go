package store

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// PostgresStore provides production PostgreSQL ACID persistence implementing Store.
type PostgresStore struct {
	pool *pgxpool.Pool // nil inside Atomically
	conn postgresConn
}

// postgresConn is the database, or one transaction on it.
type postgresConn interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

func OpenPostgres(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	s := &PostgresStore{pool: pool, conn: pool}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

func (s *PostgresStore) Close() error {
	s.pool.Close()
	return nil
}

func (s *PostgresStore) Atomically(ctx context.Context, fn func(Store) error) error {
	if s.pool == nil {
		return fn(s)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(&PostgresStore{conn: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS players (
			id TEXT PRIMARY KEY,
			callsign TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL DEFAULT '',
			token_hash TEXT NOT NULL DEFAULT '',
			current_system_id TEXT NOT NULL,
			state_json TEXT NOT NULL,
			in_transit_json TEXT NOT NULL DEFAULT '',
			updated_at_ms BIGINT NOT NULL
		)`,
		// Callsigns are looked up ignoring case, so they must be unique the same way.
		`CREATE UNIQUE INDEX IF NOT EXISTS players_callsign_lower ON players (LOWER(callsign))`,
		`CREATE TABLE IF NOT EXISTS ledger_entries (
			id BIGSERIAL PRIMARY KEY,
			tx_id TEXT NOT NULL,
			account TEXT NOT NULL,
			asset TEXT NOT NULL,
			debit BIGINT NOT NULL CHECK(debit >= 0),
			credit BIGINT NOT NULL CHECK(credit >= 0),
			reason TEXT NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_ledger_time ON ledger_entries(created_at_ms)`,
		ledgerAccountIndex,
		`CREATE TABLE IF NOT EXISTS system_deltas (
			system_id TEXT PRIMARY KEY,
			delta_json TEXT NOT NULL,
			updated_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS system_discoveries (
			system_id TEXT PRIMARY KEY,
			first_charted_by TEXT NOT NULL,
			first_charted_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS shared_structures (
			id TEXT PRIMARY KEY,
			owner_id TEXT NOT NULL,
			owner_callsign TEXT NOT NULL,
			system_id TEXT NOT NULL,
			access_mode TEXT NOT NULL,
			toll_credits BIGINT NOT NULL DEFAULT 0,
			state_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS market_orders (
			id TEXT PRIMARY KEY,
			system_id TEXT NOT NULL,
			owner_id TEXT NOT NULL,
			owner_callsign TEXT NOT NULL,
			side TEXT NOT NULL,
			resource_id TEXT NOT NULL,
			price BIGINT NOT NULL,
			quantity INT NOT NULL,
			remaining INT NOT NULL,
			status TEXT NOT NULL,
			created_at_ms BIGINT NOT NULL,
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
			quantity INT NOT NULL DEFAULT 0,
			reward_credits BIGINT NOT NULL,
			collateral_credits BIGINT NOT NULL DEFAULT 0,
			status TEXT NOT NULL,
			title TEXT NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS bpcs (
			id TEXT PRIMARY KEY,
			owner_id TEXT NOT NULL,
			hash TEXT NOT NULL,
			name TEXT NOT NULL,
			creator_callsign TEXT NOT NULL,
			grid_json TEXT NOT NULL,
			runs_remaining INT NOT NULL,
			max_runs INT NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS chat_messages (
			id TEXT PRIMARY KEY,
			channel TEXT NOT NULL,
			system_id TEXT NOT NULL,
			from_player_id TEXT NOT NULL,
			from_callsign TEXT NOT NULL,
			text TEXT NOT NULL,
			ts BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS factions (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			tag TEXT NOT NULL UNIQUE,
			leader_id TEXT NOT NULL,
			treasury_credits BIGINT NOT NULL DEFAULT 0,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS faction_members (
			faction_id TEXT NOT NULL,
			player_id TEXT NOT NULL,
			rank_name TEXT NOT NULL,
			rbac_permissions BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (faction_id, player_id)
		)`,
		`CREATE TABLE IF NOT EXISTS faction_diplomacy (
			faction_a TEXT NOT NULL,
			faction_b TEXT NOT NULL,
			stance TEXT NOT NULL CHECK(stance IN ('ALLY','TRUCE','NEUTRAL','ENEMY')),
			updated_at_ms BIGINT NOT NULL,
			PRIMARY KEY (faction_a, faction_b)
		)`,
		`CREATE TABLE IF NOT EXISTS structure_sieges (
			structure_id TEXT PRIMARY KEY,
			state TEXT NOT NULL CHECK(state IN ('Online','ShieldUnderSiege','Reinforced','FinalVulnerability','BreachedWreck')),
			raid_window_utc_hour INT NOT NULL DEFAULT 20,
			vulnerability_at_ms BIGINT,
			updated_at_ms BIGINT NOT NULL
		)`,
		// Databases created before orders could hold uncollected goods.
		`ALTER TABLE market_orders ADD COLUMN IF NOT EXISTS uncollected INTEGER NOT NULL DEFAULT 0`,
		// And before contracts could move goods.
		`ALTER TABLE contracts ADD COLUMN IF NOT EXISTS loaded INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE contracts ADD COLUMN IF NOT EXISTS delivered INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE contracts ADD COLUMN IF NOT EXISTS due_at_ms BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE contracts ADD COLUMN IF NOT EXISTS proven_only BOOLEAN NOT NULL DEFAULT FALSE`, // of jobs from before players chose the record they want
		`ALTER TABLE contracts ADD COLUMN IF NOT EXISTS least_done INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE contracts ADD COLUMN IF NOT EXISTS least_kept INTEGER NOT NULL DEFAULT 0`,
		// From before names could be reported, and pilots renamed.
		`ALTER TABLE chat_reports ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'chat'`,
		`ALTER TABLE chat_reports ADD COLUMN IF NOT EXISTS target_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE chat_reports ADD COLUMN IF NOT EXISTS closed_at_ms BIGINT NOT NULL DEFAULT 0`,
		`UPDATE chat_reports SET target_id = message_id WHERE target_id = ''`,
		`ALTER TABLE players ADD COLUMN IF NOT EXISTS renamed_from TEXT NOT NULL DEFAULT ''`,
		// And before recovery codes, and passwords that could change.
		`ALTER TABLE players ADD COLUMN IF NOT EXISTS recovery_hash TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE players ADD COLUMN IF NOT EXISTS epoch INTEGER NOT NULL DEFAULT 0`,
		`CREATE INDEX IF NOT EXISTS players_renamed_from ON players (LOWER(renamed_from)) WHERE renamed_from <> ''`,
	}
	for _, stmt := range stmts {
		if _, err := s.conn.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) CreatePlayer(ctx context.Context, p PlayerRecord) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO players (id, callsign, password_hash, recovery_hash, epoch, current_system_id, state_json, in_transit_json, updated_at_ms)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.Callsign, p.PasswordHash, p.RecoveryHash, p.Epoch, p.CurrentSystemID, p.StateJSON, p.InTransitJSON, p.UpdatedAtMs,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "duplicate") {
		return ErrAlreadyExists
	}
	return err
}

func (s *PostgresStore) GetPlayerByID(ctx context.Context, id string) (*PlayerRecord, error) {
	var p PlayerRecord
	err := s.conn.QueryRow(ctx,
		playersSQL+` WHERE id = $1`, id).
		Scan(p.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (s *PostgresStore) GetPlayerByCallsign(ctx context.Context, callsign string) (*PlayerRecord, error) {
	var p PlayerRecord
	err := s.conn.QueryRow(ctx,
		playerByCallsignSQL, callsign).
		Scan(p.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (s *PostgresStore) ChangeSignIn(ctx context.Context, p *PlayerRecord, to SignIn) error {
	tag, err := s.conn.Exec(ctx, changeSignInSQL, changeSignInArgs(p, to)...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *PostgresStore) ListPlayers(ctx context.Context) ([]PlayerRecord, error) {
	rows, err := s.conn.Query(ctx,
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

func (s *PostgresStore) RecordLedgerTx(ctx context.Context, txID, reason string, entries []LedgerEntry, createdAtMs int64) error {
	if err := ValidateLedgerBatch(entries); err != nil {
		return err
	}
	return s.runAll(ctx, ledgerStatements(txID, reason, entries, createdAtMs))
}

func (s *PostgresStore) LedgerCount(ctx context.Context) (int64, error) {
	var c int64
	err := s.conn.QueryRow(ctx, `SELECT COUNT(*) FROM ledger_entries`).Scan(&c)
	return c, err
}

func (s *PostgresStore) CreditFlows(ctx context.Context, fromMs, toMs int64) ([]CreditFlow, error) {
	rows, err := s.conn.Query(ctx, creditFlowsSQL, fromMs, toMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCreditFlows(rows)
}

func (s *PostgresStore) BigGivers(ctx context.Context, fromMs, toMs, least int64) ([]Giver, error) {
	rows, err := s.conn.Query(ctx, giversSQL, fromMs, toMs, least)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGivers(rows)
}

func (s *PostgresStore) SaveSystemDelta(ctx context.Context, systemID, deltaJSON string, updatedAtMs int64) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO system_deltas (system_id, delta_json, updated_at_ms) VALUES ($1,$2,$3)
		 ON CONFLICT(system_id) DO UPDATE SET delta_json=EXCLUDED.delta_json, updated_at_ms=EXCLUDED.updated_at_ms`,
		systemID, deltaJSON, updatedAtMs,
	)
	return err
}

func (s *PostgresStore) LoadAllSystemDeltas(ctx context.Context) (map[string]string, error) {
	rows, err := s.conn.Query(ctx, `SELECT system_id, delta_json FROM system_deltas`)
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

func (s *PostgresStore) RecordDiscovery(ctx context.Context, d catalog.SystemDiscovery) (bool, error) {
	tag, err := s.conn.Exec(ctx,
		`INSERT INTO system_discoveries (system_id, first_charted_by, first_charted_at_ms) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`,
		d.SystemID, d.FirstChartedBy, d.FirstChartedAt,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *PostgresStore) LoadDiscoveries(ctx context.Context) (map[string]catalog.SystemDiscovery, error) {
	rows, err := s.conn.Query(ctx, `SELECT system_id, first_charted_by, first_charted_at_ms FROM system_discoveries`)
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

func (s *PostgresStore) SaveSharedStructure(ctx context.Context, st catalog.SharedModularStructure, stateJSON string) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO shared_structures (id, owner_id, owner_callsign, system_id, access_mode, toll_credits, state_json)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)
		 ON CONFLICT(id) DO UPDATE SET owner_id=EXCLUDED.owner_id, owner_callsign=EXCLUDED.owner_callsign, access_mode=EXCLUDED.access_mode, toll_credits=EXCLUDED.toll_credits, state_json=EXCLUDED.state_json`,
		st.ID, st.OwnerID, st.OwnerCallsign, st.SystemID, string(st.AccessMode), st.TollCredits, stateJSON,
	)
	return err
}

func (s *PostgresStore) LoadSharedStructures(ctx context.Context) ([]catalog.SharedModularStructure, error) {
	rows, err := s.conn.Query(ctx, `SELECT owner_id, owner_callsign, access_mode, toll_credits, state_json FROM shared_structures`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.SharedModularStructure, 0)
	for rows.Next() {
		var oid, ocs, mode, js string
		var toll int64
		if err := rows.Scan(&oid, &ocs, &mode, &toll, &js); err != nil {
			return nil, err
		}
		var ms catalog.ModularStructure
		if err := json.Unmarshal([]byte(js), &ms); err != nil {
			slog.Error("a saved station cannot be read and is left out", "owner", oid, "err", err)
			continue
		}
		out = append(out, catalog.SharedModularStructure{
			ModularStructure: ms, OwnerID: oid, OwnerCallsign: ocs,
			AccessMode: catalog.AccessMode(mode), TollCredits: toll,
		})
	}
	return out, rows.Err()
}

func (s *PostgresStore) DeleteSharedStructure(ctx context.Context, id string) error {
	_, err := s.conn.Exec(ctx, `DELETE FROM shared_structures WHERE id = $1`, id)
	return err
}

func (s *PostgresStore) SaveMarketOrder(ctx context.Context, o catalog.MarketOrder, status string) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO market_orders (id, system_id, owner_id, owner_callsign, side, resource_id, price, quantity, remaining, status, created_at_ms, uncollected)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		 ON CONFLICT(id) DO UPDATE SET remaining=EXCLUDED.remaining, uncollected=EXCLUDED.uncollected, status=EXCLUDED.status`,
		o.ID, o.SystemID, o.OwnerID, o.OwnerCallsign, o.Side, string(o.ResourceID), o.Price, o.Quantity, o.Remaining, status, o.CreatedAtMs, o.Uncollected,
	)
	return err
}

func (s *PostgresStore) LoadOpenMarketOrders(ctx context.Context) ([]catalog.MarketOrder, error) {
	rows, err := s.conn.Query(ctx, `SELECT id, system_id, owner_id, owner_callsign, side, resource_id, price, quantity, remaining, created_at_ms, uncollected FROM market_orders WHERE status='open' AND (remaining > 0 OR uncollected > 0)`)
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

func (s *PostgresStore) SaveContract(ctx context.Context, c catalog.ContractItem) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO contracts (id, kind, issuer_id, issuer_callsign, assignee_id, assignee_callsign, origin_system_id, target_system_id, resource_id, quantity, reward_credits, collateral_credits, status, title, created_at_ms, loaded, delivered, due_at_ms, least_done, least_kept)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		 ON CONFLICT(id) DO UPDATE SET assignee_id=EXCLUDED.assignee_id, assignee_callsign=EXCLUDED.assignee_callsign, status=EXCLUDED.status, title=EXCLUDED.title,
		 loaded=EXCLUDED.loaded, delivered=EXCLUDED.delivered, due_at_ms=EXCLUDED.due_at_ms`,
		c.ID, c.Kind, c.IssuerID, c.IssuerCallsign, c.AssigneeID, c.AssigneeCallsign, c.OriginSystemID, c.TargetSystemID, string(c.ResourceID), c.Quantity, c.RewardCredits, c.CollateralCredits, c.Status, c.Title, c.CreatedAtMs, c.Loaded, c.Delivered, c.DueAtMs, c.LeastDone, c.LeastKept,
	)
	return err
}

func (s *PostgresStore) LoadContracts(ctx context.Context) ([]catalog.ContractItem, error) {
	rows, err := s.conn.Query(ctx, `SELECT id, kind, issuer_id, issuer_callsign, assignee_id, assignee_callsign, origin_system_id, target_system_id, resource_id, quantity, reward_credits, collateral_credits, status, title, created_at_ms, loaded, delivered, due_at_ms, CASE WHEN proven_only THEN 5 ELSE least_done END, CASE WHEN proven_only THEN 90 ELSE least_kept END FROM contracts WHERE status IN ('open', 'accepted') ORDER BY created_at_ms, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.ContractItem, 0)
	for rows.Next() {
		var c catalog.ContractItem
		var rid string
		if err := rows.Scan(&c.ID, &c.Kind, &c.IssuerID, &c.IssuerCallsign, &c.AssigneeID, &c.AssigneeCallsign, &c.OriginSystemID, &c.TargetSystemID, &rid, &c.Quantity, &c.RewardCredits, &c.CollateralCredits, &c.Status, &c.Title, &c.CreatedAtMs, &c.Loaded, &c.Delivered, &c.DueAtMs, &c.LeastDone, &c.LeastKept); err != nil {
			return nil, err
		}
		c.ResourceID = catalog.ResourceID(rid)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PostgresStore) SaveBPC(ctx context.Context, ownerID string, b catalog.BlueprintCopy, gridJSON string, createdAtMs int64) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO bpcs (id, owner_id, hash, name, creator_callsign, grid_json, runs_remaining, max_runs, created_at_ms)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(id) DO UPDATE SET owner_id=EXCLUDED.owner_id, runs_remaining=EXCLUDED.runs_remaining`,
		b.ID, ownerID, b.Hash, b.Name, b.CreatorCallsign, gridJSON, b.RunsRemaining, b.MaxRuns, createdAtMs,
	)
	return err
}

func (s *PostgresStore) LoadBPCs(ctx context.Context) (map[string][]catalog.BlueprintCopy, error) {
	rows, err := s.conn.Query(ctx, `SELECT id, owner_id, hash, name, creator_callsign, grid_json, runs_remaining, max_runs FROM bpcs WHERE runs_remaining > 0`)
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

func (s *PostgresStore) AppendChat(ctx context.Context, m catalog.ChatMessage) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO chat_messages (id, channel, system_id, from_player_id, from_callsign, text, ts) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		m.ID, m.Channel, m.SystemID, m.FromPlayerID, m.FromCallsign, m.Text, m.TS,
	)
	return err
}

func (s *PostgresStore) LoadRecentChat(ctx context.Context, limit int) ([]catalog.ChatMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.conn.Query(ctx,
		`SELECT id, channel, system_id, from_player_id, from_callsign, text, ts FROM chat_messages WHERE channel <> 'wing' ORDER BY ts DESC LIMIT $1`, limit)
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

func (s *PostgresStore) SaveTradeDay(ctx context.Context, r TradeDayRow) error {
	_, err := s.conn.Exec(ctx, saveTradeDaySQL, r.SystemID, r.ResourceID, r.DayMs, r.Units, r.Value)
	return err
}

func (s *PostgresStore) LoadTradeDays(ctx context.Context, sinceMs int64) ([]TradeDayRow, error) {
	rows, err := s.conn.Query(ctx, loadTradeDaysSQL, sinceMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTradeDays(rows)
}

func (s *PostgresStore) SaveWorldState(ctx context.Context, key, valueJSON string) error {
	_, err := s.conn.Exec(ctx, saveWorldStateSQL, key, valueJSON)
	return err
}

func (s *PostgresStore) LoadWorldState(ctx context.Context, key string) (string, error) {
	var v string
	err := s.conn.QueryRow(ctx, loadWorldStateSQL, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *PostgresStore) ClearWorld(ctx context.Context) error {
	_, err := s.conn.Exec(ctx, "TRUNCATE "+strings.ReplaceAll(clearedTables, " ", ", "))
	return err
}
