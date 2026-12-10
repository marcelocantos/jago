# Roles in the first build pass

Who made and who checked each piece. Updated as pieces land.

| Role | Holder | Owns | May not |
|---|---|---|---|
| Converter maker, architect | Claude Fable 5.2 (orchestrator); Claude Fable 5.2 delegates for the translator, the JDBC/transaction packs, the web/JSON packs and the security pack; a Claude Sonnet 5.5 delegate for `rt/config` | everything outside `oracle/` and `corpus/` | edit `oracle/`; read held-out services or `corpus/sealed/`; accept its own targets |
| Oracle maker | Claude Opus 5.5 delegate | `oracle/` | build converter code; learn the seeded defects |
| Clerk | Grok 4.7 delegate | `corpus/`, reference recordings | build converter code |
| Defect seeder | Grok 4.7 or Gemini 4 delegate | seeded variants for 🎯T6 | tell the oracle maker what was seeded |
| Reviewer | Grok 4.7 or Gemini 4 delegate, never the maker's model | acceptance of each target | have made the piece under review |

## Ledger

| Target | Made by | Checked by | Result |
|---|---|---|---|
| `rt/config` pack | Claude Sonnet 5.5 delegate; taken over by a Claude Opus 5.5 delegate after two failed reviews | Gemini 4 Neon (rounds 1 and 2), Grok 4.7 (round 3) | Rounds 1 and 2 REJECTED. Round 3, after the Opus rework (689 fixtures; a port of SnakeYAML held to the real jar; an inventory of every Boot resolver, loader and key as implemented or refused): **ACCEPT WITH NAMED LIMITS** (`docs/reviews/rt-config-review-round3.md`) |
| Sweep (🎯T4) | Claude Fable 5.2 (orchestrator) | Grok 4.7 delegates | Rounds 1 to 7 NOT ACHIEVED, each fixed by the maker; criteria 2 to 6 met since round 3; the JDK is default-denied since round 4 and decided by the runtime image's package list since round 7. Round 8 (40edddd): criteria 2 to 6 met, criterion 1 partly: a long or double dynamic constant loaded with `ldc2_w` was in no list (`Wide.wideBoot`, `Wide.wideArg`); fixed by the maker with `TestWideDynamicConstantIsReported`. Round 9 running |
| Front end and model (🎯T5) | Claude Fable 5.2 (orchestrator) | Grok 4.7 delegates | Rounds 1 to 4 NOT ACHIEVED, each fixed by the maker. Round 5: all four criteria MET (`docs/reviews/T5-review-round5.md`), the pilot half judged on spring-petclinic-rest. The pilot has since changed to reitti: that half is to be re-run before the target is marked achieved |
| Oracle (🎯T2) | Claude Opus 5.5 delegate | Grok 4.7 delegates | Round 1 NOT ACHIEVED (`docs/reviews/T2-review.md`). Repaired by the maker: exact SQL by default, numeric scale compared, masked values checked for plausibility, structural differences never masked, driver shapes canonicalised, two concurrent self-tests pass. Round 2 review running |
| Seeded defects (🎯T6) | Gemini 4 Neon delegate (seeder; a trial model) | the oracle itself; results published by the seeder | Running. The oracle's maker has not been told what is seeded |
| `rt/jdbc`, `rt/tx` packs | Claude Fable 5.2 delegate | Gemini 4 Neon delegate (a trial model; review running) | 77 scenarios recorded from Spring Boot 3.5; maker's tests pass when re-run by the orchestrator (cv job 967) |
| `rt/security` pack | Claude Fable 5.2 delegate; rework by a Claude Opus 5.5 delegate (running) | Gemini 4 Neon delegate (a trial model) | Round 1: REJECTED (`docs/reviews/rt-security-review.md`). Two cases where Go admits what Spring denies: a multi-byte character slips past a `?` path wildcard, and on Security 7 an empty password authenticates (the encoder fixtures had been recorded on 6.5 only). Also silent acceptances, model templates that do not build, and unfit for the pilot (Security 7.1, form login) |
| Corpus (🎯T3) | Grok 4.7 delegates (clerk) | Gemini 4 Neon delegates (a trial model) | Round 1 NOT ACHIEVED (`docs/reviews/T3-review.md`). Re-frozen at `1592750`: 18 services, three JDBC-write families, pilot reitti, held-out 🎯T1 family alf.io. Round 2 review running |
| `rt/jdbc`, `rt/tx` packs, round 1 | (as above) | Gemini 4 Neon delegate | REJECTED (`docs/reviews/rt-jdbc-review.md`): a batch over 255 rows commits one row more than Spring; 13 model templates emit Go that does not compile; relaxed keys refused; savepoint errors swallowed. Back with the maker |
| Translator and `rt/java` | Claude Fable 5.2 delegate | Gemini 4 Neon delegate (a trial model) | REJECTED (docs/reviews/translator-review.md): of 68 held-out cases 46 match, 13 are refused with a diagnostic, 8 differ from the JVM and 1 does not compile; twelve undocumented defects (F1 to F12), among them string identity through `Object`, a missing `ClassCastException` and shell classes accepted silently. Rework by a Claude Sonnet 5.5 delegate running. The maker's own evidence: 103 differential cases match the JVM; no translator diagnostic on spring-petclinic-rest's three operations (201 of 229 closure methods translate; the rest wait on pack members) |
| `rt/web`, `rt/json` packs | Claude Fable 5.2 delegate | Grok 4.7 delegate (review running) | Recorded from real Spring on Boot 3.5 and 4.0; the security seam tested end to end on Boot 3.5 |
| Build pipeline and generators | Claude Opus 5.5 delegate (running), to the architect's contract `docs/design/generator.md` | not yet | |
