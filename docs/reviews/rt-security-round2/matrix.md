# Authorization and header results

Each cell gives full-response matches / mismatches for the 16 requests on that chain. Every access decision matched Spring.

| Guarded-path policy | Header setting | 6.5 | 7.0 | 7.1 | 7.2 |
|---|---|---:|---:|---:|---:|
| open | defaults | 16/0 | 16/0 | 16/0 | 16/0 |
| open | frame | 16/0 | 16/0 | 16/0 | 16/0 |
| open | csp | 16/0 | 16/0 | 16/0 | 16/0 |
| open | referrer | 16/0 | 16/0 | 16/0 | 16/0 |
| open | permissions | 16/0 | 16/0 | 16/0 | 16/0 |
| signed | defaults | 16/0 | 14/2 | 14/2 | 14/2 |
| signed | frame | 16/0 | 14/2 | 14/2 | 14/2 |
| signed | csp | 16/0 | 14/2 | 14/2 | 14/2 |
| signed | referrer | 16/0 | 14/2 | 14/2 | 14/2 |
| signed | permissions | 16/0 | 14/2 | 14/2 | 14/2 |
| user | defaults | 16/0 | 12/4 | 12/4 | 12/4 |
| user | frame | 16/0 | 12/4 | 12/4 | 12/4 |
| user | csp | 16/0 | 12/4 | 12/4 | 12/4 |
| user | referrer | 16/0 | 12/4 | 12/4 | 12/4 |
| user | permissions | 16/0 | 12/4 | 12/4 | 12/4 |
| staff | defaults | 16/0 | 12/4 | 12/4 | 12/4 |
| staff | frame | 16/0 | 12/4 | 12/4 | 12/4 |
| staff | csp | 16/0 | 12/4 | 12/4 | 12/4 |
| staff | referrer | 16/0 | 12/4 | 12/4 | 12/4 |
| staff | permissions | 16/0 | 12/4 | 12/4 | 12/4 |
| read | defaults | 16/0 | 10/6 | 10/6 | 10/6 |
| read | frame | 16/0 | 10/6 | 10/6 | 10/6 |
| read | csp | 16/0 | 10/6 | 10/6 | 10/6 |
| read | referrer | 16/0 | 10/6 | 10/6 | 10/6 |
| read | permissions | 16/0 | 10/6 | 10/6 | 10/6 |
