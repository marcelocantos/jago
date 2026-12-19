// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
)

// publicASM returns a published org.ow2.asm:asm jar. They are the library
// witness for a class defined twice on a class path: two published copies
// of org.objectweb.asm that differ in their bytes.
func publicASM(t *testing.T, version string) string {
	t.Helper()
	want := map[string]string{
		"9.7": "073d7b3086e14beb604ced229c302feff6449723",
		"9.4": "b4e0e2d2e023aa317b7cfcfc916377ea348e07d1",
	}[version]
	name := "asm-" + version + ".jar"
	var candidates []string
	if dir := os.Getenv("JAGO_ASM_DIR"); dir != "" {
		candidates = append(candidates, filepath.Join(dir, name))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".m2", "repository", "org", "ow2", "asm", "asm", version, name))
	}
	cache := filepath.Join(os.TempDir(), "jago-public-asm", name)
	candidates = append(candidates, cache)
	for _, file := range candidates {
		if data, err := os.ReadFile(file); err == nil && fmt.Sprintf("%x", sha1.Sum(data)) == want {
			return file
		}
	}
	resp, err := http.Get("https://repo1.maven.org/maven2/org/ow2/asm/asm/" + version + "/" + name)
	if err != nil {
		t.Skipf("no published ASM %s on disk and no network: %v", version, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 || hex.EncodeToString(sha1Sum(data)) != want {
		t.Fatalf("published ASM %s: status %d, %v", version, resp.StatusCode, err)
	}
	os.MkdirAll(filepath.Dir(cache), 0o755)
	if err := os.WriteFile(cache, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return cache
}

func sha1Sum(b []byte) []byte { s := sha1.Sum(b); return s[:] }

// jarClassDigest is the short digest jago prints for one class file of a jar.
func jarClassDigest(t *testing.T, jar, entry string) string {
	t.Helper()
	r, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, f := range r.File {
		if f.Name == entry {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return appjar.ShortDigest(data)
		}
	}
	t.Fatalf("%s has no %s", jar, entry)
	return ""
}

// checkConflictNamed requires the report to say that a class has differing
// definitions, naming both jars and both short digests, the jar that loads
// first before the one it shadows (one line for every pair of jars).
func checkConflictNamed(t *testing.T, text, class, loads, shadowed, loadsDigest, shadowedDigest string) {
	t.Helper()
	loads, shadowed = filepath.Base(loads), filepath.Base(shadowed)
	for _, want := range []string{loads + " loads first and shadows " + shadowed + " for classes with differing definitions", class + " sha256:" + loadsDigest + " vs sha256:" + shadowedDigest} {
		if !strings.Contains(text, want) {
			t.Fatalf("report does not say %q:\n%s", want, text)
		}
	}
}

// loadedFrom runs the JVM with a class path of the given jars and says which
// of them its default loader takes a class from.
func loadedFrom(t *testing.T, class string, jars ...string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "Which.java")
	if err := os.WriteFile(src, []byte(`public class Which { public static void main(String[] a) throws Exception {
  System.out.println("LOADED=" + java.nio.file.Path.of(Class.forName(a[0]).getProtectionDomain().getCodeSource().getLocation().toURI()).getFileName());
} }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := child.Command("javac", "-d", dir, src).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	out, err := child.Command("java", "-cp", dir+string(os.PathListSeparator)+strings.Join(jars, string(os.PathListSeparator)), "Which", class).CombinedOutput()
	if err != nil {
		t.Fatalf("java: %v\n%s", err, out)
	}
	_, loaded, _ := strings.Cut(string(out), "LOADED=")
	return strings.TrimSpace(loaded)
}

const asmWitnessAPI = `package example;
import org.objectweb.asm.*;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  @GetMapping("/asm") public String get() {
    ClassWriter writer = new ClassWriter(0);
    writer.visit(66, Opcodes.ACC_PUBLIC, "example/Generated", null, "java/lang/Object", null);
    byte[] bytes = writer.toByteArray();
    try { new ClassReader(bytes); return "reads Java 22"; }
    catch (IllegalArgumentException refused) { return "refuses Java 22"; }
  }
}`

// A Boot jar that nests two published copies of org.objectweb.asm (9.7 and
// 9.4, which differ in every class and in the newest class-file version they
// read). The JVM takes the body of the first jar in classpath.idx, and so
// does jago: the operation is decided, and the report names both copies.
func TestTryDuplicateLibraryClassesAgainstJVM(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	asm97, asm94 := publicASM(t, "9.7"), publicASM(t, "9.4")
	for _, tc := range []struct {
		name                  string
		first, second         string
		result, loads, shadow string
	}{
		{"newer_first", asm97, asm94, "reads Java 22", "asm-9.7.jar", "asm-9.4.jar"},
		{"older_first", asm94, asm97, "refuses Java 22", "asm-9.4.jar", "asm-9.7.jar"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := loadedFrom(t, "org.objectweb.asm.ClassReader", tc.first, tc.second); got != tc.loads {
				t.Fatalf("JVM loads ClassReader from %s, not %s", got, tc.loads)
			}
			index := fmt.Sprintf("- \"BOOT-INF/lib/%s\"\n- \"BOOT-INF/lib/%s\"\n", filepath.Base(tc.first), filepath.Base(tc.second))
			compiled := fixture
			compiled.cp = tc.first + string(os.PathListSeparator) + fixture.cp
			jar := compiled.jar(t, "example.App", map[string]string{
				"example/App.java": moduleWitness("/asm", ""),
				"example/Api.java": asmWitnessAPI,
			}, map[string][]byte{"BOOT-INF/classpath.idx": []byte(index)},
				map[string]string{"BOOT-INF/lib/" + filepath.Base(tc.first): tc.first, "BOOT-INF/lib/" + filepath.Base(tc.second): tc.second})
			rep := checkModuleFixture(t, fixture, jar, []string{tc.first, tc.second}, "/asm", "RESULT=200 "+tc.result, "")
			text := renderTry(rep)
			for _, class := range []string{"org/objectweb/asm/ClassReader", "org/objectweb/asm/ClassWriter"} {
				checkConflictNamed(t, text, class, tc.first, tc.second,
					jarClassDigest(t, tc.first, class+".class"), jarClassDigest(t, tc.second, class+".class"))
			}
		})
	}
}

// A component the scan reaches in two jars. When the bodies agree on
// everything the scan reads (class kind, annotations, supertypes) the JVM
// registers one bean, so the class-path-order body decides it. When they
// disagree the scan registers whichever copy it reads as a candidate, and
// the jar of the class is no longer the whole story: that stays refused,
// naming both jars.
func TestTryDuplicateScannedClassesAgainstJVM(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	const handler = `package example.feature;
import org.springframework.web.bind.annotation.*;
%s public class Hello { @GetMapping("/hello") public String hello() { return "%s"; } }`
	for _, tc := range []struct {
		name                string
		firstAnn, secondAnn string
		decided             bool
		jvmRoute            bool
		result              string
	}{
		{"same_metadata", "@RestController", "@RestController", true, true, "RESULT=200 first"},
		{"scan_view_differs", "@Deprecated", "@RestController", false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			first := fixtureModule(t, fixture, "first.jar", map[string]string{"example/feature/Hello.java": fmt.Sprintf(handler, tc.firstAnn, "first")}, nil)
			second := fixtureModule(t, fixture, "second.jar", map[string]string{"example/feature/Hello.java": fmt.Sprintf(handler, tc.secondAnn, "second")}, nil)
			compiled := fixture
			compiled.cp = first + string(os.PathListSeparator) + fixture.cp
			jar := compiled.jar(t, "example.App", map[string]string{"example/App.java": moduleWitness("/hello", "")},
				map[string][]byte{"BOOT-INF/classpath.idx": []byte("- \"BOOT-INF/lib/first.jar\"\n- \"BOOT-INF/lib/second.jar\"\n")},
				map[string]string{"BOOT-INF/lib/first.jar": first, "BOOT-INF/lib/second.jar": second})
			if tc.decided {
				rep := checkModuleFixture(t, fixture, jar, []string{first, second}, "/hello", tc.result, "")
				checkConflictNamed(t, renderTry(rep), "example/feature/Hello", first, second,
					jarClassDigest(t, first, "example/feature/Hello.class"), jarClassDigest(t, second, "example/feature/Hello.class"))
				return
			}
			jvm, _ := fixture.boot(t, jar, "example.App", []string{first, second})
			t.Logf("JVM:\n%s", jvm)
			rep, err := assess(tryOptions{Path: jar})
			checkUnconfirmed(t, rep, err, "example/feature/Hello")
			for _, want := range []string{"first.jar", "second.jar", jarClassDigest(t, first, "example/feature/Hello.class"), jarClassDigest(t, second, "example/feature/Hello.class")} {
				if !strings.Contains(rep.Diagnostic, want) {
					t.Fatalf("refusal does not name %q: %s", want, rep.Diagnostic)
				}
			}
		})
	}
}

// Whether Spring's class-path scan reads a copy depends on the jar having a
// directory record for the scanned package (it finds jars by the directory,
// then matches class names inside them), so the JVM, not a guess about the
// jar, decides which copies a scan reads. Over every pairing of jars with
// and without directory records, and of annotations that differ the scan's
// view, jago may decide the route only when the JVM maps it and serves the
// first jar's body; it may refuse anything else. (Measured: a copy in a jar
// without the directory record is not read, so the directory-record rule of
// classpathScanCanSee matches the JVM; the class-file name alone does not.)
func TestTryDuplicateScannedClassesWithoutDirectoryRecords(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	const handler = `package example.feature;
import org.springframework.web.bind.annotation.*;
%s public class Hello { @GetMapping("/hello") public String hello() { return "%s"; } }`
	for _, ann := range []struct{ name, first, second string }{
		{"same_view", "@RestController", "@RestController"},
		{"first_hidden", "@Deprecated", "@RestController"},
		{"second_hidden", "@RestController", "@Deprecated"},
	} {
		for _, dirs := range []struct {
			name          string
			first, second bool
		}{{"both_dirs", true, true}, {"first_only", true, false}, {"second_only", false, true}, {"neither", false, false}} {
			t.Run(ann.name+"/"+dirs.name, func(t *testing.T) {
				t.Parallel()
				first := fixtureModuleDirs(t, fixture, "first.jar", map[string]string{"example/feature/Hello.java": fmt.Sprintf(handler, ann.first, "first")}, nil, dirs.first)
				second := fixtureModuleDirs(t, fixture, "second.jar", map[string]string{"example/feature/Hello.java": fmt.Sprintf(handler, ann.second, "second")}, nil, dirs.second)
				compiled := fixture
				compiled.cp = first + string(os.PathListSeparator) + fixture.cp
				jar := compiled.jar(t, "example.App", map[string]string{"example/App.java": moduleWitness("/hello", "")},
					map[string][]byte{"BOOT-INF/classpath.idx": []byte("- \"BOOT-INF/lib/first.jar\"\n- \"BOOT-INF/lib/second.jar\"\n")},
					map[string]string{"BOOT-INF/lib/first.jar": first, "BOOT-INF/lib/second.jar": second})
				jvm, _ := fixture.boot(t, jar, "example.App", []string{first, second})
				mapped := strings.Contains(jvm, "GET [/hello]")
				served := strings.Contains(jvm, "RESULT=200 first")
				t.Logf("JVM mapped=%v served-first=%v", mapped, served)
				rep, err := assess(tryOptions{Path: jar})
				decided := err == nil && rep != nil && rep.Status == "complete" && len(rep.Operations) == 1 &&
					rep.Operations[0].Name == "GET /hello" && rep.Operations[0].Verdict != verdictUnconfirmed
				// The reviewer's case: the jar that loads has the directory record
				// and the scan reads only it; the JVM maps the route from that body.
				if mustDecide := ann.name == "second_hidden" && dirs.name == "first_only" || ann.name == "same_view" && dirs.name == "both_dirs"; mustDecide && !decided {
					t.Fatalf("jago refused a route the JVM maps from the jar that loads:\n%v\n%s", err, renderTry(rep))
				}
				if decided && !(mapped && served) {
					t.Fatalf("jago decided GET /hello but the JVM mapped=%v served-first=%v:\n%s\n%s", mapped, served, jvm, renderTry(rep))
				}
			})
		}
	}
}
