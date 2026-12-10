# T4 round 10 seeds

`run.sh` compiles `src/`, runs `emit.go` (`//go:build t4review`) and writes jars, JVM transcripts and sweep reports under the directory `scratch-root` prints, in `jago-review-t4r10-run/`. Those jars are not committed.

The jago binary is the one built from commit `31b12c46` in the review worktree. JDK 21 is Temurin. JDK 25 is used only for the versioned-class and preview witnesses.
