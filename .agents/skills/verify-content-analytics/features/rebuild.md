# Rebuild from the archive

`ca rebuild` imports the response archive under `data/raw/` into a new store: the one-time import of a `data/` written before the store was the record, and the second recovery path when `store.sql` is lost too. It refuses a store that already holds the record unless given `--force`, because it drops what only the store holds (run records, Calls, reads added by SQL).

## Sub-features

- `rebuild-import` imports sheets, typed reads (with their replacements), registrations and collector responses with nothing lost: `ca show` is the same before and after.
- `rebuild-old-store` makes every writing command refuse a store built from files before the change, naming `ca rebuild`.
- `rebuild-guard` refuses to replace a store that holds the record without `--force`.
- `rebuild-contract` lists every table and column in `contract_tables` and `contract_columns`.

## How to get to it (user POV)

- Once, after this change merges: `ca rebuild --data data` on the real `data/` (Darrell or the parent session runs it).
- After losing both `store.sqlite` and `store.sql`: `ca rebuild --force`.

## Driving it with the ca CLI

Preconditions:

- A `data/` written the old way: build the old `ca` from `main` before this change (`git archive <old-main> | tar -x -C "$RUN/old" && (cd "$RUN/old" && go build -o ../ca-old ./cmd/ca)`), then in a non-clone `$OLD=$(mktemp -d)` run `ca-old import-sheet testdata/t01-sheet.csv --batch t01`, `ca-old register testdata/t01 --labels testdata/labels.yaml`, `ca-old read t01-A2 youtube --views 6400 --at "2026-01-07 17:30"` and the same with `--views 640 --replaces <that read's raw path>`, each with `--data "$OLD"`. The old `ca` ignores `CA_NOW`, so run every command in this recipe without it.

- **Old store refused.** Run `"$RUN/ca" read t01-A1 tiktok --views 1 --no-push --data "$OLD"`. Exit 1: `store.sqlite was built from data/raw/ before the store became the record; run ca rebuild once`.
- **Import.** Save `ca-old show t01 --data "$OLD"`, then run `"$RUN/ca" rebuild --no-push --data "$OLD"`. Stdout `imported .../raw/ into the store: 7 posts, 18 numbers, 10 observations read`. `"$RUN/ca" show t01 --data "$OLD"` is identical to the saved output, and so is `show t01-A2-youtube` (24h views `640`, the replaced `6400` left out).
- **Record rows.** Run `sqlite3 -readonly "$OLD/store.sqlite" "SELECT count(*), count(replaces_id) FROM raw_reads"`. `6|1`.
- **Contract.** Run `sqlite3 -readonly "$OLD/store.sqlite" "SELECT table_name FROM contract_tables ORDER BY 1"`. It lists every name in `SELECT name FROM sqlite_master WHERE type = 'table'`, including `raw_reads`, `raw_read_numbers`, `sheet_posts`, `registered_pieces`, `registered_links`, `listed_posts`, `daily_passes`, `run_records`, `calls` and `schema_migrations`.
- **Guard.** Run `"$RUN/ca" rebuild --no-push --data "$OLD"` again. Exit 1 naming `ca restore`.

## Gotchas

- `store.sqlite` is ignored by the data repo; `store.sql` is not. Prove a rebuild with the database and `store.sql`, not `git status` alone.
- An archived response under `raw/<source>/` needs that source's parser compiled into `ca`. `raw/fake/` responses only parse in the verification build.
