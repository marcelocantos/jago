# Seed comparisons

Each row counts program/seed pairs in the order match, source refusal, different, broken. Both JDKs ran the same Java classes. All mismatches are indexed below by seed and number of different operations. The per-seed JSON and gzip files preserve the streams.

| Family | JDK 21 | JDK 25 | JDK 21 different operations by seed | JDK 25 different operations by seed |
|---|---|---|---|---|
| auditformat | 3/0/0/0 | 3/0/0/0 | — | — |
| auditlists | 3/0/0/0 | 3/0/0/0 | — | — |
| auditmaps | 3/0/0/0 | 3/0/0/0 | — | — |
| auditstreams | 0/3/0/0 | 0/3/0/0 | — | — |
| auditstrings | 0/3/0/0 | 0/3/0/0 | — | — |
| audittime | 2/0/1/0 | 2/0/1/0 | 347 (128) | 347 (128) |
| bignum | 3/0/0/0 | 0/0/3/0 | — | 347 (7), 910 (4), 1603 (3) |
| concurrent | 3/0/0/0 | 0/0/3/0 | — | 347 (754), 910 (4410), 1603 (3045) |
| deeplists | 3/0/0/0 | 3/0/0/0 | — | — |
| flowstreams | 3/0/0/0 | 3/0/0/0 | — | — |
| format | 3/0/0/0 | 0/0/3/0 | — | 347 (5), 910 (3), 1603 (2) |
| lists | 3/0/0/0 | 0/0/3/0 | — | 347 (10), 910 (11), 1603 (6) |
| maps | 3/0/0/0 | 3/0/0/0 | — | — |
| misc | 3/0/0/0 | 0/0/3/0 | — | 347 (8), 910 (8), 1603 (6) |
| numbers | 3/0/0/0 | 0/0/3/0 | — | 347 (3), 910 (1), 1603 (3) |
| queues | 3/0/0/0 | 3/0/0/0 | — | — |
| regex | 3/0/0/0 | 3/0/0/0 | — | — |
| rounddecimal | 3/0/0/0 | 3/0/0/0 | — | — |
| streams | 3/0/0/0 | 3/0/0/0 | — | — |
| strings | 3/0/0/0 | 1/0/2/0 | — | 347 (1), 910 (2) |
| time | 3/0/0/0 | 3/0/0/0 | — | — |
| uri | 3/0/0/0 | 0/0/3/0 | — | 347 (9), 910 (8), 1603 (14) |
| walkbignum | 0/3/0/0 | 0/3/0/0 | — | — |
| walkformat | 3/0/0/0 | 0/0/3/0 | — | 347 (1), 910 (3), 1603 (4) |
| walklists | 0/3/0/0 | 0/3/0/0 | — | — |
| walkmaps | 3/0/0/0 | 3/0/0/0 | — | — |
| walkstreams | 0/3/0/0 | 0/3/0/0 | — | — |
| walkstrings | 0/0/3/0 | 0/0/3/0 | 347 (416), 910 (403), 1603 (435) | 347 (416), 910 (403), 1603 (435) |
| walktime | 0/0/3/0 | 0/0/3/0 | 347 (2960), 910 (3254), 1603 (3057) | 347 (3082), 910 (3208), 1603 (3196) |
