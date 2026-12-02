ALTER TABLE multiples ADD COLUMN baseline_type TEXT CHECK (baseline_type IN ('short', 'long_form', 'live'));
