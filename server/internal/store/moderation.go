package store

import "context"

// ChatReport is one player's complaint about a chat message. It keeps its own copy of the text,
// because the chat itself moves on.
type ChatReport struct {
	ID               string `json:"id"`
	MessageID        string `json:"messageId"`
	Channel          string `json:"channel"`
	Text             string `json:"text"`
	SentAtMs         int64  `json:"sentAtMs"`
	ReportedID       string `json:"reportedId"`
	ReportedCallsign string `json:"reportedCallsign"`
	ReporterID       string `json:"reporterId"`
	ReporterCallsign string `json:"reporterCallsign"`
	Reason           string `json:"reason"`
	CreatedAtMs      int64  `json:"createdAtMs"`
}

const (
	// A player can report a message once.
	chatReportsTable = `CREATE TABLE IF NOT EXISTS chat_reports (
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
		UNIQUE (message_id, reporter_id)
	)`
	saveChatReportSQL = `INSERT INTO chat_reports (id, message_id, channel, text, sent_at_ms, reported_id, reported_callsign,
		reporter_id, reporter_callsign, reason, created_at_ms) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (message_id, reporter_id) DO NOTHING`
	loadChatReportsSQL = `SELECT id, message_id, channel, text, sent_at_ms, reported_id, reported_callsign,
		reporter_id, reporter_callsign, reason, created_at_ms FROM chat_reports ORDER BY created_at_ms DESC, id DESC`
	pruneChatSQL        = `DELETE FROM chat_messages WHERE ts < $1`
	pruneChatReportsSQL = `DELETE FROM chat_reports WHERE created_at_ms < $1`
	deleteChatSQL       = `DELETE FROM chat_messages WHERE id = $1`
)

func (r ChatReport) values() []any {
	return []any{r.ID, r.MessageID, r.Channel, r.Text, r.SentAtMs, r.ReportedID, r.ReportedCallsign,
		r.ReporterID, r.ReporterCallsign, r.Reason, r.CreatedAtMs}
}

func scanChatReports(rows rowScanner) ([]ChatReport, error) {
	out := make([]ChatReport, 0)
	for rows.Next() {
		var r ChatReport
		if err := rows.Scan(&r.ID, &r.MessageID, &r.Channel, &r.Text, &r.SentAtMs, &r.ReportedID, &r.ReportedCallsign,
			&r.ReporterID, &r.ReporterCallsign, &r.Reason, &r.CreatedAtMs); err != nil {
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

func (s *SQLiteStore) DeletePlayer(ctx context.Context, id, callsign string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, st := range deletePlayerStatements(id, callsign) {
		if _, err := tx.ExecContext(ctx, st.sql, st.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) SaveChatReport(ctx context.Context, r ChatReport) error {
	_, err := s.db.ExecContext(ctx, saveChatReportSQL, r.values()...)
	return err
}

func (s *SQLiteStore) LoadChatReports(ctx context.Context) ([]ChatReport, error) {
	rows, err := s.db.QueryContext(ctx, loadChatReportsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChatReports(rows)
}

func (s *SQLiteStore) DeleteChat(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, deleteChatSQL, id)
	return err
}

func (s *SQLiteStore) PruneChat(ctx context.Context, beforeMs int64) error {
	for _, sql := range []string{pruneChatSQL, pruneChatReportsSQL} {
		if _, err := s.db.ExecContext(ctx, sql, beforeMs); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) DeletePlayer(ctx context.Context, id, callsign string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, st := range deletePlayerStatements(id, callsign) {
		if _, err := tx.Exec(ctx, st.sql, st.args...); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) SaveChatReport(ctx context.Context, r ChatReport) error {
	_, err := s.pool.Exec(ctx, saveChatReportSQL, r.values()...)
	return err
}

func (s *PostgresStore) LoadChatReports(ctx context.Context) ([]ChatReport, error) {
	rows, err := s.pool.Query(ctx, loadChatReportsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChatReports(rows)
}

func (s *PostgresStore) DeleteChat(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, deleteChatSQL, id)
	return err
}

func (s *PostgresStore) PruneChat(ctx context.Context, beforeMs int64) error {
	for _, sql := range []string{pruneChatSQL, pruneChatReportsSQL} {
		if _, err := s.pool.Exec(ctx, sql, beforeMs); err != nil {
			return err
		}
	}
	return nil
}

func (q *Queue) SaveChatReport(ctx context.Context, r ChatReport) error {
	ctx = context.WithoutCancel(ctx)
	q.add("chat report", func() error { return q.Store.SaveChatReport(ctx, r) })
	return nil
}

func (q *Queue) DeleteChat(ctx context.Context, id string) error {
	ctx = context.WithoutCancel(ctx)
	q.add("chat removal", func() error { return q.Store.DeleteChat(ctx, id) })
	return nil
}

// DeletePlayerSoon deletes a player once every write made before it is done, so that none of
// those can bring anything back. The channel then gets the result.
func (q *Queue) DeletePlayerSoon(ctx context.Context, id, callsign string) <-chan error {
	ctx = context.WithoutCancel(ctx)
	result := make(chan error, 1)
	q.add("account deletion", func() error {
		err := q.Store.DeletePlayer(ctx, id, callsign)
		result <- err
		return err
	})
	return result
}
