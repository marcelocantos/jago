// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/jdk"
)

// What these tests hold (🎯T25): javac and the loaders read only what
// was resolved and hashed, in the order the identity records.

// classes compiles one Java source and returns its class files by path.
func classes(t *testing.T, name, source string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "src", name+".java")
	put(t, src, source)
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if log, err := child.Command(javac, "--release", "17", "-d", out, src).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, log)
	}
	files := map[string]string{}
	err = fs.WalkDir(os.DirFS(out), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(filepath.Join(out, p))
		files[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// jarOf is a jar of the files, in a fixed order, so that equal files
// give equal bytes.
func jarOf(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, name := range sortedKeys(files) {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(files[name]))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	put(t, path, b.String())
}

// converted runs the front end and returns the bytecode javac wrote for
// shop.Order, which shows what it read.
func converted(t *testing.T, m *Manifest, dir string) string {
	t.Helper()
	st, err := newState(m, "test")
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "out.work")
	if _, err := frontEnd(st, work); err != nil {
		t.Fatal(err)
	}
	return bytecode(t, work)
}

func bytecode(t *testing.T, work string) string {
	t.Helper()
	javap, err := jdk.Tool("javap")
	if err != nil {
		t.Fatal(err)
	}
	out, err := child.Command(javap, "-c", "-p", filepath.Join(work, "javac", "classes", "shop", "Order.class")).CombinedOutput()
	if err != nil {
		t.Fatalf("javap: %v\n%s", err, out)
	}
	return string(out)
}

// TestIdentityRecordsTheEffectiveClassPath: a jar's manifest places what
// it names right after it, ahead of entries the list has later. Two
// layouts with the same listed names and bytes, which javac reads in
// different orders, have different identities.
func TestIdentityRecordsTheEffectiveClassPath(t *testing.T) {
	t.Parallel()
	dep := func(n string) map[string]string {
		return classes(t, "Dep", "package shop; public class Dep { public static final int N = "+n+"; }")
	}
	one, two := dep("1"), dep("2")
	layout := func(depAt string) (string, string) {
		m, dir := tinyProject(t)
		put(t, filepath.Join(dir, "src", "shop", "Order.java"), "package shop; public class Order { int n = Dep.N; }")
		front := filepath.Join(dir, "lib", "front.jar")
		jarOf(t, front, map[string]string{"META-INF/MANIFEST.MF": "Manifest-Version: 1.0\r\nClass-Path: dep.jar nowhere.jar\r\n\r\n"})
		other := filepath.Join(dir, "lib", "other.jar")
		jarOf(t, other, two)
		// The project's own dep.jar goes, so that in one layout the
		// manifest names the jar and in the other nothing is there.
		if err := os.Remove(filepath.Join(dir, "lib", "dep.jar")); err != nil {
			t.Fatal(err)
		}
		jarOf(t, filepath.Join(dir, depAt, "dep.jar"), one)
		put(t, filepath.Join(dir, "classpath.txt"), front+"\n"+other+"\n"+filepath.Join(dir, depAt, "dep.jar")+"\n")
		return converted(t, m, dir), identityOf(t, m)
	}
	promoted, promotedID := layout("lib")
	listed, listedID := layout("elsewhere")
	if !strings.Contains(promoted, "iconst_1") || !strings.Contains(listed, "iconst_2") {
		t.Fatalf("the layouts do not compile differently:\n%s\n%s", promoted, listed)
	}
	if promotedID == listedID {
		t.Errorf("javac compiled two different programs under identity %s", promotedID)
	}
}

// TestIdentityProcessorOptions: which processor options carry paths is a
// table, never a guess from the value or from what is in the working
// directory. Anything else is refused by name.
func TestIdentityProcessorOptions(t *testing.T) {
	const metadata = "-Aorg.springframework.boot.configurationprocessor.additionalMetadataLocations="
	m, dir := identityProject(t)
	t.Chdir(dir)
	refused := func(arg string) {
		t.Helper()
		m.JavacArgs = []string{arg}
		if id, err := Identity(m, "test", &decisions.File{}); err == nil {
			t.Errorf("identity %s with %s", id, arg)
		} else if !strings.Contains(err.Error(), arg) {
			t.Errorf("error %q does not name %q", err, arg)
		}
	}
	put(t, filepath.Join(dir, "templates", "a.txt"), "one")
	refused("-Ashop.templates=templates")
	refused("-Ashop.flag=true")
	refused("-Adebug")
	refused(metadata + "templates")
	refused(metadata)

	put(t, filepath.Join(dir, "spring"), "a stray file")
	m.JavacArgs = []string{"-Amapstruct.defaultComponentModel=spring"}
	identityOf(t, m)

	first, second := filepath.Join(t.TempDir(), "first"), filepath.Join(t.TempDir(), "second")
	put(t, filepath.Join(first, "META-INF", "a.json"), "{}")
	put(t, filepath.Join(second, "META-INF", "b.json"), "{}")
	m.JavacArgs = []string{metadata + first + "," + second}
	id := identityOf(t, m)
	put(t, filepath.Join(second, "META-INF", "b.json"), `{"properties":[]}`)
	if identityOf(t, m) == id {
		t.Error("an edit in a directory a processor option names left the identity unchanged")
	}
}

// TestIdentityTiesConfigurationToItsSourceRoot: which root a lombok.config
// is above decides which sources it applies to.
func TestIdentityTiesConfigurationToItsSourceRoot(t *testing.T) {
	t.Parallel()
	m, dir := identityProject(t)
	m.SourceRoots = []string{"one/src", "two/src"}
	put(t, filepath.Join(dir, "one", "src", "A.java"), "class A {}")
	put(t, filepath.Join(dir, "two", "src", "B.java"), "class B {}")
	config := "lombok.accessors.chain=true\n"
	put(t, filepath.Join(dir, "one", "lombok.config"), config)
	id := identityOf(t, m)
	if err := os.Rename(filepath.Join(dir, "one", "lombok.config"), filepath.Join(dir, "two", "lombok.config")); err != nil {
		t.Fatal(err)
	}
	if identityOf(t, m) == id {
		t.Error("moving a lombok.config from above one root to above the other left the identity unchanged")
	}
}

// TestExcludedDirectoriesAreNotRead: the output and work directories are
// not hashed, so nothing may read them as input.
func TestExcludedDirectoriesAreNotRead(t *testing.T) {
	t.Parallel()
	t.Run("a root whose only sources are output compiles nothing", func(t *testing.T) {
		t.Parallel()
		m, dir := tinyProject(t)
		m.SourceRoots, m.Output = []string{"project"}, "project/out"
		put(t, filepath.Join(dir, "project", "out", "shop", "Order.java"), "package shop; public class Order {}")
		st, err := newState(m, "test")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := frontEnd(st, filepath.Join(dir, "project", "out.work")); err == nil || !strings.Contains(err.Error(), "no Java sources") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a configuration file in the output", func(t *testing.T) {
		t.Parallel()
		m, dir := tinyProject(t)
		extra := filepath.Join(dir, "out", "extra.properties")
		put(t, extra, "server.port=1\n")
		m.Facts, m.ReferenceConfigs[0].Dir = "facts", "."
		m.ReferenceConfigs[0].Args = []string{"--spring.config.additional-location=file:" + extra}
		st, err := newState(m, "test")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := loadReferences(st, filepath.Join(dir, "out.work")); err == nil || !strings.Contains(err.Error(), "extra.properties") || !strings.Contains(err.Error(), "identity") {
			t.Fatalf("got %v", err)
		}
	})
	for _, tc := range []struct {
		name   string
		change func(m *Manifest, dir string)
	}{
		{"a class directory that holds the output", func(m *Manifest, dir string) { m.Output = "extra/out" }},
		{"a class directory inside the output", func(m *Manifest, dir string) { m.Output = "." }},
		{"a processor option directory that holds the output", func(m *Manifest, dir string) {
			m.JavacArgs = []string{"-Aorg.springframework.boot.configurationprocessor.additionalMetadataLocations=" + dir}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, dir := tinyProject(t)
			tc.change(m, dir)
			if id, err := Identity(m, "test", &decisions.File{}); err == nil || !strings.Contains(err.Error(), "output") {
				t.Fatalf("got identity %q, error %v", id, err)
			}
		})
	}
}

// TestJavacDoesNotChooseSourcesByTime: beside a class file, javac by
// default compiles a newer .java it finds on the class path instead.
func TestJavacDoesNotChooseSourcesByTime(t *testing.T) {
	t.Parallel()
	m, dir := tinyProject(t)
	put(t, filepath.Join(dir, "src", "shop", "Order.java"), "package shop; public class Order { int n = Dep.N; }")
	for p, data := range classes(t, "Dep", "package shop; public class Dep { public static final int N = 1; }") {
		put(t, filepath.Join(dir, "extra", p), data)
	}
	stale := filepath.Join(dir, "extra", "shop", "Dep.java")
	put(t, stale, "package shop; public class Dep { public static final int N = 2; }")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(stale, later, later); err != nil {
		t.Fatal(err)
	}
	if got := converted(t, m, dir); !strings.Contains(got, "iconst_1") {
		t.Errorf("javac compiled against the .java beside the class:\n%s", got)
	}
}

// TestPluginDirectoryIsRebuilt: the export plugin's directory is first on
// javac's class path and is in the work directory, which is not hashed.
func TestPluginDirectoryIsRebuilt(t *testing.T) {
	t.Parallel()
	m, dir := tinyProject(t)
	put(t, filepath.Join(dir, "src", "shop", "Order.java"), "package shop; public class Order { int n = Dep.N; }")
	for p, data := range classes(t, "Dep", "package shop; public class Dep { public static final int N = 1; }") {
		put(t, filepath.Join(dir, "extra", p), data)
	}
	converted(t, m, dir)
	plugins, err := filepath.Glob(filepath.Join(dir, "out.work", "javac", "plugin-*"))
	if err != nil || len(plugins) != 1 {
		t.Fatalf("plugin directories %v: %v", plugins, err)
	}
	for p, data := range classes(t, "Dep", "package shop; public class Dep { public static final int N = 2; }") {
		put(t, filepath.Join(plugins[0], p), data)
	}
	if got := converted(t, m, dir); !strings.Contains(got, "iconst_1") {
		t.Errorf("javac read a class left in the work directory:\n%s", got)
	}
}
