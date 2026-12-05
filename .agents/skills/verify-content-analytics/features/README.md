# content-analytics verification map

The maintained source for verifying what Darrell does with `ca`. Read this index, then use the matching feature file as the recipe.

## Baseline preconditions

- `$RUN`, `$RUN/ca` and `$DATA` exist as the skill's Launch section makes them; the Doctor checks pass.
- `$DATA` starts empty apart from `.gitignore`. Seed it with the sheet when a recipe says so:
  `CA_NOW="2026-01-05 09:00" "$RUN/ca" import-sheet testdata/t01-sheet.csv --batch t01 --no-push --data "$DATA"`
- `$RUN/ca` is the verification build (`-tags verify`). Every command sets `CA_NOW`; the recipes give the value.
- Never drive the real `data/`.

## Driving conventions

- Run `ca` as `"$RUN/ca"`, from the repo root, so `testdata/...` paths resolve.
- Treat commands as literal; keep flags and quoting.
- Use `--no-push` unless the recipe proves pushing; the scratch `remote.git` is the only remote.

## Proof and skip reporting

- CLI proof is the command, stdout, stderr and exit code, saved under `$RUN/evidence/`.
- A change in `data/` is proved with a second read-only view: `git -C "$DATA" log --stat -1`, `ls`, or `sqlite3 -readonly "$DATA/store.sqlite"`.
- Report a step you could not run with the command and the unmet precondition. Do not report it as verified through another path.

## Feature entry contract

Each feature file has an H1, one paragraph, then four H2s in order: `Sub-features`, `How to get to it (user POV)`, `Driving it with the ca CLI`, `Gotchas`.

## Features

- [Daily pass](./pass.md): `ca pass` with the fake collector: due reads only, new Posts, skipped sources, run record, commit and push, full and short passes.
- [YouTube collector](./youtube.md): `ca pass --youtube` against a made-up Google: uploads and their type, polls, daily totals that fill in later or stay missing, account totals, a revoked token, and `ca pass --credentials` naming the folder the credentials are read from.
- [Instagram collector](./instagram.md): `ca pass --instagram-fake` against a made-up Instagram API: Reels listed, due Reels read, a rejected metric retried, account totals, log in again, and no token in any Raw read.
- [Link a Post](./link.md): `ca link` gives a Post its link with no number, merges a Piece a pass made of it, and the pass matches a listed Post by planned time.
- [The store is the record](./store.md): a write, a refused UPDATE, a fix by SQL with `ca recompute`, and `ca restore` from `store.sql`.
- [Rebuild from the archive](./rebuild.md): the one-time import of `data/raw/` with `ca rebuild`, compared with `ca show` before and after.
- [Checkout visits](./checkout.md): `ca pass --checkout-fake` against a made-up Vercel: days read once, the range, out of reach, skipped keys.
- [Browser reads due](./due.md): `ca due --browser` lists the TikTok and Instagram numbers only a browser shows, read-only: due, not due, past limit, only the numbers still unread, JSON.
- [Show](./show.md): `ca show` prints Check-ins and Observations for a Batch, Piece or Post.
- [Serve](./serve.md): `ca serve --port 0` on loopback, then curl the home screen and walk to a Piece: pace, due list, not read, no baseline yet, late reads; then a Batch read in two steps and saving a Call; then the decision page in a browser, from Home through a saved Call.
