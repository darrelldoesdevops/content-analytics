CREATE TABLE contract_tables (
	table_name TEXT PRIMARY KEY,
	meaning    TEXT NOT NULL
);
CREATE TABLE contract_columns (
	table_name  TEXT NOT NULL REFERENCES contract_tables(table_name),
	column_name TEXT NOT NULL,
	meaning     TEXT NOT NULL,
	unit        TEXT,
	PRIMARY KEY (table_name, column_name)
);
CREATE TABLE metrics (
	name    TEXT PRIMARY KEY,
	unit    TEXT NOT NULL,
	meaning TEXT NOT NULL
);
CREATE TABLE platform_metrics (
	platform TEXT NOT NULL,
	metric   TEXT NOT NULL REFERENCES metrics(name),
	PRIMARY KEY (platform, metric)
);
CREATE TABLE check_ins (
	name      TEXT PRIMARY KEY,
	age_hours   REAL NOT NULL,
	limit_hours REAL NOT NULL,
	metrics     TEXT NOT NULL CHECK (metrics IN ('views', 'all'))
);
CREATE TABLE pieces (
	id    TEXT PRIMARY KEY,
	batch TEXT,
	name  TEXT NOT NULL
);
CREATE TABLE posts (
	id                 TEXT PRIMARY KEY,
	piece_id           TEXT NOT NULL REFERENCES pieces(id),
	platform           TEXT NOT NULL CHECK (platform IN ('youtube', 'tiktok', 'instagram')),
	url                TEXT,
	planned_publish_at TEXT,
	published_at       TEXT,
	age_from           TEXT NOT NULL CHECK (age_from IN ('published', 'planned', 'unknown')),
	UNIQUE (piece_id, platform)
);
CREATE TABLE numbers (
	post_id   TEXT NOT NULL REFERENCES posts(id),
	metric    TEXT NOT NULL REFERENCES metrics(name),
	value     NUMERIC NOT NULL,
	kind      TEXT NOT NULL CHECK (kind IN ('poll', 'daily')),
	source    TEXT NOT NULL CHECK (source IN ('api', 'studio_export', 'manual')),
	read_at   TEXT NOT NULL,
	as_of     TEXT NOT NULL,
	age_hours REAL,
	raw_path  TEXT NOT NULL,
	PRIMARY KEY (post_id, metric, as_of, kind, source)
);
CREATE TABLE observations (
	post_id   TEXT NOT NULL REFERENCES posts(id),
	check_in  TEXT NOT NULL REFERENCES check_ins(name),
	metric    TEXT NOT NULL REFERENCES metrics(name),
	due_at    TEXT,
	status    TEXT NOT NULL CHECK (status IN ('read', 'not_yet_read', 'not_on_platform')),
	value     NUMERIC,
	read_at   TEXT,
	as_of     TEXT,
	age_hours REAL,
	kind      TEXT CHECK (kind IN ('poll', 'daily')),
	source    TEXT CHECK (source IN ('api', 'studio_export', 'manual')),
	raw_path  TEXT,
	PRIMARY KEY (post_id, check_in, metric),
	CHECK ((status = 'read') = (value IS NOT NULL)),
	CHECK (status <> 'read' OR (read_at IS NOT NULL AND as_of IS NOT NULL AND kind IS NOT NULL AND source IS NOT NULL AND raw_path IS NOT NULL))
);
CREATE TABLE per_view_metrics (
	name      TEXT PRIMARY KEY,
	numerator TEXT NOT NULL REFERENCES metrics(name),
	unit      TEXT NOT NULL,
	meaning   TEXT NOT NULL
);
CREATE TABLE multiples (
	post_id        TEXT NOT NULL REFERENCES posts(id),
	check_in       TEXT NOT NULL REFERENCES check_ins(name),
	metric         TEXT NOT NULL,
	value          NUMERIC NOT NULL,
	baseline       NUMERIC,
	baseline_posts INTEGER NOT NULL CHECK (baseline_posts BETWEEN 0 AND 30),
	multiple       REAL,
	status         TEXT NOT NULL CHECK (status IN ('multiple', 'no_baseline_yet')),
	PRIMARY KEY (post_id, check_in, metric),
	CHECK ((baseline IS NULL) = (baseline_posts = 0)),
	CHECK ((status = 'multiple') = (multiple IS NOT NULL)),
	CHECK (status <> 'multiple' OR (baseline > 0 AND baseline_posts >= 5))
);
CREATE TABLE benchmarks (
	name       TEXT NOT NULL,
	metric     TEXT,
	applies_to TEXT,
	relation   TEXT NOT NULL CHECK (relation IN ('about', 'at_least', 'above', 'between')),
	low        REAL NOT NULL,
	high       REAL,
	unit       TEXT NOT NULL,
	as_written TEXT NOT NULL,
	source     TEXT NOT NULL,
	reference  TEXT,
	CHECK ((relation = 'between') = (high IS NOT NULL))
);
CREATE TABLE piece_labels (
	piece_id       TEXT PRIMARY KEY REFERENCES pieces(id),
	job            TEXT CHECK (job <> ''),
	topic          TEXT CHECK (topic <> ''),
	format         TEXT CHECK (format <> ''),
	look           TEXT CHECK (look <> ''),
	opening        TEXT CHECK (opening <> ''),
	call_to_action TEXT CHECK (call_to_action <> ''),
	tactic         TEXT CHECK (tactic <> ''),
	raw_path       TEXT NOT NULL
);
CREATE TABLE account_totals (
	platform    TEXT NOT NULL CHECK (platform IN ('youtube', 'tiktok', 'instagram')),
	metric      TEXT NOT NULL,
	value       NUMERIC NOT NULL,
	from_day    TEXT NOT NULL,
	through_day TEXT NOT NULL,
	read_at     TEXT NOT NULL,
	source      TEXT NOT NULL CHECK (source IN ('api', 'studio_export', 'manual')),
	raw_path    TEXT NOT NULL,
	PRIMARY KEY (platform, metric, from_day, through_day, raw_path),
	CHECK (from_day <= through_day)
);
CREATE TABLE daily_pass_sources (
	pass_date    TEXT NOT NULL,
	source       TEXT NOT NULL,
	status       TEXT NOT NULL CHECK (status IN ('read', 'skipped')),
	reason       TEXT,
	last_read_on TEXT,
	days_unread  INTEGER,
	listed       INTEGER NOT NULL,
	due_reads    INTEGER NOT NULL,
	raw_reads    INTEGER NOT NULL,
	archived_responses INTEGER NOT NULL,
	run_path     TEXT NOT NULL,
	PRIMARY KEY (pass_date, source),
	CHECK ((status = 'skipped') = (reason IS NOT NULL)),
	CHECK ((last_read_on IS NULL) = (days_unread IS NULL))
);
CREATE TABLE raw_reads (
	id           INTEGER PRIMARY KEY,
	post_id      TEXT,
	link         TEXT,
	kind         TEXT NOT NULL CHECK (kind IN ('poll', 'daily')),
	source       TEXT NOT NULL CHECK (source IN ('api', 'studio_export', 'manual')),
	read_at      TEXT NOT NULL,
	as_of        TEXT NOT NULL,
	entered_at   TEXT,
	published_at TEXT,
	url          TEXT,
	replaces_id  INTEGER REFERENCES raw_reads(id),
	raw_path     TEXT NOT NULL,
	recorded_at  TEXT NOT NULL,
	CHECK ((post_id IS NULL) <> (link IS NULL)),
	CHECK (replaces_id IS NULL OR replaces_id < id)
);
CREATE TABLE raw_read_numbers (
	read_id INTEGER NOT NULL REFERENCES raw_reads(id),
	metric  TEXT NOT NULL,
	value   NUMERIC NOT NULL,
	PRIMARY KEY (read_id, metric)
);
CREATE TABLE sheet_posts (
	raw_path           TEXT NOT NULL,
	sheet_row          INTEGER NOT NULL,
	post_id            TEXT NOT NULL,
	piece_id           TEXT NOT NULL,
	batch              TEXT NOT NULL,
	piece_name         TEXT NOT NULL,
	platform           TEXT NOT NULL CHECK (platform IN ('youtube', 'tiktok', 'instagram')),
	url                TEXT,
	planned_publish_at TEXT,
	published_at       TEXT,
	recorded_at        TEXT NOT NULL,
	PRIMARY KEY (raw_path, sheet_row)
);
CREATE TABLE registered_pieces (
	raw_path       TEXT NOT NULL,
	registered_at  TEXT NOT NULL,
	piece_id       TEXT NOT NULL,
	batch          TEXT NOT NULL,
	piece_name     TEXT NOT NULL,
	job            TEXT CHECK (job <> ''),
	topic          TEXT CHECK (topic <> ''),
	format         TEXT CHECK (format <> ''),
	look           TEXT CHECK (look <> ''),
	opening        TEXT CHECK (opening <> ''),
	call_to_action TEXT CHECK (call_to_action <> ''),
	tactic         TEXT CHECK (tactic <> ''),
	recorded_at    TEXT NOT NULL,
	PRIMARY KEY (raw_path, piece_id)
);
CREATE TABLE registered_links (
	raw_path TEXT NOT NULL,
	piece_id TEXT NOT NULL,
	platform TEXT NOT NULL CHECK (platform IN ('youtube', 'tiktok', 'instagram')),
	url      TEXT NOT NULL,
	PRIMARY KEY (raw_path, piece_id, platform),
	FOREIGN KEY (raw_path, piece_id) REFERENCES registered_pieces(raw_path, piece_id)
);
CREATE TABLE listed_posts (
	id           INTEGER PRIMARY KEY,
	platform     TEXT NOT NULL CHECK (platform IN ('youtube', 'tiktok', 'instagram')),
	listed_key   TEXT NOT NULL,
	url          TEXT NOT NULL,
	published_at TEXT,
	raw_path     TEXT NOT NULL,
	recorded_at  TEXT NOT NULL
);
CREATE TABLE daily_passes (
	pass_date   TEXT PRIMARY KEY,
	started_at  TEXT NOT NULL,
	finished_at TEXT NOT NULL,
	recorded_at TEXT NOT NULL
);
CREATE TABLE run_records (
	id              INTEGER PRIMARY KEY,
	pass_date       TEXT NOT NULL REFERENCES daily_passes(pass_date),
	pass_started_at TEXT NOT NULL,
	attempted_at    TEXT NOT NULL,
	pass            TEXT NOT NULL CHECK (pass IN ('full', 'retry', 'late_reads')),
	source          TEXT NOT NULL,
	status          TEXT NOT NULL CHECK (status IN ('read', 'skipped')),
	reason          TEXT,
	last_read_on    TEXT,
	listed          INTEGER NOT NULL,
	new_posts       TEXT NOT NULL,
	due             TEXT NOT NULL,
	reads           INTEGER NOT NULL,
	archived        TEXT NOT NULL,
	recorded_at     TEXT NOT NULL,
	CHECK ((status = 'skipped') = (reason IS NOT NULL))
);
CREATE TABLE schema_migrations (
	version    INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
);
CREATE TABLE calls (
	id           INTEGER PRIMARY KEY,
	made_on      TEXT NOT NULL,
	batch        TEXT NOT NULL,
	check_in     TEXT NOT NULL,
	worked       TEXT,
	did_not_work TEXT,
	to_repeat    TEXT,
	replaces_id  INTEGER REFERENCES calls(id),
	recorded_at  TEXT NOT NULL,
	CHECK (replaces_id IS NULL OR replaces_id < id)
);
CREATE TRIGGER raw_reads_no_update BEFORE UPDATE ON raw_reads BEGIN SELECT RAISE(ABORT, 'raw_reads is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER raw_reads_no_delete BEFORE DELETE ON raw_reads BEGIN SELECT RAISE(ABORT, 'raw_reads is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER raw_reads_no_overwrite BEFORE INSERT ON raw_reads WHEN EXISTS (SELECT 1 FROM raw_reads o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'raw_reads is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER raw_read_numbers_no_update BEFORE UPDATE ON raw_read_numbers BEGIN SELECT RAISE(ABORT, 'raw_read_numbers is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER raw_read_numbers_no_delete BEFORE DELETE ON raw_read_numbers BEGIN SELECT RAISE(ABORT, 'raw_read_numbers is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER raw_read_numbers_no_overwrite BEFORE INSERT ON raw_read_numbers WHEN EXISTS (SELECT 1 FROM raw_read_numbers o WHERE o.read_id = NEW.read_id AND o.metric = NEW.metric) BEGIN SELECT RAISE(ABORT, 'raw_read_numbers is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER sheet_posts_no_update BEFORE UPDATE ON sheet_posts BEGIN SELECT RAISE(ABORT, 'sheet_posts is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER sheet_posts_no_delete BEFORE DELETE ON sheet_posts BEGIN SELECT RAISE(ABORT, 'sheet_posts is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER sheet_posts_no_overwrite BEFORE INSERT ON sheet_posts WHEN EXISTS (SELECT 1 FROM sheet_posts o WHERE o.raw_path = NEW.raw_path AND o.sheet_row = NEW.sheet_row) BEGIN SELECT RAISE(ABORT, 'sheet_posts is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER registered_pieces_no_update BEFORE UPDATE ON registered_pieces BEGIN SELECT RAISE(ABORT, 'registered_pieces is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER registered_pieces_no_delete BEFORE DELETE ON registered_pieces BEGIN SELECT RAISE(ABORT, 'registered_pieces is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER registered_pieces_no_overwrite BEFORE INSERT ON registered_pieces WHEN EXISTS (SELECT 1 FROM registered_pieces o WHERE o.raw_path = NEW.raw_path AND o.piece_id = NEW.piece_id) BEGIN SELECT RAISE(ABORT, 'registered_pieces is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER registered_links_no_update BEFORE UPDATE ON registered_links BEGIN SELECT RAISE(ABORT, 'registered_links is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER registered_links_no_delete BEFORE DELETE ON registered_links BEGIN SELECT RAISE(ABORT, 'registered_links is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER registered_links_no_overwrite BEFORE INSERT ON registered_links WHEN EXISTS (SELECT 1 FROM registered_links o WHERE o.raw_path = NEW.raw_path AND o.piece_id = NEW.piece_id AND o.platform = NEW.platform) BEGIN SELECT RAISE(ABORT, 'registered_links is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER listed_posts_no_update BEFORE UPDATE ON listed_posts BEGIN SELECT RAISE(ABORT, 'listed_posts is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER listed_posts_no_delete BEFORE DELETE ON listed_posts BEGIN SELECT RAISE(ABORT, 'listed_posts is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER listed_posts_no_overwrite BEFORE INSERT ON listed_posts WHEN EXISTS (SELECT 1 FROM listed_posts o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'listed_posts is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER account_totals_no_update BEFORE UPDATE ON account_totals BEGIN SELECT RAISE(ABORT, 'account_totals is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER account_totals_no_delete BEFORE DELETE ON account_totals BEGIN SELECT RAISE(ABORT, 'account_totals is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER account_totals_no_overwrite BEFORE INSERT ON account_totals WHEN EXISTS (SELECT 1 FROM account_totals o WHERE o.platform = NEW.platform AND o.metric = NEW.metric AND o.from_day = NEW.from_day AND o.through_day = NEW.through_day AND o.raw_path = NEW.raw_path) BEGIN SELECT RAISE(ABORT, 'account_totals is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER daily_passes_no_update BEFORE UPDATE ON daily_passes BEGIN SELECT RAISE(ABORT, 'daily_passes is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER daily_passes_no_delete BEFORE DELETE ON daily_passes BEGIN SELECT RAISE(ABORT, 'daily_passes is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER daily_passes_no_overwrite BEFORE INSERT ON daily_passes WHEN EXISTS (SELECT 1 FROM daily_passes o WHERE o.pass_date = NEW.pass_date) BEGIN SELECT RAISE(ABORT, 'daily_passes is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER run_records_no_update BEFORE UPDATE ON run_records BEGIN SELECT RAISE(ABORT, 'run_records is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER run_records_no_delete BEFORE DELETE ON run_records BEGIN SELECT RAISE(ABORT, 'run_records is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER run_records_no_overwrite BEFORE INSERT ON run_records WHEN EXISTS (SELECT 1 FROM run_records o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'run_records is insert-only: a row with this key is already recorded'); END;
CREATE TRIGGER calls_no_update BEFORE UPDATE ON calls BEGIN SELECT RAISE(ABORT, 'calls is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER calls_no_delete BEFORE DELETE ON calls BEGIN SELECT RAISE(ABORT, 'calls is insert-only: insert a row that replaces the wrong one instead'); END;
CREATE TRIGGER calls_no_overwrite BEFORE INSERT ON calls WHEN EXISTS (SELECT 1 FROM calls o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'calls is insert-only: a row with this key is already recorded'); END;
