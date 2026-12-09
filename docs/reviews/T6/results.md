# T6 Seeded-Defect Evaluation Results

- **Plan fixed at:** `2026-12-10T10:23:47+11:00` (before any oracle execution; see [plan.md](plan.md))
- **Oracle revision:** `c67f1ea6a4dc3a030f3be9aa4d2112aeda4351dc` (`oracle/`), repo HEAD `0d97ca65c0203b54b1c96dd48878542eeb164e35`
- **Status:** Pre-run frozen variant list recorded; execution pending.

## Frozen Pre-Run Variant List (35 variants + 1 unmodified baseline)

- Baseline control: `unmodified-copy`
- `missing-rollback`: `rollback-no-transactional`, `rollback-swallow-overdraft`, `rollback-checked-exception`, `rollback-separate-tx-transfer`
- `wrong-tenant`: `tenant-missing-predicate-get`, `tenant-cache-key-unscoped`, `tenant-wrong-stamp-entry`, `tenant-risk-hardcoded`
- `duplicate-message`: `dupmsg-send-twice`, `dupmsg-before-and-after-commit`, `dupmsg-after-completion`, `dupmsg-two-partitions`
- `stale-read`: `stale-no-evict-on-write`, `stale-evict-only-from`, `stale-evict-before-commit`
- `changed-error-mapping`: `err-wrong-status`, `err-different-message`, `err-leak-exception-field`, `err-extra-response-header`
- Other production defects: `math-off-by-one-cent`, `math-overdraft-boundary`, `num-round-instead-of-reject`, `num-float64-arithmetic`, `conc-missing-for-update`, `sql-drop-order-by-list`, `sql-extra-read-query`, `outbound-skip-risk-call`, `sec-permit-admin-user`, `sec-permit-get-accounts`, `http-drop-x-frame-options`, `http-drop-location-header`, `time-shifted-timezone`, `tx-isolation-repeatable-read`, `msg-wrong-kafka-key`, `idemp-blind-retry-on-tx-error`

*(Results will be appended below after running the unmodified baseline and all 35 variants as written.)*
