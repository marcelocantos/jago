// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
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
// reach (packs.WorkflowFrameworks).
var workflowFrameworks = packs.WorkflowFrameworks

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
	if why := workflowTemporalRefusal(owner, ref.Name); why != "" {
		w.blockWorkflow(fmt.Sprintf("%s.%s%s in workflow code: %s", owner, ref.Name, ref.Descriptor, why), at)
		return true
	}
	if forbidden, reads := w.a.workflowForbidden(owner, ref.Name, ref.Descriptor, map[string]bool{}); forbidden {
		why := replayNote
		if reads != "" {
			why = "it reads " + reads + ", which comes from the host and not from the history, and " + replayNote
		}
		w.blockWorkflow(fmt.Sprintf("%s.%s%s in workflow code: %s", owner, ref.Name, ref.Descriptor, why), at)
		return true
	}
	if fw := w.a.Cat.FrameworkOf(owner); fw != "" && !workflowFrameworks[fw] {
		w.blockWorkflow(fmt.Sprintf("%s.%s%s in workflow code: %s is I/O or a bean's state, which workflow code reaches only through activity stubs", owner, ref.Name, ref.Descriptor, fw), at)
		return true
	}
	return false
}

// workflowConverts holds a string conversion in workflow code to the
// profile: concatenation, String.valueOf(Object), StringBuilder.append
// (Object) and Objects.toString call the operand's own toString, which
// no member reference names (javac 9+ compiles `s + o` to an
// invokedynamic site, and since JDK 19 converts o first through
// String.valueOf). Each converted operand whose class the bytecode
// shows (ArgTypes, or a concatenation site's declared operand type) is
// checked as if its toString were called: Date's reads the default
// zone, Object's is an identity, an application class's own is walked.
// An operand whose class is not known statically is held at run time,
// where the conversion reaches the same marked function.
func (w *walker) workflowConverts(c *classfile.Class, r *classfile.Ref, at sweep.Where) {
	var params []string
	var converted []int
	switch {
	case r.Dynamic != nil:
		if r.Dynamic.Bootstrap >= len(c.Bootstrap) || c.Bootstrap[r.Dynamic.Bootstrap].Handle.Ref.Owner != "java/lang/invoke/StringConcatFactory" {
			return
		}
		params, _ = classfile.SplitDescriptor(r.Dynamic.Descriptor)
		for i := range params {
			converted = append(converted, i)
		}
	case r.Member.Owner != "":
		converted = conversions[r.Member.Owner+"."+r.Member.Name+r.Member.Descriptor]
		if converted == nil {
			return
		}
		params, _ = classfile.SplitDescriptor(r.Member.Descriptor)
	default:
		return
	}
	for _, i := range converted {
		if i >= len(params) {
			continue
		}
		owner := ""
		if i < len(r.ArgTypes) {
			owner = r.ArgTypes[i]
		}
		if owner == "" && params[i] != "Ljava/lang/Object;" {
			owner = strings.TrimSuffix(strings.TrimPrefix(params[i], "L"), ";")
		}
		switch {
		case owner == "", owner == "java/lang/String", !strings.HasPrefix(params[i], "L") && !strings.HasPrefix(params[i], "["):
			continue
		case strings.HasPrefix(owner, "["):
			owner = "java/lang/Object" // an array's toString is Object's
		}
		w.member(classfile.MemberRef{Owner: owner, Name: "toString", Descriptor: "()Ljava/lang/String;"}, true, at)
	}
}

