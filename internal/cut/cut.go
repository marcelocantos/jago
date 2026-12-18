// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package cut is the Java side of a hybrid deployment: what the Java
// service must not do because the Go binary in front of it does it.
//   - Kafka: a @KafkaListener method the binary converted gets no
//     listener container in the Java service (docs/design/kafka.md,
//     "Hybrid deployment"), so the two never split its consumer group.
//   - Temporal: an @ActivityImpl bean whose activities the binary runs
//     is registered on no task queue in the Java service
//     (docs/design/temporal.md, "Hybrid deployment"), so its queues have
//     one worker, the binary's, and the two never take each other's
//     tasks.
package cut

import (
	"context"
	"debug/buildinfo"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/witness"
)

//go:embed java
var source embed.FS

// The probe tags are the build tags under which a generated binary
// answers jago hybrid's questions (jago build sets them; internal/gen's
// jago_probe.go). Go records build tags in the binary's build
// information, where probeVersion reads them without running the
// binary. Each version adds questions, and a binary is asked only what
// its version answers: jago_probe_1 (🎯T45) answers
// --jago.kafka-listeners; jago_probe_2 (🎯T39, 🎯T40) adds
// --jago.temporal-queues, and refuses any --jago. flag it does not know
// instead of taking it for a Spring property and starting the service.
// A binary carries every version up to its own, so an older jago hybrid
// still asks it what it knows.
const (
	ProbeTag  = "jago_probe_2"
	ProbeTags = "jago_probe_1,jago_probe_2"
)

// Property is the system property KafkaCut reads.
const Property = "jago.cut.kafka-listeners"

// TemporalProperty is the system property TemporalCut reads.
const TemporalProperty = "jago.cut.temporal-queues"

// Cuts are what the Go binary does that the Java service must not.
type Cuts struct {
	// KafkaListeners are the converted @KafkaListener methods, as the
	// binary names them (--jago.kafka-listeners): class#name(types).
	KafkaListeners []string
	// TemporalQueues are the task queues the binary's Temporal workers
	// serve (--jago.temporal-queues): every type on each converted, so
	// the Java service polls none of them.
	TemporalQueues []string
}

// cutSources are the Java sources and initializers a set of cuts needs.
// Each cut compiles alone, against its own library: a service without
// spring-kafka can cut its Temporal activities.
type cutSources struct {
	files        []string // under the embedded java/
	initializers string   // spring.factories' comma-separated list
}

func sources(c Cuts) (cutSources, error) {
	var out cutSources
	var inits []string
	if len(c.KafkaListeners) > 0 {
		for _, l := range c.KafkaListeners {
			if strings.ContainsAny(l, "; \t\n") || !strings.Contains(l, "#") {
				return out, fmt.Errorf("cut: %q is not a listener method (class#name(types))", l)
			}
		}
		out.files = append(out.files, "java/jago/cut/KafkaCut.java")
		inits = append(inits, "jago.cut.KafkaCut")
	}
	if len(c.TemporalQueues) > 0 {
		for _, q := range c.TemporalQueues {
			if q == "" || strings.ContainsAny(q, ";\n\r") {
				return out, fmt.Errorf("cut: %q is not a task queue name the cut can carry (empty, or holding ; or a line break)", q)
			}
		}
		out.files = append(out.files, "java/jago/cut/TemporalCut.java")
		inits = append(inits, "jago.cut.TemporalCut")
	}
	out.initializers = strings.Join(inits, ",")
	return out, nil
}

