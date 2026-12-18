// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/packs"
)

// The cases of the round 9 review: code a JVM runs, or a framework
// type it loads, that the sweep had in no list.

// writeSources writes Java sources (path to text) under dir.
func writeSources(t *testing.T, dir string, sources map[string]string) {
	t.Helper()
	for path, text := range sources {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// compiled compiles sources and returns the class files by path.
func compiled(t *testing.T, sources map[string]string, classpath string) map[string][]byte {
	t.Helper()
	src, out := t.TempDir(), t.TempDir()
	writeSources(t, src, sources)
	compile(t, src, out, classpath)
	classes := map[string][]byte{}
	for path := range sources {
		name := strings.TrimSuffix(path, ".java") + ".class"
		data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		classes[name] = data
	}
	return classes
}

// zipEntry is one archive entry; a list, not a map, because one test
// needs two entries of the same name.
type zipEntry struct {
	name string
	data []byte
}

func zipOf(t *testing.T, entries []zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		f, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// bootJar writes a Spring Boot layout: the application's classes and
// one dependency jar.
func bootJar(t *testing.T, appClasses map[string][]byte, libName string, lib []byte) string {
	t.Helper()
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\n\r\n")}}
	for name, data := range appClasses {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	entries = append(entries, zipEntry{"BOOT-INF/lib/" + libName, lib})
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func sweepJar(t *testing.T, jar string) *Report {
	t.Helper()
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	return run(t, jar, model)
}

// forNameSites returns "class variant" for every Class.forName
// primitive of the report.
func forNameSites(rep *Report) []string {
	var out []string
	for _, p := range rep.Primitives {
		if strings.Contains(p.Primitive, "java/lang/Class.forName") {
			out = append(out, strings.TrimSpace(p.Class+" "+p.Variant))
		}
	}
	return out
}

func contains(list []string, want string) bool {
	for _, x := range list {
		if x == want {
			return true
		}
	}
	return false
}

const multiReleaseManifest = "Manifest-Version: 1.0\r\nMulti-Release: true\r\n\r\n"

// A multi-release dependency jar: the JVM runs the versioned body of
// Payload and loads VersionOnly, which has no unversioned copy.
func TestMultiReleaseVersionsAreSwept(t *testing.T) {
	versioned := compiled(t, map[string]string{
		"mr/Payload.java":     `package mr; public class Payload { public static String hit() throws Exception { Class.forName(System.getProperty("a")); return "versioned"; } }`,
		"mr/VersionOnly.java": `package mr; public class VersionOnly { public static void go() throws Exception { Class.forName(System.getProperty("b")); } }`,
	}, "")
	base := compiled(t, map[string]string{
		"mr/Payload.java": `package mr; public class Payload { public static String hit() { return "base"; } }`,
	}, "")
	libClasses := t.TempDir()
	for name, data := range versioned {
		p := filepath.Join(libClasses, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) throws Exception { mr.Payload.hit(); mr.VersionOnly.go(); } }`,
	}, libClasses)

	lib := func(manifest string) []byte {
		return zipOf(t, []zipEntry{
			{"META-INF/MANIFEST.MF", []byte(manifest)},
			{"META-INF/versions/21/mr/Payload.class", versioned["mr/Payload.class"]},
			{"mr/Payload.class", base["mr/Payload.class"]},
			{"META-INF/versions/21/mr/VersionOnly.class", versioned["mr/VersionOnly.class"]},
		})
	}

	rep := sweepJar(t, bootJar(t, app, "mr.jar", lib(multiReleaseManifest)))
	sites := forNameSites(rep)
	t.Logf("multi-release: Class.forName at %q; missing %v", sites, rep.Missing)
	if !contains(sites, "mr/Payload META-INF/versions/21 in mr.jar") {
		t.Errorf("the versioned body of mr/Payload was not swept: %q", sites)
	}
	if !contains(sites, "mr/VersionOnly") {
		t.Errorf("mr/VersionOnly, which exists only under versions/21, was not swept: %q", sites)
	}
	if contains(rep.Missing, "mr/VersionOnly") {
		t.Errorf("mr/VersionOnly is reported missing: %v", rep.Missing)
	}

	// Without the manifest attribute the JVM ignores the directory.
	rep = sweepJar(t, bootJar(t, app, "mr.jar", lib("Manifest-Version: 1.0\r\n\r\n")))
	if sites := forNameSites(rep); len(sites) != 0 {
		t.Errorf("a jar that is not multi-release had its versions directory swept: %q", sites)
	}
	if !contains(rep.Missing, "mr/VersionOnly") {
		t.Errorf("mr/VersionOnly should be missing when the jar is not multi-release: %v", rep.Missing)
	}
}

// Two entries of one name in one jar: the JDK loads the last. Both
// bodies are swept, whichever comes first.
func TestDuplicateEntriesInOneJarAreBothSwept(t *testing.T) {
	danger := compiled(t, map[string]string{
		"dup/Same.java": `package dup; public class Same { public static void go() throws Exception { Class.forName(System.getProperty("a")); } }`,
	}, "")
	benign := compiled(t, map[string]string{
		"dup/Same.java": `package dup; public class Same { public static void go() {} }`,
	}, "")
	libClasses := t.TempDir()
	os.MkdirAll(filepath.Join(libClasses, "dup"), 0o755)
	if err := os.WriteFile(filepath.Join(libClasses, "dup", "Same.class"), benign["dup/Same.class"], 0o644); err != nil {
		t.Fatal(err)
	}
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) throws Exception { dup.Same.go(); } }`,
	}, libClasses)

	benignFirst := zipOf(t, []zipEntry{{"dup/Same.class", benign["dup/Same.class"]}, {"dup/Same.class", danger["dup/Same.class"]}})
	sites := forNameSites(sweepJar(t, bootJar(t, app, "dup.jar", benignFirst)))
	t.Logf("benign first: %q", sites)
	if !contains(sites, "dup/Same") {
		t.Errorf("the last entry, which the JDK loads, was not swept as the class: %q", sites)
	}

	dangerFirst := zipOf(t, []zipEntry{{"dup/Same.class", danger["dup/Same.class"]}, {"dup/Same.class", benign["dup/Same.class"]}})
	sites = forNameSites(sweepJar(t, bootJar(t, app, "dup.jar", dangerFirst)))
	t.Logf("danger first: %q", sites)
	if !contains(sites, "dup/Same an earlier entry of the same name in dup.jar") {
		t.Errorf("the earlier entry was not swept as a variant: %q", sites)
	}
}

// A string handed to a bootstrap method names a dependency class,
// which the bootstrap loads; its static initialiser then runs.
func TestClassNamedByBootstrapArgumentIsKept(t *testing.T) {
	lib := compiled(t, map[string]string{
		"hid/Hidden.java": `package hid; public class Hidden { static { try { Class.forName(System.getProperty("a")); } catch (Exception e) {} } }`,
	}, "")
	p := &craftPool{index: map[string]int{}}
	boot := p.handle(refInvokeStatic, "craft/Run", "boot", "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;Ljava/lang/String;)J")
	run := condyClass(p, "craft/Run", []condy{{"loadHidden", "J", boot, []int{p.str("hid.Hidden")}}})

	rep := sweepJar(t, bootJar(t, map[string][]byte{"craft/Run.class": run}, "hid.jar", zipOf(t, []zipEntry{{"hid/Hidden.class", lib["hid/Hidden.class"]}})))
	sites := forNameSites(rep)
	t.Logf("kept library classes %v; Class.forName at %q", rep.KeptLibrary, sites)
	if !contains(rep.KeptLibrary, "hid/Hidden") {
		t.Errorf("hid/Hidden, named by a bootstrap argument, is not kept: %v", rep.KeptLibrary)
	}
	if !contains(sites, "hid/Hidden") {
		t.Errorf("the call in hid/Hidden's static initialiser is not reported: %q", sites)
	}
}

// A framework type named only as the type of a dynamic constant, or
// only in a method type handed to its bootstrap, is loaded by the JVM.
func TestFrameworkTypeNamedOnlyByDynamicConstantIsASeamType(t *testing.T) {
	const (
		registry   = "org/springframework/beans/factory/support/BeanDefinitionRegistry"
		definition = "org/springframework/beans/factory/config/BeanDefinition"
		controller = "org/springframework/stereotype/Controller"
	)
	p := &craftPool{index: map[string]int{}}
	nullConstant := p.handle(refInvokeStatic, "java/lang/invoke/ConstantBootstraps", "nullConstant", nullConstantDesc)
	class := condyClass(p, "craft/Types", []condy{
		{"fwType", "L" + registry + ";", nullConstant, nil},
		{"mt", "Ljava/lang/Object;", nullConstant, []int{p.methodType("(L" + definition + ";)V"), p.class(controller)}},
	})
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "craft"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "craft", "Types.class"), class, 0o644); err != nil {
		t.Fatal(err)
	}
	rep := sweepJar(t, dir)
	seam := map[string]bool{}
	for _, st := range rep.SeamTypes {
		seam[st.Type] = true
	}
	for _, want := range []string{registry, definition, controller} {
		if !seam[want] {
			t.Errorf("%s is not a seam type", want)
		}
	}
}

// Code that enters from outside the class files or is run by name in
// the manifest: a native method, a Class-Path, an agent, and Boot's
// launcher that takes its class path at launch.
func TestNativeMethodsAndManifestEntryPointsAreReported(t *testing.T) {
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { static native int probe(long handle); public static void main(String[] a) {} }`,
	}, "")
	agent := compiled(t, map[string]string{
		"agent/Agent.java": `package agent; public class Agent { public static void premain(String a) throws Exception { Class.forName(a); } }`,
	}, "")
	manifest := "Manifest-Version: 1.0\r\n" +
		"Main-Class: org.springframework.boot.loader.launch.PropertiesLauncher\r\n" +
		"Start-Class: app.Main\r\n" +
		"Class-Path: ext/one.jar ext/a-rather-long-name-that-the-jar-tool-would-wrap-onto-a-s\r\n" +
		" econd-line.jar\r\n" +
		"Launcher-Agent-Class: agent.Agent\r\n\r\n"
	entries := []zipEntry{
		{"META-INF/MANIFEST.MF", []byte(manifest)},
		{"BOOT-INF/classes/app/Main.class", app["app/Main.class"]},
		{"BOOT-INF/lib/agent.jar", zipOf(t, []zipEntry{{"agent/Agent.class", agent["agent/Agent.class"]}})},
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := sweepJar(t, path)
	var got []string
	for _, p := range rep.Primitives {
		got = append(got, p.Class+": "+p.Primitive+" ["+p.Status+"]")
	}
	t.Logf("primitives: %q; kept library classes %v", got, rep.KeptLibrary)
	for _, want := range []string{
		"app/Main: native method [open]",
		"META-INF/MANIFEST.MF: manifest Class-Path: ext/one.jar ext/a-rather-long-name-that-the-jar-tool-would-wrap-onto-a-second-line.jar [open]",
		"META-INF/MANIFEST.MF: manifest Launcher-Agent-Class: agent.Agent [open]",
		"META-INF/MANIFEST.MF: launcher org.springframework.boot.loader.launch.PropertiesLauncher: the class path is set at launch [open]",
	} {
		if !contains(got, want) {
			t.Errorf("not reported: %s", want)
		}
	}
	if !contains(rep.KeptLibrary, "agent/Agent") {
		t.Errorf("the agent class the manifest names is not kept: %v", rep.KeptLibrary)
	}
	if !contains(forNameSites(rep), "agent/Agent") {
		t.Errorf("the agent's own call is not reported")
	}
}

// The cases of the round 10 review: the loader chose one body per
// class and the JVM loaded another.

// bootJarLibs writes a Spring Boot layout with several dependency
// jars, in the order given.
func bootJarLibs(t *testing.T, appClasses map[string][]byte, libs []zipEntry) string {
	t.Helper()
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\n\r\n")}}
	for name, data := range appClasses {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	for _, lib := range libs {
		entries = append(entries, zipEntry{"BOOT-INF/lib/" + lib.name, lib.data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// classDir writes class files under a directory, for use as a compile
// class path.
func classDir(t *testing.T, classes map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range classes {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// body compiles one class whose static method hit loads the class
// named by a system property, so that each body's call is its own
// open site; with call empty the method has no call.
func body(t *testing.T, class, call string) []byte {
	t.Helper()
	pkg, name, _ := strings.Cut(class, "/")
	stmt := ""
	if call != "" {
		stmt = `Class.forName(System.getProperty("` + call + `"));`
	}
	src := `package ` + pkg + `; public class ` + name + ` { public static void hit() throws Exception { ` + stmt + ` } }`
	return compiled(t, map[string]string{class + ".java": src}, "")[class+".class"]
}

// One class in two jars: the earlier jar has it only under
// versions/25, the later has an unversioned body and two versions. A
// JDK 21 loads versions/21 from the later jar; a JDK 25 loads the
// earlier jar's. Every body is swept.
func TestVersionedClassInALaterJarIsSwept(t *testing.T) {
	early := zipOf(t, []zipEntry{
		{"META-INF/MANIFEST.MF", []byte(multiReleaseManifest)},
		{"META-INF/versions/25/sp/Split.class", body(t, "sp/Split", "v25")},
	})
	late := zipOf(t, []zipEntry{
		{"META-INF/MANIFEST.MF", []byte(multiReleaseManifest)},
		{"sp/Split.class", body(t, "sp/Split", "")},
		{"META-INF/versions/17/sp/Split.class", body(t, "sp/Split", "v17")},
		{"META-INF/versions/21/sp/Split.class", body(t, "sp/Split", "v21")},
	})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) throws Exception { sp.Split.hit(); } }`,
	}, classDir(t, map[string][]byte{"sp/Split.class": body(t, "sp/Split", "")}))
	sites := forNameSites(sweepJar(t, bootJarLibs(t, app, []zipEntry{{"early.jar", early}, {"late.jar", late}})))
	t.Logf("Class.forName at %q", sites)
	for _, want := range []string{
		"sp/Split",
		"sp/Split META-INF/versions/21 in late.jar",
		"sp/Split META-INF/versions/17 in late.jar",
	} {
		if !contains(sites, want) {
			t.Errorf("not swept: %s", want)
		}
	}
}