// conversions are the JDK members that convert an Object argument by
// its toString: the argument indices they convert.
var conversions = map[string][]int{
	"java/lang/String.valueOf(Ljava/lang/Object;)Ljava/lang/String;":                     {0},
	"java/lang/StringBuilder.append(Ljava/lang/Object;)Ljava/lang/StringBuilder;":        {0},
	"java/lang/StringBuilder.insert(ILjava/lang/Object;)Ljava/lang/StringBuilder;":       {1},
	"java/lang/StringBuffer.append(Ljava/lang/Object;)Ljava/lang/StringBuffer;":          {0},
	"java/lang/StringBuffer.insert(ILjava/lang/Object;)Ljava/lang/StringBuffer;":         {1},
	"java/util/Objects.toString(Ljava/lang/Object;)Ljava/lang/String;":                   {0},
	"java/util/Objects.toString(Ljava/lang/Object;Ljava/lang/String;)Ljava/lang/String;": {0},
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
		"java/nio/charset/":     "", // charsets are values; Charset.defaultCharset is refused by name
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
		"java/lang/Math.random()D":                                                   "randomness the history does not hold",
		"java/lang/StrictMath.random()D":                                             "randomness the history does not hold",
		"java/util/Date.<init>()V":                                                   "the system clock",
		"java/util/concurrent/TimeUnit.sleep(J)V":                                    "a wall-clock wait",
		"java/lang/Integer.getInteger(Ljava/lang/String;)Ljava/lang/Integer;":        "a system property",
		"java/lang/Long.getLong(Ljava/lang/String;)Ljava/lang/Long;":                 "a system property",
		"java/lang/Boolean.getBoolean(Ljava/lang/String;)Z":                          "a system property",
		"java/util/Locale.getDefault()Ljava/util/Locale;":                            "the process's default locale",
		"java/util/Locale.getDefault(Ljava/util/Locale$Category;)Ljava/util/Locale;": "the process's default locale",
		"java/nio/charset/Charset.defaultCharset()Ljava/nio/charset/Charset;":        "the process's default charset",
	}
	// workflowIOExempt are java.io types the package refusal does not
	// treat as I/O (🎯T50). Holding a value by one of these is not a
	// read or a write: Serializable is a marker with no methods,
	// ObjectStreamConstants holds serialization protocol constants,
	// and Serial is an annotation. File, streams, readers and writers
	// stay refused by the package list.
	workflowIOExempt = map[string]string{
		"java/io/Serializable":          "a marker interface with no methods",
		"java/io/ObjectStreamConstants": "serialization protocol constants, no I/O methods",
		"java/io/Serial":                "an annotation, no I/O methods",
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
	if _, ok := workflowIOExempt[owner]; ok {
		return ""
	}
	if why, ok := workflowPlatformTypes[owner]; ok {
		return why
	}
	// The longest package prefix decides: java/nio/charset is not I/O.
	best, why := "", ""
	for p, w := range workflowPlatformPackages {
		if strings.HasPrefix(owner, p) && len(p) > len(best) {
			best, why = p, w
		}
	}
	return why
}

// workflowHandlers are the handler annotations of a workflow interface
// or class. The Go worker registers the workflow method alone, so a
// workflow with any handler is refused at the handler.
var workflowHandlers = map[string]string{
	"io/temporal/workflow/SignalMethod":          "signal handlers are not modelled: the Go worker would register none, and a signal sent to the workflow would never reach it",
	"io/temporal/workflow/QueryMethod":           "query handlers are not modelled: a query of the workflow would fail with an unknown query type",
	"io/temporal/workflow/UpdateMethod":          "update handlers are not modelled: an update of the workflow would be rejected",
	"io/temporal/workflow/UpdateValidatorMethod": "update validators are not modelled, nor the updates they validate",
}

var workflowHandlerTypes = slices.Sorted(maps.Keys(workflowHandlers))

// workflowTemporal names the Temporal workflow API jago does not model
// and why, by type or by member name (every overload): refused at the
// call with that reason rather than as an unmodelled member.
var workflowTemporal = map[string]string{
	"io/temporal/workflow/Async":                                   "Async and Promise are not modelled (🎯T41)",
	"io/temporal/workflow/Promise":                                 "Async and Promise are not modelled (🎯T41)",
	"io/temporal/workflow/CompletablePromise":                      "Async and Promise are not modelled (🎯T41)",
	"io/temporal/workflow/ChildWorkflowOptions":                    "child workflows are not modelled (🎯T41)",
	"io/temporal/workflow/ChildWorkflowStub":                       "child workflows are not modelled (🎯T41)",
	"io/temporal/workflow/ExternalWorkflowStub":                    "signalling or cancelling another workflow is not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.newChildWorkflowStub":           "child workflows are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.newUntypedChildWorkflowStub":    "child workflows are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.newExternalWorkflowStub":        "signalling or cancelling another workflow is not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.newUntypedExternalWorkflowStub": "signalling or cancelling another workflow is not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.upsertSearchAttributes":         "search attributes are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.upsertTypedSearchAttributes":    "search attributes are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.getSearchAttributes":            "search attributes are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.getTypedSearchAttributes":       "search attributes are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.getSearchAttribute":             "search attributes are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.getSearchAttributeValues":       "search attributes are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.upsertMemo":                     "memos are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.await":                          "Workflow.await waits for state a signal or update handler changes, and handlers are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.registerListener":               "dynamic signal, query and update handlers are not modelled (🎯T41)",
	"io/temporal/workflow/Workflow.newLocalActivityStub":           "local activities are not modelled",
	"io/temporal/workflow/Workflow.sleep":                          "timers are not modelled: the Java SDK names each timer from the run's UUID counter and the Go SDK gives no way to set a timer's id, so neither SDK could replay the other's history",
	"io/temporal/workflow/Workflow.newTimer":                       "timers are not modelled: the Java SDK names each timer from the run's UUID counter and the Go SDK gives no way to set a timer's id, so neither SDK could replay the other's history",
	"io/temporal/workflow/Workflow.randomUUID":                     "the workflow's random UUIDs are not modelled until the Java SDK's seeding is reproduced and recorded",
	"io/temporal/workflow/Workflow.newRandom":                      "the workflow's Random is not modelled until the Java SDK's seeding is reproduced and recorded",
	"io/temporal/workflow/Workflow.continueAsNew":                  "continue-as-new is not modelled",
	"io/temporal/workflow/Workflow.newContinueAsNewStub":           "continue-as-new is not modelled",
	"io/temporal/workflow/Workflow.sideEffect":                     "side effects and their markers are not modelled",
	"io/temporal/workflow/Workflow.mutableSideEffect":              "side effects and their markers are not modelled",
	"io/temporal/workflow/Workflow.getVersion":                     "versioning markers are not modelled",
}

