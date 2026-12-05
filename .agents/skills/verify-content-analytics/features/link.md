# Link a Post

`ca link <piece> <platform> <url>` gives a Post its link without a number: one insert-only row in `post_links`, archived under `raw/link/`, committed and pushed like every write. A listed Post with that link is then that Post. A Piece an earlier pass made of it is merged in, and its typed reads move by replacing rows. Before a pass makes a Piece of its own from a listed Post with no known link, it tries the one unlinked Piece on that Platform planned within 15 minutes of the Post's publish time.

## Sub-features

- `link-by-hand` writes a `post_links` row and no number; a later link replaces an earlier one, which stays in the record.
- `link-merge` merges a Piece a pass made: collector reads follow the link, typed reads get a replacing row on the linked Post.
- `link-refuse` refuses a link that another Batch's Post holds by hand or by sheet, a link whose host names another Platform, an unknown Piece, or a link without a scheme.
- `link-takeover`: `ca register` takes over a history Batch's Post (a Batch only sheets made, none of its Posts planned) when one of its Pieces has that link. The Post keeps its publish time and lifetime reads, which stay out of Check-ins. A release Batch's Post is never taken over, and register prints a `note:` for each link a Post of its Batch shares.
- `link-by-time`: loading never matches by time. Each pass matches a Piece of its own to the one Piece planned within 15 minutes and records it as a `planned_time` row in `post_links`; with none or several, a `note:` line says why. `ca link` takes over a `planned_time` match and moves its typed reads.

## How to get to it (user POV)

- A pass printed `note: <post> <url>: its own Piece outside any Batch: ...` for a Post Darrell knows is a Batch's. He runs `ca link <piece> <platform> <url>`.

## Driving it with the ca CLI

Preconditions: Launch and Doctor passed; `$DATA` seeded with the t01 sheet (see the README).

- **Pass makes a Piece of its own.** `CA_NOW="2026-01-14 18:00" "$RUN/ca" pass --fake testdata/pass/fake --no-push --data "$DATA"`. Stdout has `note: instagramigc1-instagram https://example.com/instagram/c1: its own Piece outside any Batch: no Piece on instagram planned within 15 minutes of 2026-01-13 17:30 PT`.
- **Type a read on it.** `CA_NOW="2026-01-14 18:01" "$RUN/ca" read instagramigc1 instagram --likes 4 --at "2026-01-14 17:45" --no-push --data "$DATA"`.
- **Link it.** `CA_NOW="2026-01-14 18:02" "$RUN/ca" link A2 instagram https://example.com/instagram/c1 --no-push --data "$DATA"`. Stdout has `moved raw/manual/... from instagramigc1-instagram to t01-A2-instagram as raw/manual/..., which replaces it`, `linked t01-A2-instagram to https://example.com/instagram/c1` and `committed "link t01-A2-instagram"`.
- **Merged.** `sqlite3 -readonly "$DATA/store.sqlite" "SELECT id FROM pieces WHERE batch IS NULL; SELECT post_id, metric, value FROM numbers WHERE post_id LIKE '%instagram'"`. Only `youtubeytb1`; `t01-A2-instagram|likes|4` and `t01-A2-instagram|views|40`.
- **Rebuild agrees.** `ca show t01-A2-instagram` before and after `ca rebuild --force --no-push` is the same.
- **Refused.** `CA_NOW="2026-01-14 18:04" "$RUN/ca" link A1 tiktok https://example.com/tiktok/a2 --no-push --data "$DATA"` exits 1 with `is already t01-A2-tiktok's link`.

- **Takeover.** On a fresh `$DATA`: `CA_NOW="2026-01-20 10:00" "$RUN/ca" import-sheet testdata/t01-sheet.csv --batch t01 --no-push --data "$DATA"`, the same for `testdata/h01-sheet.csv --batch h01`, then `CA_NOW="2026-01-20 10:00" "$RUN/ca" register testdata/t11 --no-push --data "$DATA"`. Stdout has `t11-K1-tiktok takes over h01-v1-tiktok, a history Batch's Post, with its publish time and reads` and `note: t11-K2-tiktok shares its link with t01-A1-tiktok, and neither takes the other over`: that link is the release Post's. `sqlite3 -readonly "$DATA/store.sqlite" "SELECT id, published_at FROM posts WHERE url LIKE '%tiktok/h1%'"` gives only `t11-K1-tiktok|2025-12-02T01:00:00Z`.

## Gotchas

- Matching by time only considers Posts with a planned time and no link. A Piece of its own that has typed reads is never matched by time; link it with `ca link` so its reads move.
- `ca link` always writes its row, even when the Post already has that link.
- A time match is kept as a `planned_time` row the moment a pass makes it, so a sheet imported later that puts a second Piece within 15 minutes does not undo it. To move it, `ca link` the right Piece.
- The `note:` lines go into `run_records.notes` only where the store has that column.
- The ambiguous case (two Pieces within 15 minutes) needs a sheet the fixtures lack; `go test ./internal/raw/` covers it.
