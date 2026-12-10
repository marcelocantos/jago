# Maker challenge seeds by JVM release

Each generator ran at its committed operation count on seeds 101–140 and 201–260. The raw archive records the operation at the first difference, both values and the three transcript digests. The runtime targets JDK 21. These JDK 25 comparisons separately measure library-version differences.

| Family | JDK 21 matches | JDK 21 different seeds | JDK 25 matches | JDK 25 different seeds |
|---|---|---|---|---|
| bignum | 100 | — | 2 | 101–124, 126, 128–140, 201–260 |
| concurrent | 100 | — | 0 | 101–140, 201–260 |
| format | 100 | — | 6 | 101–113, 115–140, 201–208, 210–229, 231–237, 239–241, 243–259 |
| lists | 100 | — | 0 | 101–140, 201–260 |
| maps | 100 | — | 100 | — |
| misc | 100 | — | 0 | 101–140, 201–260 |
| numbers | 100 | — | 3 | 101–111, 114–140, 201–239, 241–260 |
| queues | 100 | — | 100 | — |
| regex | 100 | — | 100 | — |
| streams | 100 | — | 100 | — |
| strings | 100 | — | 64 | 102, 104, 106–107, 111–113, 126, 129–130, 134, 138, 140, 204–207, 213, 217, 221–226, 228–230, 239, 241–242, 244–245, 255–256, 258 |
| time | 100 | — | 100 | — |
| uri | 100 | — | 0 | 101–140, 201–260 |
