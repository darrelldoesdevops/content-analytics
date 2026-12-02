ALTER TABLE listed_posts ADD COLUMN post_type TEXT CHECK (post_type IN ('short', 'long_form', 'live'));
ALTER TABLE posts ADD COLUMN post_type TEXT CHECK (post_type IN ('short', 'long_form', 'live'));
