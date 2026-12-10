# Frozen comparison plan

Run the recorder on Boot 3.5.16, 4.0.2, 4.1.2 and 4.2.0. Define 25 disjoint security chains under /api/review/{policy}/{headers}/**, crossing these independently chosen settings.

| Policy on /guarded/** | Response header policy |
| --- | --- |
| permitAll | defaults |
| authenticated | frame options SAMEORIGIN |
| hasRole(USER) | CSP default-src 'self' |
| hasAnyRole(ADMIN, STAFF) | referrer policy same-origin |
| hasAuthority(perm:read) | permissions policy camera=() |

Use the full Cartesian product of the columns. Each chain permits its public path, uses HTTP Basic, disables CSRF and uses stateless sessions. For each chain send GET and POST to the guarded and public path, each as anonymous, user, admin and reader (16 exchanges per chain, 400 per line). Compare the recorded status, all security headers and the response body with the Go pack. This corpus measures ordinary authorization and header combinations.

Separately exercise configuration construction with unsupported properties and probe Java DSL translation. Keep request replay, startup and compile-time checks as distinct denominators.
