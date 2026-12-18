// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
)

// The determinism profile (🎯T39, docs/design/temporal.md section 5).
// A Temporal workflow is replayed from its history, so every decision
// its code makes must be a function of that history. An operation of
// kind workflow refuses, by name and at the place, each use the profile
// marks: a model member or type marked `workflow: forbidden` (the
// system clock, randomness, threads, executors, locks), a member of a
// framework family that does I/O or holds shared state, a static field
// write, a synchronized block or method, and a workflow class that
// Spring would inject or advise. rt/java fails the same calls loudly
// at run time on a workflow's thread (java.BindWorkflow), so a gap in
// this list is a named failure, never a workflow that replays
// differently.

// workflowFrameworks are the framework families workflow code may
// reach: Temporal's own (each member as modelled), logging (a plain
// logger logs again on replay on the JVM too) and the pure value
// libraries. Every other family is I/O or a Spring bean's state.
var workflowFrameworks = map[string]bool{"temporal": true, "logging": true, "jackson": true, "lombok": true}

const replayNote = "it does not replay as it ran (docs/design/temporal.md section 5)"

func (w *walker) blockWorkflow(name string, at sweep.Where) {
	w.block(Blocker{Kind: BlockFeature, Framework: "temporal", Name: name, Where: at})
}

// workflowMember refuses a JDK or framework member workflow code may not
// use, and reports whether it did.
func (w *walker) workflowMember(owner string, ref classfile.MemberRef, at sweep.Where) bool {
	if why := workflowPlatform(owner, ref.Name, ref.Descriptor); why != "" {
		w.blockWorkflow(fmt.Sprintf("%s.%s%s in workflow code: %s, and %s", owner, ref.Name, ref.Descriptor, why, replayNote), at)
		return true
	}
	if w.a.workflowForbidden(owner, ref.Name, ref.Descriptor, map[string]bool{}) {
		w.blockWorkflow(fmt.Sprintf("%s.%s%s in workflow code: %s", owner, ref.Name, ref.Descriptor, replayNote), at)
		return true
	}
	if fw := w.a.Cat.FrameworkOf(owner); fw != "" && !workflowFrameworks[fw] {
		w.blockWorkflow(fmt.Sprintf("%s.%s%s in workflow code: %s is I/O or a bean's state, which workflow code reaches only through activity stubs", owner, ref.Name, ref.Descriptor, fw), at)
		return true
	}
	return false
}

// The platform side of the profile: JDK members are the translator's to
// resolve, modelled or not, so the pack marks (`workflow: forbidden`)
// reach only modelled ones. These lists refuse the rest by name, whether
// a pack models them or not: whole packages of I/O, the process's
// environment, and the members that read a clock or unseeded
// randomness.
var (
	workflowPlatformPackages = map[string]string{
		"java/io/":              "I/O",
		"java/nio/":             "I/O",
		"java/net/":             "network I/O",
		"java/sql/":             "database I/O",
		"javax/sql/":            "database I/O",
		"java/rmi/":             "network I/O",
		"javax/net/":            "network I/O",
		"java/lang/management/": "the JVM's state",
	}
	workflowPlatformTypes = map[string]string{
		"java/lang/System":                       "the process's clock, environment and streams",
		"java/lang/Runtime":                      "the process's state",
		"java/lang/Process":                      "a process",
		"java/lang/ProcessBuilder":               "a process",
		"java/lang/ProcessHandle":                "a process",
		"java/util/Timer":                        "a timer thread",
		"java/util/TimerTask":                    "a timer thread",
		"java/util/Random":                       "randomness the history does not hold", // seeded or not: Workflow.newRandom is the seeded one
		"java/util/SplittableRandom":             "randomness the history does not hold",
		"java/util/concurrent/ThreadLocalRandom": "randomness the history does not hold",
		"java/util/Calendar":                     "the system clock and zone",
		"java/util/TimeZone":                     "the system zone",
	}
	workflowPlatformMembers = map[string]string{
		"java/lang/System.arraycopy(Ljava/lang/Object;ILjava/lang/Object;II)V": "",
		"java/lang/Math.random()D":                                            "randomness the history does not hold",
		"java/lang/StrictMath.random()D":                                      "randomness the history does not hold",
		"java/util/Date.<init>()V":                                            "the system clock",
		"java/util/concurrent/TimeUnit.sleep(J)V":                             "a wall-clock wait",
		"java/lang/Integer.getInteger(Ljava/lang/String;)Ljava/lang/Integer;": "a system property",
		"java/lang/Long.getLong(Ljava/lang/String;)Ljava/lang/Long;":          "a system property",
		"java/lang/Boolean.getBoolean(Ljava/lang/String;)Z":                   "a system property",
	}
)

// workflowPlatform is why the profile refuses a platform member in
// workflow code, or "".
func workflowPlatform(owner, name, desc string) string {
	if !classfile.IsPlatformType(owner) {
		return ""
	}
	if why, ok := workflowPlatformMembers[owner+"."+name+desc]; ok {
		return why
	}
	if why, ok := workflowPlatformTypes[owner]; ok {
		return why
	}
	for p, why := range workflowPlatformPackages {
		if strings.HasPrefix(owner, p) {
			return why
		}
	}
	return ""
}