// The JDK was measured loading a class from META-INF/versions/8,
// which its specification excludes. Every version directory is read.
func TestEveryVersionDirectoryIsRead(t *testing.T) {
	lib := zipOf(t, []zipEntry{
		{"META-INF/MANIFEST.MF", []byte(multiReleaseManifest)},
		{"META-INF/versions/8/od/TooOld.class", body(t, "od/TooOld", "a")},
	})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) throws Exception { od.TooOld.hit(); } }`,
	}, classDir(t, map[string][]byte{"od/TooOld.class": body(t, "od/TooOld", "")}))
	rep := sweepJar(t, bootJarLibs(t, app, []zipEntry{{"odd.jar", lib}}))
	if sites := forNameSites(rep); !contains(sites, "od/TooOld") {
		t.Errorf("od/TooOld under versions/8 was not swept: %q; missing %v", sites, rep.Missing)
	}
}

// One class in two jars, neither versioned. Which the launcher loads
// depends on an order the sweep was measured getting wrong (Boot's
// class path index does not decide it). Both bodies are swept.
func TestTheSameClassInTwoJarsIsSweptInBoth(t *testing.T) {
	danger := zipOf(t, []zipEntry{{"ix/IdxBody.class", body(t, "ix/IdxBody", "a")}})
	benign := zipOf(t, []zipEntry{{"ix/IdxBody.class", body(t, "ix/IdxBody", "")}})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) throws Exception { ix.IdxBody.hit(); } }`,
	}, classDir(t, map[string][]byte{"ix/IdxBody.class": body(t, "ix/IdxBody", "")}))
	for _, order := range [][]zipEntry{
		{{"a-danger.jar", danger}, {"b-benign.jar", benign}},
		{{"a-benign.jar", benign}, {"b-danger.jar", danger}},
	} {
		sites := forNameSites(sweepJar(t, bootJarLibs(t, app, order)))
		t.Logf("%s then %s: %q", order[0].name, order[1].name, sites)
		if len(sites) != 1 {
			t.Errorf("%s then %s: want the one call reported once, got %q", order[0].name, order[1].name, sites)
		}
	}
}

