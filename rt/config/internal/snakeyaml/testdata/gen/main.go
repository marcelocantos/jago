// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command gen writes random small YAML-ish documents for the differential
// oracle: gen -seed N -n COUNT -out DIR. The same seed always produces the
// same files (gen-SEED-INDEX.yaml). Half of the documents are token soup
// (random YAML-significant fragments glued together), half are structured
// documents that are mostly well formed, with a few random mutations.
//
// With -mutate DIR it instead writes byte-level mutants (gen-mut-SEED-INDEX.yaml)
// of the small files in DIR, which reaches encodings and malformed bytes.
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
)

var soup = []string{
	"- ", "-", "? ", "?", ": ", ":", ", ", ",", "[", "]", "{", "}", "&a ", "&a", "*a", "*a ", "&b ", "*b", "!t ", "!!str ",
	"!!int ", "!", "!!", "!<x> ", "!e!x ", "|", ">", "|-", ">+", "|2", ">1-", "\"", "'", "\\", "\\n", "\\x4", "\\u00e9", "\\uD83D",
	"#", " #c", "%YAML 1.1", "%TAG !e! x:", "%FOO", "---", "...", "--- ", "... ", "\n", "\n", "\n", "\n  ", "\n    ", "\n\t",
	" ", " ", "  ", "\t", "a", "b", "key", "b c", "1", "1.5", "0x1f", "~", "null", "true", "yes", "<<", "=", "é", "😀", "\r\n",
	"\r", "\u2028", "\u0085", "\ufeff", "\u00a0", "@", "`", "%", "x:y", "a: b", "- a", "[a, b]", "{a: b}", "\"q\"", "'q'",
	"''", "\"\"", "\\\n", "\\ ", "\\\"", "'''",
}

func tokenSoup(r *rand.Rand) string {
	n := 1 + r.Intn(30)
	var sb strings.Builder
	for i := 0; i < n; i++ {
		sb.WriteString(soup[r.Intn(len(soup))])
	}
	return sb.String()
}

var scalars = []string{"a", "b", "key", "value", "1", "2.5", "true", "null", "~", "x y", "é", "😀", "<<", "=", "0x1f", "2001-12-14", "-", "a:b", "a#b", "/p/q"}

func scalar(r *rand.Rand, flow bool) string {
	s := scalars[r.Intn(len(scalars))]
	switch r.Intn(8) {
	case 0:
		return "\"" + s + "\""
	case 1:
		return "'" + s + "'"
	case 2:
		return "&a " + s
	case 3:
		return "!!str " + s
	case 4:
		return "*a"
	}
	return s
}

func block(r *rand.Rand, sb *strings.Builder, indent int, depth int) {
	pad := strings.Repeat(" ", indent)
	n := 1 + r.Intn(3)
	switch r.Intn(3) {
	case 0: // mapping
		for i := 0; i < n; i++ {
			sb.WriteString(pad)
			if r.Intn(10) == 0 {
				sb.WriteString("? " + scalar(r, false) + "\n" + pad + ":")
			} else {
				sb.WriteString(scalar(r, false) + ":")
			}
			if depth > 0 && r.Intn(3) == 0 {
				sb.WriteString("\n")
				block(r, sb, indent+1+r.Intn(3), depth-1)
			} else if r.Intn(6) == 0 {
				sb.WriteString(" |\n" + pad + "  text\n" + pad + "  more\n")
			} else if r.Intn(5) == 0 {
				sb.WriteString(" " + flowNode(r, 2) + "\n")
			} else {
				sb.WriteString(" " + scalar(r, false) + "\n")
			}
		}
	case 1: // sequence
		for i := 0; i < n; i++ {
			sb.WriteString(pad + "-")
			if depth > 0 && r.Intn(3) == 0 {
				sb.WriteString("\n")
				block(r, sb, indent+1+r.Intn(3), depth-1)
			} else if r.Intn(5) == 0 {
				sb.WriteString(" " + flowNode(r, 2) + "\n")
			} else {
				sb.WriteString(" " + scalar(r, false) + "\n")
			}
		}
	default:
		sb.WriteString(pad + scalar(r, false) + "\n")
	}
}

func flowNode(r *rand.Rand, depth int) string {
	switch r.Intn(4) {
	case 0:
		if depth > 0 {
			n := r.Intn(4)
			parts := make([]string, n)
			for i := range parts {
				parts[i] = flowNode(r, depth-1)
			}
			return "[" + strings.Join(parts, ", ") + "]"
		}
	case 1:
		if depth > 0 {
			n := r.Intn(4)
			parts := make([]string, n)
			for i := range parts {
				if r.Intn(8) == 0 {
					parts[i] = scalar(r, true)
				} else {
					parts[i] = scalar(r, true) + ": " + flowNode(r, depth-1)
				}
			}
			return "{" + strings.Join(parts, ", ") + "}"
		}
	}
	return scalar(r, true)
}

var mutations = []string{" ", "\t", "\n", ":", "-", "?", "#", "[", "]", "{", "}", ",", "&", "*", "!", "|", ">", "\"", "'", "\\", "%", "\u00a0", "\x01", "é", "😀", "\r"}