// workflowRef refuses the instructions the profile marks: a
// synchronized block, and a static field write outside the class
// initialiser (state shared between executions, which a replay does not
// restore). It reports true when r needs no further walking.
func (w *walker) workflowRef(class string, m *classfile.Member, r *classfile.Ref, at sweep.Where) bool {
	switch {
	case r.Op == classfile.OpMonitorenter:
		w.blockWorkflow(fmt.Sprintf("synchronized block in %s.%s%s in workflow code: a lock waits on other threads, and %s", class, m.Name, m.Descriptor, replayNote), at)
		return true
	case r.Op == classfile.OpPutstatic && m.Name != "<clinit>":
		w.blockWorkflow(fmt.Sprintf("write to static field %s.%s in workflow code: state outlives the execution, and a replay does not restore it", r.Member.Owner, r.Member.Name), at)
	}
	return false
}

// workflowMethod refuses a synchronized method reached by workflow code.
func (w *walker) workflowMethod(class string, m *classfile.Member, at sweep.Where) {
	if m.Access&classfile.AccSynchronized != 0 {
		w.blockWorkflow(fmt.Sprintf("synchronized method %s.%s%s in workflow code: a lock waits on other threads, and %s", class, m.Name, m.Descriptor, replayNote), at)
	}
}

// injectionPrefixes are the annotation packages whose annotations make
// Spring inject into, call back on or advise an instance it creates.
var injectionPrefixes = []string{"org/springframework/", "jakarta/inject/", "jakarta/annotation/", "javax/inject/", "javax/annotation/", "jakarta/resource/"}

// workflowInstance refuses a workflow class whose instances Spring would
// not leave plain. The starter makes each execution's instance with
// ConfigurableListableBeanFactory.createBean (javap, temporal-spring-boot-
// autoconfigure 1.38.0): a constructor with parameters is autowired, an
// injection annotation is honoured, a lifecycle callback or Aware
// interface is called, and an aspect may wrap the workflow method. The
// generated worker makes the instance with its no-argument constructor
// and nothing else, so each of these is refused by name.
func (w *walker) workflowInstance(op spring.Operation) {
	ix := w.a.Ix
	at := sweep.Where{Class: op.Class}
	for _, n := range append([]string{op.Class}, ix.Supers(op.Class)...) {
		e := w.a.App.Classes[n]
		if e == nil || !w.a.kept[n] {
			if strings.HasPrefix(n, "org/springframework/") {
				w.blockWorkflow(fmt.Sprintf("workflow class %s is a %s, which Spring calls back when the starter creates each execution's instance", op.Class, n), at)
			}
			continue
		}
		c := e.Class
		for _, m := range c.Methods {
			where := sweep.Where{Class: n, Member: m.Name + m.Descriptor}
			if m.Name == "<init>" && m.Access&classfile.AccSynthetic == 0 && !strings.HasPrefix(m.Descriptor, "()") && n == op.Class {
				w.blockWorkflow(fmt.Sprintf("workflow class %s has constructor %s: the starter's createBean would autowire it (or @WorkflowInit would take the arguments)", op.Class, m.Descriptor), where)
			}
			for _, an := range ix.MethodAnnotations(n, m) {
				if injecting(an.TypeName()) {
					w.blockWorkflow(fmt.Sprintf("%s on %s.%s%s: Spring honours it on the workflow instance the starter creates", an.TypeName(), n, m.Name, m.Descriptor), where)
				}
			}
		}
		for _, f := range c.Fields {
			for _, an := range f.Annotations {
				if injecting(an.TypeName()) {
					w.blockWorkflow(fmt.Sprintf("%s on field %s.%s: Spring injects it into the workflow instance the starter creates", an.TypeName(), n, f.Name), sweep.Where{Class: n, Member: f.Name})
				}
			}
		}
	}
	for _, n := range w.a.App.AppClasses() {
		if w.a.beanClass[n] && !w.a.Inactive[n] && ix.Has(ix.ClassAnnotations(n), "org/aspectj/lang/annotation/Aspect") {
			w.blockWorkflow(fmt.Sprintf("aspect %s may advise workflow class %s, whose instances the starter creates as beans", n, op.Class), at)
		}
	}
}

func injecting(annotation string) bool {
	for _, p := range injectionPrefixes {
		if strings.HasPrefix(annotation, p) {
			return true
		}
	}
	return false
}

// workflowForbidden reports whether the model marks a member, its type,
// or the modelled or class-file supertype that declares it, as
// forbidden in workflow code.
func (a *Analysis) workflowForbidden(owner, name, desc string, seen map[string]bool) bool {
	if seen[owner] {
		return false
	}
	seen[owner] = true
	mt, ok := a.Model.Types[owner]
	if ok {
		if mt.Workflow == "forbidden" {
			return true
		}
		if mm, ok := mt.Members[name+desc]; ok {
			return mm.Workflow == "forbidden"
		}
		if mm, ok := mt.Members[name]; ok {
			return mm.Workflow == "forbidden"
		}
	}
	supers := append([]string{}, mt.Supers...)
	if e, ok := a.App.Classes[owner]; ok {
		if e.Class.Super != "" {
			supers = append(supers, e.Class.Super)
		}
		supers = append(supers, e.Class.Interfaces...)
	}
	for _, s := range supers {
		if a.workflowForbidden(s, name, desc, seen) {
			return true
		}
	}
	return false
}