// A versioned body may implement an extension interface the
// unversioned one does not. It is the body a newer JVM loads, so the
// class is a participant.
func TestVersionedBodyMakesTheClassAParticipant(t *testing.T) {
	stub := compiled(t, map[string]string{
		"org/springframework/context/ApplicationContextInitializer.java": `package org.springframework.context; public interface ApplicationContextInitializer<C> { void initialize(C context); }`,
	}, "")
	versioned := compiled(t, map[string]string{
		"pk/Kind.java": `package pk; public class Kind implements org.springframework.context.ApplicationContextInitializer<Object> { public void initialize(Object c) {} public static void hit() {} }`,
	}, classDir(t, stub))
	lib := zipOf(t, []zipEntry{
		{"META-INF/MANIFEST.MF", []byte(multiReleaseManifest)},
		{"pk/Kind.class", body(t, "pk/Kind", "")},
		{"META-INF/versions/21/pk/Kind.class", versioned["pk/Kind.class"]},
	})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) throws Exception { pk.Kind.hit(); } }`,
	}, classDir(t, map[string][]byte{"pk/Kind.class": body(t, "pk/Kind", "")}))
	rep := sweepJar(t, bootJarLibs(t, app, []zipEntry{{"kind.jar", lib}}))
	found := false
	for _, p := range rep.Participants {
		t.Logf("participant %s %s via %v", p.Class, p.Kind, p.Via)
		if p.Class == "pk/Kind" {
			found = true
			if !contains(p.Via, "org/springframework/context/ApplicationContextInitializer") {
				t.Errorf("pk/Kind is a participant, but not through ApplicationContextInitializer: %v", p.Via)
			}
		}
	}
	if !found {
		t.Error("pk/Kind, whose versioned body implements ApplicationContextInitializer, is not a participant")
	}
}

// The cases of the round 11 review: a dependency class that runs
// because something other than code names it.

// initBody compiles a dependency class whose static initialiser loads
// a class named by a system property, so the call is an open site.
func initBody(t *testing.T, class string) []byte {
	t.Helper()
	pkg, name, _ := strings.Cut(class, "/")
	src := `package ` + pkg + `; public class ` + name + ` { static { try { Class.forName(System.getProperty("x")); } catch (Exception e) {} } }`
	return compiled(t, map[string]string{class + ".java": src}, "")[class+".class"]
}

func TestClassesNamedByResourcesAreKept(t *testing.T) {
	lib := zipOf(t, []zipEntry{
		{"dep/DepLf.class", initBody(t, "dep/DepLf")},
		{"dep/DepCrlf.class", initBody(t, "dep/DepCrlf")},
		{"dep/DepImp.class", initBody(t, "dep/DepImp")},
		{"dep/DepSvc.class", initBody(t, "dep/DepSvc")},
		{"dep/DepComp.class", initBody(t, "dep/DepComp")},
		{"dep/DepXml.class", initBody(t, "dep/DepXml")},
		{"dep/Unnamed.class", initBody(t, "dep/Unnamed")},
		{"META-INF/spring.components", []byte("dep.DepComp=org.springframework.stereotype.Component\ndep.NoComp=org.springframework.stereotype.Component\n")},
	})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) {} }`,
	}, "")
	entries := []zipEntry{
		{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")},
		{"BOOT-INF/classes/app/Main.class", app["app/Main.class"]},
		{"BOOT-INF/classes/META-INF/spring.factories", []byte("# registered below\r\norg.springframework.context.ApplicationContextInitializer=dep.DepLf,\\\r\n  dep.DepCrlf,\\\r\n  dep.NoSuch\r\n")},
		{"BOOT-INF/classes/META-INF/spring/org.springframework.context.ApplicationContextInitializer.imports", []byte("# twice\ndep.DepImp\ndep.DepImp\ndep.MissingImp\n")},
		{"BOOT-INF/classes/META-INF/services/dep.Marker", []byte("# provider\ndep.DepSvc\n")},
		{"BOOT-INF/classes/beans.xml", []byte(`<beans><bean id="x" class="dep.DepXml"/></beans>`)},
		{"BOOT-INF/lib/dep.jar", lib},
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := sweepJar(t, path)
	sites := forNameSites(rep)
	t.Logf("kept %v; Class.forName at %q", rep.KeptLibrary, sites)
	for _, want := range []string{"dep/DepLf", "dep/DepCrlf", "dep/DepImp", "dep/DepSvc", "dep/DepComp", "dep/DepXml"} {
		if !contains(rep.KeptLibrary, want) {
			t.Errorf("%s is named by a resource and not kept", want)
		}
		if !contains(sites, want) {
			t.Errorf("the call in %s's static initialiser is not reported", want)
		}
	}
	if contains(rep.KeptLibrary, "dep/Unnamed") {
		t.Error("dep/Unnamed is named by nothing and is kept")
	}
	for _, p := range rep.Participants {
		if strings.ContainsAny(p.Class, "\\\r ") || p.Class == "" {
			t.Errorf("a participant that is not a class name: %q (the registration file has CRLF line ends and continuations)", p.Class)
		}
	}
}

// An annotation attribute whose default is a class literal: code that
// reads the attribute gets that class and may initialise it.
func TestAnnotationDefaultClassIsKept(t *testing.T) {
	libClasses := compiled(t, map[string]string{
		"ann/AnnHid.java": `package ann; public class AnnHid { static { try { Class.forName(System.getProperty("x")); } catch (Exception e) {} } }`,
	}, "")
	app := compiled(t, map[string]string{
		"app/Gate.java": `package app; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface Gate { Class<?> value() default ann.AnnHid.class; }`,
		"app/Main.java": `package app; @Gate public class Main { public static void main(String[] a) throws Exception { Class.forName(Main.class.getAnnotation(Gate.class).value().getName()); } }`,
	}, classDir(t, libClasses))
	rep := sweepJar(t, bootJar(t, app, "ann.jar", zipOf(t, []zipEntry{{"ann/AnnHid.class", libClasses["ann/AnnHid.class"]}})))
	if !contains(rep.KeptLibrary, "ann/AnnHid") {
		t.Errorf("ann/AnnHid, an annotation attribute's default, is not kept: %v", rep.KeptLibrary)
	}
	if !contains(forNameSites(rep), "ann/AnnHid") {
		t.Error("the call in ann/AnnHid's static initialiser is not reported")
	}
}

// A class file stored under another name, which a class loader of the
// application's own reads as a resource and defines.
func TestClassFileUnderAnotherNameIsSwept(t *testing.T) {
	hid := body(t, "hd/Hid", "x")
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main extends ClassLoader { public static void main(String[] a) throws Exception { byte[] b = Main.class.getResourceAsStream("/Hid.clazz").readAllBytes(); new Main().defineClass("hd.Hid", b, 0, b.length); } }`,
	}, "")
	entries := []zipEntry{
		{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")},
		{"BOOT-INF/classes/app/Main.class", app["app/Main.class"]},
		{"BOOT-INF/classes/Hid.clazz", hid},
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	if sites := forNameSites(sweepJar(t, path)); !contains(sites, "hd/Hid") {
		t.Errorf("the call in the class stored as Hid.clazz is not reported: %q", sites)
	}
}

// A string constant names a dependency class in the forms code uses
// when it builds a name or a resource path itself: with slashes, as a
// descriptor, as a class-file path, or inside a longer text.
func TestClassNamedByAStringInAnyFormIsKept(t *testing.T) {
	var libEntries []zipEntry
	for _, c := range []string{"fm/Slashed", "fm/Described", "fm/Pathed", "fm/Listed", "fm/Never"} {
		libEntries = append(libEntries, zipEntry{c + ".class", initBody(t, c)})
	}
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) throws Exception {
			String[] names = { "fm/Slashed", "Lfm/Described;", "/fm/Pathed.class", "first=fm.Listed, second=fm.Absent" };
			for (String n : names) System.out.println(n);
		} }`,
	}, "")
	rep := sweepJar(t, bootJar(t, app, "fm.jar", zipOf(t, libEntries)))
	t.Logf("kept %v", rep.KeptLibrary)
	for _, want := range []string{"fm/Slashed", "fm/Described", "fm/Pathed", "fm/Listed"} {
		if !contains(rep.KeptLibrary, want) {
			t.Errorf("%s is named by a string constant and not kept", want)
		}
	}
	if contains(rep.KeptLibrary, "fm/Never") {
		t.Error("fm/Never is named by nothing and is kept")
	}
}

// The cases of the round 12 review: what a class is and refers to
// through its annotations.

// springStubs compiles just enough of the framework's declarations to
// compile test sources against; the stubs are not put in any jar.
func springStubs(t *testing.T) string {
	t.Helper()
	ann := func(pkg, name, body string) (string, string) {
		return strings.ReplaceAll(pkg, ".", "/") + "/" + name + ".java",
			"package " + pkg + "; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface " + name + " { " + body + " }"
	}
	sources := map[string]string{}
	add := func(path, src string) { sources[path] = src }
	add(ann("org.springframework.context.annotation", "Configuration", "boolean proxyBeanMethods() default true;"))
	add(ann("org.springframework.context.annotation", "Bean", ""))
	add(ann("org.springframework.context.annotation", "ComponentScan", "String[] value() default {};"))
	add(ann("org.springframework.web.bind.annotation", "ControllerAdvice", ""))
	add(ann("org.springframework.data.jpa.repository", "Query", "String value() default \"\"; String countQuery() default \"\";"))
	add(ann("org.springframework.web.bind.annotation", "RequestMapping", "RequestMethod[] method() default {};"))
	add("org/springframework/web/bind/annotation/RequestMethod.java", "package org.springframework.web.bind.annotation; public enum RequestMethod { GET, POST }")
	add("org/springframework/util/StringUtils.java", "package org.springframework.util; public class StringUtils { public static String trimAllWhitespace(String s) { return s; } }")
	add("org/jspecify/annotations/Nullable.java", "package org.jspecify.annotations; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) @Target(ElementType.TYPE_USE) public @interface Nullable { }")
	return classDir(t, compiled(t, sources, ""))
}

