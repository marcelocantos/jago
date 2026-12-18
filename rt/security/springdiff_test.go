// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// Compile the driver once for this test and Boot line. Each batch
// still starts a new JVM, including the second batch of encoder queries.
func springQueries(t *testing.T, boot string) func([][]string) []string {
	t.Helper()
	home, err := jdk.Home()
	if err != nil {
		t.Fatalf("needs a JDK: %v", err)
	}
	cp := strings.Join(recorderClasspath(t, boot), string(os.PathListSeparator))
	work := t.TempDir()
	classes := filepath.Join(work, "classes")
	srcs, _ := filepath.Glob(filepath.Join("testdata", "diff", "src", "diff", "*.java"))
	args := append([]string{"-J-XX:TieredStopAtLevel=1", "-proc:none", "-nowarn", "-d", classes, "-cp", cp}, srcs...)
	if out, err := child.Command(filepath.Join(home, "bin", "javac"), args...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	return func(queries [][]string) []string {
		t.Helper()
		work := t.TempDir()
		in := filepath.Join(work, "queries.txt")
		var b strings.Builder
		for _, q := range queries {
			for i, f := range q {
				if i > 0 {
					b.WriteByte('\t')
				}
				b.WriteString(sectest.QuoteJava(f))
			}
			b.WriteByte('\n')
		}
		if err := os.WriteFile(in, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		outFile := filepath.Join(work, "answers.txt")
		cmd := child.Command(filepath.Join(home, "bin", "java"), "-Xss8m", "-Dfile.encoding=UTF-8", "-cp", classes+string(os.PathListSeparator)+cp, "diff.Diff", in, outFile)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("java: %v\n%.4000s", err, out)
		}
		f, err := os.Open(outFile)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		var answers []string
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			v, err := sectest.ParseJavaLiteral(sc.Text())
			if err != nil {
				t.Fatal(err)
			}
			answers = append(answers, v)
		}
		if len(answers) != len(queries) {
			t.Fatalf("Spring answered %d of %d queries", len(answers), len(queries))
		}
		return answers
	}
}

// diffSeed is the generators' seed: JAGO_SECURITY_DIFF_SEED, else a
// fixed one, so a run is reproducible and another seed is a variable
// away.
func diffSeed(t *testing.T) uint64 {
	if v := os.Getenv("JAGO_SECURITY_DIFF_SEED"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatalf("JAGO_SECURITY_DIFF_SEED=%s: %v", v, err)
		}
		return n
	}
	return 20261211
}

// fullBoot is the Spring Boot release a line was recorded with.
func fullBoot(line bootLine) string {
	return map[string]string{"3.5": "3.5.16", "4.0": "4.0.2", "4.1": "4.1.2", "4.2": "4.2.0"}[line.boot]
}
