package store

// No column has a DEFAULT: a number that was not read stays NULL or has no
// row, never 0. TestNoColumnDefaults holds this.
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
}
