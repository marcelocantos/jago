// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package appjar

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"sort"
	"strings"
	"testing"
)

// classBytes builds the smallest class file the parser accepts. note is
// a constant-pool string, so two calls with different notes give two
// different bodies of one class.
func classBytes(name, note string) []byte {
	var b bytes.Buffer
	u2 := func(v int) { binary.Write(&b, binary.BigEndian, uint16(v)) }
	utf := func(s string) { b.WriteByte(1); u2(len(s)); b.WriteString(s) }
	b.Write([]byte{0xCA, 0xFE, 0xBA, 0xBE})
	u2(0)
	u2(52)
	u2(6)
	utf(name)
	b.WriteByte(7)
	u2(1)
	utf("java/lang/Object")
	b.WriteByte(7)
	u2(3)
	utf(note)
	u2(0x21)
	u2(2)
	u2(4)
	u2(0)
	u2(0)
	u2(0)
	u2(0)
	return b.Bytes()
}

func zipBytes(t *testing.T, files map[string][]byte, order []string) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, name := range order {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(files[name])
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// bootArchive packs libs, in class-path order, as nested jars of a Boot
// archive whose classpath.idx lists them in that order.
func bootArchive(t *testing.T, libs ...map[string][]byte) *App {
	t.Helper()
	files := map[string][]byte{}
	var order []string
	var idx strings.Builder
	for i, lib := range libs {
		name := "BOOT-INF/lib/lib" + string(rune('a'+i)) + ".jar"
		var names []string
		for n := range lib {
			names = append(names, n)
		}
		sort.Strings(names)
		files[name] = zipBytes(t, lib, names)
		order = append(order, name)
		idx.WriteString("- \"" + name + "\"\n")
	}
	files["BOOT-INF/classpath.idx"] = []byte(idx.String())
	order = append(order, "BOOT-INF/classpath.idx")
	app, err := LoadArchive(zipBytes(t, files, order))
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:8]
}

func TestIdenticalCopiesAreOneDefinition(t *testing.T) {
	body := classBytes("demo/Same", "x")
	app := bootArchive(t, map[string][]byte{"demo/Same.class": body}, map[string][]byte{"demo/Same.class": body})
	if issue := app.ClassIssue("demo/Same"); issue != "" {
		t.Fatalf("identical copies refused: %s", issue)
	}
	if c := app.ClassConflict("demo/Same"); c != "" {
		t.Fatalf("identical copies reported as a conflict: %s", c)
	}
}

func TestDifferingCopiesUseClassPathOrderAndNameBoth(t *testing.T) {
	first, second := classBytes("demo/Two", "one"), classBytes("demo/Two", "two")
	app := bootArchive(t, map[string][]byte{"demo/Two.class": first}, map[string][]byte{"demo/Two.class": second})
	if issue := app.ClassIssue("demo/Two"); issue != "" {
		t.Fatalf("differing ordinary copies are still refused: %s", issue)
	}
	if e := app.Classes["demo/Two"]; e == nil || e.Origin != "liba.jar" || !bytes.Equal(e.Raw, first) {
		t.Fatalf("winner is not the first class-path entry: %+v", e)
	}
	c := app.ClassConflict("demo/Two")
	for _, want := range []string{"demo/Two", "liba.jar", "libb.jar", digest(first), digest(second)} {
		if !strings.Contains(c, want) {
			t.Fatalf("conflict %q does not name %q", c, want)
		}
	}
	// The winner is the one that loads, so it is named as such.
	if i, j := strings.Index(c, "liba.jar"), strings.Index(c, "libb.jar"); i > j {
		t.Fatalf("conflict names the shadowed jar before the winner: %q", c)
	}
}

func TestOtherBodiesStayRefusedByName(t *testing.T) {
	body, other := classBytes("demo/Odd", "one"), classBytes("demo/Odd", "two")
	for _, tc := range []struct {
		name string
		libs []map[string][]byte
		want []string
	}{
		{"resource body", []map[string][]byte{{"demo/Odd.class": body}, {"data/odd.bin": other}}, []string{"data/odd.bin", "libb.jar", digest(other)}},
		{"versioned body", []map[string][]byte{{"demo/Odd.class": body}, {"META-INF/MANIFEST.MF": []byte("Manifest-Version: 1.0\nMulti-Release: true\n\n"), "META-INF/versions/17/demo/Odd.class": other}}, []string{"META-INF/versions/17", "libb.jar", digest(other)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := bootArchive(t, tc.libs...)
			issue := app.ClassIssue("demo/Odd")
			if issue == "" {
				t.Fatal("still-unproven body accepted")
			}
			for _, want := range tc.want {
				if !strings.Contains(issue, want) {
					t.Fatalf("refusal %q does not name %q", issue, want)
				}
			}
			if app.OrdinaryClass("demo/Odd") {
				t.Fatal("OrdinaryClass accepted it")
			}
		})
	}
}

