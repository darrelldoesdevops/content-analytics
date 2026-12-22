# Show

`ca show [batch|piece|post]` prints each Post's Check-ins with due time, status and views, and for one Piece or Post, every Observation read with its actual age and source. A number not read shows as `—`.

## Sub-features

- `show-summary` prints one line per Post and Check-in: due time, status (`upcoming`, `due`, `partial`, `read`, `past limit`), views and read count.
- `show-detail` prints each read Observation with value, read time, age, kind and source for a single Piece or Post.
- `show-missing` shows `—` for a number not read and `(nothing read yet)` for a Post with no reads.
- `show-late` ends the summary line, the detail row and each Multiples row of a Late read with `late, Nh past limit`.

## How to get to it (user POV)

- Run `ca show`, `ca show t01`, `ca show t01-A2` or `ca show t01-A2-tiktok` in a terminal.
- `ca read` prints `ca show <post>` after writing a read.

## Driving it with the ca CLI

Preconditions:

- The Daily pass feature's first pass has run on `$DATA`.

- **Post detail.** Run `CA_NOW="2026-01-16 09:00" "$RUN/ca" show t01-A2-tiktok --data "$DATA"`. The summary has `t01-A2-tiktok  7d  Tue Jan 13 17:04  partial  5200  168.9h  3/11`, and the detail has `7d  views  5200  Tue Jan 13 18:00  168.9h  poll  api`.
- **New Post.** Run `CA_NOW="2026-01-16 09:00" "$RUN/ca" show youtubeytb1 --data "$DATA"`. The 24h line shows views `800` read from source `api`.
- **Nothing read.** Run `CA_NOW="2026-01-16 09:00" "$RUN/ca" show instagramigc1 --data "$DATA"`. The detail says `(nothing read yet)`; views are `—`, never `0`.
- **Batch.** Run `CA_NOW="2026-01-16 09:00" "$RUN/ca" show t01 --data "$DATA"`. Six Posts, three Check-ins each, summary only.

## Gotchas

- Status depends on `CA_NOW`: the same store shows `due` or `past limit` at different clocks.
- More than three Posts prints the summary only, with no detail tables.
