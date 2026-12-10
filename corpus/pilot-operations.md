# Pilot operations

`dedicatedcode/reitti`, pinned at `c34a69913b2e7567ae0e74980b986c40a59503a1`. The clerk chose the three operations below and ran them against that process. The recipe boots in `eclipse-temurin:25-jdk`, with PostGIS on port 25432 and Redis on port 25479. `GET /actuator/health` returned 200 with status UP.

The service is form-login with CSRF. `SecurityConfig` permits `/setup/**` and `/actuator/health`, and requires `hasAnyRole(ADMIN, USER)` on `/settings/**` and on any request that no earlier matcher takes. Unauthenticated `/api/*` returns 401 after setup. Before setup, `SetupFilter` redirects those requests to `/setup`.

`POST /setup` is `permitAll`. It is not the access-rule write. It sets the admin password. The run below used username `admin` and a password chosen for the run. Login is a form POST to `/login`. The login response rotates the CSRF cookie. A later POST sends that value as the form field `_csrf` and the header `X-XSRF-TOKEN`. `GET /settings/job-status` returns a page that contains a fresh token.

## Operations for T10

1. JDBC write, explicit SQL, behind an access rule. After setup and a form login as `admin`, `POST /settings/users` with the form fields `username`, `displayName`, `password`, `role=USER`, `preferred_language=EN`, `unit_system=METRIC`, `time_display_mode=DEFAULT`, `time_mode=TWENTY_FOUR_HOUR`, `day_start_time=00:00`, `color` as a hex colour, and `userType=NORMAL`. Handler `UserSettingsController.createUser`. It refuses the call unless the signed-in user's role is `ADMIN`, and `/settings/**` also requires `ADMIN` or `USER`. `UserService.createNewUser` (the password overload) calls `UserJdbcService.createUser`. That class is `@Transactional`. The insert is `INSERT INTO users (username, password, display_name, role, user_type, profile_url, external_id, version) VALUES (?, ?, ?, ?, ?, ?, ?, 1) RETURNING id`. The run returned 200 and the fragment "User created successfully". The `users` table then held the admin row and the new user.

2. Rollback, a write that succeeds and then a later statement in the same transaction fails. `UserService.deleteUser` is `@Transactional`. It issues explicit `DELETE`s, including `userSettingsJdbcService.deleteFor`, before `UserJdbcService.deleteUser` runs `DELETE FROM users WHERE id = ?`. `location_metadata.user_id` references `users` with no `ON DELETE CASCADE`, and `deleteUser` does not delete that table. After inserting one `location_metadata` row for the user created above, `POST /settings/users/{id}/delete` with the session and the CSRF token returned 200 and the alert `Error deleting user: ... violates foreign key constraint "location_metadata_user_id_fkey"`. The user row, the `user_settings` row for that user, and the blocking `location_metadata` row were all still present. A missing rollback would have removed `user_settings`.

3. Denied. `GET /api/v1/visits` with no cookie and no authorization header, after setup. `SecurityConfig` matches that path with `hasAnyRole` for the map-history roles. The response was 401.

## What this service does not use for these three

`POST /settings` with no further path is 405. The user collection is `POST /settings/users`. A trip row is not a usable blocker: deleting processed visits cascades to trips.
