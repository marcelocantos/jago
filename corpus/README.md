# Corpus

Owned by the clerk. The rule is [selection-rule.md](selection-rule.md).

- `corpus.yaml`: the frozen list. Fields per service: `name`, `family`,
  `repo`, `rev`, `boot_major`, `features` (`mvc`, `jdbc`, `jpa_writes`,
  `security`, `messaging`), `build_tool`, `jdk`, `held_out`, and for
  services that are not held out a `recipe`.
- `recipe` fields: `subdir` (module directory, `.` if the root),
  `build` (shell commands run in the checkout, with `$JAGO_CACHE`
  naming a private Maven/Gradle cache directory), `build_image` (a
  Docker image to run the build in when the host JDK 21 cannot),
  `jar` (path of the runnable jar after the build; a glob is allowed,
  and the path may sit under `$JAGO_CACHE` when the build unpacks it
  there), `source_roots`,
  `dependencies` (Docker services it needs to boot: image, env, port,
  and an optional `command` that is the arguments after the image
  name), `boot` (arguments and environment), `ready` (URL path,
  expected status, an optional `method` (GET when omitted), and an
  optional `body`),
  `reference_configs` (named sets of properties or profiles
  the service is documented to run with).
- `considered.md`: every candidate looked at, accepted or rejected, why.
- `sealed/`: held-out recipes and notes. Makers do not open it.
- `excluded` in `corpus.yaml`: services dropped, with the reason.

Checkouts and build caches live under the directory `scratch-root`
prints, never in this repository.
