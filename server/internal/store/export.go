package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ExportRow is one row of a player's data, by field.
type ExportRow map[string]any

// exportQuery finds one kind of a player's data. Fields ending in "At" are times, kept in
// milliseconds, and those ending in "JSON" hold JSON.
type exportQuery struct {
	kind   string
	fields string
	sql    string
	arg    func(id, callsign string) string
}

// ReportsAbout is the kind of data that says what others reported a player for.
const ReportsAbout = "reportsAboutYou"

func byID(id, _ string) string { return id }

// exportQueries cover every table that says anything about a player. They leave out who else is in a
// report or a contract, as that is the other person's.
var exportQueries = []exportQuery{
	{"callsigns", "callsign callsignTakenAway", `SELECT callsign, renamed_from FROM players WHERE id = $1`, byID},
	{"holdings", "kind id stateJSON", `SELECT kind, id, state_json FROM player_parts WHERE owner_id = $1 ORDER BY kind, id`, byID},
	{"chat", "sentAt channel systemId text", `SELECT ts, channel, system_id, text FROM chat_messages WHERE from_player_id = $1 ORDER BY ts`, byID},
	{"reportsYouMade", "madeAt about reason text", `SELECT created_at_ms, kind, reason, text FROM chat_reports WHERE reporter_id = $1 ORDER BY created_at_ms`, byID},
	{ReportsAbout, "madeAt about reason text closedAt", `SELECT created_at_ms, kind, reason, text, closed_at_ms FROM chat_reports WHERE reported_id = $1 ORDER BY created_at_ms`, byID},
	{"marketOrders", "createdAt id systemId side resourceId price quantity remaining uncollected status",
		`SELECT created_at_ms, id, system_id, side, resource_id, price, quantity, remaining, uncollected, status FROM market_orders WHERE owner_id = $1 ORDER BY created_at_ms`, byID},
	{"contracts", "createdAt id yourPart kind title originSystemId targetSystemId resourceId quantity loaded delivered rewardCredits depositCredits dueAt leastDone leastKept status",
		`SELECT created_at_ms, id, CASE WHEN issuer_id = $1 THEN 'posted it' ELSE 'took it on' END, kind, title, origin_system_id, target_system_id, resource_id, quantity, loaded, delivered, reward_credits, collateral_credits, due_at_ms, CASE WHEN proven_only THEN 5 ELSE least_done END, CASE WHEN proven_only THEN 90 ELSE least_kept END, status
		FROM contracts WHERE issuer_id = $1 OR assignee_id = $1 ORDER BY created_at_ms`, byID},
	{"blueprints", "createdAt id name gridJSON runsRemaining maxRuns", `SELECT created_at_ms, id, name, grid_json, runs_remaining, max_runs FROM bpcs WHERE owner_id = $1 ORDER BY created_at_ms`, byID},
	{"stations", "id systemId accessMode tollCredits stateJSON", `SELECT id, system_id, access_mode, toll_credits, state_json FROM shared_structures WHERE owner_id = $1 ORDER BY id`, byID},
	{"systemsChartedFirst", "chartedAt systemId", `SELECT first_charted_at_ms, system_id FROM system_discoveries WHERE first_charted_by = $1 ORDER BY first_charted_at_ms`,
		func(_, callsign string) string { return callsign }},
	{"movements", "at reason asset out in", `SELECT created_at_ms, reason, asset, debit, credit FROM ledger_entries WHERE account = $1 ORDER BY created_at_ms, id`,
		func(id, _ string) string { return "player:" + id }},
}

func (q exportQuery) read(rows rowScanner) ([]ExportRow, error) {
	names := strings.Fields(q.fields)
	out := []ExportRow{}
	for rows.Next() {
		values, into := make([]any, len(names)), make([]any, len(names))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return nil, err
		}
		row := ExportRow{}
		for i, name := range names {
			switch v := values[i].(type) {
			case int64:
				if name == "at" || strings.HasSuffix(name, "At") {
					if v > 0 {
						row[name] = time.UnixMilli(v).UTC().Format(time.RFC3339)
					}
					continue
				}
				row[name] = v
			case string:
				if short, is := strings.CutSuffix(name, "JSON"); is && json.Valid([]byte(v)) {
					row[short] = json.RawMessage(v)
					continue
				}
				row[name] = v
			default:
				row[name] = v
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ExportPlayer(ctx context.Context, id, callsign string) (map[string][]ExportRow, error) {
	out := map[string][]ExportRow{}
	for _, q := range exportQueries {
		rows, err := s.conn.QueryContext(ctx, q.sql, q.arg(id, callsign))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", q.kind, err)
		}
		out[q.kind], err = q.read(rows)
		_ = rows.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", q.kind, err)
		}
	}
	return out, nil
}

func (s *PostgresStore) ExportPlayer(ctx context.Context, id, callsign string) (map[string][]ExportRow, error) {
	out := map[string][]ExportRow{}
	for _, q := range exportQueries {
		rows, err := s.conn.Query(ctx, q.sql, q.arg(id, callsign))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", q.kind, err)
		}
		out[q.kind], err = q.read(rows)
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", q.kind, err)
		}
	}
	return out, nil
}
