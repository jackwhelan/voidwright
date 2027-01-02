package store

import "context"

// What a Report can be about.
const (
	ReportChat     = "chat"
	ReportStation  = "station"
	ReportContract = "contract"
	ReportPilot    = "pilot"
)

// Report is one player's complaint about something another wrote. It keeps its own copy of the
// text, because chat moves on and names can change.
type Report struct {
	ID               string `json:"id"`
	Kind             string `json:"kind"`
	TargetID         string `json:"targetId"`  // the message, station, contract or pilot
	MessageID        string `json:"messageId"` // the same for all reports of one text
	Channel          string `json:"channel"`
	Text             string `json:"text"`
	SentAtMs         int64  `json:"sentAtMs"`
	ReportedID       string `json:"reportedId"`
	ReportedCallsign string `json:"reportedCallsign"`
	ReporterID       string `json:"reporterId"`
	ReporterCallsign string `json:"reporterCallsign"`
	Reason           string `json:"reason"`
	CreatedAtMs      int64  `json:"createdAtMs"`
	ClosedAtMs       int64  `json:"closedAtMs"` // when the operator dealt with it, or 0
}

// ReasonDanger is for what cannot wait: someone in danger, or harm to a child.
const ReasonDanger = "danger"

const (
	// A player can report a text once, and only make it more urgent afterwards. The table is older than reports of names, hence its name.
	reportsTable = `CREATE TABLE IF NOT EXISTS chat_reports (
		id TEXT PRIMARY KEY,
		message_id TEXT NOT NULL,
		channel TEXT NOT NULL,
		text TEXT NOT NULL,
		sent_at_ms BIGINT NOT NULL,
		reported_id TEXT NOT NULL,
		reported_callsign TEXT NOT NULL,
		reporter_id TEXT NOT NULL,
		reporter_callsign TEXT NOT NULL,
		reason TEXT NOT NULL,
		created_at_ms BIGINT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'chat',
		target_id TEXT NOT NULL DEFAULT '',
		closed_at_ms BIGINT NOT NULL DEFAULT 0,
		UNIQUE (message_id, reporter_id)
	)`
	saveReportSQL = `INSERT INTO chat_reports (id, message_id, channel, text, sent_at_ms, reported_id, reported_callsign,
		reporter_id, reporter_callsign, reason, created_at_ms, kind, target_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (message_id, reporter_id) DO UPDATE SET reason = excluded.reason WHERE excluded.reason = '` + ReasonDanger + `' AND chat_reports.closed_at_ms = 0`
	loadReportsSQL = `SELECT id, message_id, channel, text, sent_at_ms, reported_id, reported_callsign,
		reporter_id, reporter_callsign, reason, created_at_ms, kind, target_id, closed_at_ms FROM chat_reports ORDER BY created_at_ms DESC, id DESC`
	closeReportsSQL = `UPDATE chat_reports SET closed_at_ms = $1 WHERE closed_at_ms = 0 AND kind = $2 AND target_id = $3`
	pruneChatSQL    = `DELETE FROM chat_messages WHERE ts < $1`
	pruneReportsSQL = `DELETE FROM chat_reports WHERE created_at_ms < $1`
	deleteChatSQL   = `DELETE FROM chat_messages WHERE id = $1`
)

func (r Report) values() []any {
	return []any{r.ID, r.MessageID, r.Channel, r.Text, r.SentAtMs, r.ReportedID, r.ReportedCallsign,
		r.ReporterID, r.ReporterCallsign, r.Reason, r.CreatedAtMs, r.Kind, r.TargetID}
}

