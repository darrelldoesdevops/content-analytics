ALTER TABLE calls ADD COLUMN moved_by TEXT CHECK (moved_by <> '');
ALTER TABLE calls ADD COLUMN posts_shown TEXT CHECK (json_valid(posts_shown) AND json_type(posts_shown) = 'array');
ALTER TABLE calls ADD COLUMN medians_shown TEXT CHECK (json_valid(medians_shown) AND json_type(medians_shown) = 'array');
ALTER TABLE calls ADD COLUMN labels_shown TEXT CHECK (json_valid(labels_shown) AND json_type(labels_shown) = 'array');
ALTER TABLE calls ADD COLUMN checkout_shown TEXT CHECK (json_valid(checkout_shown) AND json_type(checkout_shown) = 'object');
ALTER TABLE calls ADD COLUMN previous_batch TEXT CHECK (previous_batch <> '');
