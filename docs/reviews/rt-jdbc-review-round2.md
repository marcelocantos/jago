# Independent Review (Round 2): `rt/jdbc`, `rt/tx`, and `packs/models/spring-{jdbc,tx}.yaml`

**Reviewer:** Gemini 4 Neon (independent reviewer; authors: Claude Fable 5.2 and Grok 4.7)
**Target:** [`rt/jdbc`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc), [`rt/tx`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/tx), [`packs/models/spring-jdbc.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-jdbc.yaml), [`packs/models/spring-tx.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-tx.yaml)
**Rework commits under review:** `b36492e` (Claude Fable 5.2) and `12239a9` (Grok 4.7)
**Prior review:** [`docs/reviews/rt-jdbc-review.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc-review.md) (Round 1 verdict: REJECT)
**Governing contracts:** [`docs/design/principles.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/principles.md), [`docs/design/runtime-packs.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/runtime-packs.md)
**Review artefacts:** [`docs/reviews/rt-jdbc-round2/`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc-round2)

---

## Verdict: *(IN PROGRESS)*

---

## 1. Step 1: Maker's Checks

| Check | Result | Evidence kind |
|---|---|---|
| `make jdbc-test` via `cv -d -wait -label review-jdbc-r2-test jdbc-test` (job 1116, Boot 3.5.16 / Spring 6.2.19 / pgjdbc 42.7.11) | **PASS** in 1m17s (`rt/jdbc` 57.207s, `rt/jdbc/internal/pgwire` 0.286s, `rt/tx` 47.240s; 70 JDBC + 58 TX fixtures) | Measured |
| `GOWORK=off go vet ./rt/jdbc/... ./rt/tx/...` | **PASS** (0 issues) | Measured |
| `JAGO_JDBC_BOOT_LINE=4.2 GOWORK=off go test -count=1 ./rt/jdbc/... ./rt/tx/...` (Boot 4.2.0 / Spring 7.1.0 / pgjdbc 42.7.14) | **PASS** in 36s (`rt/jdbc` 33.077s, `rt/jdbc/internal/pgwire` 0.050s, `rt/tx` 34.145s; 70 JDBC + 58 TX fixtures) | Measured |

---

## 2. Step 2: Verification of Round 1 Required Changes & Unchanged Round 1 Adversarial Tests

*(Pending)*

---

## 3. Step 3: New Round 2 Adversarial Scenarios & Configuration Audit

*(Pending)*

---

## 4. Step 4: Model Files End-to-End Translation, Build, and Runtime Behaviour

*(Pending)*

---

## 5. Step 5: Both Boot Lines (Boot 3.5.16 and Boot 4.2.0)

*(Pending)*