func TestTwoEntriesInOneJarStayRefusedByName(t *testing.T) {
	first, second := classBytes("demo/Odd", "one"), classBytes("demo/Odd", "two")
	var lib bytes.Buffer
	w := zip.NewWriter(&lib)
	for _, body := range [][]byte{first, second} {
		f, _ := w.Create("demo/Odd.class")
		f.Write(body)
	}
	w.Close()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	f, _ := z.Create("BOOT-INF/lib/liba.jar")
	f.Write(lib.Bytes())
	z.Close()
	app, err := LoadArchive(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	issue := app.ClassIssue("demo/Odd")
	for _, want := range []string{"liba.jar", digest(first), digest(second)} {
		if !strings.Contains(issue, want) {
			t.Fatalf("refusal %q does not name %q", issue, want)
		}
	}
}

func TestConflictsAreGroupedByJars(t *testing.T) {
	a1, a2 := classBytes("demo/A", "1"), classBytes("demo/A", "2")
	b1, b2 := classBytes("demo/B", "1"), classBytes("demo/B", "2")
	same := classBytes("demo/Same", "s")
	app := bootArchive(t,
		map[string][]byte{"demo/A.class": a1, "demo/B.class": b1, "demo/Same.class": same},
		map[string][]byte{"demo/A.class": a2, "demo/B.class": b2, "demo/Same.class": same})
	got := app.ClassConflicts([]string{"demo/A", "demo/B", "demo/Same"})
	want := "liba.jar loads first and shadows libb.jar for classes with differing definitions: 2: " +
		"demo/A sha256:" + digest(a1) + " vs sha256:" + digest(a2) + "; demo/B sha256:" + digest(b1) + " vs sha256:" + digest(b2)
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want [%q]", got, want)
	}
}

// archive packs the given files into a Boot archive in the given order.
func archive(t *testing.T, files map[string][]byte, order ...string) *App {
	t.Helper()
	app, err := LoadArchive(zipBytes(t, files, order))
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestClassPathOrderMustBeStated(t *testing.T) {
	one, two := classBytes("demo/Order", "one"), classBytes("demo/Order", "two")
	libA := zipBytes(t, map[string][]byte{"demo/Order.class": one}, []string{"demo/Order.class"})
	libB := zipBytes(t, map[string][]byte{"demo/Order.class": two}, []string{"demo/Order.class"})
	const a, b, idx = "BOOT-INF/lib/liba.jar", "BOOT-INF/lib/libb.jar", "BOOT-INF/classpath.idx"
	libs := map[string][]byte{a: libA, b: libB}
	with := func(index string) map[string][]byte {
		return map[string][]byte{a: libA, b: libB, idx: []byte(index)}
	}
	t.Run("no index", func(t *testing.T) {
		issue := archive(t, libs, a, b).ClassIssue("demo/Order")
		for _, want := range []string{"liba.jar", "libb.jar", "classpath.idx", digest(one), digest(two)} {
			if !strings.Contains(issue, want) {
				t.Fatalf("refusal %q does not name %q", issue, want)
			}
		}
	})
	t.Run("one jar indexed", func(t *testing.T) {
		if issue := archive(t, with("- \""+a+"\"\n"), a, b, idx).ClassIssue("demo/Order"); issue == "" {
			t.Fatal("an order only half stated was trusted")
		}
	})
	t.Run("index reverses the archive", func(t *testing.T) {
		app := archive(t, with("- \""+b+"\"\n- \""+a+"\"\n"), a, b, idx)
		if issue := app.ClassIssue("demo/Order"); issue != "" {
			t.Fatal(issue)
		}
		if e := app.Classes["demo/Order"]; e.Origin != "libb.jar" || !bytes.Equal(e.Raw, two) {
			t.Fatalf("index order not followed: %+v", e)
		}
	})
	t.Run("the application's classes come first", func(t *testing.T) {
		own := classBytes("demo/Order", "own")
		app := archive(t, map[string][]byte{"BOOT-INF/classes/demo/Order.class": own, a: libA}, "BOOT-INF/classes/demo/Order.class", a)
		if issue := app.ClassIssue("demo/Order"); issue != "" {
			t.Fatal(issue)
		}
		if c := app.ClassConflicts([]string{"demo/Order"}); len(c) != 1 || !strings.Contains(c[0], "the application's own classes loads first and shadows liba.jar") {
			t.Fatalf("conflicts %q", c)
		}
	})
}
