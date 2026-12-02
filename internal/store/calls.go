package store

import (
	"database/sql"
	"encoding/json"
	"time"
)

// Call is one row of calls: Darrell's dated conclusion from a Batch read,
// kept with the numbers he was shown. An empty text field is NULL.
type Call struct {
	ID           int64
	MadeOn       string
	Batch        string
	CheckIn      string
	Worked       string
	DidNotWork   string
	ToRepeat     string
	MovedBy      string
	PostsShown   json.RawMessage
	MediansShown json.RawMessage
	LabelsShown  json.RawMessage
	RecordedAt   time.Time
}

// InsertCall adds a Call to the record and returns its id.
func InsertCall(db *sql.DB, c Call) (int64, error) {
	res, err := db.Exec(`INSERT INTO calls (made_on, batch, check_in, worked, did_not_work, to_repeat, moved_by, posts_shown, medians_shown, labels_shown, recorded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.MadeOn, c.Batch, c.CheckIn, nullable(c.Worked), nullable(c.DidNotWork), nullable(c.ToRepeat), nullable(c.MovedBy),
		nullable(string(c.PostsShown)), nullable(string(c.MediansShown)), nullable(string(c.LabelsShown)), recTime(c.RecordedAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Calls is every Call, newest first, or only the Batch's when batch is not
// empty.
func Calls(db Queryer, batch string) ([]Call, error) {
	rows, err := db.Query(`
		SELECT id, made_on, batch, check_in, COALESCE(worked, ''), COALESCE(did_not_work, ''), COALESCE(to_repeat, ''),
		       COALESCE(moved_by, ''), COALESCE(posts_shown, ''), COALESCE(medians_shown, ''), COALESCE(labels_shown, ''), recorded_at
		FROM calls WHERE ?1 = '' OR batch = ?1 ORDER BY id DESC`, batch)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Call
	for rows.Next() {
		var c Call
		var posts, medians, labels, at string
		if err := rows.Scan(&c.ID, &c.MadeOn, &c.Batch, &c.CheckIn, &c.Worked, &c.DidNotWork, &c.ToRepeat, &c.MovedBy, &posts, &medians, &labels, &at); err != nil {
			return nil, err
		}
		c.PostsShown, c.MediansShown, c.LabelsShown = rawJSON(posts), rawJSON(medians), rawJSON(labels)
		if c.RecordedAt, err = parseRec(at); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func rawJSON(s string) json.RawMessage {
	if s == "" {
		return nil
	}
	return json.RawMessage(s)
}