// workflowTemporalRefusal is why the profile names a Temporal workflow
// member, or "".
func workflowTemporalRefusal(owner, name string) string {
	if why, ok := workflowTemporal[owner+"."+name]; ok {
		return why
	}
	return workflowTemporal[owner]
}

// workflowRef refuses the instructions the profile marks: a
// synchronized block, a static field write outside the class
// initialiser, and a static field read that is not a constant (state
// shared between executions, which a replay does not restore). It reports true when r needs no further walking.
func (w *walker) workflowRef(class string, m *classfile.Member, r *classfile.Ref, at sweep.Where) bool {
	switch {
	case r.Op == classfile.OpMonitorenter:
		w.blockWorkflow(fmt.Sprintf("synchronized block in %s.%s%s in workflow code: a lock waits on other threads, and %s", class, m.Name, m.Descriptor, replayNote), at)
		return true
	case r.Op == classfile.OpPutstatic && m.Name != "<clinit>":
		w.blockWorkflow(fmt.Sprintf("write to static field %s.%s in workflow code: state outlives the execution, and a replay does not restore it", r.Member.Owner, r.Member.Name), at)
	case r.Op == classfile.OpGetstatic:
		if why := w.a.workflowStaticRead(r.Member.Owner, r.Member.Name, r.Member.Descriptor); why != "" {
			w.blockWorkflow(fmt.Sprintf("read of static field %s.%s in workflow code: %s, and %s", r.Member.Owner, r.Member.Name, why, replayNote), at)
		}
	}
	return false
}

// workflowStaticRead is why workflow code may not read a static field,
// or "". A static is shared by every execution in the process, and by
// activities and beans, which may change it between a run and its
// replay. Allowed are the values a replay reads as the run did: a static
// final primitive or String (set once, by a class initialiser the
// profile walks for a kept class); an enum constant; the compiler's
// synthetic statics (enum switch maps, an enum's value array, the
// assertion flag); and a static final slf4j Logger, which carries no
// decision (Workflow.getLogger's is replay-aware). A JDK static is a
// platform constant; the platform lists refuse System and the like by
// type.
func (a *Analysis) workflowStaticRead(owner, name, desc string) string {
	if classfile.IsPlatformType(owner) {
		return ""
	}
	f := a.staticField(owner, name, desc, map[string]bool{})
	if f == nil {
		return "its declaration is not in the jar, so it cannot be shown to be a constant"
	}
	const staticFinal = classfile.AccStatic | classfile.AccFinal
	if f.Access&staticFinal == staticFinal {
		switch {
		case f.Access&(classfile.AccEnum|classfile.AccSynthetic) != 0,
			len(desc) == 1, desc == "Ljava/lang/String;", desc == "Lorg/slf4j/Logger;":
			return ""
		}
	}
	return "state shared with other executions, activities and beans"
}

// staticField is the field a getstatic of owner.name resolves to: the
// owner's own, else a supertype's.
func (a *Analysis) staticField(owner, name, desc string, seen map[string]bool) *classfile.Member {
	e := a.App.Classes[owner]
	if e == nil || seen[owner] {
		return nil
	}
	seen[owner] = true
	for _, f := range e.Class.Fields {
		if f.Name == name && f.Descriptor == desc {
			return f
		}
	}
	for _, s := range append([]string{e.Class.Super}, e.Class.Interfaces...) {
		if f := a.staticField(s, name, desc, seen); f != nil {
			return f
		}
	}
	return nil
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
			// Where the handler annotation is written (the interface,
			// usually), not again at each implementation.
			for _, h := range workflowHandlerTypes {
				if ix.Find(m.Annotations, h) != nil {
					w.blockWorkflow(fmt.Sprintf("@%s %s.%s%s: %s (🎯T41)", path.Base(h), n, m.Name, m.Descriptor, workflowHandlers[h]), where)
				}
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
// forbidden in workflow code, and what process defaults the member
// reads when that is why (packs.ModelMember.Reads).
func (a *Analysis) workflowForbidden(owner, name, desc string, seen map[string]bool) (bool, string) {
	if seen[owner] {
		return false, ""
	}
	seen[owner] = true
	mt, ok := a.Model.Types[owner]
	if ok {
		if mt.Workflow == "forbidden" {
			return true, ""
		}
		if mm, ok := mt.Members[name+desc]; ok {
			return mm.Workflow == "forbidden", mm.Reads
		}
		if mm, ok := mt.Members[name]; ok {
			return mm.Workflow == "forbidden", mm.Reads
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
		if forbidden, reads := a.workflowForbidden(s, name, desc, seen); forbidden {
			return true, reads
		}
	}
	return false, ""
}
