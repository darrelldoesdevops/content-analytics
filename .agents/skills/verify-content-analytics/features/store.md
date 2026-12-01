# The store is the record

`data/store.sqlite` is the record. Every write inserts rows, recomputes the worked-out tables, writes `data/store.sql` and commits it with the archived response. Reads cannot be changed or deleted; a fix by SQL is a new row that replaces the wrong one, then `ca recompute`. `ca restore` makes the store again from `store.sql`.

## Sub-features

- `store-write` makes `ca read` (and `import-sheet`, `register`, `pass`, `recompute`) insert rows and commit `store.sql` with the archived response.
- `store-refuse` makes SQLite refuse UPDATE, DELETE, REPLACE, INSERT OR REPLACE and upsert on `raw_reads`, `raw_read_numbers` and the other record tables.
- `store-missing` makes every writer refuse a missing `store.sqlite` beside `store.sql`, naming `ca restore`.
- `store-recompute` makes `ca recompute` show a read inserted by SQL that replaces a wrong one.
- `store-restore` makes `ca restore` give the same `ca show` from `store.sql`, and refuse when the store holds rows `store.sql` lacks.
- `store-rebuild-guard` makes `ca rebuild` refuse a store that already holds the record.

## How to get to it (user POV)

- Darrell types `ca read`; the pass writes on its own.
- An agent fixes a number with `sqlite3 data/store.sqlite`, then runs `ca recompute`.
- After a lost or broken `store.sqlite`, Darrell runs `ca restore`.

## Driving it with the ca CLI

Preconditions:

- Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`.
- Seeded: `CA_NOW="2026-01-05 09:00" "$RUN/ca" import-sheet testdata/t01-sheet.csv --batch t01 --no-push --data "$DATA"`.

- **Write.** Run `CA_NOW="2026-01-07 18:00" "$RUN/ca" read t01-A2 youtube --views 640 --at "2026-01-07 17:30" --no-push --data "$DATA"`. Stdout has `recomputed the store: 6 posts, 18 numbers, 10 observations read` and `committed "read t01-A2-youtube"`. `git -C "$DATA" show --name-only --format=%s HEAD` lists the archived response and `store.sql`.
- **Refused UPDATE and overwrite.** `sqlite3 "$DATA/store.sqlite" "UPDATE raw_read_numbers SET value = 604"` fails with `raw_read_numbers is insert-only: insert a row that replaces the wrong one instead`. `... "INSERT OR REPLACE INTO raw_read_numbers SELECT read_id, metric, 604 FROM raw_read_numbers LIMIT 1"` fails with `a row with this key is already recorded`; so do `REPLACE` and `ON CONFLICT DO UPDATE`.
- **Fix by SQL.** Run `sqlite3 "$DATA/store.sqlite" "INSERT INTO raw_reads (post_id, kind, source, read_at, as_of, replaces_id, raw_path, recorded_at) SELECT post_id, kind, source, read_at, as_of, id, 'sql: Studio says 604', '2026-01-08T02:00:00Z' FROM raw_reads WHERE raw_path LIKE 'raw/manual/%'; INSERT INTO raw_read_numbers (read_id, metric, value) VALUES (last_insert_rowid(), 'views', 604);"`. Exit 0.
- **Restore refuses to drop the fix.** `CA_NOW="2026-01-07 18:00" "$RUN/ca" restore --data "$DATA"` exits 1: `store.sqlite holds rows store.sql lacks; restoring would drop them`.
- **Recompute.** Run `CA_NOW="2026-01-07 18:00" "$RUN/ca" recompute --no-push --data "$DATA"`. Stdout has `committed "recompute 2026-01-07 18:00"`; `ca show t01-A2-youtube` has `24h  views  604  Wed Jan 7 17:30  24.5h  poll  manual`.
- **Missing store refused.** Save `CA_NOW="2026-01-13 18:00" "$RUN/ca" show t01 --data "$DATA"`, move `$DATA/store.sqlite` away, then run `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --fake testdata/pass/fake --no-push --data "$DATA"`. Exit 1: `store.sqlite is missing but store.sql holds the record; run ca restore first`; no store is made and nothing is committed. `read`, `register`, `import-sheet` and `recompute` refuse the same way.
- **Restore.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" restore --data "$DATA"`. Stdout `restored store.sqlite from store.sql and recomputed the store: 6 posts, 18 numbers, 10 observations read`; `ca show t01` is identical to the saved one.
- **Rebuild guard.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" rebuild --no-push --data "$DATA"`. Exit 1: `store.sqlite already holds the record; ca restore makes it again from store.sql`.

## Gotchas

- `ca recompute` commits and pushes `store.sql` like any write; use `--no-push` in the scratch repo.
- A dump with fewer rows in any record table than the committed `store.sql` is refused (`ca rebuild --force` is the only way to shrink it).
- Never UPDATE a worked-out table (`observations`, `numbers`, `posts`, ...): the next recompute overwrites it. Fix the record instead.
- `sqlite3` without `-readonly` takes a write lock; close it before running `ca`.
