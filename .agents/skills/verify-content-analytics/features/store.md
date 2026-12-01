# The store is the record

`data/store.sqlite` is the record. Every write inserts rows, recomputes the worked-out tables, writes `data/store.sql` and commits it with the archived response. Reads cannot be changed or deleted; a fix by SQL is a new row that replaces the wrong one, then `ca recompute`. `ca restore` makes the store again from `store.sql`.

## Sub-features

- `store-write` makes `ca read` (and `import-sheet`, `register`, `pass`) insert a row and commit `store.sql` with the archived response.
- `store-refuse` makes SQLite refuse UPDATE and DELETE on `raw_reads`, `raw_read_numbers` and the other record tables.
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

- **Write.** Run `CA_NOW="2026-01-07 18:00" "$RUN/ca" read t01-A2 youtube --views 640 --at "2026-01-07 17:30" --no-push --data "$DATA"`. Stdout has `wrote raw/manual/2026-01-07/...-t01-A2-youtube.json`, `recomputed the store: 6 posts, 18 numbers, 10 observations read` and `committed "read t01-A2-youtube"`. `git -C "$DATA" show --name-only --format=%s HEAD` lists the archived read and `store.sql`.
- **Refused UPDATE.** Run `sqlite3 "$DATA/store.sqlite" "UPDATE raw_read_numbers SET value = 604"`. It fails with `raw_read_numbers is insert-only: insert a row that replaces the wrong one instead`. `DELETE FROM raw_reads` fails the same way.
- **Fix and recompute.** Run `sqlite3 "$DATA/store.sqlite" "INSERT INTO raw_reads (post_id, kind, source, read_at, as_of, replaces_id, raw_path, recorded_at) SELECT post_id, kind, source, read_at, as_of, id, 'sql: Studio says 604', '2026-01-08T02:00:00Z' FROM raw_reads WHERE raw_path LIKE 'raw/manual/%'; INSERT INTO raw_read_numbers (read_id, metric, value) VALUES (last_insert_rowid(), 'views', 604);"`, then `CA_NOW="2026-01-07 18:00" "$RUN/ca" recompute --data "$DATA"`. `CA_NOW="2026-01-07 18:00" "$RUN/ca" show t01-A2-youtube --data "$DATA"` has `24h  views  604  Wed Jan 7 17:30  24.5h  poll  manual`.
- **Restore refuses to drop the fix.** Run `CA_NOW="2026-01-07 18:00" "$RUN/ca" restore --data "$DATA"`. Exit 1: `store.sqlite holds rows store.sql lacks; restoring would drop them`.
- **The next write commits the fix.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --fake testdata/pass/fake --no-push --data "$DATA"`. Stdout starts `committed "keep the store and archived responses an earlier ca left uncommitted"`; `grep -c "sql: Studio says 604" "$DATA/store.sql"` is `1`.
- **Restore.** Save `CA_NOW="2026-01-13 18:00" "$RUN/ca" show t01 --data "$DATA"`, run `rm "$DATA/store.sqlite"` and `CA_NOW="2026-01-13 18:00" "$RUN/ca" restore --data "$DATA"`. Stdout is `restored store.sqlite from store.sql and recomputed the store: 8 posts, 29 numbers, 19 observations read`, and `ca show t01` is identical to the saved one.
- **Rebuild guard.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" rebuild --no-push --data "$DATA"`. Exit 1: `store.sqlite already holds the record; ca restore makes it again from store.sql`.

## Gotchas

- `ca recompute` does not commit; the SQL fix reaches `store.sql` and git on the next write, or the next pass's catch-up.
- Never UPDATE a worked-out table (`observations`, `numbers`, `posts`, ...): the next recompute overwrites it. Fix the record instead.
- `sqlite3` without `-readonly` takes a write lock; close it before running `ca`.