// JavaArgs returns the java arguments that start jar with the cuts
// applied, in place of "-jar jar": the application runs exploded under
// dir with the cuts' initializers beside it. With nothing to cut it
// returns "-jar jar" unchanged.
func JavaArgs(jar, dir string, c Cuts) ([]string, error) {
	src, err := sources(c)
	if err != nil {
		return nil, err
	}
	if len(src.files) == 0 {
		return []string{"-jar", jar}, nil
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return nil, err
	}
	exploded := filepath.Join(dir, "exploded")
	start, err := witness.Explode(jar, exploded)
	if err != nil {
		return nil, fmt.Errorf("cut: %w", err)
	}
	cp := []string{filepath.Join(exploded, "BOOT-INF", "classes"), filepath.Join(exploded, "BOOT-INF", "lib", "*")}
	classes := filepath.Join(dir, "cut")
	if err := build(javac, classes, strings.Join(cp, string(os.PathListSeparator)), src); err != nil {
		return nil, err
	}
	var args []string
	if len(c.KafkaListeners) > 0 {
		args = append(args, "-D"+Property+"="+strings.Join(c.KafkaListeners, ";"))
	}
	if len(c.TemporalQueues) > 0 {
		args = append(args, "-D"+TemporalProperty+"="+strings.Join(c.TemporalQueues, ";"))
	}
	return append(args, "-cp", strings.Join(append(cp, classes), string(os.PathListSeparator)), start), nil
}

func build(javac, dir, classpath string, src cutSources) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	var paths []string
	for _, p := range src.files {
		data, err := fs.ReadFile(source, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, "src", p)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		paths = append(paths, dst)
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	out, err := child.Command(javac, append([]string{"-nowarn", "--release", "17", "-cp", classpath, "-d", dir}, paths...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("cut: compiling %s against the application (is its library on the class path?): %w\n%s", src.initializers, err, out)
	}
	meta := filepath.Join(dir, "META-INF")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(meta, "spring.factories"),
		[]byte("org.springframework.context.ApplicationContextInitializer="+src.initializers+"\n"), 0o644)
}

// Listeners asks a generated binary which @KafkaListener methods it
// runs. It runs the binary only when the binary's build information
// says it was built with the probe (ProbeTag): a binary without it, from
// before the probe or not from jago, would take the flag for a Spring
// property and start the whole service, so it is refused by name and
// never executed.
func Listeners(bin string) ([]string, error) { return ask(bin, "--jago.kafka-listeners", 1) }

// TemporalQueues asks a generated binary which task queues its Temporal
// workers serve, under the same rule as Listeners: a binary without the
// probe is refused by name and never executed. A jago_probe_1 binary is
// not asked: it predates Temporal workers in Go, so it serves none.
func TemporalQueues(bin string) ([]string, error) { return ask(bin, "--jago.temporal-queues", 2) }

// ask runs bin with flag when its probe version is at least since, the
// version that added flag; an older probe answers nothing for it.
func ask(bin, flag string, since int) ([]string, error) {
	v, err := probeVersion(bin)
	if err != nil {
		return nil, err
	}
	if v < since {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := child.CommandContext(ctx, bin, flag).Output()
	if err != nil {
		return nil, fmt.Errorf("cut: %s %s: %w", bin, flag, err)
	}
	var ls []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			ls = append(ls, l)
		}
	}
	return ls, nil
}

// probeVersion reads bin's build information, without running it, and
// returns the highest probe version it was built with: the questions it
// answers. A binary with none is refused.
func probeVersion(bin string) (int, error) {
	refuse := func(why string) error {
		return fmt.Errorf("cut: %s %s, so it is not run to ask what it converted (Kafka listeners, Temporal task queues): rebuild it with jago build (the probe, build tag %s, is in binaries built since 🎯T45)", bin, why, ProbeTag)
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return 0, refuse("has no Go build information (" + err.Error() + ")")
	}
	v := 0
	for _, st := range info.Settings {
		if st.Key != "-tags" {
			continue
		}
		for _, tag := range strings.Split(st.Value, ",") {
			for i, known := range strings.Split(ProbeTags, ",") {
				if tag == known && i+1 > v {
					v = i + 1
				}
			}
		}
	}
	if v == 0 {
		return 0, refuse("was not built with the probe")
	}
	return v, nil
}

// Launch is jago hybrid's start of the Java service beside bin: it asks
// bin what it converted (refusing, never running, a binary without the
// probe) and returns the java arguments that cut it, in place of
// "-jar jar". dir holds the cut's classes.
func Launch(bin, jar, dir string) ([]string, error) {
	listeners, err := Listeners(bin)
	if err != nil {
		return nil, err
	}
	queues, err := TemporalQueues(bin)
	if err != nil {
		return nil, err
	}
	return JavaArgs(jar, dir, Cuts{KafkaListeners: listeners, TemporalQueues: queues})
}
