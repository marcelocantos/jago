# T4 round-9 review seeds

Independent of the earlier rounds. Sources and `emit.go` are the input.
Built jars and class files stay out of git. The measured results are
in [docs/reviews/T4-review-round9.md](../T4-review-round9.md).

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
Every Go command needs `GOWORK=off`.
Do not modify PetClinic. The commands that were run are `run.sh`.
Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r9-*`. Remove that directory when the run is finished.

The shared checkout may hold another agent's uncommitted files.
`run.sh` builds `jago` from a clean worktree of `HEAD` so those files
are not compiled in.

## What a correct sweep reports

`Run.loadHidden` is `ldc2_w` of a long dynamic constant whose bootstrap
calls `Class.forName` on the string argument `rev.r9.lib.Hidden`.
`Hidden.<clinit>` calls `Class.forName("java.lang.Integer")` and that
call runs. Both the bootstrap call and `Hidden.<clinit>` are reported,
and `Hidden` is kept.

`Run.fwType` is `ldc` of a dynamic constant whose descriptor is
`BeanDefinitionRegistry`. The JVM loads that class. It is a seam type.
`Run.loadTouch` names `Touch` the same way. `Touch.<clinit>` does not
run. The descriptor is still a reference to that class.

`WideD.wideDouble` is `ldc2_w` of a double dynamic constant whose
bootstrap is `Class.forName`. The constant and the bootstrap are
reported.

`MtArg.go` loads a dynamic constant whose arguments are a method type
naming `BeanDefinition` and a class constant naming `Controller`. Both
types are seam types. `NestArgs` carries one bootstrap argument of
every constant kind, including those handles, and an `invokedynamic`
whose method type names `Environment`. Each framework type and each
primitive handle is reported.

`Forms` is the instruction set javac emits: `checkcast`, `instanceof`,
`multianewarray`, `invokeinterface`, a method reference to
`Class.forName`, `Class.forName` in a handler, and `Class.forName`
after a switch. `SuperCall.go` is `invokespecial` of
`ReviewFace.super.go()`. `Attrs` carries a `CLASS` retention parameter
annotation, a type annotation, a signature, a record, and an annotation
default. `PreviewUse` is compiled `--enable-preview`.

`OldJsr`, `LiveThrow`, `WidePrefix`, `Switches`, `BigCode` (code length
65535), `OldMajor` (major 45), and `PreviewCraft` (minor 65535) each
execute `Class.forName`. Each call is reported. `DeadThrow` has a
`forName` after an `athrow` that the JVM does not reach. `HugeCode`
has a code length the JVM rejects.

`Payload`, `VersionOnly`, and `Older` are the classes JDK 21 runs out
of a multi-release dependency jar. `FutureOnly` is under `versions/25`
and does not run. `AppVer` is the same shape for `java.lang.Short`.
The versioned bodies' `Class.forName` calls are reported. Spring's
loader only maps a nested jar when that entry is stored uncompressed.

`Dup` is two jars. Class-path order, and `BOOT-INF/classpath.idx` when
the jar is a boot jar, decide which body runs. `dup-*-first.jar` is two
zip entries of one name. The JVM loads the last entry.

`NestRef` calls `InnerHidden`, which is packaged inside a jar inside a
jar. A plain jar inside a plain jar is not on the class path. A boot
jar inside a boot jar is not on Spring's class path either.

`FileOnly.class` and `InternalName.class` each carry the other's
internal name. The JVM refuses to load them.
