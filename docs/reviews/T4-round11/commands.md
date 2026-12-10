# Commands for the round-11 review

The review binary is `5c2a9a0d`, built with `GOWORK=off` from the locked
worktree. The parent binary is `331d64ae`. JDK 21 is Temurin 21.0.13.1.
JDK 25 is `/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home`.

`scratch-root`'s probe timed out during the run and fell back to
`~/work/wt` while `/Volumes/Storage` was mounted. The jars, the
historical reports, and `witness.txt` were written under
`~/work/wt/jago-review-t4r11-seeds` and
`~/work/wt/jago-review-t4r11-hist`. The binaries and the PetClinic
reports stayed under `/Volumes/Storage/worktrees/jago-review-t4r11-*`.
Those directories are scratch. They are not part of this commit.

`pack.py` compiles the seeds, writes the jars, runs the first witness,
and sweeps. `recheck.sh` rebuilds rounds 1 to 9 from
`docs/reviews/T4-round9/run.sh` and sweeps them with both binaries.
`diffrows.py` compares two reports. It reads `class` and `member` from
the primitive object.

The first `java -jar` of a Python `zipfile` jar failed with
`ClassNotFoundException` for the `Start-Class`: Boot 4.2 does not see
`BOOT-INF/classes` in a jar that has no directory entries. The Boot
and WAR results in the review are a second run of a repack that adds
directory entries, keeps nested jars stored, and keeps both `BootDup`
entries. The sweep was of the original archives.

The factories, components, and XML cases need `commons-logging` on the
classpath. The first witness threw `NoClassDefFoundError` for
`org.apache.commons.logging.LogFactory`. The second run added
`commons-logging-1.4.0.jar` from the PetClinic jar and is the run the
review cites for `DepLf`, `DepCrlf`, `DepComp`, and the XML rejection.

`DepSvc`'s cause chain was a separate Temurin 21 process:

```bash
java -cp app.jar:lib.jar T4Svc
```

`T4Svc` calls `ServiceLoader.load(rev.r11.lib.Marker.class)` and prints
each cause. The class is not in the repo. The services file it reads
is the one in `app.jar`.
