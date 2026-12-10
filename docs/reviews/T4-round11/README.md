# T4 review, round 11

Seeds and commands for the review of commit `5c2a9a0d`. Built jars and
class files stay out of git. Scratch belongs under `$(scratch-root)`,
in directories named `jago-review-t4r11-*`. The run that produced the
measurements fell back to `~/work/wt` because `scratch-root`'s probe
timed out. [commands.md](commands.md) records that, and the witness
reruns `pack.py` does not contain.

The review binary is built from a locked worktree at that commit:

```bash
root="$(scratch-root)"
git -C ~/work/github.com/marcelocantos/jago worktree add --lock \
  --reason "review under scratch-root" "$root/jago-review-t4r11" 5c2a9a0d
(cd "$root/jago-review-t4r11" && GOWORK=off go build -o "$root/jago-review-t4r11-bin/jago" ./cmd/jago)
```

`pack.py` compiles the round-11 seeds, replays the four round-10 defect
jars from `docs/reviews/T4-round10/src`, runs them on JDK 21 and JDK 25,
and sweeps them with that binary. `recheck.sh` rebuilds the round 1 to 9
jars the way `docs/reviews/T4-round9/run.sh` does and sweeps them with
the review binary and with the parent commit `331d64ae`.

```bash
python3 docs/reviews/T4-round11/pack.py
docs/reviews/T4-round11/recheck.sh
```

JDK 21 is Temurin 21.0.13.1 (`/usr/libexec/java_home -v 21`). JDK 25 is
`/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home`. PetClinic's
jar is not modified.

A jar written by Python's zipfile without directory entries does not
launch under Boot 4.2: `JarLauncher` starts and then cannot see
`BOOT-INF/classes`. The round-11 `java -jar` runs used a repack of
those same class entries with directory entries added. Nested jars
stayed stored, and both `BootDup` entries were kept. `diffrows.py`
reads `class` and `member` from the primitive object.
