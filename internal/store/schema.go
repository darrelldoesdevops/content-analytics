package store

const schema = `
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
`

const checkoutSchema = `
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
`

const postTypes = `
ALTER TABLE listed_posts ADD COLUMN post_type TEXT CHECK (post_type IN ('short', 'long_form', 'live'));
ALTER TABLE posts ADD COLUMN post_type TEXT CHECK (post_type IN ('short', 'long_form', 'live'));
`

const baselineTypes = `
ALTER TABLE multiples ADD COLUMN baseline_type TEXT CHECK (baseline_type IN ('short', 'long_form', 'live'));
`

const postLinks = `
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
`

type tableDoc struct {
	name    string
	meaning string
	columns []columnDoc
}

type columnDoc struct {
	name, meaning, unit string
}

const timeUnit = "UTC, RFC 3339"

var contract = []tableDoc{
	{"contract_tables", "Every contract table and what it holds. Query this and contract_columns first. PRAGMA user_version is the contract version; it goes up only when a column is renamed or removed (schema_migrations tracks migrations). Tables whose meaning starts with The record are the record of truth; every other table is worked out from them by ca recompute and must not be edited by hand.", []columnDoc{
		{"table_name", "Table name.", ""},
		{"meaning", "What one row is.", ""},
	}},
	{"contract_columns", "Every column of every contract table, with its meaning and unit.", []columnDoc{
		{"table_name", "Table name.", ""},
		{"column_name", "Column name.", ""},
		{"meaning", "What the column holds.", ""},
		{"unit", "Unit or format, NULL for plain text.", ""},
	}},
	{"metrics", "One row per metric a Post can be read for.", []columnDoc{
		{"name", "Metric name, as used in numbers.metric and observations.metric.", ""},
		{"unit", "count, seconds, hours or percent (0-100).", ""},
		{"meaning", "What the platform means by it.", ""},
	}},
	{"platform_metrics", "Which metrics exist on which Platform. A metric missing here does not exist on that Platform (status not_on_platform), which is different from not yet read.", []columnDoc{
		{"platform", "youtube, tiktok or instagram.", ""},
		{"metric", "metrics.name.", ""},
	}},
	{"check_ins", "The Check-ins every Post is judged at.", []columnDoc{
		{"name", "24h, 7d or 28d.", ""},
		{"age_hours", "Post age at which the Check-in falls due.", "hours"},
		{"limit_hours", "Latest Post age at which a number still counts for the Check-in. A later number stays in numbers but does not count; with no number in between, the Check-in stays not_yet_read.", "hours"},
		{"metrics", "views: only views are judged; all: every metric.", ""},
	}},
	{"pieces", "One row per Piece: one item Darrell made, published as one or more Posts.", []columnDoc{
		{"id", "Piece id: <batch>-<name>, for example sc01-D3.", ""},
		{"batch", "Batch the Piece belongs to; NULL when outside any Batch.", ""},
		{"name", "The Piece's name within its Batch, for example D3.", ""},
	}},
	{"posts", "One row per Post: one Piece on one Platform.", []columnDoc{
		{"id", "Post id: <piece id>-<platform>, for example sc01-D3-tiktok.", ""},
		{"piece_id", "pieces.id.", ""},
		{"platform", "youtube, tiktok or instagram.", ""},
		{"url", "Public link; NULL when not yet known.", ""},
		{"planned_publish_at", "Scheduled publish time; NULL when unknown.", timeUnit},
		{"published_at", "Actual publish time; NULL when not yet confirmed.", timeUnit},
		{"age_from", "What ages are measured from: published (published_at), planned (planned_publish_at) or unknown.", ""},
		{"post_type", "What the Platform says the Post is: short, long_form or live, from the latest listing that said; NULL when the Platform has not said.", ""},
	}},
	{"numbers", "Every number from every Raw read, one row per Post, metric and moment. Observations are chosen from these; reads that serve no Check-in (for example the sheet's 72h, or a read past a Check-in's limit_hours) stay here.", []columnDoc{
		{"post_id", "posts.id.", ""},
		{"metric", "metrics.name.", ""},
		{"value", "The running total (or average, or percent) the platform showed.", "metrics.unit"},
		{"kind", "poll: a running total as of read_at. daily: a total built from whole Pacific days, as of as_of.", ""},
		{"source", "api, studio_export or manual (typed by hand, including the batch sheets).", ""},
		{"read_at", "When the number was read.", timeUnit},
		{"as_of", "The moment the number stands at: read_at for a poll, midnight Pacific after the last day for a daily bucket.", timeUnit},
		{"age_hours", "Post age at as_of, from the time posts.age_from names; NULL when unknown.", "hours"},
		{"raw_path", "The Raw read it came from, relative to data/.", ""},
	}},
	{"observations", "One row per Post, Check-in and metric judged at that Check-in. A read row holds the first number at or after the Check-in's age and no later than its limit_hours, with the age it was actually read at.", []columnDoc{
		{"post_id", "posts.id.", ""},
		{"check_in", "check_ins.name.", ""},
		{"metric", "metrics.name.", ""},
		{"due_at", "When the Check-in falls due; NULL when the publish time is unknown.", timeUnit},
		{"status", "read; not_yet_read (exists on the Platform, no number between the Check-in's age and its limit_hours yet); not_on_platform (the Platform has no such number).", ""},
		{"value", "The number; NULL unless status is read. Never 0 for a missing number.", "metrics.unit"},
		{"read_at", "When the number was actually read; NULL unless read.", timeUnit},
		{"as_of", "The moment the number stands at; NULL unless read.", timeUnit},
		{"age_hours", "Post age at as_of, which can be later than the Check-in's age but never past its limit_hours; NULL unless read.", "hours"},
		{"kind", "poll or daily; NULL unless read.", ""},
		{"source", "api, studio_export or manual; NULL unless read.", ""},
		{"raw_path", "The Raw read it came from, relative to data/; NULL unless read.", ""},
	}},
	{"per_view_metrics", "One row per rate derived from two read numbers at the same Check-in: a metric per 100 views. It exists only where both numbers are read and views is above 0.", []columnDoc{
		{"name", "Per-view metric name, as used in multiples.metric.", ""},
		{"numerator", "metrics.name divided by views.", ""},
		{"unit", "percent (0-100): the numerator per 100 views.", ""},
		{"meaning", "What the rate is.", ""},
	}},
	{"multiples", "One row per read Observation and per per-view rate whose two numbers are read: its Baseline and Multiple. The Baseline is the median of the same Platform's 30 most recent Posts of the same type published before this one (by planned date when no publish time is known) with that metric known at the same Check-in, leaving out the Post's Batch. A Post with no type is compared with every Post on its Platform. Newer Posts never enter it, so a Multiple does not shift as they arrive. Not-read Observations never enter a Baseline.", []columnDoc{
		{"post_id", "posts.id.", ""},
		{"check_in", "check_ins.name.", ""},
		{"metric", "metrics.name or per_view_metrics.name.", ""},
		{"value", "The Post's number: observations.value, or the per-view rate.", "metrics.unit, or percent for a per-view rate"},
		{"baseline", "Median of the other Posts' numbers; with an even count, the mean of the two middle values. NULL when no other Post has the number.", "same as value"},
		{"baseline_posts", "How many Posts the Baseline rests on, 0 to 30.", "count"},
		{"multiple", "value divided by baseline. NULL unless status is multiple; never 0 or infinity for a missing Baseline.", "times"},
		{"status", "multiple: the Baseline is above 0 and rests on at least 5 Posts. no_baseline_yet: show the raw value with \"no baseline yet\".", ""},
		{"baseline_type", "posts.post_type of this Post: short, long_form or live, the only type its Baseline takes. NULL when the type is unknown (shown as \"type unknown\"): the Baseline then takes every Post on the Platform.", ""},
	}},
	{"benchmarks", "Outside reference values from a teacher's material (Maria Wendt, Lana Kearney). Shown beside a Multiple, never used to compute one or to judge.", []columnDoc{
		{"name", "What is measured, for example comments per view.", ""},
		{"metric", "metrics.name or per_view_metrics.name it sits beside; NULL when the store does not hold that number yet.", ""},
		{"applies_to", "Which Posts it is meant for, for example videos 30 seconds or shorter; NULL for any.", ""},
		{"relation", "about (low is the value), at_least, above (low is the bound) or between (low to high).", ""},
		{"low", "The value, or the lower bound.", "unit"},
		{"high", "The upper bound; NULL unless relation is between.", "unit"},
		{"unit", "percent (0-100) or views per day.", ""},
		{"as_written", "The value as the teacher gave it.", ""},
		{"source", "Maria Wendt or Lana Kearney.", ""},
		{"reference", "Where in the source material, when known.", ""},
	}},
	{"piece_labels", "One row per Piece in a registered Batch: its six Labels and its Tactic, from the Batch's latest registered pieces.json. An alias is stored as its value; a Label left out is NULL (unlabelled), never an empty string. A Piece with no row here has no Labels: its Batch was never registered, or its Batch's latest pieces.json leaves it out.", []columnDoc{
		{"piece_id", "pieces.id.", ""},
		{"job", "Job: what the Piece is meant to do. A value from labels.yaml, for example growth, trust or sales; NULL when unlabelled.", ""},
		{"topic", "Topic Label, a value from labels.yaml; NULL when unlabelled.", ""},
		{"format", "Format Label, a value from labels.yaml; NULL when unlabelled.", ""},
		{"look", "Look Label: how Darrell's own cut looks on screen, a value from labels.yaml; NULL when unlabelled.", ""},
		{"opening", "Opening Label, a value from labels.yaml; NULL when unlabelled.", ""},
		{"call_to_action", "Call to action Label, a value from labels.yaml; NULL when unlabelled.", ""},
		{"tactic", "Tactic: the one thing the Piece tries on purpose, in Darrell's words; NULL when none was given.", ""},
		{"raw_path", "The registered pieces.json it came from, relative to data/. The labels.yaml it was checked against sits beside it.", ""},
	}},
	{"account_totals", "One row per account-wide number a collector read for a Platform over a range of whole Pacific days. The same range read twice keeps both rows; the latest read_at is the current one.", []columnDoc{
		{"platform", "youtube, tiktok or instagram.", ""},
		{"metric", "The collector's name for the number, for example followers or net_follows. Not a metrics.name: account numbers are not Post numbers.", ""},
		{"value", "The number the Platform showed for the whole range. Can be negative for a net change. A number not read has no row, never 0.", ""},
		{"from_day", "First Pacific day the number covers.", "YYYY-MM-DD, Pacific"},
		{"through_day", "Last Pacific day the number covers, inclusive.", "YYYY-MM-DD, Pacific"},
		{"read_at", "When the number was read.", timeUnit},
		{"source", "api, studio_export or manual.", ""},
		{"raw_path", "The archived response it came from, relative to data/.", ""},
	}},
	{"daily_pass_sources", "One row per Daily pass and source, worked out from run_records: whether the source was read or skipped and why. A skipped source with days_unread is what the page shows as, for example, log in to TikTok again.", []columnDoc{
		{"pass_date", "Pacific day of the Daily pass.", "YYYY-MM-DD, Pacific"},
		{"source", "The collector, named as its raw/<source>/ folder, for example tiktok.", ""},
		{"status", "read, or skipped (for example an expired login).", ""},
		{"reason", "Why the source was skipped; NULL when read.", ""},
		{"last_read_on", "Last Pacific day the source was read, this pass included; NULL when never read.", "YYYY-MM-DD, Pacific"},
		{"days_unread", "Whole days from last_read_on to pass_date: 0 when read this pass; NULL when never read.", "days"},
		{"listed", "Posts the source listed this pass.", "count"},
		{"due_reads", "Post Check-ins that were due when the source was asked to read.", "count"},
		{"raw_reads", "Raw reads the source inserted into raw_reads that day.", "count"},
		{"archived_responses", "Responses the source archived under data/raw/ that day.", "count"},
		{"run_path", "Where the day's attempts are: run_records/<pass_date>.", ""},
	}},
	{"raw_reads", "The record: one row per Raw read, insert-only (UPDATE and DELETE are refused). A wrong read is corrected by inserting one whose replaces_id names it; numbers and observations then leave the replaced one out. Platform responses behind a read are archived under data/raw/.", []columnDoc{
		{"id", "Read id, in the order reads were recorded.", ""},
		{"post_id", "posts.id the read is of; NULL when a collector names the Post by link.", ""},
		{"link", "The Post's link as a collector gave it; NULL when post_id is set. Resolved to a Post on recompute.", ""},
		{"kind", "poll or daily, as in numbers.kind.", ""},
		{"source", "api, studio_export or manual.", ""},
		{"read_at", "When the numbers were read.", "UTC, RFC 3339 with fractions"},
		{"as_of", "The moment the numbers stand at, as in numbers.as_of.", "UTC, RFC 3339 with fractions"},
		{"entered_at", "When a hand-typed read was entered; NULL otherwise. Orders the links and publish times typed with reads.", "UTC, RFC 3339 with fractions"},
		{"published_at", "The Post's actual publish time typed with this read; NULL when not given.", "UTC, RFC 3339 with fractions"},
		{"url", "The Post's link typed with this read (ca read --url); NULL when not given.", ""},
		{"replaces_id", "raw_reads.id of an earlier read this one corrects; NULL otherwise.", ""},
		{"raw_path", "Where the read came from, relative to data/: an archived file under raw/, or a short note for a read inserted by SQL.", ""},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"raw_read_numbers", "The record: each number a Raw read holds, insert-only. A number not read has no row, never 0.", []columnDoc{
		{"read_id", "raw_reads.id.", ""},
		{"metric", "metrics.name.", ""},
		{"value", "The number as read.", "metrics.unit"},
	}},
	{"sheet_posts", "The record: one row per row of an imported batch sheet, as the Post it names. Insert-only.", []columnDoc{
		{"raw_path", "The sheet, archived under raw/sheet/, relative to data/.", ""},
		{"sheet_row", "The row's place in the sheet, from 1.", ""},
		{"post_id", "posts.id.", ""},
		{"piece_id", "pieces.id.", ""},
		{"batch", "The Batch the sheet was imported for.", ""},
		{"piece_name", "The Piece's name within its Batch.", ""},
		{"platform", "youtube, tiktok or instagram.", ""},
		{"url", "The link in the sheet; NULL when blank.", ""},
		{"planned_publish_at", "Scheduled publish time; NULL when blank.", "UTC, RFC 3339 with fractions"},
		{"published_at", "Actual publish time; NULL when blank.", "UTC, RFC 3339 with fractions"},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"registered_pieces", "The record: one row per Piece in each registered pieces.json, aliases turned into values. Insert-only; piece_labels shows each Batch's latest registration.", []columnDoc{
		{"raw_path", "The registered pieces.json, archived under raw/labels/, relative to data/.", ""},
		{"registered_at", "When the Batch was registered.", "UTC, RFC 3339 with fractions"},
		{"piece_id", "pieces.id.", ""},
		{"batch", "The Batch.", ""},
		{"piece_name", "The Piece's name within its Batch.", ""},
		{"job", "Job Label; NULL when unlabelled.", ""},
		{"topic", "Topic Label; NULL when unlabelled.", ""},
		{"format", "Format Label; NULL when unlabelled.", ""},
		{"look", "Look Label; NULL when unlabelled.", ""},
		{"opening", "Opening Label; NULL when unlabelled.", ""},
		{"call_to_action", "Call to action Label; NULL when unlabelled.", ""},
		{"tactic", "Tactic; NULL when none was given.", ""},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"registered_links", "The record: each Post link a registered pieces.json gives. Insert-only.", []columnDoc{
		{"raw_path", "registered_pieces.raw_path.", ""},
		{"piece_id", "registered_pieces.piece_id.", ""},
		{"platform", "youtube, tiktok or instagram.", ""},
		{"url", "The Post's link.", ""},
	}},
	{"listed_posts", "The record: one row per Post a collector listed, insert-only. A link matching a known Post is that Post; any other is the Post of the one Piece on that Platform planned within 15 minutes of its publish time, or else the only Post of its own Piece outside any Batch.", []columnDoc{
		{"id", "Listing id, in the order recorded.", ""},
		{"platform", "youtube, tiktok or instagram.", ""},
		{"listed_key", "The Platform's own id for the Post.", ""},
		{"url", "The Post's link.", ""},
		{"published_at", "Publish time the Platform gave; NULL when not given.", "UTC, RFC 3339 with fractions"},
		{"raw_path", "The archived response it came from, relative to data/.", ""},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
		{"post_type", "short, long_form or live, as the Platform gave it (YouTube creatorContentType); NULL when not given.", ""},
	}},
	{"daily_passes", "The record: one row per Pacific day that had its full Daily pass, insert-only. A day with a row only gets short passes.", []columnDoc{
		{"pass_date", "Pacific day of the Daily pass.", "YYYY-MM-DD, Pacific"},
		{"started_at", "When the full pass started.", "UTC, RFC 3339 with fractions"},
		{"finished_at", "When the full pass finished collecting.", "UTC, RFC 3339 with fractions"},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"run_records", "The record: one row per attempt at one source in one pass, insert-only. A source's state for a day is its full or retry attempt, plus the reads of later late_reads attempts; daily_pass_sources is worked out from it.", []columnDoc{
		{"id", "Attempt id, in the order recorded.", ""},
		{"pass_date", "daily_passes.pass_date.", "YYYY-MM-DD, Pacific"},
		{"pass_started_at", "When the pass this attempt belongs to started.", "UTC, RFC 3339 with fractions"},
		{"attempted_at", "When the attempt started.", "UTC, RFC 3339 with fractions"},
		{"pass", "full; retry (a short pass retrying a source skipped earlier that day); late_reads (a short pass reading Check-ins newly due or closing before the next morning).", ""},
		{"source", "The collector, named as its raw/<source>/ folder.", ""},
		{"status", "read or skipped.", ""},
		{"reason", "Why it was skipped; NULL when read.", ""},
		{"last_read_on", "Last Pacific day the source was read, as of this attempt; NULL when never read.", "YYYY-MM-DD, Pacific"},
		{"listed", "Posts the source listed in this attempt.", "count"},
		{"new_posts", "posts.id of the Posts first seen in this attempt.", "JSON array"},
		{"due", "The Check-ins the source was asked to read, as {post, check_in}.", "JSON array"},
		{"reads", "Raw reads this attempt inserted into raw_reads.", "count"},
		{"archived", "Responses this attempt archived under data/raw/, relative to data/.", "JSON array"},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"post_links", "The record: one row per link given to a Post with ca link, or by a pass that matched a listed Post to the one Piece planned within 15 minutes of its publish time; insert-only. A Post's latest entered link, here or with a typed read, is its link, and a later link of the same URL to another Post takes it over; a listed Post with that link is then that Post.", []columnDoc{
		{"id", "Link id, in the order recorded.", ""},
		{"post_id", "posts.id of the Post linked.", ""},
		{"piece_id", "pieces.id.", ""},
		{"platform", "youtube, tiktok or instagram.", ""},
		{"url", "The Post's link.", ""},
		{"source", "by_hand: ca link; planned_time: a pass matched it by planned publish time.", ""},
		{"entered_at", "When the link was entered.", "UTC, RFC 3339 with fractions"},
		{"raw_path", "The archived entry under raw/link/, relative to data/.", ""},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"schema_migrations", "One row per migration applied to this store, in order. ca applies any it lacks when it opens the store.", []columnDoc{
		{"version", "Migration number, from 1.", ""},
		{"applied_at", "When it was applied.", "UTC, RFC 3339 with fractions"},
	}},
	{"calls", "The record: Darrell's dated Calls, insert-only. A later Call whose replaces_id names an earlier one supersedes it.", []columnDoc{
		{"id", "Call id, in the order recorded.", ""},
		{"made_on", "Pacific day the Call was made.", "YYYY-MM-DD, Pacific"},
		{"batch", "The Batch judged.", ""},
		{"check_in", "check_ins.name it was judged at, or packaging.", ""},
		{"worked", "What worked, in Darrell's words; NULL when not said.", ""},
		{"did_not_work", "What didn't work; NULL when not said.", ""},
		{"to_repeat", "What to repeat; NULL when not said.", ""},
		{"replaces_id", "calls.id of an earlier Call this one supersedes; NULL otherwise.", ""},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"checkout_reads", "The record: one row per Vercel Web Analytics read of the checkout page (requestPath /), insert-only. Each covers one whole Pacific day, or the range from 2026-11-23 to the moment it was read. A row with a reason is a day Vercel refused. Counts include Darrell's own and QA visits.", []columnDoc{
		{"id", "Read id, in the order reads were recorded.", ""},
		{"span", "day: one whole Pacific day; since: from 2026-11-23 00:00 Pacific to until_at.", ""},
		{"endpoint", "aggregate: visits/aggregate, which reaches back only through the plan's reporting window; count: visits/count, which is not bounded by it.", ""},
		{"since_at", "Start of the window asked for, inclusive.", "UTC, RFC 3339 with fractions"},
		{"until_at", "End of the window asked for, inclusive.", "UTC, RFC 3339 with fractions"},
		{"visitors", "Vercel visitors in the window: a request hash that resets daily, so one person on three days counts three times. 0 when Vercel answered with no row for /; NULL when not read.", "count"},
		{"pageviews", "Vercel page views in the window. 0 when Vercel answered with no row for /; NULL when not read.", "count"},
		{"vercel_since", "The query.since Vercel echoed back, as written: shows whether Vercel moved the start, for example to a UTC day. NULL when none was echoed.", ""},
		{"reason", "Why a day has no numbers: Vercel's refusal of the visits/count for it. NULL for a read.", ""},
		{"read_at", "When Vercel was asked.", "UTC, RFC 3339 with fractions"},
		{"raw_path", "The archived response it came from, relative to data/.", ""},
		{"recorded_at", "When the row was inserted.", "UTC, RFC 3339 with fractions"},
	}},
	{"checkout_visits", "Checkout page visits worked out from checkout_reads: one row per Pacific day from 2026-11-23 through the day before the latest Daily pass or checkout read, and one since row counted against the goal. Every count includes Darrell's own and QA visits; nothing is subtracted.", []columnDoc{
		{"span", "day, or since: the whole range from 2026-11-23.", ""},
		{"from_day", "First Pacific day covered.", "YYYY-MM-DD, Pacific"},
		{"through_day", "Last Pacific day covered, inclusive. For a since row with basis vercel_count it is the day of as_of, which may be partial.", "YYYY-MM-DD, Pacific"},
		{"status", "read, or not_read: no read covers it, so its numbers stay NULL.", ""},
		{"visitors", "Visitors: for a day, its latest read; for since, see basis. NULL when not read, never 0.", "count"},
		{"pageviews", "Page views, as visitors. NULL when not read, never 0.", "count"},
		{"as_of", "The moment the numbers stand at: the end of the window read. NULL when not read.", timeUnit},
		{"basis", "since only: where the total came from. vercel_count: Vercel's visits/count of the whole range, taken with the latest checkout read; sum_of_days: that count is missing or older than the latest read, so the read days are added up. NULL for a day.", ""},
		{"days_missing", "since only: the days a sum_of_days total lacks because they were never read; [] for vercel_count. NULL for a day.", "JSON array of YYYY-MM-DD"},
		{"goal_visitors", "since only: the visitors the count is measured against. NULL for a day.", "count"},
		{"includes_own_traffic", "Always 1: the counts include Darrell's own and QA visits, which Vercel cannot separate.", ""},
		{"reason", "Why a not_read day stays missing, when Vercel refused it; NULL otherwise.", ""},
		{"read_at", "When the latest read behind the numbers was taken. NULL when not read.", timeUnit},
		{"raw_path", "The archived response behind the numbers, relative to data/. NULL when not read, or when summed from several days.", ""},
	}},
}
