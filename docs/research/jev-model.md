# JEV: what it accepts, returns and costs

Research for issue #9. Researched 2026-11-29. No API calls were made, and no key or `.env` file was read.

JEV is Typesafe's "System One" judgment model. One POST carries a `state` and a map of typed questions. Each answer comes back as a probability distribution. Billing is $0.042 per million input tokens, and output is free. The pinned `jev-1.13.0` accepts PNG and JPEG images behind an opt-in header that the docs mark not production-ready; Darrell has only ever used it on text. Identical requests are not guaranteed to return the same answer. Darrell's two live-03 trials are the only measurement against his own verdicts, and they show narrow questions working and broad ones failing on 12 clips.

Labels used below:
- **Docs**: stated in Typesafe's documentation, with a link.
- **Use**: observed in Darrell's files, with a path. `~/yr` means `~/darrelldoesdevops/youtube-research`; `~/njl` means `~/nexarapacific/nexara-judgment-library`.
- **Inferred**: a conclusion drawn here, with the reason given.

## 1. Request

| Fact | Basis | Source |
|---|---|---|
| `POST https://api.typesafe.ai/v1/systemone`, with `Authorization: Bearer <key>`. A `GET /v1/models` endpoint lists models | Docs | [api/system-one](https://docs.typesafe.ai/api/system-one), [openapi.json](https://api.typesafe.ai/openapi.json) |
| Body fields: `model` (required); `state` (string, object or array; required); `questions` (a map from your IDs to question objects, at least one; required); `assets` (optional images) | Docs | [api/system-one](https://docs.typesafe.ai/api/system-one) |
| Every question has `type`, `instructions` and, for most types, `criteria` | Docs | [api/system-one](https://docs.typesafe.ai/api/system-one) |
| Types: `noul` (yes/no), `choice`, `score` and `box`. Box needs 1.14, so 1.13 has noul, choice and score only | Docs | [models](https://docs.typesafe.ai/models), [images](https://docs.typesafe.ai/images.md) |
| Choice `criteria` is a map of 1 to 255 named options, each with an optional description | Docs | [primitives/choice](https://docs.typesafe.ai/primitives/choice.md) |
| Score `criteria` is an ordered array, low to high. "Should have at least two levels; the API accepts up to 10" | Docs | [primitives/score](https://docs.typesafe.ai/primitives/score.md) |
| Noul `criteria` is optional and takes `{true, false}` | Docs | [primitives/noul](https://docs.typesafe.ai/primitives/noul.md) |
| There is no temperature, seed, max_tokens, top_p or logprobs field | Docs (schema) | [openapi.json](https://api.typesafe.ai/openapi.json) |
| Context limit for 1.13: "64k per-request / 32k per-question". The per-question figure counts state plus one question | Docs | [models](https://docs.typesafe.ai/models) |
| The header `TypeSafe-Danger-Zone-Long-Context: true` raises both limits to 262k at the same price, but is "slower and less accurate" | Docs | [models](https://docs.typesafe.ai/models), [changelog](https://docs.typesafe.ai/changelog.md) |
| "There is no separate limit on the number of questions in a request." Questions in one request are evaluated in parallel | Docs | [models](https://docs.typesafe.ai/models), [primitives/choice](https://docs.typesafe.ai/primitives/choice.md) |
| Body is 32 MiB at most and UTF-8; nesting is limited to 64 levels; numbers must be finite; one layer of gzip or zstd is accepted | Docs | [api/errors](https://docs.typesafe.ai/api/errors.md) |
| Darrell sends `state` both as a string (`~/njl` README) and as a JSON object holding the audience, candidate, before/after text and limitations (`~/yr` runners) | Use | `~/njl/README.md`; `~/yr/workflows/clip-selection/experiments/jev_live02.py:195`, `jev_researched_live02.py:299` |
| His largest request was 6 questions (`jev_live02.py`) and 2,657 input tokens (live-03 trials). That is far below the 64k limit | Use | `jev_live02.py:42-64`; `~/yr/live/streams/03-office-hours-2026-09-26/transcript/jev-b1-trial*/raw/` |
| State is billed once per request, not once per question. Across 149 live-03 requests, input tokens divided by request characters stayed at about 1.3 × (chars/4) whether a request held 1, 4 or 5 questions. If state were charged per question, that ratio would fall to 0.3–0.5. Batching questions that share a state is therefore cheap | Inferred | computed from `jev-b1-trial-2026-10-03/raw/` and `jev-b1-trial-v2/raw/` |

## 2. Response

| Field | Content | Basis | Source |
|---|---|---|---|
| `model` | The resolved versioned ID, which can differ from an alias you sent | Docs | [api/system-one](https://docs.typesafe.ai/api/system-one) |
| `answers.<id>` for noul | `noul`: P(yes) from 0 to 1. "There is no separate `confidence` value for a Noul." | Docs | [primitives/noul](https://docs.typesafe.ai/primitives/noul.md) |
| `answers.<id>` for choice | `choice` (the top option), `confidence`, `probabilities` (sum to 1) | Docs | [primitives/choice](https://docs.typesafe.ai/primitives/choice.md) |
| `answers.<id>` for score | `score` (probability-weighted mean, can be fractional), `confidence`, `legend`, `probabilities` keyed `"0"`, `"1"`, … | Docs | [primitives/score](https://docs.typesafe.ai/primitives/score.md) |
| `confidence` | How concentrated the distribution is. It is "different from the probability that the selected answer is correct" | Docs | [confidence](https://docs.typesafe.ai/confidence.md) |
| `usage` | `input_tokens` (billable) and `output_tokens` | Docs | [openapi.json](https://api.typesafe.ai/openapi.json) |
| Request ID | None, either in the body or in a documented header | Docs (absence) | [openapi.json](https://api.typesafe.ai/openapi.json) |
| No explanation text | Darrell's files note that JEV "does not return a reliable explanation or generate the repair". The schema has no reason field | Use + Docs | `~/yr/workflows/carousels/question-bank.md:33` |
| Observed keys | Every live response had exactly `answers`, `model` and `usage`, and `model` was always `jev-1.13.0`. Noul answers had only `type` and `noul` | Use | live-03 `raw/` files; validators in `jev_researched_live02.py:229-262` |
| Consistency checks | Darrell's validators check that probabilities sum to 1 within 0.02 and that `score` equals the expectation within 0.03. All saved responses passed | Use | `jev_live02.py:114-144`; `~/yr/live/streams/02-office-hours-2026-09-12/transcript/jev-pilot-2026-09-19/audit.md:7` |

### Do repeat requests return the same answer?

| Finding | Basis | Source |
|---|---|---|
| The API, model and primitive pages say nothing about determinism, seeding or caching | Docs (absence) | [api/system-one](https://docs.typesafe.ai/api/system-one), [models](https://docs.typesafe.ai/models) |
| Typesafe's own cookbook ran `jev-1.14.0` 15 times per claim. "The least stable decision changes 3.8% of the time on an average claim … and 8.4% on its worst." The Choice cookbook reports 4.0% on average and 6.7% at worst | Docs (cookbook) | [consistency_noul_cookbook](https://docs.typesafe.ai/cookbooks/consistency_noul_cookbook.md), [consistency_choice_cookbook](https://docs.typesafe.ai/cookbooks/consistency_choice_cookbook.md) |
| The cookbooks change a `uid` on every request "so no cache along the way can hand back an earlier answer". Typesafe therefore expects some cache may sit in the path | Docs (cookbook) | same |
| An alias "moves when a new release ships, so its answers can change". Pinning `jev-1.13.0` prevents that drift, but not run-to-run variation | Docs + Inferred | [models](https://docs.typesafe.ai/models) |
| Darrell has never sent an identical request twice. The 15 baseline records shared between live-03 trial 1 and trial 2 have the same timestamps and responses, so they were copied rather than called again. Every run used a single pass. The live-02 pilot lists "One judge pass per arm cannot measure model variance" among its limitations | Use | live-03 `raw/baseline-*.json` (compared); `jev_live02.py:180` |
| Answers held across a small wording change. CTX2, CTX3 and DEC2 kept their choices when only the `unknown` definition changed between trials. Those were different requests, so this is weak evidence of stability | Use | `jev-b1-trial-v2/report.md:57` |
| Expect 1.13 to vary by a similar few percent. Cache by request hash, as Darrell's runners already do, whenever one answer has to stand | Inferred | from the 1.14 cookbook; there are no 1.13 numbers |

## 3. Images or text only

| Finding | Basis | Source |
|---|---|---|
| "Jev 1.13 and Jev 1.14 both accept images." PNG or JPEG, still images only, sent base64 in JSON or as a multipart part. URLs are not accepted | Docs | [images](https://docs.typesafe.ai/images.md) |
| Every image request needs `TypeSafe-Danger-Zone-Images: true`, or it returns 400 | Docs | [images](https://docs.typesafe.ai/images.md) |
| Limits per image: 16 MiB; 280–1568 px per side; 78,400–2,458,624 total pixels. The 32 MiB body limit still applies | Docs | [images](https://docs.typesafe.ai/images.md) |
| Images are billed as input tokens at the text price. There is no image token estimator yet | Docs | [images](https://docs.typesafe.ai/images.md) |
| The page is marked "Dreamer-ready": "Images and Box questions aren't yet up to our standards to call ready for production"; format and limits may change | Docs | [images](https://docs.typesafe.ai/images.md) |
| "It does not natively accept audio or video (yet)." PDF is not mentioned | Docs | [models](https://docs.typesafe.ai/models) |
| All of Darrell's usage is text only, by design. The clip bank says "Text-only Jev must not infer footage", and the carousel bank says "Keep this bank text-only … until an image integration is separately tested" | Use | `~/yr/workflows/clip-selection/question-bank.md:14`; `~/yr/workflows/carousels/question-bank.md:47` |
| Darrell's carousel note (2026-11-27) tied images to "a compatible vision model". The current docs list 1.13 itself as image-capable. The note is outdated on that point, but its text-only rule still holds | Inferred | same file, against [images](https://docs.typesafe.ai/images.md) |

## 4. Price and rate limits

| Finding | Basis | Source |
|---|---|---|
| `jev-1.13.0` costs "$42 / $0.042" per billion / million tokens, the same as 1.14. "You pay per input token. Output tokens are free." | Docs | [models](https://docs.typesafe.ai/models) (typesafe.ai/pricing redirects here) |
| There is no per-call or per-question fee. Extra questions and options add only their own tokens | Docs | [primitives/choice](https://docs.typesafe.ai/primitives/choice.md) |
| Free tier, credits and minimum charge are not mentioned | Docs (absence) | [models](https://docs.typesafe.ai/models), [quickstart](https://docs.typesafe.ai/introduction/quickstart.md) |
| Rate limits are set per organization in tokens per second and requests per second, and exceeding them returns 429. The numbers are published only in the logged-in console | Docs | [models](https://docs.typesafe.ai/models) |
| Errors: 400 (`max_tokens_exceeded` among others), 401, 413, 415, 422, 429, 529 Overloaded. The SDK retries 408, 429 and 5xx twice, with backoff from 0.5 s up to 5 s | Docs | [api/errors](https://docs.typesafe.ai/api/errors.md), [sdk retries](https://docs.typesafe.ai/sdk/python/api/retries.md) |
| There is no batch endpoint | Docs (absence) | [openapi.json](https://api.typesafe.ai/openapi.json) |
| Actual spend in four live runs: | Use | |
| • live-02 pilot: 30 requests, 41,953 tokens, about $0.0018 | | `~/yr/live/streams/02-office-hours-2026-09-12/transcript/jev-pilot-2026-09-19/report.md` |
| • live-02 researched bank: 56 requests, 135,396 tokens, $0.0057 | | `…/jev-researched-pilot-2026-09-19/report.md` |
| • live-03 trial 1: 78 requests, 86,035 tokens, $0.0036 | | `~/yr/live/streams/03-office-hours-2026-09-26/transcript/jev-b1-trial-2026-10-03/report.md` |
| • live-03 trial 2: 56 requests, 66,745 tokens, $0.0028 | | `…/jev-b1-trial-v2/report.md` |
| Latency: median 0.26 s per request; 0.36 s was the slowest seen in the live-03 raw records | Use | live-02 pilot `report.md`; live-03 `raw/` |
| Darrell's runners cap spending conservatively (for example 100 attempts, 300 judgments, $0.25 admitted input) and never retry blindly | Use | `~/yr/workflows/clip-selection/experiments/README.md:34-38`, `jev_b1.py:33` |
| Cost will not limit a code-review use. At 30k input tokens per pull request review, 1,000 reviews cost about $1.26. The real limits are rate limits and the evidence each request carries | Inferred | arithmetic from the price above |

## 5. Data handling

| Finding | Basis | Source |
|---|---|---|
| "We will not train or fine tune any artificial intelligence or machine learning models on your prompts." | Docs | [privacy policy](https://typesafe.ai/legal/privacy-policy) |
| No fixed retention period is given. Data is kept "as long as reasonably necessary to provide you with the Services" | Docs | [privacy policy](https://typesafe.ai/legal/privacy-policy), [DPA Schedule I §8](https://typesafe.ai/legal/data-processing) |
| "We also offer zero data retention (ZDR) for enterprise customers." | Docs | [legal](https://docs.typesafe.ai/legal.md) |
| Services are hosted in the United States | Docs | [privacy policy](https://typesafe.ai/legal/privacy-policy) |
| On AWS, request data is "stored and processed"; on Modal, Nebius and CoreWeave, prompts are "processed, but not stored". Azure, GCP and Cloudflare are also listed | Docs | [subprocessors](https://trust.typesafe.ai/subprocessors) |
| Darrell's rules: send client evidence only with explicit per-engagement approval; keep no request or response files in shared repos; never copy client code or model I/O into the library | Use | `~/njl/README.md:29-33,100-101`, `~/njl/AGENTS.md:22-24` |
| Typesafe should be treated as storing whatever is sent for an unknown period. That fits the map's rule that sales data and OAuth credentials never go to an outside model: such fields must be removed before a request is built, not trusted to a retention policy | Inferred | |

## 6. How Darrell writes and governs questions

These are patterns only; question text is not copied. Sources: `~/njl/README.md`, `~/njl/AGENTS.md`, `~/njl/questions/{terraform,ansible,cicd}.md`, `~/yr/workflows/clip-selection/question-bank.md`, `~/yr/workflows/carousels/question-bank.md`, `~/yr/workflows/carousels/questions.json`.

| Pattern | Where |
|---|---|
| Each question has a stable ID (`TF-001`, `ELI2`, `FID1`) so feedback and revisions can refer to it. IDs carry no meaning; the meaning lives in the instructions and criteria | njl README; carousels `question-bank.md:45` |
| One property per question. Compound questions "make failures uninterpretable" | clip `question-bank.md:12` |
| Choice with explicit missing-evidence options: `conforms` / `violation` / `not_applicable` / `insufficient_context` (code), or `yes` / `no` / `unknown` (content). "Missing evidence is not a pass" | njl README:22-26; carousels `question-bank.md:37` |
| Questions are selected by a human for each change; not every question is sent. "A GitHub-only change must not receive Azure DevOps questions" | njl README:81-82, AGENTS.md:11 |
| Send the smallest relevant evidence: the diff, nearby structure and validation output. Missing inputs are recorded as `blocked/missing_input` and JEV is not called | njl README:20-21; clip `question-bank.md:109` |
| Polarity is recorded with each answer (for example `yes` = a risk was found) | clip `question-bank.md:266`; carousels `question-bank.md:37` |
| No summed votes, multiplied probabilities or thresholds; "Low confidence prompts human review; it is not an automated threshold or gate" | njl README:90; clip `question-bank.md:251-262` |
| Answers are advisory. They never authorize a merge, an apply or a publish | njl README:96-98, AGENTS.md:26 |
| Questions are refined only from Darrell's explicit feedback, "never to make the current output pass" | njl AGENTS.md:24 |
| Calibration before reliance: freeze the wording, label cases blind, add one-defect variants, then test on held-out cases | carousels `question-bank.md:49-57` |
| Cache by hash of the evidence bundle, question version and model version. Any change invalidates the answer | clip `question-bank.md:264-268` |

## 7. What worked, what failed, and agreement with Darrell's verdicts

| Run | Human labels? | Measured | Source |
|---|---|---|---|
| live-02 pilot, 6 questions × 30 windows | None. It was compared against another LLM | 17/18 decision agreement with an LLM judge and 4/6 portfolio overlap. The report calls this instrumentation only | `~/yr/live/streams/02-office-hours-2026-09-12/transcript/jev-pilot-2026-09-19/report.md` |
| live-02 researched bank, 194 judgments | None | 11 of 46 context/payoff judgments disagreed with a blind proposing model; "neither is human ground truth" | `…/jev-researched-pilot-2026-09-19/report.md`, `assessment.md` |
| live-03 trial 1, 12 clips, 126 judgments | **Yes.** Darrell labelled the clips before seeing answers: 7 retain or repair, 5 reject | Results below | `~/yr/live/streams/03-office-hours-2026-09-26/transcript/jev-b1-trial-2026-10-03/report.md`, `human-judgments.json` |
| live-03 trial 2, revised bank on the same clips | **Yes**, plus 2 labels on which variant he preferred | Results below | `…/jev-b1-trial-v2/report.md`, `human-variant-judgments.json` |

### Trial 1: the broad baseline questions did not separate keeps from rejects

| Question | Mean on rejected clips | Mean on retained clips |
|---|---|---|
| ELI1 (stands alone) | 0.73 | 0.73 |
| ELI2 (has a payoff) | 0.77 | 0.60 |
| OP1 (opening, 0–3 scale) | 1.95 | 1.86 |

- ELI1 rated the mock-interview answers as standalone, but those are exactly the clips Darrell rejected for missing context.
- RSN1 said yes on 8 of 8 clips, so it carried no information.
- MIS2 said yes on 5 of 5 because its inputs were circular.

### Trial 2: narrow, single-property questions did better

| Question | Agreement with Darrell |
|---|---|
| CTX2 | Agreed on the one context reject it was tested on, in both trials |
| CTX3 | Matched 2 of 2 variant labels |
| VAR4 | Matched 0 of 2 variant labels |
| FRM1 (new) | Flagged 2 of 5 rejects and 0 of 7 retained clips (no false alarms), but caught only 1 of the 4 interview-context rejects |
| INT2 | Missed 2 of 2 unattributed openings |

The report's own reading: the remaining disagreements trace mostly to question wording, editor inputs or text-only evidence. It finds one plain model error (MIS3 on clip C01). Its caveat: "12 candidates, one reviewer … None of it is validation."

**Review effort.** JEV itself cost $0.0064 and about 26 s for both trials. The hidden costs were the editor writing 63 evidence bundles (and introducing two defects in them), and Darrell needing 9:16 previews before he could judge.

**Code reviews in the judgment library.** No runs are recorded. The library deliberately stores no requests, responses or results (`~/njl/README.md:100-104`). Its git log (7 commits) shows wording refinements such as "Clarify root composition, version pins…", but no agreement figures.

## Not determined

- Whether 1.13 varies on repeat, and by how much. Only 1.14 was tested, and Darrell never repeated a request.
- Rate-limit numbers for Darrell's organization (they are behind the console login).
- How long Typesafe retains data, what it logs, and whether a non-enterprise account can get ZDR.
- The deprecation date or policy for `jev-1.13.0`, and its release date (the changelog has only a 1.14 entry).
- Any published accuracy or benchmark figures. The only claims are "calibrated" across groups and a list of known weak spots ([model-jaggedness](https://docs.typesafe.ai/model-jaggedness.md)), such as counting, numeric precision, date comparison, choice order and large irrelevant `state`.
- Image token cost (no estimator yet) and how accurate image answers are.
- What "JEV" or "Noul" stands for.
- The Master Customer Agreement ([typesafe.ai/legal/mca](https://typesafe.ai/legal/mca)) was not read.

## What this means for the decision (#17)

| Ticket bullet | Answer |
|---|---|
| **Request shape and limits** | One request carries one `state` and any number of noul, choice or score questions. Score allows up to 10 levels, choice up to 255 options. Limits are 64k tokens per request and 32k per question (state plus one question). Request count is not the limit; the evidence size per question is. Batch the questions that share a diff in one request, since state appears to be billed once. |
| **Response shape** | Choice and score return a choice or mean, plus `confidence` and `probabilities`. Noul returns only P(yes). `usage` holds input and output tokens. There is no explanation and no request ID, so the repo must store its own request hash next to each answer. |
| **Repeat answers stable?** | **No guarantee.** The docs offer no seed or determinism promise. Typesafe's own test of 1.14 changed the least stable decision 3.8% of the time on average and 8.4% at worst. Nothing is measured for 1.13. Cache answers by request hash, and test repeatability before any answer can block a merge. |
| **Images or text?** | **JEV 1.13 is not text-only.** It accepts PNG and JPEG behind `TypeSafe-Danger-Zone-Images: true`, but the docs mark this not production-ready. Darrell's use has been text only. For this repo, send text: diffs, Go source, the decision page's HTML or text. Treat screenshot checks as an untested experiment. |
| **Price and rate limits** | $0.042 per million input tokens; output is free. Cost will not limit anything here. Rate limits are per organization in tokens and requests per second, with unpublished numbers and 429 when exceeded, so a pull request runner needs backoff. |
| **Data handling** | No training on prompts. Retention is open-ended. Data is hosted in the US and stored on AWS. ZDR is enterprise only. Remove credentials and sales rows before building any request; nothing in Typesafe's terms makes sending them safe. |
| **How Darrell writes questions** | Stable IDs; one property each; explicit `insufficient_context` / `not_applicable` options; humans select which questions apply to a change; answers are advisory; wording changes only from his feedback. #17 can adopt the `~/njl` conventions unchanged. |
| **Measured agreement with Darrell** | One stream, 12 clips, one reviewer. Broad questions (ELI1, RSN1) did not separate his keeps from his rejects. Narrow, single-property questions (CTX2, CTX3, DEC2) agreed in the few cases tested. There is no agreement data at all for code review. For #17, this means no JEV answer has yet earned a blocking role. A question needs a blind-labelled, held-out set of Darrell's verdicts on this repo's own changes, plus a repeatability check, before it can fail a merge. Until then, answers go to Darrell as comments. |
