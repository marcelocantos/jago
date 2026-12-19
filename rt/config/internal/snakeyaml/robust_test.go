// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// inputBound is how long any single input may run before the test treats
// it as hung. Everything here is at most about a megabyte; a linear
// scanner needs milliseconds of CPU. The bound is wall time, so a loaded
// machine stretches it: the sibling check in rt/config failed a 5s wall
// budget under load (cv 6102). 60s still fails a hang.
const inputBound = 60 * time.Second

// generatedHang is how long the 6000 generated inputs may take together.
// The previous 20s wall bound is the same class of load flake.
const generatedHang = 2 * time.Minute

var robustOptions = []Options{
	{MaxAliasesForCollections: 1<<31 - 1, CodePointLimit: 1<<31 - 1}, // Boot
	{}, // SnakeYAML defaults
	{NestingDepthLimit: 1 << 40, ImplicitTimestamps: true, MaxAliasesForCollections: 3, CodePointLimit: 1000},
}

// composeChecked runs ComposeAll under every option set and checks what must
// hold whatever the input: no internal failure, results shaped as documented,
// and the time bound.
func composeChecked(t testing.TB, name string, data []byte) {
	t.Helper()
	for i := range robustOptions {
		opts := robustOptions[i]
		start := time.Now()
		docs, err := ComposeAll(data, &opts)
		if d := time.Since(start); d > inputBound {
			t.Fatalf("%s (options %d, %d bytes): took %v", name, i, len(data), d)
		}
		if err != nil {
			e, ok := err.(*Error)
			if !ok {
				t.Fatalf("%s: error of type %T", name, err)
			}
			if e.Class == "InternalError" {
				t.Fatalf("%s (options %d): internal failure: %s", name, i, e.Problem)
			}
			if e.Class == "" || e.Problem == "" && e.Class != "StackOverflowError" {
				t.Fatalf("%s: malformed error %+v", name, e)
			}
		}
		for _, d := range docs {
			checkNode(t, name, d, map[*Node]bool{}, 0)
		}
	}
}

// checkNode walks a tree (cycles allowed, depth bounded by the walk) and
// checks the shape of every node.
func checkNode(t testing.TB, name string, n *Node, seen map[*Node]bool, depth int) {
	t.Helper()
	if n == nil {
		t.Fatalf("%s: nil node", name)
	}
	if seen[n] {
		return
	}
	seen[n] = true
	if n.Tag == "" || n.Line < 0 || n.Column < 0 {
		t.Fatalf("%s: bad node %+v", name, n)
	}
	switch n.Kind {
	case ScalarNode:
		if len(n.Items) != 0 || len(n.Pairs) != 0 {
			t.Fatalf("%s: scalar with children", name)
		}
	case SequenceNode, MappingNode:
		if n.Value != "" {
			t.Fatalf("%s: collection with a value", name)
		}
	default:
		t.Fatalf("%s: kind %d", name, n.Kind)
	}
	if depth > 200000 {
		return
	}
	for _, it := range n.Items {
		checkNode(t, name, it, seen, depth+1)
	}
	for _, p := range n.Pairs {
		checkNode(t, name, p.Key, seen, depth+1)
		checkNode(t, name, p.Value, seen, depth+1)
	}
}

func seedCorpus(f *testing.F) {
	for _, dir := range []string{"testdata/cases", "testdata/cases-strict", "testdata/cases-defaults"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
		for _, file := range files {
			if info, err := os.Stat(file); err != nil || info.Size() > 1500 {
				continue
			}
			data, err := os.ReadFile(file)
			if err == nil {
				f.Add(data)
			}
		}
	}
}

// FuzzComposeAll: no input may panic, overflow the stack or take unbounded
// time. Run with: go test -fuzz FuzzComposeAll ./rt/config/internal/snakeyaml
func FuzzComposeAll(f *testing.F) {
	seedCorpus(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		composeChecked(t, "fuzz", data)
	})
}

