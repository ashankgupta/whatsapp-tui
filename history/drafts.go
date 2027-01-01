package history

import "encoding/json"

// draftsSchema holds the unsent message of each chat.
const draftsSchema = `
CREATE TABLE IF NOT EXISTS drafts (
	chat_jid TEXT PRIMARY KEY,
	text     TEXT NOT NULL,
	mentions TEXT NOT NULL DEFAULT ''
);
`

// Draft is an unsent message. Mentions maps each "@Name" in the text to the
// member it stands for.
type Draft struct {
	Text     string
	Mentions map[string]string
}

// SaveDraft stores the unsent message of a chat. An empty text removes it.
func (s *Store) SaveDraft(chatJID string, d Draft) error {
	if d.Text == "" {
		_, err := s.db.Exec(`DELETE FROM drafts WHERE chat_jid = ?`, chatJID)
		return err
	}
	mentions := ""
	if len(d.Mentions) > 0 {
		raw, err := json.Marshal(d.Mentions)
		if err != nil {
			return err
		}
		mentions = string(raw)
	}
	_, err := s.db.Exec(
		`INSERT INTO drafts (chat_jid, text, mentions) VALUES (?, ?, ?)
		 ON CONFLICT(chat_jid) DO UPDATE SET text = excluded.text, mentions = excluded.mentions`,
		chatJID, d.Text, mentions)
	return err
}

// Drafts returns every unsent message by chat.
func (s *Store) Drafts() (map[string]Draft, error) {
	rows, err := s.db.Query(`SELECT chat_jid, text, mentions FROM drafts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	drafts := map[string]Draft{}
	for rows.Next() {
		var (
			chat, mentions string
			d              Draft
		)
		if err := rows.Scan(&chat, &d.Text, &mentions); err != nil {
			return nil, err
		}
		if mentions != "" {
			if err := json.Unmarshal([]byte(mentions), &d.Mentions); err != nil {
				return nil, err
			}
		}
		drafts[chat] = d
	}
	return drafts, rows.Err()
}
