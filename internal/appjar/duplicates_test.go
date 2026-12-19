// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package appjar_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/appjar/appjartest"
)

// bootArchive packs libs, in class-path order, as nested jars of a Boot
// archive whose classpath.idx lists them in that order.
func bootArchive(t *testing.T, libs ...map[string][]byte) *appjar.App {
	t.Helper()
	app, err := appjar.LoadArchive(appjartest.BootArchive(t, true, libs...))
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
	body := appjartest.ClassBytes("demo/Same", "x")
	app := bootArchive(t, map[string][]byte{"demo/Same.class": body}, map[string][]byte{"demo/Same.class": body})
	if issue := app.ClassIssue("demo/Same"); issue != "" {
		t.Fatalf("identical copies refused: %s", issue)
	}
	if c := app.ClassConflict("demo/Same"); c != "" {
		t.Fatalf("identical copies reported as a conflict: %s", c)
	}
}

func TestDifferingCopiesUseClassPathOrderAndNameBoth(t *testing.T) {
	first, second := appjartest.ClassBytes("demo/Two", "one"), appjartest.ClassBytes("demo/Two", "two")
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
	body, other := appjartest.ClassBytes("demo/Odd", "one"), appjartest.ClassBytes("demo/Odd", "two")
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
	first, second := appjartest.ClassBytes("demo/Odd", "one"), appjartest.ClassBytes("demo/Odd", "two")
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
	app, err := appjar.LoadArchive(out.Bytes())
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
	a1, a2 := appjartest.ClassBytes("demo/A", "1"), appjartest.ClassBytes("demo/A", "2")
	b1, b2 := appjartest.ClassBytes("demo/B", "1"), appjartest.ClassBytes("demo/B", "2")
	same := appjartest.ClassBytes("demo/Same", "s")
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
func archive(t *testing.T, files map[string][]byte, order ...string) *appjar.App {
	t.Helper()
	app, err := appjar.LoadArchive(appjartest.ZipBytes(t, files, order))
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestClassPathOrderMustBeStated(t *testing.T) {
	one, two := appjartest.ClassBytes("demo/Order", "one"), appjartest.ClassBytes("demo/Order", "two")
	libA := appjartest.ZipBytes(t, map[string][]byte{"demo/Order.class": one}, []string{"demo/Order.class"})
	libB := appjartest.ZipBytes(t, map[string][]byte{"demo/Order.class": two}, []string{"demo/Order.class"})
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
		own := appjartest.ClassBytes("demo/Order", "own")
		app := archive(t, map[string][]byte{"BOOT-INF/classes/demo/Order.class": own, a: libA}, "BOOT-INF/classes/demo/Order.class", a)
		if issue := app.ClassIssue("demo/Order"); issue != "" {
			t.Fatal(issue)
		}
		if c := app.ClassConflicts([]string{"demo/Order"}); len(c) != 1 || !strings.Contains(c[0], "the application's own classes loads first and shadows liba.jar") {
			t.Fatalf("conflicts %q", c)
		}
	})
}

// Jars handed to Load beside the application are on no stated class path:
// the order the caller lists them in is not the launcher's, so only
// byte-identical copies are one definition.
func TestExtraJarsHaveNoStatedOrder(t *testing.T) {
	one, two := appjartest.ClassBytes("demo/Extra", "one"), appjartest.ClassBytes("demo/Extra", "two")
	dir := t.TempDir()
	write := func(name string, body []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, appjartest.Jar(t, map[string][]byte{"demo/Extra.class": body}), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	plain := write("plain.jar", one)
	same, other := write("same.jar", one), write("other.jar", two)
	for _, tc := range []struct {
		name   string
		extras []string
		refuse bool
	}{
		{"identical copies", []string{same}, false},
		{"differing against the application", []string{other}, true},
		{"differing against each other", []string{same, other}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := appjar.Load(plain, tc.extras)
			if err != nil {
				t.Fatal(err)
			}
			issue := app.ClassIssue("demo/Extra")
			if tc.refuse != (issue != "") {
				t.Fatalf("refuse=%v, issue %q", tc.refuse, issue)
			}
			if tc.refuse {
				for _, want := range []string{"other.jar", "classpath.idx", appjar.ShortDigest(one), appjar.ShortDigest(two)} {
					if !strings.Contains(issue, want) {
						t.Fatalf("refusal %q does not name %q", issue, want)
					}
				}
			}
		})
	}
	t.Run("nested jar against an extra one", func(t *testing.T) {
		boot := filepath.Join(dir, "boot.jar")
		if err := os.WriteFile(boot, appjartest.BootArchive(t, true, map[string][]byte{"demo/Extra.class": one}), 0o644); err != nil {
			t.Fatal(err)
		}
		app, err := appjar.Load(boot, []string{other})
		if err != nil {
			t.Fatal(err)
		}
		if app.ClassIssue("demo/Extra") == "" {
			t.Fatal("an indexed jar was ordered against a jar the index does not list")
		}
	})
}