func participantsOf(rep *Report) map[string]string {
	out := map[string]string{}
	for _, p := range rep.Participants {
		if p.Kind != "registered" {
			out[p.Class] = p.Kind
		}
	}
	return out
}

func memberListed(rep *Report, member, class string) bool {
	for _, m := range rep.SeamMembers {
		if strings.HasPrefix(m.Member, member) {
			for _, w := range m.Sites {
				if w.Class == class {
					return true
				}
			}
		}
	}
	return false
}

// A class takes part in the framework through an annotation as much
// as through an interface: a configuration class, one made so by an
// annotation of the application's own, a class with factory methods,
// an advice.
func TestParticipantsByAnnotation(t *testing.T) {
	stubs := springStubs(t)
	app := compiled(t, map[string]string{
		"app/Conf.java":   `package app; @org.springframework.context.annotation.Configuration public class Conf { }`,
		"app/MyApp.java":  `package app; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) @org.springframework.context.annotation.Configuration public @interface MyApp { }`,
		"app/Main.java":   `package app; @MyApp public class Main { public static void main(String[] a) {} }`,
		"app/Lite.java":   `package app; public class Lite { @org.springframework.context.annotation.Bean public String title() { return "t"; } }`,
		"app/Advice.java": `package app; @org.springframework.web.bind.annotation.ControllerAdvice public class Advice { }`,
		"app/Plain.java":  `package app; public class Plain { }`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	got := participantsOf(sweepJar(t, path))
	t.Logf("participants %v", got)
	for class, kind := range map[string]string{
		"app/Conf":   "definition-phase",
		"app/Main":   "definition-phase",
		"app/Lite":   "definition-phase",
		"app/Advice": "runtime-extension",
	} {
		if got[class] != kind {
			t.Errorf("%s: participant kind %q, want %q", class, got[class], kind)
		}
	}
	if _, ok := got["app/Plain"]; ok {
		t.Error("app/Plain carries no annotation and is a participant")
	}
}

// @ComponentScan("cookbook") names a package of a dependency jar.
// Spring scans it, registers the configuration class there and calls
// its factory method, which calls the framework.
func TestComponentScannedDependencyPackageIsKept(t *testing.T) {
	stubs := springStubs(t)
	lib := compiled(t, map[string]string{
		"cookbook/Cookbook.java":   `package cookbook; @org.springframework.context.annotation.Configuration public class Cookbook { @org.springframework.context.annotation.Bean public String recipeTitle() { return org.springframework.util.StringUtils.trimAllWhitespace("Spring Soup"); } }`,
		"cookbook/sub/Deeper.java": `package cookbook.sub; public class Deeper { }`,
		"pantry/Unscanned.java":    `package pantry; public class Unscanned { }`,
	}, stubs)
	app := compiled(t, map[string]string{
		"recipe/ScanApp.java": `package recipe; @org.springframework.context.annotation.Configuration @org.springframework.context.annotation.ComponentScan("cookbook") public class ScanApp { public static void main(String[] a) {} }`,
	}, stubs)
	var libEntries []zipEntry
	for name, data := range lib {
		libEntries = append(libEntries, zipEntry{name, data})
	}
	rep := sweepJar(t, bootJar(t, app, "cookbook.jar", zipOf(t, libEntries)))
	t.Logf("kept %v; participants %v", rep.KeptLibrary, participantsOf(rep))
	for _, want := range []string{"cookbook/Cookbook", "cookbook/sub/Deeper"} {
		if !contains(rep.KeptLibrary, want) {
			t.Errorf("%s is in a scanned package and not kept", want)
		}
	}
	if contains(rep.KeptLibrary, "pantry/Unscanned") {
		t.Error("pantry/Unscanned is in no scanned package and is kept")
	}
	if participantsOf(rep)["cookbook/Cookbook"] != "definition-phase" {
		t.Error("cookbook/Cookbook is not a definition-phase participant")
	}
	if !memberListed(rep, "org/springframework/util/StringUtils.trimAllWhitespace", "cookbook/Cookbook") {
		t.Error("the framework call in cookbook/Cookbook is not a seam member")
	}
}

// An annotation is a reference to each element it assigns and to each
// enum constant among its values, and a type-use annotation is a
// reference to its type.
func TestAnnotationElementsAndTypeUsesAreSeamReferences(t *testing.T) {
	stubs := springStubs(t)
	app := compiled(t, map[string]string{
		"app/Repo.java": `package app; import org.springframework.data.jpa.repository.Query; import org.springframework.web.bind.annotation.*;
			public interface Repo {
				@Query(value = "select 1", countQuery = "select count(*)") Object find(String name);
				@RequestMapping(method = RequestMethod.GET) Object list();
			}`,
		"app/TypeUse.java": `package app; import java.util.List; public class TypeUse { public List<@org.jspecify.annotations.Nullable String> titles; }`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := sweepJar(t, path)
	for _, want := range []string{
		"org/springframework/data/jpa/repository/Query.value",
		"org/springframework/data/jpa/repository/Query.countQuery",
		"org/springframework/web/bind/annotation/RequestMapping.method",
		"org/springframework/web/bind/annotation/RequestMethod.GET",
	} {
		if !memberListed(rep, want, "app/Repo") {
			t.Errorf("%s, used in an annotation on app/Repo, is not a seam member", want)
		}
	}
	nullable := false
	for _, st := range rep.SeamTypes {
		nullable = nullable || st.Type == "org/jspecify/annotations/Nullable"
	}
	if !nullable {
		t.Error("org/jspecify/annotations/Nullable, a type-use annotation, is not a seam type")
	}
}

// The application's resources are read whatever their encoding and
// size: a UTF-16 properties file, and one a byte over eight mebibytes.
func TestResourcesAreScannedWhateverTheirEncodingOrSize(t *testing.T) {
	lib := zipOf(t, []zipEntry{
		{"lb/Wide.class", initBody(t, "lb/Wide")},
		{"lb/Large.class", initBody(t, "lb/Large")},
	})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) {} }`,
	}, "")
	utf16 := []byte{0xFF, 0xFE}
	for _, r := range "formatter=lb.Wide\n" {
		utf16 = append(utf16, byte(r), 0)
	}
	const eightMebibytes = 8 << 20
	large := append([]byte("formatter=lb.Large\n# "), bytes.Repeat([]byte{'x'}, eightMebibytes)...)
	entries := []zipEntry{
		{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")},
		{"BOOT-INF/classes/app/Main.class", app["app/Main.class"]},
		{"BOOT-INF/classes/wide.properties", utf16},
		{"BOOT-INF/classes/large.properties", large},
		{"BOOT-INF/lib/lb.jar", lib},
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := sweepJar(t, path)
	for _, want := range []string{"lb/Wide", "lb/Large"} {
		if !contains(rep.KeptLibrary, want) {
			t.Errorf("%s is named by a resource and not kept: %v", want, rep.KeptLibrary)
		}
	}
}

// The cases of the round 13 review.

// scanStubs adds to the framework stubs the declarations the scan and
// callback cases compile against.
func scanStubs(t *testing.T) string {
	t.Helper()
	base := springStubs(t)
	ann := func(pkg, name, body string) (string, string) {
		return strings.ReplaceAll(pkg, ".", "/") + "/" + name + ".java",
			"package " + pkg + "; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface " + name + " { " + body + " }"
	}
	sources := map[string]string{}
	add := func(path, src string) { sources[path] = src }
	add(ann("org.springframework.context.annotation", "ComponentScan", "String[] value() default {}; String[] basePackages() default {}; Class<?>[] basePackageClasses() default {};"))
	add(ann("org.springframework.context.annotation", "Import", "Class<?>[] value();"))
	add(ann("org.springframework.scheduling.annotation", "Scheduled", "String cron() default \"\";"))
	add(ann("org.springframework.scheduling.annotation", "Async", ""))
	add(ann("jakarta.annotation", "PostConstruct", ""))
	add(ann("org.springframework.boot.context.properties", "ConfigurationProperties", "String prefix() default \"\";"))
	add(ann("org.springframework.stereotype", "Repository", ""))
	extra := compiled(t, sources, "")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(base)); err != nil {
		t.Fatal(err)
	}
	for name, data := range extra {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// pantryJar is a dependency with a configuration class whose factory
// method calls the framework, and a marker class beside it.
func pantryJar(t *testing.T, stubs string) []byte {
	t.Helper()
	lib := compiled(t, map[string]string{
		"pantry/Tag.java": `package pantry; public interface Tag { }`,
		"pantry/Pan.java": `package pantry; @org.springframework.context.annotation.Configuration public class Pan { @org.springframework.context.annotation.Bean public String dish() { return org.springframework.util.StringUtils.trimAllWhitespace("Pine Apple"); } }`,
	}, stubs)
	var entries []zipEntry
	for name, data := range lib {
		entries = append(entries, zipEntry{name, data})
	}
	return zipOf(t, entries)
}

// @ComponentScan(basePackageClasses = pantry.Tag.class): the package
// of the marker class is scanned.
func TestScanByMarkerClassKeepsThePackage(t *testing.T) {
	stubs := scanStubs(t)
	lib := pantryJar(t, stubs)
	libDir := t.TempDir()
	os.WriteFile(filepath.Join(libDir, "pantry.jar"), lib, 0o644)
	app := compiled(t, map[string]string{
		"entry/Start.java": `package entry; @org.springframework.context.annotation.Configuration @org.springframework.context.annotation.ComponentScan(basePackageClasses = pantry.Tag.class) public class Start { }`,
	}, stubs+string(os.PathListSeparator)+filepath.Join(libDir, "pantry.jar"))
	rep := sweepJar(t, bootJar(t, app, "pantry.jar", lib))
	if !contains(rep.KeptLibrary, "pantry/Pan") {
		t.Errorf("pantry/Pan is in the marker class's package and not kept: %v", rep.KeptLibrary)
	}
	if !memberListed(rep, "org/springframework/util/StringUtils.trimAllWhitespace", "pantry/Pan") {
		t.Error("the framework call in pantry/Pan is not a seam member")
	}
}

// @ComponentScan(basePackages = "${review.scan}"): the package comes
// from configuration. The scan is an open primitive whatever the
// archive says; when a resource of the application or the
// placeholder's default gives the value, the package is kept too.
func TestScanByPlaceholder(t *testing.T) {
	stubs := scanStubs(t)
	lib := pantryJar(t, stubs)
	scanApp := func(placeholder string) map[string][]byte {
		return compiled(t, map[string]string{
			"entry/Start.java": `package entry; @org.springframework.context.annotation.Configuration @org.springframework.context.annotation.ComponentScan(basePackages = "` + placeholder + `") public class Start { }`,
		}, stubs)
	}
	openScan := func(rep *Report) bool {
		for _, p := range rep.Primitives {
			if p.Class == "entry/Start" && p.Category == "component-scan" && p.Status == StatusOpen {
				return true
			}
		}
		return false
	}

	// The value is given only when the service is started.
	rep := sweepJar(t, bootJar(t, scanApp("${review.scan}"), "pantry.jar", lib))
	if !openScan(rep) {
		t.Error("a scan of packages named by configuration is not an open primitive")
	}

	// The placeholder's default names the package.
	rep = sweepJar(t, bootJar(t, scanApp("${review.scan:pantry}"), "pantry.jar", lib))
	if !openScan(rep) || !contains(rep.KeptLibrary, "pantry/Pan") {
		t.Errorf("default value: open scan %v, kept %v", openScan(rep), rep.KeptLibrary)
	}

	// A resource of the application gives the value.
	app := scanApp("${review.scan}")
	entries := []zipEntry{
		{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")},
		{"BOOT-INF/classes/entry/Start.class", app["entry/Start.class"]},
		{"BOOT-INF/classes/application.properties", []byte("server.port=8080\nreview.scan = pantry\n")},
		{"BOOT-INF/lib/pantry.jar", lib},
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	rep = sweepJar(t, path)
	if !openScan(rep) || !contains(rep.KeptLibrary, "pantry/Pan") {
		t.Errorf("packaged property: open scan %v, kept %v", openScan(rep), rep.KeptLibrary)
	}
}

// Spring treats a class as a configuration source for a factory
// method its superclass declares, for a default method of an
// interface it implements, and for an import declared on either.
func TestInheritedConfigurationMakesAParticipant(t *testing.T) {
	stubs := scanStubs(t)
	app := compiled(t, map[string]string{
		"role/Parent.java":      `package role; public class Parent { @org.springframework.context.annotation.Bean public String inheritedDish() { return "parent"; } }`,
		"role/Child.java":       `package role; public class Child extends Parent { }`,
		"role/Contract.java":    `package role; public interface Contract { @org.springframework.context.annotation.Bean default String interfaceDish() { return "interface"; } }`,
		"role/Implementor.java": `package role; public class Implementor implements Contract { }`,
		"role/Imported.java":    `package role; public class Imported { }`,
		"role/Enabled.java":     `package role; @org.springframework.context.annotation.Import(Imported.class) public interface Enabled { }`,
		"role/Impl.java":        `package role; public class Impl implements Enabled { }`,
		"role/Plain.java":       `package role; public class Plain { }`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	got := participantsOf(sweepJar(t, path))
	t.Logf("participants %v", got)
	for _, class := range []string{"role/Parent", "role/Child", "role/Contract", "role/Implementor", "role/Enabled", "role/Impl"} {
		if got[class] != "definition-phase" {
			t.Errorf("%s: participant kind %q, want definition-phase", class, got[class])
		}
	}
	if _, ok := got["role/Plain"]; ok {
		t.Error("role/Plain inherits nothing and is a participant")
	}
}

// Hosts of callbacks the framework installs from an annotation, a
// configuration-properties class, and a class of two kinds at once.
func TestAnnotatedCallbackHostsAreParticipants(t *testing.T) {
	stubs := scanStubs(t)
	app := compiled(t, map[string]string{
		"job/CouponJob.java":   `package job; public class CouponJob { @org.springframework.scheduling.annotation.Scheduled(cron = "0 0 * * * *") public void check() {} }`,
		"job/Notify.java":      `package job; public class Notify { @org.springframework.scheduling.annotation.Async public void send() {} }`,
		"job/TaskService.java": `package job; public class TaskService { @jakarta.annotation.PostConstruct private void init() {} }`,
		"job/Props.java":       `package job; @org.springframework.boot.context.properties.ConfigurationProperties(prefix = "shop") public class Props { }`,
		"job/Both.java":        `package job; @org.springframework.context.annotation.Configuration public class Both { @org.springframework.scheduling.annotation.Scheduled public void tick() {} }`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := sweepJar(t, path)
	got := participantsOf(rep)
	t.Logf("participants %v", got)
	for class, kind := range map[string]string{
		"job/CouponJob":   "annotated-callback",
		"job/Notify":      "annotated-callback",
		"job/TaskService": "annotated-callback",
		"job/Props":       "definition-phase",
		"job/Both":        "definition-phase",
	} {
		if got[class] != kind {
			t.Errorf("%s: participant kind %q, want %q", class, got[class], kind)
		}
	}
	for _, p := range rep.Participants {
		if p.Class == "job/Both" && !(contains(p.Kinds, "definition-phase") && contains(p.Kinds, "annotated-callback")) {
			t.Errorf("job/Both is a configuration class and a scheduled host; kinds %v", p.Kinds)
		}
	}
}

// An annotation on the module descriptor is read by reflection like
// any other; its type is a seam type.
func TestModuleDescriptorAnnotationIsASeamType(t *testing.T) {
	run := func(args ...string) {
		t.Helper()
		if msg, err := child.Command(javac(t), args...).CombinedOutput(); err != nil {
			t.Fatalf("javac %v: %v\n%s", args, err, msg)
		}
	}
	// The annotation in a module of its own, so that the application's
	// module descriptor can name it.
	annSrc, annOut := t.TempDir(), filepath.Join(t.TempDir(), "org.jspecify")
	writeSources(t, annSrc, map[string]string{
		"module-info.java":                         `module org.jspecify { exports org.jspecify.annotations; }`,
		"org/jspecify/annotations/NullMarked.java": `package org.jspecify.annotations; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) @Target({ElementType.MODULE, ElementType.TYPE}) public @interface NullMarked { }`,
	})
	run("-d", annOut, "--release", "17", filepath.Join(annSrc, "module-info.java"), filepath.Join(annSrc, "org", "jspecify", "annotations", "NullMarked.java"))

	src, out := t.TempDir(), t.TempDir()
	writeSources(t, src, map[string]string{
		"module-info.java":  `@org.jspecify.annotations.NullMarked module review.position { requires org.jspecify; }`,
		"modular/Main.java": `package modular; public class Main { public static void main(String[] a) {} }`,
	})
	run("-d", out, "--release", "17", "--module-path", filepath.Dir(annOut), filepath.Join(src, "module-info.java"), filepath.Join(src, "modular", "Main.java"))

	rep := sweepJar(t, out)
	found := false
	for _, st := range rep.SeamTypes {
		found = found || st.Type == "org/jspecify/annotations/NullMarked"
	}
	if !found {
		t.Error("org/jspecify/annotations/NullMarked, on the module descriptor, is not a seam type")
	}
}

// A dependency jar no kept code leads to is listed, not swept.
func TestUnreferencedLibraryIsListed(t *testing.T) {
	lib := zipOf(t, []zipEntry{{"drv/Driver.class", initBody(t, "drv/Driver")}})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) {} }`,
	}, "")
	rep := sweepJar(t, bootJar(t, app, "driver.jar", lib))
	if len(rep.UnreferencedLibraries) != 1 || rep.UnreferencedLibraries[0].Jar != "driver.jar" || rep.UnreferencedLibraries[0].Classes != 1 {
		t.Errorf("unreferenced libraries %+v, want driver.jar with one class", rep.UnreferencedLibraries)
	}
	if len(forNameSites(rep)) != 0 {
		t.Error("a library no kept code leads to was swept")
	}
}

