# Review of rt/web and rt/json, round 2

Reviewer: Grok 4.7, independent of the authors (Claude Fable 5.2 and, for the rework, Claude Sonnet 5.5). Round 1 was also reviewed by a Grok 4.7 session; this report does not reuse that session.

Piece: commit `eb6bce8d` (`rt/web: README and DECISIONS for the repairs`), frozen worktree `jago-review-web-r2g`. The main checkout was left for other agents except `docs/reviews/`. JDK 21 is Temurin at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`. Gradle is 9.9.3. Every Go command uses `GOWORK=off`.

Verdict: **in progress**. Sections below are filled as each step is measured.

## What was run

### 1. Maker suite

Measured. cv job 1267, label `review-web-r2`, exit 0, 2026-12-10 18:21:37–18:24:33, in the frozen worktree:

```
GOWORK=off go vet ./rt/web/... ./rt/json/... && GOWORK=off go test -count=1 ./rt/web/... ./rt/json/...
```

`go vet` produced no output. Tests:

| Package | Result |
|---|---|
| `rt/web` | ok, 98.687s |
| `rt/web/webjava` | ok, 73.024s |
| `rt/json` | ok, 1.748s |
| `rt/json/witness` | ok, 0.580s |

This is the maker's suite, not this review's oracle. The re-record of the rework's fixtures is the next measurement in this section.

## Round 1 items

Not yet re-measured. The seven required changes, the silent-acceptance list and the "did not measure" list will be filled here.

## New material

The case list was written to [docs/reviews/rt-web-round2/PRE_RUN.md](docs/reviews/rt-web-round2/PRE_RUN.md) before any adversarial recording. Outcomes are not filled yet.

## Measured and judgement

Measured so far: the maker suite, above.
