# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Go, one binary, serving the decision page as a local web page on Darrell's Mac. Frontend technology inside it is not yet decided.

## Users

Darrell, alone. He runs Darrell Does DevOps and publishes short and long videos to YouTube, TikTok and Instagram. He opens the page whenever a Check-in lands, at his desk in daytime or on the laptop in the evening.

## Product Purpose

The one place Darrell judges what content is working. At each Check-in (24h views, 7d, 28d) the page asks one question at a time: the Batch read ("what worked, and what do you repeat?"), then Label groups, then any YouTube packaging fix. He answers with a dated Call that is stored with the numbers it was based on. Checkout pace (visits against 1,000) is glanced at, with no Call.

## Positioning

The page asks and Darrell decides. It never writes advice and never flags a standout. Every number is a raw Multiple against that Platform's Baseline: the median of its last 30 Posts at the same Check-in, with the Batch being judged left out.

## Operating Context

Vocabulary is in `GLOSSARY.md` (Piece, Post, Platform, Batch, Check-in, Observation, Job, Label, Baseline, Multiple, Benchmark, Call). The content creation repo reads the Calls. When nothing is due, the page shows checkout pace, the last Call and the last ~10 Pieces.

## Capabilities and Constraints

- A number not yet read shows as "not read", never zero.
- The Job (growth, trust, sales) decides which metrics lead.
- Benchmarks from Maria Wendt and Lana Kearney show beside a Multiple and never judge.
- A Label group with fewer than 4 Posts gets no summary.
- No forecasts in version 1.

## Evidence on Hand

Real numbers in `prototypes/decision-page/data.js`, extracted 2026-11-30. sc01 has no reads yet.

## Product Principles

- Answer what to do next within a short scan; evidence sits behind the question.
- Show the number, not an opinion of it.
- Missing is visible, never hidden or zero.

## Accessibility & Inclusion

Darrell is red-green colourblind. Meaning is carried by luminance and blue/yellow, never red against green.
