// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/child"
)

// The JDK generators (testdata/gen/<family>): each is a Java program
// that, from a seed, performs a long sequence of operations on the
// real JDK classes of one family and prints a trace of each operation,
// its result or exception, and the state after it. The trace is the
// oracle: the Go test translates the same program and compares what
// the translated program prints with it.
//
//	record -gen [family ...]        record the traces of these families (all when none)
//	record -gen-check [family ...]  record into a temporary directory and compare
//	                                with the committed digests; change nothing
//
// JAGO_GEN_TRACES=<dir> reads the seeds from and writes the traces to
// <dir>/<family> instead: exploratory runs that are not committed.
//
// For each seed line ("<seed> <ops>") of testdata/gen/<family>/seeds.txt
// the program is run as `java gen.<family>.Main <seed> <ops>` on JDK 21
// and its output written to trace-<seed>.txt.gz. DIGESTS holds the
// SHA-256 of each uncompressed trace. With JAGO_JAVA25_HOME set the
// same classes (compiled by JDK 21) also run on JDK 25: DIGESTS gets a
// jdk25 line per seed, and a trace that differs is kept beside the
// other as trace-<seed>.jdk25.txt.gz.

type seedLine struct {
	seed string
	ops  string
}

func readSeeds(path string) ([]seedLine, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []seedLine
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) != 2 {
			return nil, fmt.Errorf("%s: %q: want <seed> <ops>", path, l)
		}
		out = append(out, seedLine{f[0], f[1]})
	}
	return out, nil
}

func genFamilies(dir string, only []string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, "gen"))
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, n := range only {
		want[n] = true
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "common" || (len(want) > 0 && !want[e.Name()]) {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "gen", e.Name(), "seeds.txt")); err != nil {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil, fmt.Errorf("no generator families under %s match %v", filepath.Join(dir, "gen"), only)
	}
	return out, nil
}

// gzipBytes compresses deterministically: no name, no time.
func gzipBytes(data []byte) []byte {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	_, _ = w.Write(data)
	_ = w.Close()
	return b.Bytes()
}

func sha(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func compileGen(dir string, h jdkHome, families []string, work string) (string, error) {
	sources := javaFiles(filepath.Join(dir, "gen", "common"))
	for _, f := range families {
		sources = append(sources, javaFiles(filepath.Join(dir, "gen", f))...)
	}
	classes := filepath.Join(work, "classes")
	argv := []string{"-g", "-parameters", "-encoding", "UTF-8", "-nowarn", "--release", strconv.Itoa(baseRelease), "-d", classes}
	if out, err := child.Command(h.tool("javac"), append(argv, sources...)...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("javac: %w\n%s", err, out)
	}
	return classes, nil
}

func runGen(h jdkHome, classes, family string, s seedLine) ([]byte, error) {
	// -XX:-OmitStackTraceInFastThrow: HotSpot otherwise throws a
	// preallocated exception without a message once a site has thrown
	// often enough in compiled code, which makes the trace depend on
	// warm-up (a Known difference: a program cannot rely on the message
	// of a hot implicit exception).
	cmd := child.Command(h.tool("java"), "-Xss8m", "-XX:-OmitStackTraceInFastThrow", "-cp", classes, "gen."+family+".Main", s.seed, s.ops)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	cmd.Env = append(os.Environ(), "TZ=UTC", "JAVA_TOOL_OPTIONS=-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8")
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s seed %s: %w\n%s", family, s.seed, err, se.String())
	}
	return so.Bytes(), nil
}