// The cases of the round 14 review.

// A scan string is read as the framework reads it: a placeholder may
// be part of a name, and one string may list several packages.
func TestScanStringIsReadAsAListOfPackages(t *testing.T) {
	stubs := scanStubs(t)
	lib := pantryJar(t, stubs)
	for _, value := range []string{"pan${review.tail:try}", "unused,pantry", "unused; pantry.**"} {
		app := compiled(t, map[string]string{
			"entry/Start.java": `package entry; @org.springframework.context.annotation.Configuration @org.springframework.context.annotation.ComponentScan("` + value + `") public class Start { }`,
		}, stubs)
		rep := sweepJar(t, bootJar(t, app, "pantry.jar", lib))
		if !contains(rep.KeptLibrary, "pantry/Pan") {
			t.Errorf("@ComponentScan(%q): pantry/Pan is not kept: %v", value, rep.KeptLibrary)
		}
		if !memberListed(rep, "org/springframework/util/StringUtils.trimAllWhitespace", "pantry/Pan") {
			t.Errorf("@ComponentScan(%q): the framework call in pantry/Pan is not a seam member", value)
		}
	}
	// A word of an ordinary annotation string on a class that does not
	// scan is not a package to keep.
	app := compiled(t, map[string]string{
		"entry/Repo.java": `package entry; public interface Repo { @org.springframework.data.jpa.repository.Query("select pantry from Larder pantry") Object find(); }`,
	}, stubs)
	if rep := sweepJar(t, bootJar(t, app, "pantry.jar", lib)); contains(rep.KeptLibrary, "pantry/Pan") {
		t.Error("a word in a query on a class that does not scan kept a dependency package")
	}
}

