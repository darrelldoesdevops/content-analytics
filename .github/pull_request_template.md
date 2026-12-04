<!-- Write for a reader who has not seen the code. One idea per sentence, at most 20 words. Use active voice. Name things by what they do, not by file or function names. Explain each technical term the first time. The pr-body check fails any sentence over 25 words under For Darrell, Why or What changed. -->

## For Darrell
<!-- Required when the pull request gets the needs-darrell label, because it touches a path in .github/protected-paths.txt. Drop it otherwise. Darrell does not read code: he decides the merge from this section alone. Plain words, no code. Keep each part's name and colon, and give each part at least 3 words. -->
- **What changes for Darrell:** <!-- What he will see or do differently. "Nothing you see changes" is a fine answer. -->
- **What could go wrong:** <!-- The worst likely failure, in one or two sentences. -->
- **How we would notice:** <!-- The check, message or number that would show it. -->

## Why
<!-- Open with 1–2 sentences on what the change means for Darrell. Then the problem, in a sentence or two. Closes #N. -->

## What changed
<!-- What a reviewer will see in the diff, by behaviour rather than by file. -->

## Scope
<!-- What this leaves out on purpose. Drop Scope, Tradeoffs or Blast Radius when empty. -->

## Tradeoffs
<!-- Only rejected alternatives a reviewer would otherwise ask about. -->

## Blast Radius
<!-- What could break, and which protected paths this touches. -->

## Verification
<!-- The `just check` line. Then, for each changed feature, the commands run against testdata/ and their trimmed output in a fenced block. Put long output in a collapsed <details>. Keep the body at most 40 lines outside <details>. -->