func recordGenerators(dir string, only []string, check bool) error {
	families, err := genFamilies(dir, only)
	if err != nil {
		return err
	}
	base, err := baseJDK()
	if err != nil {
		return err
	}
	h25, have25, err := home25()
	if err != nil {
		return err
	}
	_, line, _ := base.major()
	fmt.Fprintf(os.Stderr, "generators %s on %s", strings.Join(families, " "), line)
	work, err := os.MkdirTemp("", "jago-record-gen-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	classes, err := compileGen(dir, base, families, work)
	if err != nil {
		return err
	}
	mismatch := 0
	for _, fam := range families {
		fdir := filepath.Join(dir, "gen", fam)
		if alt := os.Getenv("JAGO_GEN_TRACES"); alt != "" {
			// Exploratory seeds and traces kept outside the repository:
			// <dir>/<family>/seeds.txt.
			fdir = filepath.Join(alt, fam)
		}
		seeds, err := readSeeds(filepath.Join(fdir, "seeds.txt"))
		if err != nil {
			return err
		}
		var digests []string
		var lines int
		for _, s := range seeds {
			out, err := runGen(base, classes, fam, s)
			if err != nil {
				return err
			}
			lines += bytes.Count(out, []byte("\n"))
			d21 := sha(out)
			digests = append(digests, fmt.Sprintf("%s  trace-%s.txt  jdk21", d21, s.seed))
			if have25 {
				out25, err := runGen(h25, classes, fam, s)
				if err != nil {
					return err
				}
				d25 := sha(out25)
				digests = append(digests, fmt.Sprintf("%s  trace-%s.txt  jdk25", d25, s.seed))
				if d25 != d21 && !check {
					update(filepath.Join(fdir, "trace-"+s.seed+".jdk25.txt.gz"), gzipBytes(out25))
					fmt.Fprintf(os.Stderr, "  %s seed %s: JDK 25 differs from JDK 21 at line %d\n", fam, s.seed, firstDiff(out, out25))
				} else if !check {
					_ = os.Remove(filepath.Join(fdir, "trace-"+s.seed+".jdk25.txt.gz"))
				}
			}
			if !check {
				update(filepath.Join(fdir, "trace-"+s.seed+".txt.gz"), gzipBytes(out))
			}
		}
		text := strings.Join(digests, "\n") + "\n"
		if check {
			old, _ := os.ReadFile(filepath.Join(fdir, "DIGESTS"))
			if !sameDigests(string(old), text, have25) {
				mismatch++
				fmt.Printf("DIFFERS %s\n  committed:\n%s  regenerated:\n%s", fam, indent(string(old)), indent(text))
			} else {
				fmt.Printf("same    %s (%d seeds, %d lines)\n", fam, len(seeds), lines)
			}
			continue
		}
		if !have25 {
			// Keep the committed JDK 25 digests: this run did not measure them.
			old, _ := os.ReadFile(filepath.Join(fdir, "DIGESTS"))
			sc := bufio.NewScanner(bytes.NewReader(old))
			for sc.Scan() {
				if strings.HasSuffix(sc.Text(), "jdk25") {
					text += sc.Text() + "\n"
				}
			}
			fmt.Fprintf(os.Stderr, "  %s: JDK 25 not run (set %s)\n", fam, home25Var)
		}
		update(filepath.Join(fdir, "DIGESTS"), []byte(text))
		fmt.Fprintf(os.Stderr, "  %s: %d seeds, %d trace lines\n", fam, len(seeds), lines)
	}
	if mismatch > 0 {
		return fmt.Errorf("%d families regenerate to other traces than the committed ones", mismatch)
	}
	return nil
}

// sameDigests compares the JDK 21 lines always and the JDK 25 lines
// when this run measured them.
func sameDigests(old, now string, with25 bool) bool {
	keep := func(s string) string {
		var out []string
		for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
			if strings.HasSuffix(l, "jdk25") && !with25 {
				continue
			}
			out = append(out, l)
		}
		sort.Strings(out)
		return strings.Join(out, "\n")
	}
	return keep(old) == keep(now)
}

func indent(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		b.WriteString("    " + l + "\n")
	}
	return b.String()
}

func firstDiff(a, b []byte) int {
	la, lb := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	for i := 0; i < len(la) || i < len(lb); i++ {
		if i >= len(la) || i >= len(lb) || la[i] != lb[i] {
			return i + 1
		}
	}
	return 0
}
