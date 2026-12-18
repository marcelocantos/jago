// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package cut is the Java side of a hybrid deployment: what the Java
// service must not do because the Go binary in front of it does it.
// Today that is Kafka: a @KafkaListener method the binary converted gets
// no listener container in the Java service (docs/design/kafka.md,
// "Hybrid deployment"), so the two never split its consumer group.
package cut

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/witness"
)

//go:embed java
var source embed.FS

// Property is the system property KafkaCut reads.
const Property = "jago.cut.kafka-listeners"

// JavaArgs returns the java arguments that start jar with the converted
// Kafka listeners cut out, in place of "-jar jar": the application runs
// exploded under dir with KafkaCut beside it. listeners are the methods
// as the Go binary names them (--jago.kafka-listeners). With none it
// returns "-jar jar" unchanged.
func JavaArgs(jar, dir string, listeners []string) ([]string, error) {
	if len(listeners) == 0 {
		return []string{"-jar", jar}, nil
	}
	for _, l := range listeners {
		if strings.ContainsAny(l, "; \t\n") || !strings.Contains(l, "#") {
			return nil, fmt.Errorf("cut: %q is not a listener method (class#name(types))", l)
		}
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
	if err := build(javac, classes, strings.Join(cp, string(os.PathListSeparator))); err != nil {
		return nil, err
	}
	return []string{
		"-D" + Property + "=" + strings.Join(listeners, ";"),
		"-cp", strings.Join(append(cp, classes), string(os.PathListSeparator)),
		start,
	}, nil
}

func build(javac, dir, classpath string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	var paths []string
	err := fs.WalkDir(source, "java", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := source.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, "src", p)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		paths = append(paths, dst)
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		return err
	}
	out, err := exec.Command(javac, append([]string{"-nowarn", "--release", "17", "-cp", classpath, "-d", dir}, paths...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("cut: compiling KafkaCut against the application (is spring-kafka on its class path?): %w\n%s", err, out)
	}
	meta := filepath.Join(dir, "META-INF")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(meta, "spring.factories"),
		[]byte("org.springframework.context.ApplicationContextInitializer=jago.cut.KafkaCut\n"), 0o644)
}

// Listeners asks a generated binary which @KafkaListener methods it runs.
func Listeners(bin string) ([]string, error) {
	// A binary from before the flag would take it as a Spring argument
	// and serve: bounded, and that is an error.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--jago.kafka-listeners").Output()
	if err != nil {
		return nil, fmt.Errorf("cut: %s --jago.kafka-listeners: %w", bin, err)
	}
	var ls []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			ls = append(ls, l)
		}
	}
	return ls, nil
}
