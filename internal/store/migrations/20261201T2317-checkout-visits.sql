CREATE TABLE checkout_reads (
	id          INTEGER PRIMARY KEY,
	span        TEXT NOT NULL CHECK (span IN ('day', 'since')),
	endpoint    TEXT NOT NULL CHECK (endpoint IN ('aggregate', 'count')),
	since_at    TEXT NOT NULL,
	until_at    TEXT NOT NULL,
	visitors    NUMERIC,
	pageviews   NUMERIC,
	vercel_since TEXT,
	reason      TEXT,
	read_at     TEXT NOT NULL,
	raw_path    TEXT NOT NULL,
	recorded_at TEXT NOT NULL,
	CHECK ((reason IS NULL) = (visitors IS NOT NULL OR pageviews IS NOT NULL))
);
CREATE TABLE checkout_visits (
	span         TEXT NOT NULL CHECK (span IN ('day', 'since')),
	from_day     TEXT NOT NULL,
	through_day  TEXT NOT NULL,
	status       TEXT NOT NULL CHECK (status IN ('read', 'not_read')),
	visitors     NUMERIC,
	pageviews    NUMERIC,
	as_of        TEXT,
	basis        TEXT CHECK (basis IN ('vercel_count', 'sum_of_days')),
	days_missing TEXT,
	goal_visitors INTEGER,
	includes_own_traffic INTEGER NOT NULL CHECK (includes_own_traffic = 1),
	reason       TEXT,
	read_at      TEXT,
	raw_path     TEXT,
	PRIMARY KEY (span, from_day),
	CHECK (reason IS NULL OR status = 'not_read'),
	CHECK ((status = 'read') = (visitors IS NOT NULL OR pageviews IS NOT NULL)),
	CHECK ((span = 'since') = (basis IS NOT NULL AND days_missing IS NOT NULL AND goal_visitors IS NOT NULL))
);
CREATE TRIGGER checkout_reads_no_update BEFORE UPDATE ON checkout_reads BEGIN SELECT RAISE(ABORT, 'checkout_reads is insert-only: insert a later read instead'); END;
CREATE TRIGGER checkout_reads_no_delete BEFORE DELETE ON checkout_reads BEGIN SELECT RAISE(ABORT, 'checkout_reads is insert-only: insert a later read instead'); END;
CREATE TRIGGER checkout_reads_no_overwrite BEFORE INSERT ON checkout_reads WHEN EXISTS (SELECT 1 FROM checkout_reads o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'checkout_reads is insert-only: a row with this key is already recorded'); END;
