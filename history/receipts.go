package history

import "time"

// Receipt statuses, in increasing order: a later status replaces an earlier one.
const (
	ReceiptDelivered = 1
	ReceiptRead      = 2
	ReceiptPlayed    = 3
)

// receiptsSchema records who received and read our own messages.
const receiptsSchema = `
CREATE TABLE IF NOT EXISTS receipts (
	wa_id  TEXT NOT NULL,
	user   TEXT NOT NULL,
	status INTEGER NOT NULL,
	time   INTEGER NOT NULL,
	PRIMARY KEY (wa_id, user)
);
`

// Receipt is one recipient's latest status for a message.
type Receipt struct {
	User   string
	Status int
	Time   time.Time
}

// SaveReceipt records a delivery, read or played receipt. A lower status
// never replaces a higher one (a late "delivered" after "read").
func (s *Store) SaveReceipt(waID, user string, status int, t time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO receipts (wa_id, user, status, time) VALUES (?, ?, ?, ?)
		 ON CONFLICT(wa_id, user) DO UPDATE SET status = excluded.status, time = excluded.time
		 WHERE excluded.status > receipts.status`,
		waID, user, status, t.Unix())
	return err
}

// Receipts lists who received or read a message, highest status first.
func (s *Store) Receipts(waID string) ([]Receipt, error) {
	rows, err := s.db.Query(
		`SELECT user, status, time FROM receipts WHERE wa_id = ? ORDER BY status DESC, time ASC`, waID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Receipt
	for rows.Next() {
		var (
			r  Receipt
			ts int64
		)
		if err := rows.Scan(&r.User, &r.Status, &ts); err != nil {
			return nil, err
		}
		r.Time = time.Unix(ts, 0)
		out = append(out, r)
	}
	return out, rows.Err()
}
