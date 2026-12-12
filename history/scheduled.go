package history

import (
	"database/sql"
	"time"
)

// Scheduled message states.
const (
	ScheduledPending   = "pending"   // waiting for its time
	ScheduledSending   = "sending"   // claimed by the app or the background timer
	ScheduledSent      = "sent"      // delivered to WhatsApp
	ScheduledFailed    = "failed"    // gave up; see Error
	ScheduledMissed    = "missed"    // came due too long ago to send without asking
	ScheduledCancelled = "cancelled" // removed by the user
)

// Scheduled is a message waiting to be sent later.
type Scheduled struct {
	ID       int64
	ChatJID  string
	Text     string // the message, or the caption when FilePath is set
	FilePath string // a copy of the file to send, if any
	SendAt   time.Time
	Created  time.Time
	WaID     string // WhatsApp message ID, chosen before the first attempt
	Status   string
	Error    string
	Attempts int
}

const scheduledSchema = `
CREATE TABLE IF NOT EXISTS scheduled (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_jid  TEXT NOT NULL,
	text      TEXT NOT NULL DEFAULT '',
	file_path TEXT NOT NULL DEFAULT '',
	send_at   INTEGER NOT NULL,
	created   INTEGER NOT NULL,
	wa_id     TEXT NOT NULL DEFAULT '',
	status    TEXT NOT NULL DEFAULT 'pending',
	error     TEXT NOT NULL DEFAULT '',
	attempts  INTEGER NOT NULL DEFAULT 0,
	claimed   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_scheduled_due ON scheduled(status, send_at);
`

const scheduledColumns = `id, chat_jid, text, file_path, send_at, created, wa_id, status, error, attempts`

func scanScheduled(rows *sql.Rows) ([]Scheduled, error) {
	defer rows.Close()
	var out []Scheduled
	for rows.Next() {
		var (
			s               Scheduled
			sendAt, created int64
		)
		if err := rows.Scan(&s.ID, &s.ChatJID, &s.Text, &s.FilePath, &sendAt, &created,
			&s.WaID, &s.Status, &s.Error, &s.Attempts); err != nil {
			return nil, err
		}
		s.SendAt, s.Created = time.Unix(sendAt, 0), time.Unix(created, 0)
		out = append(out, s)
	}
	return out, rows.Err()
}

// AddScheduled stores a new scheduled message and returns its ID.
func (s *Store) AddScheduled(item Scheduled) (int64, error) {
	if item.Created.IsZero() {
		item.Created = time.Now()
	}
	res, err := s.db.Exec(
		`INSERT INTO scheduled (chat_jid, text, file_path, send_at, created, status) VALUES (?, ?, ?, ?, ?, ?)`,
		item.ChatJID, item.Text, item.FilePath, item.SendAt.Unix(), item.Created.Unix(), ScheduledPending,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetScheduled returns one scheduled message.
func (s *Store) GetScheduled(id int64) (Scheduled, bool, error) {
	rows, err := s.db.Query(`SELECT `+scheduledColumns+` FROM scheduled WHERE id = ?`, id)
	if err != nil {
		return Scheduled{}, false, err
	}
	list, err := scanScheduled(rows)
	if err != nil || len(list) == 0 {
		return Scheduled{}, false, err
	}
	return list[0], true, nil
}

// ListScheduled returns the messages still to deal with (pending, sending,
// failed or missed), soonest first. With chat set, only that chat's.
func (s *Store) ListScheduled(chat string) ([]Scheduled, error) {
	query := `SELECT ` + scheduledColumns + ` FROM scheduled
		WHERE status IN ('pending', 'sending', 'failed', 'missed')`
	args := []any{}
	if chat != "" {
		query += ` AND chat_jid = ?`
		args = append(args, chat)
	}
	rows, err := s.db.Query(query+` ORDER BY send_at, id`, args...)
	if err != nil {
		return nil, err
	}
	return scanScheduled(rows)
}

// DueScheduled returns pending messages whose time has come.
func (s *Store) DueScheduled(now time.Time) ([]Scheduled, error) {
	rows, err := s.db.Query(`SELECT `+scheduledColumns+` FROM scheduled
		WHERE status = 'pending' AND send_at <= ? ORDER BY send_at, id`, now.Unix())
	if err != nil {
		return nil, err
	}
	return scanScheduled(rows)
}

// HasDueScheduled reports cheaply whether anything is due, so the
// background timer can exit without connecting when nothing is.
func (s *Store) HasDueScheduled(now time.Time) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM scheduled WHERE status = 'pending' AND send_at <= ?`, now.Unix()).Scan(&n)
	return n > 0, err
}

// ClaimScheduled marks a pending message as being sent, so the app and the
// background timer never both send it. The WhatsApp message ID is fixed on
// the first claim, so a retry after a crash reuses it and WhatsApp drops
// the duplicate. It reports whether this caller got the message, and the ID
// to send with.
func (s *Store) ClaimScheduled(id int64, newWaID string, now time.Time) (bool, string, error) {
	res, err := s.db.Exec(
		`UPDATE scheduled SET status = 'sending', claimed = ?, attempts = attempts + 1,
		   wa_id = CASE WHEN wa_id = '' THEN ? ELSE wa_id END
		 WHERE id = ? AND status = 'pending'`,
		now.Unix(), newWaID, id,
	)
	if err != nil {
		return false, "", err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, "", err
	}
	var waID string
	err = s.db.QueryRow(`SELECT wa_id FROM scheduled WHERE id = ?`, id).Scan(&waID)
	return err == nil, waID, err
}

// RecoverScheduled puts messages back in line whose sender stopped (for
// example the computer slept) before finishing.
func (s *Store) RecoverScheduled(stuckSince time.Time) error {
	_, err := s.db.Exec(`UPDATE scheduled SET status = 'pending' WHERE status = 'sending' AND claimed < ?`, stuckSince.Unix())
	return err
}

// FinishScheduled records a scheduled message as sent.
func (s *Store) FinishScheduled(id int64) error {
	_, err := s.db.Exec(`UPDATE scheduled SET status = 'sent', error = '' WHERE id = ?`, id)
	return err
}

// FailScheduled records a failed attempt. With retry the message goes back
// in line; otherwise it stays failed until the user resends or cancels it.
func (s *Store) FailScheduled(id int64, reason string, retry bool) error {
	status := ScheduledFailed
	if retry {
		status = ScheduledPending
	}
	_, err := s.db.Exec(`UPDATE scheduled SET status = ?, error = ? WHERE id = ?`, status, reason, id)
	return err
}

// MissScheduled sets aside a message that came due too long ago.
func (s *Store) MissScheduled(id int64) error {
	_, err := s.db.Exec(`UPDATE scheduled SET status = 'missed' WHERE id = ? AND status = 'pending'`, id)
	return err
}

// CancelScheduled removes a message that hasn't been sent. It reports
// whether there was one to cancel.
func (s *Store) CancelScheduled(id int64) (bool, error) {
	res, err := s.db.Exec(`UPDATE scheduled SET status = 'cancelled'
		WHERE id = ? AND status IN ('pending', 'failed', 'missed')`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RescheduleScheduled sets a new time for a message that hasn't been sent
// (also to retry a failed or missed one). It reports whether it could.
func (s *Store) RescheduleScheduled(id int64, at time.Time) (bool, error) {
	res, err := s.db.Exec(`UPDATE scheduled SET status = 'pending', send_at = ?, error = '', attempts = 0
		WHERE id = ? AND status IN ('pending', 'failed', 'missed')`, at.Unix(), id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