// Start-up roles measured on eladmin and mall-admin.
func TestMoreStartupRolesAreParticipants(t *testing.T) {
	stubs := scanStubs(t)
	ann := func(pkg, name, body string) (string, string) {
		return strings.ReplaceAll(pkg, ".", "/") + "/" + name + ".java",
			"package " + pkg + "; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface " + name + " { " + body + " }"
	}
	more := map[string]string{}
	add := func(path, src string) { more[path] = src }
	add(ann("jakarta.websocket.server", "ServerEndpoint", "String value();"))
	add(ann("jakarta.websocket", "OnOpen", ""))
	add(ann("org.springframework.beans.factory.annotation", "Value", "String value();"))
	add(ann("org.springframework.beans.factory.annotation", "Autowired", ""))
	add(ann("jakarta.persistence", "EntityListeners", "Class<?>[] value();"))
	add(ann("jakarta.persistence", "MappedSuperclass", ""))
	add("org/springframework/boot/web/embedded/tomcat/TomcatConnectorCustomizer.java", "package org.springframework.boot.web.embedded.tomcat; public interface TomcatConnectorCustomizer { void customize(Object connector); }")
	add("org/springframework/security/web/access/intercept/FilterInvocationSecurityMetadataSource.java", "package org.springframework.security.web.access.intercept; public interface FilterInvocationSecurityMetadataSource { }")
	moreDir := classDir(t, compiled(t, more, ""))
	cp := stubs + string(os.PathListSeparator) + moreDir
	app := compiled(t, map[string]string{
		"ws/Socket.java":     `package ws; @jakarta.websocket.server.ServerEndpoint("/ws") public class Socket { @jakarta.websocket.OnOpen public void open() {} }`,
		"ws/Rsa.java":        `package ws; public class Rsa { public static String key; @org.springframework.beans.factory.annotation.Value("${rsa.key}") public void setKey(String k) { key = k; } }`,
		"ws/Built.java":      `package ws; public class Built { @org.springframework.beans.factory.annotation.Autowired public Built(String s) {} }`,
		"ws/Customizer.java": `package ws; @org.springframework.context.annotation.Configuration public class Customizer implements org.springframework.boot.web.embedded.tomcat.TomcatConnectorCustomizer { public void customize(Object c) {} }`,
		"ws/Base.java":       `package ws; @jakarta.persistence.MappedSuperclass @jakarta.persistence.EntityListeners(Object.class) public class Base { }`,
		"ws/Order.java":      `package ws; public class Order extends Base { }`,
		"ws/Source.java":     `package ws; public class Source implements org.springframework.security.web.access.intercept.FilterInvocationSecurityMetadataSource { @jakarta.annotation.PostConstruct public void load() {} }`,
	}, cp)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := sweepJar(t, path)
	by := map[string]Participant{}
	for _, p := range rep.Participants {
		by[p.Class] = p
		t.Logf("%s: kind %s, kinds %v, via %v", p.Class, p.Kind, p.Kinds, p.Via)
	}
	has := func(class, kind string) bool {
		p, ok := by[class]
		return ok && (p.Kind == kind || contains(p.Kinds, kind))
	}
	for class, kind := range map[string]string{
		"ws/Socket": "runtime-extension",
		"ws/Rsa":    "annotated-callback",
		"ws/Base":   "definition-phase",
		"ws/Order":  "annotated-callback",
	} {
		if !has(class, kind) {
			t.Errorf("%s is not a participant of kind %s", class, kind)
		}
	}
	if _, ok := by["ws/Built"]; ok {
		t.Error("ws/Built only has an annotated constructor, which is ordinary instantiation, and is a participant")
	}
	// A framework interface the catalogue does not classify is named
	// beside whatever other kinds the class has.
	for class, iface := range map[string]string{
		"ws/Customizer": "org/springframework/boot/web/embedded/tomcat/TomcatConnectorCustomizer",
		"ws/Source":     "org/springframework/security/web/access/intercept/FilterInvocationSecurityMetadataSource",
	} {
		p := by[class]
		if !contains(p.Via, iface) || !has(class, "unclassified") {
			t.Errorf("%s: kinds %v via %v: want the unclassified extension through %s kept beside its other kinds", class, append([]string{p.Kind}, p.Kinds...), p.Via, iface)
		}
	}
	if !has("ws/Customizer", "definition-phase") || !has("ws/Source", "annotated-callback") {
		t.Error("the other kinds of ws/Customizer or ws/Source were lost")
	}
}

// The cases of the round 15 review, and the default-deny rules that
// answer its recommendation.

// More forms of a packaged scan, each resolved by Spring from the
// archive alone: a nested placeholder default, a package pattern, a
// repeated annotation, and a value among many packaged candidates.
func TestScanFormsResolvedFromTheArchive(t *testing.T) {
	stubs := scanStubs(t)
	more := classDir(t, compiled(t, map[string]string{
		"org/springframework/context/annotation/ComponentScan.java":  `package org.springframework.context.annotation; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) @Repeatable(ComponentScans.class) public @interface ComponentScan { String[] value() default {}; String[] basePackages() default {}; Class<?>[] basePackageClasses() default {}; }`,
		"org/springframework/context/annotation/ComponentScans.java": `package org.springframework.context.annotation; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface ComponentScans { ComponentScan[] value(); }`,
	}, ""))
	cp := more + string(os.PathListSeparator) + stubs
	lib := pantryJar(t, stubs)
	keptPan := func(annotations string, resources map[string]string) bool {
		t.Helper()
		app := compiled(t, map[string]string{
			"entry/Start.java": `package entry; import org.springframework.context.annotation.*; @Configuration ` + annotations + ` public class Start { }`,
		}, cp)
		entries := []zipEntry{
			{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")},
			{"BOOT-INF/classes/entry/Start.class", app["entry/Start.class"]},
			{"BOOT-INF/lib/pantry.jar", lib},
		}
		for name, text := range resources {
			entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, []byte(text)})
		}
		path := filepath.Join(t.TempDir(), "app.jar")
		if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
			t.Fatal(err)
		}
		rep := sweepJar(t, path)
		return contains(rep.KeptLibrary, "pantry/Pan") && memberListed(rep, "org/springframework/util/StringUtils.trimAllWhitespace", "pantry/Pan")
	}
	if !keptPan(`@ComponentScan("pan${review.outer:${review.tail:try}}")`, nil) {
		t.Error("a nested placeholder default was not resolved")
	}
	if !keptPan(`@ComponentScan("pa?try")`, nil) || !keptPan(`@ComponentScan("p*y")`, nil) {
		t.Error("a package pattern was not matched")
	}
	if !keptPan(`@ComponentScan("unused") @ComponentScan("ignored,pantry")`, nil) {
		t.Error("a repeated @ComponentScan was not read")
	}
	many := map[string]string{"zz.properties": "review.tail=try\n"}
	for i := 0; i < 80; i++ {
		many[fmt.Sprintf("a%02d.properties", i)] = fmt.Sprintf("review.tail=other%d\n", i)
	}
	if !keptPan(`@ComponentScan("pan${review.tail}")`, many) {
		t.Error("a packaged value among many candidates was not tried")
	}
}

