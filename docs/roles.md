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
| `rt/config` pack | Claude Sonnet 5.5 delegate | Gemini 4 Neon delegate (a trial model; review running) | 169 fixtures recorded from Spring Boot 4.2; maker's tests pass when re-run by the orchestrator |
