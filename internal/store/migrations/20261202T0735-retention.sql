CREATE TABLE retention_reads (
	id                             INTEGER PRIMARY KEY,
	link                           TEXT NOT NULL,
	check_in                       TEXT NOT NULL,
	elapsed_ratio                  NUMERIC NOT NULL CHECK (elapsed_ratio > 0 AND elapsed_ratio <= 1),
	audience_watch_ratio           NUMERIC NOT NULL CHECK (audience_watch_ratio >= 0),
	relative_retention_performance NUMERIC CHECK (relative_retention_performance BETWEEN 0 AND 1),
	as_of                          TEXT NOT NULL,
	read_at                        TEXT NOT NULL,
	raw_path                       TEXT NOT NULL,
	recorded_at                    TEXT NOT NULL
);
CREATE TABLE retention_curves (
	post_id                        TEXT NOT NULL REFERENCES posts(id),
	check_in                       TEXT NOT NULL REFERENCES check_ins(name),
	elapsed_ratio                  NUMERIC NOT NULL,
	audience_watch_ratio           NUMERIC NOT NULL,
	relative_retention_performance NUMERIC,
	as_of                          TEXT NOT NULL,
	read_at                        TEXT NOT NULL,
	raw_path                       TEXT NOT NULL,
	PRIMARY KEY (post_id, check_in, elapsed_ratio)
);
CREATE TRIGGER retention_reads_no_update BEFORE UPDATE ON retention_reads BEGIN SELECT RAISE(ABORT, 'retention_reads is insert-only: insert a later read instead'); END;
CREATE TRIGGER retention_reads_no_delete BEFORE DELETE ON retention_reads BEGIN SELECT RAISE(ABORT, 'retention_reads is insert-only: insert a later read instead'); END;
CREATE TRIGGER retention_reads_no_overwrite BEFORE INSERT ON retention_reads WHEN EXISTS (SELECT 1 FROM retention_reads o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'retention_reads is insert-only: a row with this key is already recorded'); END;
