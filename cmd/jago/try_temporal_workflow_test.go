// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// A workflow converts only when its closure holds to the determinism
// profile (🎯T39, internal/closure/workflow.go): each case puts one use
// the profile marks into the public fixture's FlowImpl and expects the
// workflow operation refused by that name. The unedited fixture, whose
// workflow only builds an activity stub, converts; its JVM side is
// rt/temporal's TestWorkflowFromGoMatchesJVM and internal/build's
// TestGeneratedTemporalServiceMatchesJVM.
func TestTryTemporalWorkflowDeterminism(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	// Workflow.getLogger returns an slf4j Logger, which a boot jar holds
	// in BOOT-INF/lib; the fixture packs only the temporal- artifacts.
	for _, jar := range filepath.SplitList(fixture.cp) {
		if name := filepath.Base(jar); strings.HasPrefix(name, "slf4j-api-") {
			libs["BOOT-INF/lib/"+name] = jar
		}
	}
	const props = "spring.temporal.namespace=default\nspring.temporal.workers-auto-discovery.packages=example.work\n"
	server := []string{"--spring.temporal.connection.target=127.0.0.1:7233"}
	// body replaces run's body; fields adds members to FlowImpl.
	flow := func(fields, body string) func(map[string]string) {
		return func(s map[string]string) {
			src := s["example/work/FlowImpl.java"]
			src = strings.Replace(src, "public String run(String value) {", fields+"\n  public String run(String value) {\n"+body, 1)
			s["example/work/FlowImpl.java"] = src
		}
	}
	cases := []struct {
		name string
		edit func(map[string]string)
		want string // a substring of a blocker's name; "": converts
	}{
		{name: "the fixture converts"},
		{name: "Workflow.getInfo and a replay-aware logger convert", edit: flow(
			"private static final org.slf4j.Logger log = Workflow.getLogger(FlowImpl.class);",
			"log.info(\"run {} attempt {}\", Workflow.getInfo().getWorkflowId(), Workflow.getInfo().getAttempt());")},
		{name: "Workflow.sleep converts", edit: flow("", "Workflow.sleep(Duration.ofSeconds(1));")},
		{name: "Workflow.sleep(long) converts", edit: flow("", "Workflow.sleep(1);")},
		{name: "Workflow.newTimer().get() converts", edit: flow("", "Workflow.newTimer(Duration.ofMillis(1)).get();")},
		{name: "Promise.isCompleted stays refused", edit: flow("", "Workflow.newTimer(Duration.ofMillis(1)).isCompleted();"),
			want: "io/temporal/workflow/Promise.isCompleted()Z"},
		{name: "a wall clock", edit: flow("", "value += java.time.Instant.now();"),
			want: "java/time/Instant.now()Ljava/time/Instant; in workflow code"},
		{name: "the system clock", edit: flow("", "value += System.currentTimeMillis();"),
			want: "java/lang/System.currentTimeMillis()J"},
		{name: "a random UUID", edit: flow("", "value += java.util.UUID.randomUUID();"),
			want: "java/util/UUID.randomUUID()Ljava/util/UUID; in workflow code"},
		{name: "unseeded randomness", edit: flow("", "value += new java.security.SecureRandom().nextInt();"),
			want: "java/security/SecureRandom"},
		{name: "a thread", edit: flow("", "new Thread(() -> {}).start();"),
			want: "java/lang/Thread.<init>"},
		{name: "an executor", edit: flow("", "java.util.concurrent.Executors.newSingleThreadExecutor();"),
			want: "java/util/concurrent/Executors.newSingleThreadExecutor()Ljava/util/concurrent/ExecutorService; in workflow code"},
		{name: "a CompletableFuture", edit: flow("", "value = java.util.concurrent.CompletableFuture.completedFuture(value).join();"),
			want: "java/util/concurrent/CompletableFuture.completedFuture"},
		{name: "a lock", edit: flow("", "new java.util.concurrent.locks.ReentrantLock().lock();"),
			want: "java/util/concurrent/locks/ReentrantLock.<init>()V in workflow code"},
		{name: "a synchronized block", edit: flow("", "synchronized (this) { value += \"!\"; }"),
			want: "synchronized block in example/work/FlowImpl.run"},
		{name: "a synchronized method", edit: func(s map[string]string) {
			s["example/work/FlowImpl.java"] = strings.Replace(s["example/work/FlowImpl.java"], "public String run(", "public synchronized String run(", 1)
		}, want: "synchronized method example/work/FlowImpl.run"},
		{name: "a static write", edit: flow("static int runs;", "runs++;"),
			want: "write to static field example/work/FlowImpl.runs"},
		// Values that differ between executions and reach the workflow
		// by an implicit path (🎯T39 review): identity, shared statics.
		{name: "an identity toString", edit: flow("", "value += new Object().toString();"),
			want: "java/lang/Object.toString()Ljava/lang/String; in workflow code"},
		{name: "an identity hashCode", edit: flow("", "value += new Object().hashCode();"),
			want: "java/lang/Object.hashCode()I in workflow code"},
		{name: "an enum's hashCode", edit: flow("enum Mode { A }", "value += Mode.A.hashCode();"),
			want: "java/lang/Enum.hashCode()I in workflow code"},
		{name: "a static an activity sets", edit: func(s map[string]string) {
			s["example/work/TasksImpl.java"] = strings.Replace(s["example/work/TasksImpl.java"],
				`public String greet(String value) { return`, "public static String last = \"\";\n  public String greet(String value) { last = value; return", 1)
			flow("", "value += TasksImpl.last;")(s)
		}, want: "read of static field example/work/TasksImpl.last in workflow code"},
		{name: "the default locale", edit: flow("", "value += java.util.Locale.getDefault();"),
			want: "java/util/Locale.getDefault()Ljava/util/Locale; in workflow code: the process's default locale"},
		// Process defaults: marked at their source in the runtime and
		// derived into the model (packs/process_defaults.go).
		{name: "a log level query", edit: flow(
			"private static final org.slf4j.Logger log = Workflow.getLogger(FlowImpl.class);",
			"if (log.isInfoEnabled()) value += \"on\";"),
			want: "org/slf4j/Logger.isInfoEnabled()Z in workflow code: it reads the log level"},
		{name: "a LoggerFactory level query", edit: flow(
			"private static final org.slf4j.Logger log = org.slf4j.LoggerFactory.getLogger(FlowImpl.class);",
			"if (log.isDebugEnabled()) value += \"on\";"),
			want: "org/slf4j/Logger.isDebugEnabled()Z in workflow code: it reads the log level"},
		{name: "default-locale toUpperCase", edit: flow("", "value = value.toUpperCase();"),
			want: "java/lang/String.toUpperCase()Ljava/lang/String; in workflow code: it reads the default locale"},
		{name: "default-locale toLowerCase", edit: flow("", "value = value.toLowerCase();"),
			want: "java/lang/String.toLowerCase()Ljava/lang/String; in workflow code: it reads the default locale"},
		{name: "default-locale String.format", edit: flow("", "value = String.format(\"%s!\", value);"),
			want: "java/lang/String.format(Ljava/lang/String;[Ljava/lang/Object;)Ljava/lang/String; in workflow code: it reads the default locale"},
		{name: "a default-locale Formatter", edit: flow("", "value += new java.util.Formatter().format(\"%s\", value);"),
			want: "java/util/Formatter.<init>()V in workflow code: it reads the default locale"},
		{name: "a default-locale DateTimeFormatter", edit: flow("", "value += java.time.format.DateTimeFormatter.ofPattern(\"yyyy\");"),
			want: "java/time/format/DateTimeFormatter.ofPattern(Ljava/lang/String;)Ljava/time/format/DateTimeFormatter; in workflow code: it reads the default locale"},
		{name: "a Date in the default zone", edit: flow("", "value += new java.util.Date(0L).toString();"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		// Concatenation converts each operand by its own toString, which
		// no member reference names: the operand types come from the
		// invokedynamic site.
		{name: "concatenating a Date", edit: flow("", "value = value + new java.util.Date(0L);"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		{name: "concatenating an Object", edit: flow("", "Object o = new Object(); value = value + o;"),
			want: "java/lang/Object.toString()Ljava/lang/String; in workflow code"},
		{name: "appending a held Date", edit: flow("", "java.util.Date d = new java.util.Date(0L); value = new StringBuilder(value).append(d).toString();"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		{name: "concatenating a class without its own toString", edit: flow("static final class Box { }", "value = value + new Box();"),
			want: "java/lang/Object.toString()Ljava/lang/String; in workflow code"},
		{name: "concatenating a Date field", edit: flow("java.util.Date at = new java.util.Date(0L);", "value = value + at;"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		// A generic result is declared Object, and javac casts it only
		// where the use needs the type: its toString is held at run
		// time (rt/java's workflow-bound test), not refused here.
		{name: "concatenating list elements converts", edit: flow("", "java.util.List<Integer> l = java.util.List.of(1, 2); value = value + l.get(0) + l.get(1);")},
		{name: "concatenating a Date parameter", edit: flow("String show(java.util.Date d) { return \"\" + d; }", "value += show(null);"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		{name: "concatenating an element of a Date array", edit: flow("String first(java.util.Date[] a) { return \"\" + a[0]; }", "value += first(new java.util.Date[1]);"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		{name: "concatenating a Comparable cast to a Date", edit: flow("Comparable<java.util.Date> held = null;", "value += \"at \" + (java.util.Date) held;"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		// A store to the slot after a parameter, or a handler's, keeps
		// the parameter's class.
		{name: "concatenating a Date parameter after an int local", edit: flow("String counted(java.util.Date d) { int n = 0; return \"\" + d; }", "value += counted(null);"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		{name: "concatenating a Date parameter after a null local", edit: flow("String held(java.util.Date d) { Object o = null; return \"\" + d; }", "value += held(null);"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		{name: "concatenating a Date parameter in a catch handler", edit: flow("String caught(java.util.Date d) { try { Integer.parseInt(\"1\"); } catch (RuntimeException e) { return \"\" + d; } return \"\"; }", "value += caught(null);"),
			want: "java/util/Date.toString()Ljava/lang/String; in workflow code: it reads the default time zone"},
		{name: "a region zone", edit: flow("", "value += java.time.ZoneId.of(\"Europe/Paris\").getId();"),
			want: "java/time/ZoneId.of(Ljava/lang/String;)Ljava/time/ZoneId; in workflow code: it reads the time zone database"},
		{name: "concatenating strings, numbers and a Duration converts", edit: flow("",
			"value = value + 1 + 2L + true + java.time.Duration.ofSeconds(3);")},
		{name: "plain log calls and an explicit locale convert", edit: flow(
			"private static final org.slf4j.Logger log = org.slf4j.LoggerFactory.getLogger(FlowImpl.class);",
			"log.info(\"run {}\", value); value = value.toUpperCase(java.util.Locale.ROOT);")},
		{name: "a static final collection", edit: flow("static final java.util.List<String> SEEN = new java.util.ArrayList<>();", "value += SEEN.size();"),
			want: "read of static field example/work/FlowImpl.SEEN in workflow code"},
		{name: "constant statics, enum constants and an enum switch convert", edit: flow(
			"static final int LIMIT = Integer.parseInt(\"3\"); static final String NAME = \"n\" + LIMIT; enum Mode { A, B }",
			"Mode m = value.isEmpty() ? Mode.A : Mode.B; switch (m) { case A: value += NAME; break; default: value += LIMIT; }\n"+
				"value = new String(value.getBytes(java.nio.charset.StandardCharsets.UTF_8), java.nio.charset.StandardCharsets.UTF_8);")},
		{name: "I/O", edit: flow("", "value += new java.io.File(value).exists();"),
			want: "java/io/File"},
		{name: "a stream", edit: flow("", "value += new java.io.ByteArrayInputStream(new byte[0]).available();"),
			want: "java/io/ByteArrayInputStream"},
		{name: "a reader", edit: flow("", "try { value += new java.io.StringReader(value).read(); } catch (java.io.IOException e) { throw new RuntimeException(e); }"),
			want: "java/io/StringReader"},
		{name: "a writer", edit: flow("", "value += new java.io.StringWriter().getBuffer().length();"),
			want: "java/io/StringWriter"},
		{name: "concatenating a Serializable converts", edit: flow(
			"java.io.Serializable held = \"s\";",
			"value = value + held;")},
		{name: "concatenating a Serializable holding a Date converts", edit: flow(
			"java.io.Serializable held = new java.util.Date(0L);",
			"value = value + held;")},
		{name: "toString on a Serializable converts", edit: flow(
			"java.io.Serializable held = \"s\";",
			"value = held.toString();")},
		{name: "String == null converts", edit: flow("",
			"if (null == value) value = \"\";")},
		{name: "String == a constant converts", edit: flow("",
			"if (\"a\" == \"a\") value += \"\";")},
		{name: "a stored literal == a constant", edit: flow("",
			"String q = \"a\"; if (q == \"a\") value += \"!\";"),
			want: "== on String values compares references"},
		{name: "computed String == a constant", edit: flow("",
			"if (value == \"x\") value += \"!\";"),
			want: "== on String values compares references"},
		{name: "computed String == computed String", edit: flow("",
			"String other = value + \"\"; if (value == other) value += \"!\";"),
			want: "== on String values compares references"},
		{name: "a Spring bean", edit: flow("@org.springframework.beans.factory.annotation.Autowired io.temporal.client.WorkflowClient client;", ""),
			want: "org/springframework/beans/factory/annotation/Autowired on field example/work/FlowImpl.client"},
		{name: "a constructor with parameters", edit: flow("public FlowImpl(io.temporal.client.WorkflowClient c) {}", ""),
			want: "workflow class example/work/FlowImpl has constructor (Lio/temporal/client/WorkflowClient;)V"},
		{name: "a Spring call", edit: flow("", "value += new org.springframework.web.client.RestTemplate().getForObject(\"http://x\", String.class);"),
			want: "org/springframework/web/client/RestTemplate.<init>()V in workflow code"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sources := temporalSources("", `"fixture"`, true)
			if tc.edit != nil {
				tc.edit(sources)
			}
			jar := fixture.jar(t, "example.App", sources, temporalConfig(props), libs)
			rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Args: server}})
			var wf *operationView
			for i := range rep.Operations {
				if rep.Operations[i].Name == "temporal workflow PublicFlow" {
					wf = &rep.Operations[i]
				}
			}
			if wf == nil {
				t.Fatalf("no workflow operation:\n%s", renderTry(rep))
			}
			var names []string
			for _, b := range wf.Blockers {
				names = append(names, b.Name)
			}
			if tc.want == "" {
				if wf.Verdict != verdictConvertible {
					t.Fatalf("want %s, got %s with %q\n%s", verdictConvertible, wf.Verdict, names, renderTry(rep))
				}
				return
			}
			for _, n := range names {
				if strings.Contains(n, tc.want) {
					return
				}
			}
			t.Fatalf("want a blocker naming %q, got %s with %q\n%s", tc.want, wf.Verdict, names, renderTry(rep))
		})
	}
}
