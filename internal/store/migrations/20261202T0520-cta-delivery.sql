ALTER TABLE registered_pieces ADD COLUMN cta_delivery TEXT CHECK (cta_delivery <> '');
ALTER TABLE piece_labels ADD COLUMN cta_delivery TEXT CHECK (cta_delivery <> '');
