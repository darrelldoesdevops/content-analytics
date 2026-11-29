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

**Check-in**:
A scheduled reading point after a **Post** is published: 24 hours, 72 hours or 7 days.
_Avoid_: Review, window, snapshot

**Observation**:
One **Post**'s numbers at one **Check-in**. A number not yet read is missing, never zero.
_Avoid_: Reading, measurement, data point

**Content creation repo**:
The repository where videos and posts are planned and produced, currently named `youtube-research`. It reads from this repo.
_Avoid_: Content repo, research repo
