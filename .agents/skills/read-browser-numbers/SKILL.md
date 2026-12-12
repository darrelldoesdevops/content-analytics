---
name: read-browser-numbers
description: Read the numbers only a signed-in browser shows (TikTok Studio; Instagram profile activity and watch time) in Darrell's own Chrome with Claude in Chrome, and record each one with `ca read`. Use when Darrell says "do today's reads", "read the browser numbers" or "read TikTok".
---

# Read browser numbers

`ca due --browser` lists every browser read due now; this skill reads each one in Darrell's normal signed-in Chrome and records it with `ca read` ([Whether browser-only numbers come from a Go robot or a Claude in Chrome session](https://github.com/darrelldoesdevops/content-analytics/issues/71)). Work from the repo root of Darrell's checkout, where `data/` is the real data repo. Never in an agent worktree.

## Never

- Type into a login, password, two-factor or captcha field, or read cookies or tokens. If a sign-in page appears, stop and ask Darrell to sign in in that tab, then go on.
- Click anything that changes the account: post, delete, like, comment, follow, edit, settings.
- Guess a number. A number the page does not show stays out of the command: missing, never 0.

## 1. List what is due

```bash
ca due --browser
```

Each item is a Post and Check-in with `open` (the link), `published`, `numbers` (the browser-only numbers still unread for that Check-in; numbers an API collector reads are never asked for), `limit` (reads after it count only as a late read: an item headed `late, Nh past limit` is past it, and its `until` line says when the late window ends) and `record` (the `ca read` command with `N` and `TIME` to fill in). Nothing due: say so and stop. Work most urgent first, as listed.

## 2. Open each link in a new tab

Load the Chrome tools in one call: `ToolSearch` with `select:mcp__claude-in-chrome__tabs_context_mcp,mcp__claude-in-chrome__tabs_create_mcp,mcp__claude-in-chrome__navigate,mcp__claude-in-chrome__get_page_text,mcp__claude-in-chrome__find,mcp__claude-in-chrome__computer,mcp__claude-in-chrome__tabs_close_mcp`. Call `tabs_context_mcp` first, then `tabs_create_mcp` for each item; keep the tab IDs you made.

## 3. Read the page

**TikTok** (`https://www.tiktok.com/tiktokstudio/analytics/<item_id>`): `get_page_text`. The first five numbers are views, likes, comments, shares and saves, in that order; the rest are named.

| Page says | Flag | Write it as |
|---|---|---|
| Video views | `--views` | whole number |
| Likes, Comments, Shares, Saves (or Favorites) | `--likes`, `--comments`, `--shares`, `--saves` | whole number |
| New followers | `--follows-attributed` | whole number |
| Average watch time | `--average-watch-seconds` | seconds: `7.5s` is `7.5`, `1m 3s` is `63` |
| Watched full video | `--completion-percent` | `18.2%` is `18.2` |
| Profile views | `--profile-visits-attributed` | whole number, only if shown |
| Reached audience | `--accounts-reached` | whole number, only if shown |

**Instagram** (the Reel's link): click "View insights" (`find` it, then `computer` to click), then `get_page_text`. Average watch time is `--average-watch-seconds` (seconds). "Profile activity" is a total of profile actions (visits, follows, link taps); never record the total. Its "Profile visits" row is `--profile-visits-attributed`; when that row is not shown, leave the flag out (missing, never 0). Its "Follows" row is `--follows-attributed`.

A number shown rounded (`1.2K`) is not exact: hover or open its detail for the exact value; if there is none, leave it out and say so.

## 4. Check it is the live Post

The page must show the same Post: its posted date and time match `published` (within a few minutes), and it is not deleted or private. `published` saying `planned for ... not confirmed`, or a page time that differs, means use the page's time for `--published-at`. A different Post, or none: skip it and report it.

## 5. Record

Run the printed `record` command with each `N` replaced, the flags for numbers you could not read removed, and `TIME` replaced by the real publish time (`YYYY-MM-DD HH:MM` Pacific, quoted). Record each item as soon as it is read; if you record more than a few minutes later, add `--at "YYYY-MM-DD HH:MM"` with the time you read it. `ca read` commits and pushes `data/`.

- A note that the read is before the Check-in: it did not count; report it.
- A typo: enter it again with `--replaces <raw/manual/... path>` from the note.

## 6. Close and report

Close every tab you opened (`tabs_close_mcp`), then run `ca due --browser` again. An item stays listed, with only its still-missing numbers, until each is read or its late window ends; one the page does not show will keep reappearing, so say which in the report rather than reading it again. Report in one short table:

| Post | Check-in | Recorded | Left out | Note |
|---|---|---|---|---|