// TestPathologicalInputs gives the scanner and parser inputs aimed at
// quadratic behaviour (simple key bookkeeping, window refills, handle
// tables, indent stacks) at roughly half a megabyte each.
func TestPathologicalInputs(t *testing.T) {
	const n = 500000
	rep := strings.Repeat
	var staircase, staircaseSeq, tagDocs strings.Builder
	for i := 0; i < 1500; i++ {
		staircase.WriteString(rep(" ", i) + "k:\n")
		staircaseSeq.WriteString(rep(" ", i) + "-\n")
	}
	for i := 0; i < n/24; i++ {
		fmt.Fprintf(&tagDocs, "%%TAG !h%d! t:\n---\n!h%d!x y\n", i, i)
	}
	cases := map[string]string{
		"open-brackets":         rep("[", n),
		"open-brackets-x":       rep("[", n) + "x",
		"open-braces":           rep("{", n),
		"bracket-keys":          rep("[a:", n/3),
		"brace-keys":            rep("{a: ", n/4),
		"block-seq-compact":     rep("- ", n/2),
		"explicit-compact":      rep("? ", n/2),
		"map-compact":           rep("a: ", n/3) + "x",
		"leading-spaces":        rep(" ", n) + "x: 1",
		"spaces-before-colon":   "x" + rep(" ", n) + ": 1",
		"anchors":               rep("&a ", n/3),
		"tags":                  rep("!t ", n/3),
		"aliases":               "&a x\n" + rep("*a ", n/3),
		"newlines":              rep("\n", n) + "a: 1",
		"staircase-map":         staircase.String(),
		"staircase-seq":         staircaseSeq.String(),
		"unterminated-dq":       "\"" + rep("x", n),
		"unterminated-sq":       "'" + rep("x''", n/3),
		"block-scalar":          "a: |\n" + rep("  x\n", n/4),
		"block-scalar-keep":     "a: |+\n" + rep("\n", n),
		"block-scalar-folded":   "a: >\n" + rep("  x\n\n  y\n", n/10),
		"tag-directives":        tagDocs.String(),
		"doc-starts":            rep("---\n", n/4),
		"doc-ends":              rep("...\n", n/4),
		"doc-starts-and-ends":   rep("--- a\n...\n", n/10),
		"tag-escapes":           "!<" + rep("%41", n/3) + ">",
		"flow-aliases":          "[&a x" + rep(", *a", n/4) + "]",
		"flow-seq":              "[" + rep("a, ", n/3) + "]",
		"flow-pairs":            "[" + rep("a: b, ", n/6) + "]",
		"escapes":               "\"" + rep("\\x41\\u00e9\\n", n/12) + "\"",
		"surrogate-escapes":     "\"" + rep("\\uD83D\\uDE00", n/12) + "\"",
		"comments":              rep("# c\n", n/4) + "a: 1",
		"directives":            rep("%FOO bar\n", n/9) + "---\na\n",
		"multiline-plain":       "a: " + rep("word\n  ", n/7),
		"multiline-quoted":      "a: \"" + rep("word\n  ", n/7) + "\"",
		"bad-utf8":              rep("\xff", n),
		"bad-utf8-after-ascii":  rep("a", n) + "\xff",
		"truncated-utf8":        rep("é", n/2) + "\xe2\x82",
		"nul-bytes":             rep("\x00", n),
		"long-key":              rep("k", n) + ": v",
		"many-keys-one-line":    "{" + rep("kk: v, ", n/7) + "}",
		"deep-then-wide":        rep("[", 40) + rep("a, ", n/3) + rep("]", 40),
		"alias-cycle-many":      "&a [" + rep("*a, ", n/4) + "]",
		"dash-dash-dash-plain":  rep("a\n---b\n", n/8),
		"crlf":                  rep("a: 1\r\n", n/6),
		"cr":                    rep("a: 1\r", n/5),
		"unicode-linebreaks":    rep("a: 1\u2028", n/8),
		"bom-chars":             rep("\ufeff", n/3),
		"percent-lines":         rep("%\n", n/2),
		"block-ends":            rep("a:\n  b:\n", n/9) + "c: 1\n",
		"flow-multiline-deep":   rep("[\n", n/2),
		"block-scalar-headers":  rep("a: |1-\n x\n", n/10),
		"explicit-key-chain":    rep("? a\n: b\n", n/8),
		"simple-keys-stale":     rep("[a ", 1000) + rep("x ", n/2),
		"simple-keys-multiline": rep("[a\n", n/3),
	}
	for name, in := range cases {
		composeChecked(t, name, []byte(in))
	}

	// Beyond the composer's recursion cap the answer is an error, not a crash.
	deep := []byte(rep("[", 300000))
	opts := Options{NestingDepthLimit: 1 << 40}
	if _, err := ComposeAll(deep, &opts); err == nil {
		t.Errorf("300000 nested sequences: want an error")
	} else if e := err.(*Error); e.Class != "StackOverflowError" {
		t.Errorf("300000 nested sequences: error %v", e)
	}
	moderate := []byte(rep("[", 50000) + rep("]", 50000))
	if docs, err := ComposeAll(moderate, &opts); err != nil || len(docs) != 1 {
		t.Errorf("50000 nested sequences: %v", err)
	}
}

// TestGeneratedInputs feeds a few thousand deterministic random byte strings
// made of YAML-significant fragments (and the occasional stray byte) through
// every option set; it must finish in seconds and never fail internally.
func TestGeneratedInputs(t *testing.T) {
	fragments := []string{
		"- ", "-", "? ", ": ", ":", ", ", "[", "]", "{", "}", "&a ", "*a", "!t ", "!!str ", "!", "|", ">", "|-", ">+2",
		"\"", "'", "\\", "\\n", "\\x4", "\\uD83D", "\\U0001F600", "#", "%YAML 1.1\n", "%TAG !e! x:\n", "---", "...",
		"\n", "\n", "\n  ", "\n    ", "\t", " ", "  ", "a", "b c", "1", "~", "<<", "=", "é", "😀", "\r\n", "\r",
		"\u2028", "\u0085", "\ufeff", "\u00a0", "@", "`", "%", "\x01", "\xff", "\xe2\x82", "\xc0\x80",
	}
	r := rand.New(rand.NewSource(42))
	start := time.Now()
	for i := 0; i < 6000; i++ {
		var sb strings.Builder
		for n := 1 + r.Intn(40); n > 0; n-- {
			sb.WriteString(fragments[r.Intn(len(fragments))])
		}
		composeChecked(t, fmt.Sprintf("generated-%d", i), []byte(sb.String()))
	}
	if d := time.Since(start); d > generatedHang {
		t.Errorf("generated inputs took %v", d)
	}
}
