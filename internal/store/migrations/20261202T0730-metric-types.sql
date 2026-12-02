ALTER TABLE metrics ADD COLUMN post_types TEXT CHECK (json_valid(post_types));
