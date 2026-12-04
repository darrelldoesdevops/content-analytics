package store

import (
	"database/sql"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// TypedListings is the listed keys of a Platform's Posts that a listing has
// already given a type. A Post's type never changes, so a collector need not
// ask for it again.
func TypedListings(db *sql.DB, p content.Platform) (map[string]bool, error) {
	rows, err := db.Query(`SELECT DISTINCT listed_key FROM listed_posts WHERE platform = ? AND post_type IS NOT NULL`, string(p))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	typed := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		typed[key] = true
	}
	return typed, rows.Err()
}

// ListedTypes is the type the latest typed listing gave each listed key of a
// Platform's Posts.
func ListedTypes(db *sql.DB, p content.Platform) (map[string]content.PostType, error) {
	rows, err := db.Query(`SELECT listed_key, post_type FROM listed_posts WHERE platform = ? AND post_type IS NOT NULL ORDER BY id`, string(p))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	types := map[string]content.PostType{}
	for rows.Next() {
		var key, typ string
		if err := rows.Scan(&key, &typ); err != nil {
			return nil, err
		}
		types[key] = content.PostType(typ)
	}
	return types, rows.Err()
}
