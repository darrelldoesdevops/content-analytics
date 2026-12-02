CREATE TABLE youtube_reach_by_source (
	post_id               TEXT NOT NULL,
	day                   TEXT NOT NULL,
	traffic_source_type   TEXT NOT NULL,
	traffic_source        TEXT,
	impressions           NUMERIC NOT NULL,
	click_through_percent NUMERIC,
	report_id             TEXT NOT NULL,
	create_time           TEXT NOT NULL,
	raw_path              TEXT NOT NULL,
	PRIMARY KEY (post_id, day, traffic_source_type)
);
