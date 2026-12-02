CREATE TABLE post_links (
	id          INTEGER PRIMARY KEY,
	post_id     TEXT NOT NULL,
	piece_id    TEXT NOT NULL,
	platform    TEXT NOT NULL CHECK (platform IN ('youtube', 'tiktok', 'instagram')),
	url         TEXT NOT NULL,
	source      TEXT NOT NULL CHECK (source IN ('by_hand', 'planned_time')),
	entered_at  TEXT NOT NULL,
	raw_path    TEXT NOT NULL,
	recorded_at TEXT NOT NULL
);
CREATE TRIGGER post_links_no_update BEFORE UPDATE ON post_links BEGIN SELECT RAISE(ABORT, 'post_links is insert-only: insert a later link instead'); END;
CREATE TRIGGER post_links_no_delete BEFORE DELETE ON post_links BEGIN SELECT RAISE(ABORT, 'post_links is insert-only: insert a later link instead'); END;
CREATE TRIGGER post_links_no_overwrite BEFORE INSERT ON post_links WHEN EXISTS (SELECT 1 FROM post_links o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'post_links is insert-only: a row with this key is already recorded'); END;