// A factory method declares a lifecycle callback on the class it
// produces: by name, or by Spring's inference of close and shutdown.
func TestFactoryProductWithLifecycleMethodIsAParticipant(t *testing.T) {
	stubs := classDir(t, compiled(t, map[string]string{
		"org/springframework/context/annotation/Bean.java":          `package org.springframework.context.annotation; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface Bean { String initMethod() default ""; String destroyMethod() default "(inferred)"; }`,
		"org/springframework/context/annotation/Configuration.java": `package org.springframework.context.annotation; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface Configuration { }`,
	}, ""))
	app := compiled(t, map[string]string{
		"mode/Mode.java":       `package mode; public interface Mode { }`,
		"mode/Standalone.java": `package mode; public class Standalone implements Mode { public void shutdown() {} }`,
		"mode/Publisher.java":  `package mode; public class Publisher { public void close() {} }`,
		"mode/Quiet.java":      `package mode; public class Quiet { public void close() {} }`,
		"mode/Inert.java":      `package mode; public class Inert { public void stop() {} }`,
		"mode/Config.java": `package mode; import org.springframework.context.annotation.*; @Configuration public class Config {
			@Bean(destroyMethod = "shutdown") public Mode mode() { return new Standalone(); }
			@Bean public Publisher publisher() { return new Publisher(); }
			@Bean(destroyMethod = "") public Quiet quiet() { return new Quiet(); }
			@Bean public Inert inert() { return new Inert(); }
		}`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	got := participantsOf(sweepJar(t, path))
	t.Logf("participants %v", got)
	for _, class := range []string{"mode/Standalone", "mode/Publisher"} {
		if got[class] != "lifecycle" {
			t.Errorf("%s: participant kind %q, want lifecycle", class, got[class])
		}
	}
	for _, class := range []string{"mode/Quiet", "mode/Inert"} {
		if _, ok := got[class]; ok {
			t.Errorf("%s has no method the container calls and is a participant", class)
		}
	}
}

// Default-deny for annotations: a framework annotation the catalogue
// neither classifies nor lists as ordinary makes its class an
// unclassified participant, and the three web callbacks a controller
// may declare beside its routes are callbacks.
func TestUnknownFrameworkAnnotationMakesAnUnclassifiedParticipant(t *testing.T) {
	ann := func(pkg, name, target string) (string, string) {
		return strings.ReplaceAll(pkg, ".", "/") + "/" + name + ".java",
			"package " + pkg + "; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) " + target + " public @interface " + name + " { }"
	}
	sources := map[string]string{}
	add := func(path, src string) { sources[path] = src }
	add(ann("org.springframework.stereotype", "Controller", ""))
	add(ann("org.springframework.web.bind.annotation", "GetMapping", ""))
	add(ann("org.springframework.web.bind.annotation", "InitBinder", ""))
	add(ann("org.springframework.web.bind.annotation", "ModelAttribute", ""))
	add(ann("org.springframework.web.bind.annotation", "ExceptionHandler", ""))
	add(ann("org.springframework.experimental", "Enchanted", ""))
	add(ann("org.springframework.experimental", "Summoned", ""))
	stubs := classDir(t, compiled(t, sources, ""))
	app := compiled(t, map[string]string{
		"web/Routes.java":   `package web; @org.springframework.stereotype.Controller public class Routes { @org.springframework.web.bind.annotation.GetMapping public String list() { return ""; } }`,
		"web/Local.java":    `package web; import org.springframework.web.bind.annotation.*; @org.springframework.stereotype.Controller public class Local { @InitBinder public void configure() {} @ModelAttribute public String label() { return ""; } @ExceptionHandler public String handled() { return ""; } public String show(@ModelAttribute String form) { return form; } }`,
		"web/Param.java":    `package web; import org.springframework.web.bind.annotation.*; @org.springframework.stereotype.Controller public class Param { @GetMapping public String show(@ModelAttribute String form) { return form; } }`,
		"web/OnClass.java":  `package web; @org.springframework.experimental.Enchanted public class OnClass { }`,
		"web/OnMethod.java": `package web; public class OnMethod { @org.springframework.experimental.Summoned public void rise() {} }`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	got := participantsOf(sweepJar(t, path))
	t.Logf("participants %v", got)
	for class, kind := range map[string]string{
		"web/Local":    "annotated-callback",
		"web/OnClass":  "unclassified",
		"web/OnMethod": "unclassified",
	} {
		if got[class] != kind {
			t.Errorf("%s: participant kind %q, want %q", class, got[class], kind)
		}
	}
	for _, class := range []string{"web/Routes", "web/Param"} {
		if _, ok := got[class]; ok {
			t.Errorf("%s has only ordinary annotations and is a participant (%s)", class, got[class])
		}
	}
}

// What Spring was seen to register is reconciled with what the static
// rules kept: a dependency class a scan found, which no rule reached,
// is kept and listed as witnessed only; a class a framework's own
// factory made is not.
func TestWitnessedBeansAreReconciled(t *testing.T) {
	stubs := scanStubs(t)
	lib := compiled(t, map[string]string{
		"found/Scanned.java": `package found; @org.springframework.context.annotation.Configuration public class Scanned { @org.springframework.context.annotation.Bean public String dish() { return org.springframework.util.StringUtils.trimAllWhitespace("a b"); } }`,
		"found/Driver.java":  `package found; public class Driver { static { try { Class.forName(System.getProperty("x")); } catch (Exception e) {} } }`,
	}, stubs)
	var libEntries []zipEntry
	for name, data := range lib {
		libEntries = append(libEntries, zipEntry{name, data})
	}
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) {} }`,
	}, "")
	jar := bootJar(t, app, "found.jar", zipOf(t, libEntries))

	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := appjar.Load(jar, nil)
	if err != nil {
		t.Fatal(err)
	}
	if static := Run(loaded, cat, model); len(static.KeptLibrary) != 0 || len(static.WitnessedOnly) != 0 {
		t.Fatalf("without facts: kept %v, witnessed only %v", static.KeptLibrary, static.WitnessedOnly)
	}
	rep := RunWitnessed(loaded, cat, model, []Witnessed{
		{Config: "default", Bean: "scanned", Type: "found/Scanned"},
		{Config: "default", Bean: "driver", Type: "found/Driver", FactoryType: "org/springframework/boot/autoconfigure/SomeAutoConfiguration"},
		{Config: "default", Bean: "main", Type: "app/Main"},
	})
	if !contains(rep.KeptLibrary, "found/Scanned") || contains(rep.KeptLibrary, "found/Driver") {
		t.Errorf("kept %v: want found/Scanned and not found/Driver", rep.KeptLibrary)
	}
	if len(rep.WitnessedOnly) != 1 || rep.WitnessedOnly[0].Class != "found/Scanned" || !contains(rep.WitnessedOnly[0].Beans, "default:scanned") {
		t.Errorf("witnessed only %+v", rep.WitnessedOnly)
	}
	if !memberListed(rep, "org/springframework/util/StringUtils.trimAllWhitespace", "found/Scanned") {
		t.Error("the framework call in the witnessed class is not a seam member")
	}
	if participantsOf(rep)["found/Scanned"] != "definition-phase" {
		t.Error("the witnessed configuration class is not a participant")
	}
}

// The cases of the round 16 review.

// Annotations the first list of ordinary annotations wrongly exempted:
// each makes the framework register or weave something for its class.
func TestAnnotationsRound16FoundWronglyOrdinary(t *testing.T) {
	ann := func(pkg, name string) (string, string) {
		return strings.ReplaceAll(pkg, ".", "/") + "/" + name + ".java",
			"package " + pkg + "; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface " + name + " { }"
	}
	sources := map[string]string{}
	add := func(path, src string) { sources[path] = src }
	add(ann("org.apache.ibatis.annotations", "Mapper"))
	add(ann("org.springframework.data.repository", "RepositoryDefinition"))
	add(ann("org.springframework.boot.jackson", "JsonComponent"))
	add(ann("org.springframework.stereotype", "Repository"))
	add(ann("org.springframework.stereotype", "Service"))
	add(ann("org.springframework.web.context.annotation", "RequestScope"))
	stubs := classDir(t, compiled(t, sources, ""))
	app := compiled(t, map[string]string{
		"dao/OnlyMapper.java": `package dao; @org.apache.ibatis.annotations.Mapper public interface OnlyMapper { int answer(); }`,
		"dao/Rows.java":       `package dao; @org.springframework.data.repository.RepositoryDefinition public interface Rows { long count(); }`,
		"dao/Codec.java":      `package dao; @org.springframework.boot.jackson.JsonComponent public class Codec { }`,
		"dao/Store.java":      `package dao; @org.springframework.stereotype.Repository public class Store { }`,
		"dao/Ticket.java":     `package dao; @org.springframework.web.context.annotation.RequestScope public class Ticket { }`,
		"dao/Plain.java":      `package dao; @org.springframework.stereotype.Service public class Plain { }`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	got := participantsOf(sweepJar(t, path))
	t.Logf("participants %v", got)
	for class, kind := range map[string]string{
		"dao/OnlyMapper": "data-repository",
		"dao/Rows":       "data-repository",
		"dao/Codec":      "runtime-extension",
		"dao/Store":      "annotated-callback",
		"dao/Ticket":     "definition-phase",
	} {
		if got[class] != kind {
			t.Errorf("%s: participant kind %q, want %q", class, got[class], kind)
		}
	}
	if _, ok := got["dao/Plain"]; ok {
		t.Error("dao/Plain carries only a stereotype and is a participant")
	}
}

// Three more scan forms Spring resolves from the archive: a double
// wildcard that matches no segment, a package name outside ASCII, and
// a value written with a properties escape.
func TestScanFormsRound16(t *testing.T) {
	stubs := scanStubs(t)
	libFor := func(pkg string) []byte {
		path := strings.ReplaceAll(pkg, ".", "/")
		lib := compiled(t, map[string]string{
			path + "/Pan.java": `package ` + pkg + `; @org.springframework.context.annotation.Configuration public class Pan { @org.springframework.context.annotation.Bean public String dish() { return org.springframework.util.StringUtils.trimAllWhitespace("a b"); } }`,
		}, stubs)
		var entries []zipEntry
		for name, data := range lib {
			entries = append(entries, zipEntry{name, data})
		}
		return zipOf(t, entries)
	}
	kept := func(scan, class string, lib []byte, resources map[string]string) bool {
		t.Helper()
		app := compiled(t, map[string]string{
			"entry/Start.java": `package entry; @org.springframework.context.annotation.Configuration @org.springframework.context.annotation.ComponentScan("` + scan + `") public class Start { }`,
		}, stubs)
		entries := []zipEntry{
			{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")},
			{"BOOT-INF/classes/entry/Start.class", app["entry/Start.class"]},
			{"BOOT-INF/lib/lib.jar", lib},
		}
		for name, text := range resources {
			entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, []byte(text)})
		}
		path := filepath.Join(t.TempDir(), "app.jar")
		if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
			t.Fatal(err)
		}
		return contains(sweepJar(t, path).KeptLibrary, class)
	}
	if !kept("shelf.**.pantry", "shelf/pantry/Pan", libFor("shelf.pantry"), nil) {
		t.Error("shelf.**.pantry did not match shelf.pantry (no segment between)")
	}
	if !kept("shelf.**.pantry", "shelf/deep/pantry/Pan", libFor("shelf.deep.pantry"), nil) {
		t.Error("shelf.**.pantry did not match shelf.deep.pantry")
	}
	if !kept("épicerie", "épicerie/Pan", libFor("épicerie"), nil) {
		t.Error("a package name outside ASCII was not read")
	}
	if !kept("${review.scan}", "pantry/Pan", libFor("pantry"), map[string]string{"scan.properties": "review.scan=pan\\u0074ry\n"}) {
		t.Error("a properties escape in a packaged value was not decoded")
	}
	// The reviewer's bound-15 archive selects the last of 32,768
	// possible packages. The scan must retain its factory even if
	// the expansion budget is exhausted inside another property.
	var scan, first, last strings.Builder
	scan.WriteString("p")
	for i := range 15 {
		fmt.Fprintf(&scan, "${key%02d}", i)
		fmt.Fprintf(&first, "key%02d=a\n", i)
		fmt.Fprintf(&last, "key%02d=b\n", i)
	}
	pkg := "p" + strings.Repeat("b", 15)
	lib := libFor(pkg)
	props := map[string]string{"a.properties": first.String(), "z.properties": last.String()}
	for _, pattern := range []string{scan.String(), "${missing:" + scan.String() + "}"} {
		if !kept(pattern, pkg+"/Pan", lib, props) {
			t.Errorf("lost the selected package beyond the expansion limit for %s", pattern)
		}
	}
}

// A factory method's product may be built elsewhere and only returned
// by the method: every kept class that is of the declared type and
// has the callback is a candidate.
func TestLifecycleProductBuiltElsewhere(t *testing.T) {
	stubs := classDir(t, compiled(t, map[string]string{
		"org/springframework/context/annotation/Bean.java":          `package org.springframework.context.annotation; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface Bean { String initMethod() default ""; String destroyMethod() default "(inferred)"; }`,
		"org/springframework/context/annotation/Configuration.java": `package org.springframework.context.annotation; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface Configuration { }`,
	}, ""))
	app := compiled(t, map[string]string{
		"life/Valve.java":  `package life; public interface Valve { }`,
		"life/Actual.java": `package life; public class Actual implements Valve { public void warm() {} public void cool() {} }`,
		"life/Maker.java":  `package life; public class Maker { static Valve make() { return new Actual(); } }`,
		"life/Boot.java": `package life; import org.springframework.context.annotation.*; @Configuration public class Boot {
			@Bean(initMethod = "warm", destroyMethod = "cool") public Valve valve() { return Maker.make(); }
		}`,
	}, stubs)
	entries := []zipEntry{{"META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\r\n\r\n")}}
	for name, data := range app {
		entries = append(entries, zipEntry{"BOOT-INF/classes/" + name, data})
	}
	path := filepath.Join(t.TempDir(), "app.jar")
	if err := os.WriteFile(path, zipOf(t, entries), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := participantsOf(sweepJar(t, path)); got["life/Actual"] != "lifecycle" {
		t.Errorf("life/Actual, returned by a factory through a helper, is not a lifecycle participant: %v", got)
	}
}

// Reconciliation keeps a FactoryBean with its product. A framework
// factory's product is swept if its class was explicitly supplied.
func TestWitnessedFactoryBeanAndFrameworkMade(t *testing.T) {
	lib := zipOf(t, []zipEntry{
		{"hidden/Product.class", initBody(t, "hidden/Product")},
		{"hidden/Maker.class", initBody(t, "hidden/Maker")},
		{"hidden/Made.class", initBody(t, "hidden/Made")},
	})
	app := compiled(t, map[string]string{
		"app/Main.java": `package app; public class Main { public static void main(String[] a) {} }`,
	}, "")
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := appjar.Load(bootJar(t, app, "hidden.jar", lib), nil)
	if err != nil {
		t.Fatal(err)
	}
	rep := RunWitnessed(loaded, cat, model, []Witnessed{
		{Config: "default", Bean: "product", Type: "hidden/Product", DefinitionClass: "hidden/Maker"},
		{Config: "default", Bean: "made", Type: "hidden/Made", FactoryType: "org/springframework/beans/factory/support/DefaultListableBeanFactory"},
	})
	for _, want := range []string{"hidden/Product", "hidden/Maker"} {
		if !contains(rep.KeptLibrary, want) {
			t.Errorf("%s is not kept: %v", want, rep.KeptLibrary)
		}
	}
	if contains(rep.KeptLibrary, "hidden/Made") {
		t.Error("hidden/Made, made by a framework factory, was swept")
	}
	if len(rep.WitnessedFrameworkMade) != 1 || rep.WitnessedFrameworkMade[0].Class != "hidden/Made" {
		t.Errorf("witnessed framework-made %+v, want hidden/Made listed", rep.WitnessedFrameworkMade)
	}
	// The same factory can instead be given the class by a registrar.
	// The recorded Class argument belongs to the product, never to
	// every bean supplied by this factory.
	picked := Witnessed{Config: "explicit", Bean: "made", Type: "hidden/Made",
		FactoryType: "org/springframework/beans/factory/support/DefaultListableBeanFactory", ProductClassArgument: true}
	rep = RunWitnessed(loaded, cat, model, []Witnessed{picked})
	if !contains(rep.KeptLibrary, picked.Type) || len(rep.WitnessedFrameworkMade) != 0 ||
		len(rep.WitnessedOnly) != 1 || rep.WitnessedOnly[0].Class != picked.Type {
		t.Errorf("explicit factory target: kept %v, witnessed only %v, framework made %v", rep.KeptLibrary, rep.WitnessedOnly, rep.WitnessedFrameworkMade)
	}
}
