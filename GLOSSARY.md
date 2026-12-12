# Content Analytics

Collects the channel's own numbers across platforms and holds them where Darrell reviews them and makes decisions. The content creation repo reads from here; nothing is pushed to it.

## Language

**Platform**:
A place content is published: YouTube, TikTok or Instagram.
_Avoid_: Channel, network

**Piece**:
One item Darrell made, published as one or more **Posts**. A Short published on three platforms is one piece.
_Avoid_: Clip, video, content, asset

**Post**:
One **Piece** published on one **Platform**, with its own link, publish time and numbers.
_Avoid_: Video, upload, content

**Batch**:
A set of **Pieces** planned together, published over a few days and judged together at the same **Check-ins**. A Piece belongs to at most one Batch; a Piece outside any Batch is judged on its own.
_Avoid_: Round, drop, series

**Check-in**:
A point after a **Post** is published at which it is judged: 7 days, and 28 days once it has settled. Views alone are also judged at 24 hours.
_Avoid_: Review, window, snapshot

**Span**:
When reads count for one **Post** at one **Check-in**: from the moment the Post reaches the Check-in's age (due) to its limit, both included. Before the Span the Check-in is upcoming; after it, past limit.
_Avoid_: Window, range, period

**Observation**:
One **Post**'s numbers at one **Check-in**, taken from the first read after the Check-in's age and kept with the age at which they were actually read. A read taken more than 48 hours, 9 days or 35 days after publishing does not count for the 24-hour, 7-day or 28-day Check-in unless it is a **Late read**; if nothing was read in time, that Check-in stays missing. A number not yet read is missing, never zero.
_Avoid_: Reading, measurement, data point

**Late read**:
A number Darrell typed after a **Check-in**'s limit, no later than as long again as its **Span** (72 hours, 11 days or 42 days after publishing). It counts only when nothing was read inside the Span, shows "late, Nh past limit" and never enters another **Post**'s **Baseline**.
_Avoid_: missed, overdue

**Missing reason**:
Why a number is missing, shown beside it, from a fixed list: `not yet read`, `past limit`, `no baseline yet`, `no publish time`, `views is 0`, `not registered`, `type unknown`, `too few` (a Label group of fewer than 4 Posts, which gets no median Multiple) or `never read` (a source with no read at all, in `ca pass`). Only a checkout day Vercel refused gives Vercel's own words instead. A new reason joins the list in code and here first.
_Avoid_: missed, as read

**Unit**:
What a number or time is measured in, from a fixed list: `count`, `seconds`, `hours`, `days`, `percent` (0-100), `proportion` (as Google gives it: 1 is the whole, so 0.4 is 40%), `times`, `views per day`, `UTC, RFC 3339`, `UTC, RFC 3339 with fractions`, `YYYY-MM-DD, Pacific`, `JSON array`, `JSON object` or `JSON array of YYYY-MM-DD`. A contract column may instead point to another column's unit: `metrics.unit`, `metrics.unit, or percent for a per-view rate`, `same as value` or `unit`. A new unit joins the list in code and here first.
_Avoid_: as read, free text

**Raw read**:
One reading of a **Post**'s numbers from a **Platform**, the checkout or Darrell's typing: a row in the store's insert-only `raw_reads` table, which is the record. A wrong read is never edited; a later read replaces it. The response it came from is archived under `data/raw/` exactly as it arrived. **Observations** are worked out from Raw reads.
_Avoid_: Raw file, export, dump, snapshot

**Daily pass**:
The once-a-day run that lists new **Posts**, takes the **Raw reads** that are due, inserts them into the store and recomputes what is worked out from them. Later runs the same day only retry skipped sources and catch Check-ins that would close first.
_Avoid_: Sync, refresh, pull

**Job**:
What a **Piece** is meant to do: growth, trust or sales. It decides which numbers lead when the Piece is judged.
_Avoid_: Goal, intent, purpose

**Tactic**:
The one specific thing a **Piece** tries on purpose, named by Darrell in free text.
_Avoid_: Strategy (the plan behind a whole **Batch**), experiment, hypothesis

**Label**:
A **Piece**'s value on one fixed dimension: **Job**, topic, format, look, opening, call to action or call-to-action delivery (how the call to action that points to the link reaches the viewer in the video: `spoken`, `card`, `spoken-and-card` or `none`).
_Avoid_: Tag, category

**Baseline**:
The median of a **Platform**'s last 30 **Posts** of the same type (Short, long-form or live) at the same **Check-in**, leaving out the **Batch** being judged. A Post whose type is unknown is compared with Posts of every type, marked "type unknown".
_Avoid_: Average, benchmark, norm

**Multiple**:
A **Post**'s number divided by its **Baseline**, shown as for example 2.4×.
_Avoid_: Outlier score, standout, ratio

**Benchmark**:
An outside reference value from a teacher's material (Maria Wendt, Lana Kearney), shown beside a **Multiple** and never used to judge.
_Avoid_: Target, pass mark, baseline

**Call**:
Darrell's dated conclusion from a **Check-in** or packaging read, kept with the numbers it was based on. Written as what worked, what didn't and what to repeat.
_Avoid_: Verdict (the review hub's word for approving production work), takeaway, decision

**Readout**:
A dated written conclusion from the numbers made before **Calls** existed. Kept as history and read by agents, never shown or counted as a Call.
_Avoid_: Call, report, analysis

**Content creation repo**:
The repository where videos and posts are planned and produced, currently named `youtube-research`. It reads from this repo.
_Avoid_: Content repo, research repo
