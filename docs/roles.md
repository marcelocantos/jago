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
| `rt/config` pack | Claude Sonnet 5.5 delegate; taken over by a Claude Opus 5.5 delegate after two failed reviews (the routing rule's one-tier escalation) | Gemini 4 Neon delegate (a trial model) | Round 1 REJECTED (`docs/reviews/rt-config-review.md`); round 2 REJECTED (`docs/reviews/rt-config-review-round2.md`): two fatal stack overflows and several stock Boot features silently ignored. Opus rework running |
| Sweep (🎯T4) | Claude Fable 5.2 (orchestrator) | Grok 4.7 delegates | Rounds 1 to 3 NOT ACHIEVED, each fixed by the maker; round 3 found criteria 2 to 6 met and criterion 1 partly met; round 4 running |
| Front end and model (🎯T5) | Claude Fable 5.2 (orchestrator) | Grok 4.7 delegates | Rounds 1 and 2 NOT ACHIEVED, each fixed by the maker; round 3 running. Pilot half not yet judged |
| Oracle (🎯T2) | Claude Opus 5.5 delegate | Grok 4.7 delegate | Round 1: NOT ACHIEVED (`docs/reviews/T2-review.md`). Criteria 1, 3 and 4 met; criterion 2 partly met: three wrong implementations passed (constant timestamp, dropped read predicate, changed numeric scale), the message channel was masked whole by one slow control run, and pgjdbc and pgx record five shapes differently. Back with the maker |
| Seeded defects (🎯T6) | Gemini 4 Neon delegate (seeder; a trial model) | the oracle itself; results published by the seeder | Running. The oracle's maker has not been told what is seeded |
| `rt/jdbc`, `rt/tx` packs | Claude Fable 5.2 delegate | Gemini 4 Neon delegate (a trial model; review running) | 77 scenarios recorded from Spring Boot 3.5; maker's tests pass when re-run by the orchestrator (cv job 967) |
| `rt/security` pack | Claude Fable 5.2 delegate | Gemini 4 Neon delegate (a trial model; review running) | Security 6.5, 7.0 and 7.2 recorded from real Spring (about 1,000 exchanges per line) and the pilot's configuration with JDBC authentication (55 exchanges and their SQL); maker's tests pass when re-run by the orchestrator for the first version. Boot 2 refused; no JWT pack |
| Corpus (🎯T3) | Grok 4.7 delegate (clerk) | Gemini 4 Neon delegate (a trial model) | NOT ACHIEVED (`docs/reviews/T3-review.md`): one JDBC-write family where the rule needs three, so no held-out service for 🎯T1; wrong feature flags; skipped repositories. Recipes re-ran 5 of 5. Back with the clerk for a re-freeze |
| `rt/jdbc`, `rt/tx` packs, round 1 | (as above) | Gemini 4 Neon delegate | REJECTED (`docs/reviews/rt-jdbc-review.md`): a batch over 255 rows commits one row more than Spring; 13 model templates emit Go that does not compile; relaxed keys refused; savepoint errors swallowed. Back with the maker |
