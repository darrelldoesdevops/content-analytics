# Rebuild

`ca rebuild` remakes `store.sqlite` from `raw/` and `runs/` alone. The store is a working copy: deleting it and rebuilding gives the same tables, and every contract table is described in `contract_tables` and `contract_columns`.

## Sub-features

- `rebuild-from-nothing` makes the store from Raw reads and run records with no store present.
- `rebuild-same` gives the same rows as the store the pass built.
- `rebuild-contract` lists every table and column in `contract_tables` and `contract_columns`.
- `rebuild-no-zero` keeps a number not read as NULL, never 0.

## How to get to it (user POV)

- Run `ca rebuild` in a terminal.
- `ca pass`, `ca read` and `ca import-sheet` rebuild at their end.

## Driving it with the ca CLI

Preconditions:

- The Daily pass feature's first pass and skipped pass have run on `$DATA`.

- **From nothing.** Run `mv "$DATA/store.sqlite" "$RUN/evidence/before.sqlite"` then `CA_NOW="2026-01-16 09:00" "$RUN/ca" rebuild --data "$DATA"`. Exit 0 and stdout `rebuilt store: 8 posts, 25 numbers, 17 observations read`.
- **Same rows.** For each of `posts`, `numbers`, `observations`, `account_totals`, `daily_pass_sources`, compare `sqlite3 -readonly "$RUN/evidence/before.sqlite" "SELECT * FROM <table> ORDER BY 1,2,3"` with the same query on `$DATA/store.sqlite`. Identical output.
- **Contract.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT table_name FROM contract_tables ORDER BY 1"`. The list includes `account_totals` and `daily_pass_sources` and every name in `SELECT name FROM sqlite_master WHERE type = 'table'`.
- **No zero for missing.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT count(*) FROM observations WHERE status <> 'read' AND value IS NOT NULL"`. `0`.

## Gotchas

- `store.sqlite` is ignored by the data repo, so a rebuild changes no git state; prove it with the database, not `git status`.
- A Raw read under `raw/<source>/` needs that source's parser compiled into `ca`. `raw/fake/` reads only parse in a `ca` built from this repo.
