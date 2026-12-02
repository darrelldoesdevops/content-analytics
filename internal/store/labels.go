package store

import (
	"database/sql"
	"strings"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func dimensionColumns(prefix string) string {
	cols := make([]string, len(content.Dimensions))
	for i, d := range content.Dimensions {
		cols[i] = prefix + string(d)
	}
	return strings.Join(cols, ", ")
}

func loadLabels(tx *sql.Tx, labels []raw.PieceLabels, pieces map[content.PieceID]bool) error {
	insert := `INSERT INTO piece_labels (piece_id, ` + dimensionColumns("") + `, tactic, raw_path) VALUES (?` +
		strings.Repeat(", ?", len(content.Dimensions)+2) + `)`
	for _, p := range labels {
		if !pieces[p.Piece] {
			pieces[p.Piece] = true
			if _, err := tx.Exec(`INSERT INTO pieces (id, batch, name) VALUES (?, ?, ?)`, string(p.Piece), nullable(p.Batch), p.Name); err != nil {
				return err
			}
		}
		args := []any{string(p.Piece)}
		for _, d := range content.Dimensions {
			args = append(args, nullable(p.Labels[d]))
		}
		args = append(args, nullable(p.Tactic), p.Path)
		if _, err := tx.Exec(insert, args...); err != nil {
			return err
		}
	}
	return nil
}

// LabelledNumber is one known number at a Check-in of a Post whose Piece has
// Labels, with its Multiple, nil when there is no baseline yet. A Label left
// out is absent from Labels.
type LabelledNumber struct {
	Piece    string
	Metric   string
	Multiple *float64
	Labels   map[content.Dimension]string
}

// LabelledNumbers is every known number at the Check-in of a Post whose Piece
// has Labels, across all history.
func LabelledNumbers(db Queryer, checkIn string) ([]LabelledNumber, error) {
	rows, err := db.Query(`
		SELECT p.piece_id, x.metric, x.multiple, `+dimensionColumns("l.")+`
		FROM multiples x JOIN posts p ON p.id = x.post_id JOIN piece_labels l ON l.piece_id = p.piece_id
		WHERE x.check_in = ?
		ORDER BY p.piece_id, p.platform`, checkIn)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []LabelledNumber
	for rows.Next() {
		r := LabelledNumber{Labels: map[content.Dimension]string{}}
		values := make([]sql.NullString, len(content.Dimensions))
		var multiple sql.NullFloat64
		dest := []any{&r.Piece, &r.Metric, &multiple}
		for i := range values {
			dest = append(dest, &values[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, d := range content.Dimensions {
			if values[i].Valid {
				r.Labels[d] = values[i].String
			}
		}
		if multiple.Valid {
			r.Multiple = &multiple.Float64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PostTypes is each Post's type by its id; a Post whose type is unknown is
// left out.
func PostTypes(db Queryer) (map[string]content.PostType, error) {
	rows, err := db.Query(`SELECT id, post_type FROM posts WHERE post_type IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]content.PostType{}
	for rows.Next() {
		var id string
		var t content.PostType
		if err := rows.Scan(&id, &t); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

type LabelRow struct {
	Piece      string
	Registered bool
	Labels     map[content.Dimension]string
	Tactic     string
}

func Labels(db Queryer, piece string) ([]LabelRow, error) {
	rows, err := db.Query(`
		SELECT pc.id, l.piece_id IS NOT NULL, `+dimensionColumns("l.")+`, l.tactic
		FROM pieces pc LEFT JOIN piece_labels l ON l.piece_id = pc.id
		WHERE lower(?1) IN (lower(pc.id), lower(pc.name))
		ORDER BY pc.id`, piece)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []LabelRow
	for rows.Next() {
		r := LabelRow{Labels: map[content.Dimension]string{}}
		values := make([]sql.NullString, len(content.Dimensions)+1)
		dest := []any{&r.Piece, &r.Registered}
		for i := range values {
			dest = append(dest, &values[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, d := range content.Dimensions {
			if values[i].Valid {
				r.Labels[d] = values[i].String
			}
		}
		r.Tactic = values[len(content.Dimensions)].String
		out = append(out, r)
	}
	return out, rows.Err()
}
