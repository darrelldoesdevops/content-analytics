CREATE TABLE youtube_reach_reports (
	report_id   TEXT PRIMARY KEY,
	job_id      TEXT NOT NULL,
	start_time  TEXT NOT NULL,
	end_time    TEXT NOT NULL,
	create_time TEXT NOT NULL,
	read_at     TEXT NOT NULL,
	raw_path    TEXT NOT NULL,
	recorded_at TEXT NOT NULL,
	CHECK (julianday(end_time) >= julianday(start_time))
);
CREATE TABLE youtube_reach_rows (
	id                    INTEGER PRIMARY KEY,
	report_id             TEXT NOT NULL REFERENCES youtube_reach_reports (report_id),
	day                   TEXT NOT NULL,
	video_id              TEXT NOT NULL,
	traffic_source_type   TEXT NOT NULL,
	traffic_source_detail TEXT NOT NULL,
	operating_system      TEXT NOT NULL,
	device_type           TEXT NOT NULL,
	impressions           NUMERIC CHECK (impressions >= 0),
	ctr                   NUMERIC CHECK (ctr >= 0)
);
CREATE TRIGGER youtube_reach_reports_no_update BEFORE UPDATE ON youtube_reach_reports BEGIN SELECT RAISE(ABORT, 'youtube_reach_reports is insert-only: a backfill is a new report'); END;
CREATE TRIGGER youtube_reach_reports_no_delete BEFORE DELETE ON youtube_reach_reports BEGIN SELECT RAISE(ABORT, 'youtube_reach_reports is insert-only: a backfill is a new report'); END;
CREATE TRIGGER youtube_reach_reports_no_overwrite BEFORE INSERT ON youtube_reach_reports WHEN EXISTS (SELECT 1 FROM youtube_reach_reports o WHERE o.report_id = NEW.report_id) BEGIN SELECT RAISE(ABORT, 'youtube_reach_reports is insert-only: this report is already kept'); END;
CREATE TRIGGER youtube_reach_rows_no_update BEFORE UPDATE ON youtube_reach_rows BEGIN SELECT RAISE(ABORT, 'youtube_reach_rows is insert-only: a backfill is a new report'); END;
CREATE TRIGGER youtube_reach_rows_no_delete BEFORE DELETE ON youtube_reach_rows BEGIN SELECT RAISE(ABORT, 'youtube_reach_rows is insert-only: a backfill is a new report'); END;
CREATE TRIGGER youtube_reach_rows_no_overwrite BEFORE INSERT ON youtube_reach_rows WHEN EXISTS (SELECT 1 FROM youtube_reach_rows o WHERE o.id = NEW.id) BEGIN SELECT RAISE(ABORT, 'youtube_reach_rows is insert-only: a row with this key is already recorded'); END;
