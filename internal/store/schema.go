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
	run_path     TEXT NOT NULL,
	PRIMARY KEY (pass_date, source),
	CHECK ((status = 'skipped') = (reason IS NOT NULL)),
	CHECK ((last_read_on IS NULL) = (days_unread IS NULL))
);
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
	{"contract_tables", "Every contract table and what it holds. Query this and contract_columns first. PRAGMA user_version is the contract version; it goes up only when a column is renamed or removed.", []columnDoc{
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
	{"multiples", "One row per read Observation and per per-view rate whose two numbers are read: its Baseline and Multiple. The Baseline is the median of the same Platform's 30 most recent Posts published before this one (by planned date when no publish time is known) with that metric known at the same Check-in, leaving out the Post's Batch. Newer Posts never enter it, so a Multiple does not shift as they arrive. Not-read Observations never enter a Baseline.", []columnDoc{
		{"post_id", "posts.id.", ""},
		{"check_in", "check_ins.name.", ""},
		{"metric", "metrics.name or per_view_metrics.name.", ""},
		{"value", "The Post's number: observations.value, or the per-view rate.", "metrics.unit, or percent for a per-view rate"},
		{"baseline", "Median of the other Posts' numbers; with an even count, the mean of the two middle values. NULL when no other Post has the number.", "same as value"},
		{"baseline_posts", "How many Posts the Baseline rests on, 0 to 30.", "count"},
		{"multiple", "value divided by baseline. NULL unless status is multiple; never 0 or infinity for a missing Baseline.", "times"},
		{"status", "multiple: the Baseline is above 0 and rests on at least 5 Posts. no_baseline_yet: show the raw value with \"no baseline yet\".", ""},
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
		{"raw_path", "The Raw read it came from, relative to data/.", ""},
	}},
	{"daily_pass_sources", "One row per Daily pass and source, from data/runs/<pass_date>.json: whether the source was read or skipped and why. A skipped source with days_unread is what the page shows as, for example, log in to TikTok again.", []columnDoc{
		{"pass_date", "Pacific day of the Daily pass.", "YYYY-MM-DD, Pacific"},
		{"source", "The collector, named as its raw/<source>/ folder, for example tiktok.", ""},
		{"status", "read, or skipped (for example an expired login).", ""},
		{"reason", "Why the source was skipped; NULL when read.", ""},
		{"last_read_on", "Last Pacific day the source was read, this pass included; NULL when never read.", "YYYY-MM-DD, Pacific"},
		{"days_unread", "Whole days from last_read_on to pass_date: 0 when read this pass; NULL when never read.", "days"},
		{"listed", "Posts the source listed this pass.", "count"},
		{"due_reads", "Post Check-ins that were due when the source was asked to read.", "count"},
		{"raw_reads", "Raw reads the source wrote this pass.", "count"},
		{"run_path", "The run record, relative to data/.", ""},
	}},
}
