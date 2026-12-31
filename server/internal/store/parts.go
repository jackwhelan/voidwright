package store

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
)

// PlayerPart is something of a player's that is saved in a row of its own, so that a change to one
// colony or one planet does not write all the others again.
type PlayerPart struct {
	OwnerID string
	Kind    string // PartOutpost or PartGround
	ID      string
	JSON    string // "" removes it
}

const (
	PartOutpost = "outpost" // an outpost or colony, by its ID
	PartGround  = "ground"  // what a player knows of a planet, by the planet's ID
)

const (
	playerPartsTable = `CREATE TABLE IF NOT EXISTS player_parts (
		owner_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		id TEXT NOT NULL,
		state_json TEXT NOT NULL,
		PRIMARY KEY (owner_id, kind, id)
	)`
	savePlayerSQL = `UPDATE players SET current_system_id = $1, state_json = $2, in_transit_json = $3, updated_at_ms = $4 WHERE id = $5`
	savePartSQL   = `INSERT INTO player_parts (owner_id, kind, id, state_json) VALUES ($1, $2, $3, $4)
		ON CONFLICT (owner_id, kind, id) DO UPDATE SET state_json = excluded.state_json`
	deletePartSQL = `DELETE FROM player_parts WHERE owner_id = $1 AND kind = $2 AND id = $3`
	loadPartsSQL  = `SELECT owner_id, kind, id, state_json FROM player_parts`
)

func savePlayerStatements(id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64, parts []PlayerPart) []statement {
	out := []statement{{savePlayerSQL, []any{currentSystemID, stateJSON, inTransitJSON, updatedAtMs, id}}}
	for _, p := range parts {
		if p.JSON == "" {
			out = append(out, statement{deletePartSQL, []any{id, p.Kind, p.ID}})
		} else {
			out = append(out, statement{savePartSQL, []any{id, p.Kind, p.ID, p.JSON}})
		}
	}
	return out
}

func scanParts(rows rowScanner) ([]PlayerPart, error) {
	var out []PlayerPart
	for rows.Next() {
		var p PlayerPart
		if err := rows.Scan(&p.OwnerID, &p.Kind, &p.ID, &p.JSON); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SavePlayerState(ctx context.Context, id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64, parts ...PlayerPart) error {
	return s.runAll(ctx, savePlayerStatements(id, currentSystemID, stateJSON, inTransitJSON, updatedAtMs, parts))
}

func (s *SQLiteStore) LoadPlayerParts(ctx context.Context) ([]PlayerPart, error) {
	rows, err := s.db.QueryContext(ctx, loadPartsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanParts(rows)
}

// runAll does all of the statements or none of them.
func (s *SQLiteStore) runAll(ctx context.Context, list []statement) error {
	if len(list) == 1 {
		_, err := s.db.ExecContext(ctx, list[0].sql, list[0].args...)
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, st := range list {
		if _, err := tx.ExecContext(ctx, st.sql, st.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *PostgresStore) SavePlayerState(ctx context.Context, id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64, parts ...PlayerPart) error {
	return s.runAll(ctx, savePlayerStatements(id, currentSystemID, stateJSON, inTransitJSON, updatedAtMs, parts))
}

func (s *PostgresStore) LoadPlayerParts(ctx context.Context) ([]PlayerPart, error) {
	rows, err := s.pool.Query(ctx, loadPartsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanParts(rows)
}

// runAll does all of the statements or none of them.
func (s *PostgresStore) runAll(ctx context.Context, list []statement) error {
	if len(list) == 1 {
		_, err := s.pool.Exec(ctx, list[0].sql, list[0].args...)
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	batch := &pgx.Batch{}
	for _, st := range list {
		batch.Queue(st.sql, st.args...)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *LocalStore) SavePlayerState(ctx context.Context, id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64, parts ...PlayerPart) error {
	p, err := s.GetPlayerByID(ctx, id)
	if err != nil {
		return err
	}
	p.CurrentSystemID, p.StateJSON, p.InTransitJSON, p.UpdatedAtMs = currentSystemID, stateJSON, inTransitJSON, updatedAtMs
	js, err := json.Marshal(p)
	if err != nil {
		return err
	}
	// Under one lock, so that TakeChanges never hands over half of it.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setLocked(localPlayer+id, string(js))
	for _, part := range parts {
		if key := localPart + id + "/" + part.Kind + "/" + part.ID; part.JSON == "" {
			s.removeLocked(key)
		} else {
			s.setLocked(key, part.JSON)
		}
	}
	return nil
}

func (s *LocalStore) LoadPlayerParts(context.Context) ([]PlayerPart, error) {
	raw, err := load[json.RawMessage](s, localPart)
	var out []PlayerPart
	for key, js := range raw {
		if at := strings.SplitN(key, "/", 3); len(at) == 3 {
			out = append(out, PlayerPart{OwnerID: at[0], Kind: at[1], ID: at[2], JSON: string(js)})
		}
	}
	return out, err
}