func scanReports(rows rowScanner) ([]Report, error) {
	out := make([]Report, 0)
	for rows.Next() {
		var r Report
		if err := rows.Scan(&r.ID, &r.MessageID, &r.Channel, &r.Text, &r.SentAtMs, &r.ReportedID, &r.ReportedCallsign,
			&r.ReporterID, &r.ReporterCallsign, &r.Reason, &r.CreatedAtMs, &r.Kind, &r.TargetID, &r.ClosedAtMs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const (
	// FormerPilot stands where a deleted player's callsign was. Callsigns have no spaces, so nobody can take it.
	FormerPilot = "Former pilot"
	// deletedAccount keeps the ledger balanced once nothing in it says whose entries these were.
	deletedAccount = "player:deleted"
)

type statement struct {
	sql  string
	args []any
}

// deletePlayerStatements erase a player and take their name off what others still use.
// Each argument is used once and in order, which both databases understand.
func deletePlayerStatements(id, callsign string) []statement {
	return []statement{
		{`DELETE FROM players WHERE id = $1`, []any{id}},
		{`DELETE FROM player_parts WHERE owner_id = $1`, []any{id}},
		{`DELETE FROM chat_messages WHERE from_player_id = $1`, []any{id}},
		{`DELETE FROM chat_reports WHERE reported_id = $1`, []any{id}},
		// The report's own ID keeps it unique once the reporter is gone.
		{`UPDATE chat_reports SET reporter_id = id, reporter_callsign = $1 WHERE reporter_id = $2`, []any{FormerPilot, id}},
		{`DELETE FROM market_orders WHERE owner_id = $1`, []any{id}},
		{`DELETE FROM bpcs WHERE owner_id = $1`, []any{id}},
		{`UPDATE contracts SET issuer_id = '', issuer_callsign = $1, title = '' WHERE issuer_id = $2`, []any{FormerPilot, id}},
		{`UPDATE contracts SET assignee_id = '', assignee_callsign = $1 WHERE assignee_id = $2`, []any{FormerPilot, id}},
		{`UPDATE shared_structures SET owner_id = '', owner_callsign = $1 WHERE owner_id = $2`, []any{FormerPilot, id}},
		{`UPDATE system_discoveries SET first_charted_by = $1 WHERE first_charted_by = $2`, []any{FormerPilot, callsign}},
		{`UPDATE ledger_entries SET account = $1 WHERE account = $2`, []any{deletedAccount, "player:" + id}},
	}
}

// renamePlayerStatements give a player another callsign wherever the old one shows. Reports keep the
// old one in their text. Signing in with formerly works too, unless it is "".
func renamePlayerStatements(id, from, to, formerly string) []statement {
	return []statement{
		{`UPDATE players SET callsign = $1, renamed_from = $2 WHERE id = $3`, []any{to, formerly, id}},
		{`UPDATE chat_messages SET from_callsign = $1 WHERE from_player_id = $2`, []any{to, id}},
		{`UPDATE chat_reports SET reported_callsign = $1 WHERE reported_id = $2`, []any{to, id}},
		{`UPDATE chat_reports SET reporter_callsign = $1 WHERE reporter_id = $2`, []any{to, id}},
		{`UPDATE market_orders SET owner_callsign = $1 WHERE owner_id = $2`, []any{to, id}},
		{`UPDATE bpcs SET creator_callsign = $1 WHERE owner_id = $2`, []any{to, id}},
		{`UPDATE contracts SET issuer_callsign = $1 WHERE issuer_id = $2`, []any{to, id}},
		{`UPDATE contracts SET assignee_callsign = $1 WHERE assignee_id = $2`, []any{to, id}},
		{`UPDATE shared_structures SET owner_callsign = $1 WHERE owner_id = $2`, []any{to, id}},
		{`UPDATE system_discoveries SET first_charted_by = $1 WHERE first_charted_by = $2`, []any{to, from}},
	}
}

func (s *SQLiteStore) RenamePlayer(ctx context.Context, id, from, to, formerly string) error {
	return s.runAll(ctx, renamePlayerStatements(id, from, to, formerly))
}

func (s *PostgresStore) RenamePlayer(ctx context.Context, id, from, to, formerly string) error {
	return s.runAll(ctx, renamePlayerStatements(id, from, to, formerly))
}

// RenamePlayerSoon takes its turn among the other writes. The channel then gets the result.
func (q *Queue) RenamePlayerSoon(id, from, to, formerly string) <-chan error {
	result := make(chan error, 1)
	q.addWrite(&queuedWrite{
		what:       "callsign",
		do:         func(ctx context.Context, st Store) error { return st.RenamePlayer(ctx, id, from, to, formerly) },
		doneLocked: func(err error) { result <- err },
	})
	return result
}

func (s *SQLiteStore) CloseReports(ctx context.Context, kind, targetID string, atMs int64) error {
	_, err := s.conn.ExecContext(ctx, closeReportsSQL, atMs, kind, targetID)
	return err
}

func (s *PostgresStore) CloseReports(ctx context.Context, kind, targetID string, atMs int64) error {
	_, err := s.conn.Exec(ctx, closeReportsSQL, atMs, kind, targetID)
	return err
}

func (q *Queue) CloseReports(_ context.Context, kind, targetID string, atMs int64) error {
	return q.add("closed reports", func(ctx context.Context, st Store) error { return st.CloseReports(ctx, kind, targetID, atMs) })
}

func (s *SQLiteStore) DeletePlayer(ctx context.Context, id, callsign string) error {
	return s.runAll(ctx, deletePlayerStatements(id, callsign))
}

func (s *SQLiteStore) SaveReport(ctx context.Context, r Report) error {
	_, err := s.conn.ExecContext(ctx, saveReportSQL, r.values()...)
	return err
}

func (s *SQLiteStore) LoadReports(ctx context.Context) ([]Report, error) {
	rows, err := s.conn.QueryContext(ctx, loadReportsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReports(rows)
}

func (s *SQLiteStore) DeleteChat(ctx context.Context, id string) error {
	_, err := s.conn.ExecContext(ctx, deleteChatSQL, id)
	return err
}

func (s *SQLiteStore) PruneChat(ctx context.Context, beforeMs int64) error {
	for _, sql := range []string{pruneChatSQL, pruneReportsSQL} {
		if _, err := s.conn.ExecContext(ctx, sql, beforeMs); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) DeletePlayer(ctx context.Context, id, callsign string) error {
	return s.runAll(ctx, deletePlayerStatements(id, callsign))
}

func (s *PostgresStore) SaveReport(ctx context.Context, r Report) error {
	_, err := s.conn.Exec(ctx, saveReportSQL, r.values()...)
	return err
}

func (s *PostgresStore) LoadReports(ctx context.Context) ([]Report, error) {
	rows, err := s.conn.Query(ctx, loadReportsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReports(rows)
}

func (s *PostgresStore) DeleteChat(ctx context.Context, id string) error {
	_, err := s.conn.Exec(ctx, deleteChatSQL, id)
	return err
}

func (s *PostgresStore) PruneChat(ctx context.Context, beforeMs int64) error {
	for _, sql := range []string{pruneChatSQL, pruneReportsSQL} {
		if _, err := s.conn.Exec(ctx, sql, beforeMs); err != nil {
			return err
		}
	}
	return nil
}

func (q *Queue) SaveReport(_ context.Context, r Report) error {
	return q.add("report", func(ctx context.Context, st Store) error { return st.SaveReport(ctx, r) })
}

func (q *Queue) DeleteChat(_ context.Context, id string) error {
	return q.add("chat removal", func(ctx context.Context, st Store) error { return st.DeleteChat(ctx, id) })
}

// DeletePlayerSoon deletes a player once every write made before it is done, so that none of
// those can bring anything back. The channel then gets the result.
func (q *Queue) DeletePlayerSoon(id, callsign string) <-chan error {
	result := make(chan error, 1)
	q.addWrite(&queuedWrite{
		what: "account deletion",
		do:   func(ctx context.Context, st Store) error { return st.DeletePlayer(ctx, id, callsign) },
		doneLocked: func(err error) {
			if err == nil {
				delete(q.unsaved, id)
				delete(q.failed, id)
			}
			result <- err
		},
	})
	return result
}