func structured(r *rand.Rand) string {
	var sb strings.Builder
	docs := 1
	if r.Intn(6) == 0 {
		docs = 2 + r.Intn(2)
	}
	for d := 0; d < docs; d++ {
		if d > 0 || r.Intn(4) == 0 {
			if r.Intn(5) == 0 {
				sb.WriteString("%YAML 1.1\n")
			}
			sb.WriteString("---")
			if r.Intn(3) == 0 {
				sb.WriteString(" ")
			} else {
				sb.WriteString("\n")
			}
		}
		block(r, &sb, 0, 2)
		if r.Intn(6) == 0 {
			sb.WriteString("...\n")
		}
	}
	s := sb.String()
	// A few mutations: insert, delete or replace a character.
	for m := r.Intn(4); m > 0 && len(s) > 0; m-- {
		rs := []rune(s)
		i := r.Intn(len(rs))
		switch r.Intn(3) {
		case 0:
			rs = append(rs[:i], append([]rune(mutations[r.Intn(len(mutations))]), rs[i:]...)...)
		case 1:
			rs = append(rs[:i], rs[i+1:]...)
		default:
			rs[i] = []rune(mutations[r.Intn(len(mutations))])[0]
		}
		s = string(rs)
	}
	return s
}

// byteMutations are inserted by the mutation mode: bytes that matter to a
// YAML decoder, scanner or reader.
var byteMutations = [][]byte{
	[]byte(" "), []byte("\t"), []byte("\n"), []byte("\r"), []byte(":"), []byte("-"), []byte("?"), []byte("#"), []byte("["),
	[]byte("]"), []byte("{"), []byte("}"), []byte(","), []byte("&"), []byte("*"), []byte("!"), []byte("|"), []byte(">"),
	[]byte("\""), []byte("'"), []byte("\\"), []byte("%"), []byte("<"), []byte("="), []byte("~"), []byte{0}, []byte{1},
	[]byte{0x7f}, []byte{0x80}, []byte{0xc2, 0x85}, []byte{0xc2, 0xa0}, []byte{0xe2, 0x80, 0xa8}, []byte{0xef, 0xbb, 0xbf},
	[]byte{0xff}, []byte{0xfe}, []byte{0xe2, 0x82}, []byte{0xf0, 0x9f, 0x98, 0x80}, []byte{0xf0, 0x9f}, []byte{0xed, 0xa0, 0x80},
	[]byte("---"), []byte("..."), []byte("\n---\n"), []byte("\n...\n"), []byte("&a "), []byte("*a"), []byte("!!str "),
}

// mutateFrom writes n mutants of the files in dir (each with one to four
// byte-level edits: insert, delete, overwrite, duplicate a range, truncate).
func mutateFrom(r *rand.Rand, from, out string, seed int64, n int) {
	files, err := filepath.Glob(filepath.Join(from, "*.yaml"))
	if err != nil || len(files) == 0 {
		fmt.Fprintln(os.Stderr, "gen: no inputs in", from)
		os.Exit(1)
	}
	var inputs [][]byte
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err == nil && len(data) > 0 && len(data) <= 4000 {
			inputs = append(inputs, data)
		}
	}
	for i := 0; i < n; i++ {
		data := append([]byte(nil), inputs[r.Intn(len(inputs))]...)
		for m := 1 + r.Intn(4); m > 0 && len(data) > 0; m-- {
			at := r.Intn(len(data))
			switch r.Intn(5) {
			case 0:
				ins := byteMutations[r.Intn(len(byteMutations))]
				data = append(data[:at], append(append([]byte(nil), ins...), data[at:]...)...)
			case 1:
				data = append(data[:at], data[at+1:]...)
			case 2:
				data[at] = byte(r.Intn(256))
			case 3:
				end := at + 1 + r.Intn(40)
				if end > len(data) {
					end = len(data)
				}
				data = append(data[:end], append(append([]byte(nil), data[at:end]...), data[end:]...)...)
			default:
				data = data[:at]
			}
		}
		name := filepath.Join(out, fmt.Sprintf("gen-mut-%d-%05d.yaml", seed, i))
		if err := os.WriteFile(name, data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func main() {
	seed := flag.Int64("seed", 1, "random seed")
	n := flag.Int("n", 1000, "number of documents")
	out := flag.String("out", "", "output directory")
	from := flag.String("mutate", "", "mutation mode: mutate the .yaml files of this directory instead of generating")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "gen: -out is required")
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	r := rand.New(rand.NewSource(*seed))
	if *from != "" {
		mutateFrom(r, *from, *out, *seed, *n)
		return
	}
	for i := 0; i < *n; i++ {
		var doc string
		if r.Intn(2) == 0 {
			doc = tokenSoup(r)
		} else {
			doc = structured(r)
		}
		name := filepath.Join(*out, fmt.Sprintf("gen-%d-%05d.yaml", *seed, i))
		if err := os.WriteFile(name, []byte(doc), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
