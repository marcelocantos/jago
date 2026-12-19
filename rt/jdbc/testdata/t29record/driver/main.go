// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command driver re-records ../recorded.json from real Spring: the
// facts the T29.2 packs follow (jakarta.transaction.Transactional and
// where Spring finds it, Spring Data's Sort and PageImpl, what the
// application's Jackson mapper does with JAXB annotations, and
// Tomcat's sendRedirect), all read from the class path of the
// census's spring-petclinic-rest (Spring Boot 4.2.0). Run it with
// cv -d -label t29-record t29-record (the cvfile target). The JVM runs
// on the loopback address only.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/marcelocantos/jago/internal/jdk"
)

func main() {
	inputs := flag.String("inputs", os.Getenv("JAGO_INPUTS"), "the census inputs (default $JAGO_INPUTS, then /Volumes/Storage/worktrees/jago-census)")
	out := flag.String("o", "", "where to write recorded.json (default: next to this driver's sources)")
	flag.Parse()
	if err := run(*inputs, *out); err != nil {
		fmt.Fprintln(os.Stderr, "t29-record:", err)
		os.Exit(1)
	}
}

func run(inputs, out string) error {
	if inputs == "" {
		inputs = "/Volumes/Storage/worktrees/jago-census"
	}
	dir, err := recordDir()
	if err != nil {
		return err
	}
	if out == "" {
		out = filepath.Join(dir, "recorded.json")
	}
	cpFile := filepath.Join(inputs, "spring-petclinic-rest", "cp.txt")
	cp, err := os.ReadFile(cpFile)
	if err != nil {
		return fmt.Errorf("the application's class path: %w", err)
	}
	app := filepath.Join(inputs, "spring-petclinic-rest", "src", "target", "classes")
	if _, err := os.Stat(app); err != nil {
		return fmt.Errorf("the application's classes: %w", err)
	}
	classpath := strings.TrimSpace(string(cp)) + string(os.PathListSeparator) + app
	work, err := os.MkdirTemp("", "jago-t29-record")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	javac, err := jdk.Tool("javac")
	if err != nil {
		return err
	}
	java, err := jdk.Tool("java")
	if err != nil {
		return err
	}
	classes := filepath.Join(work, "classes")
	compile := exec.Command(javac, "-proc:none", "-parameters", "-d", classes, "-cp", classpath,
		filepath.Join(dir, "Record.java"), filepath.Join(dir, "Placement.java"))
	if b, err := compile.CombinedOutput(); err != nil {
		return fmt.Errorf("javac: %v\n%s", err, b)
	}
	raw := filepath.Join(work, "recorded.json")
	run := exec.Command(java, "-cp", classes+string(os.PathListSeparator)+classpath, "jago.t29.Record", raw)
	var stderr bytes.Buffer
	run.Stdout, run.Stderr = &stderr, &stderr
	if err := run.Run(); err != nil {
		return fmt.Errorf("java: %v\n%s", err, stderr.String())
	}
	recording, err := os.ReadFile(raw)
	if err != nil {
		return err
	}
	if !json.Valid(recording) {
		return fmt.Errorf("the recording is not JSON")
	}
	// Record.java writes one row to a line; keep that, so a change to
	// one fact is one line of diff.
	return os.WriteFile(out, recording, 0o644)
}

// recordDir is the directory holding Record.java: this file's, found
// from the working directory when run from the repository root.
func recordDir() (string, error) {
	for _, d := range []string{".", "../..", "rt/jdbc/testdata/t29record"} {
		if _, err := os.Stat(filepath.Join(d, "Record.java")); err == nil {
			return filepath.Abs(d)
		}
	}
	wd, _ := os.Getwd()
	if _, err := os.Stat(filepath.Join(wd, "rt", "jdbc", "testdata", "t29record", "Record.java")); err == nil {
		return filepath.Join(wd, "rt", "jdbc", "testdata", "t29record"), nil
	}
	return "", fmt.Errorf("Record.java not found: run from the repository root")
}
