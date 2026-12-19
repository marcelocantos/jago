// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/jdk"
)

// tinyProject is a real one-class application: a jar, its source, and a
// compile class path of one jar and one class directory. javac can
// compile it, with no Gradle and no Spring.
func tinyProject(t *testing.T) (*Manifest, string) {
	t.Helper()
	dir := t.TempDir()
	put(t, filepath.Join(dir, "src", "shop", "Order.java"), "package shop; public class Order {}")
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	classes := filepath.Join(dir, "classes")
	if out, err := child.Command(javac, "-d", classes, filepath.Join(dir, "src", "shop", "Order.java")).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	class, err := os.ReadFile(filepath.Join(classes, "shop", "Order.class"))
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "app.jar"), zipped(t, "shop/Order.class", string(class)))
	put(t, filepath.Join(dir, "lib", "dep.jar"), zipped(t, "META-INF/MANIFEST.MF", "Manifest-Version: 1.0\n\n"))
	put(t, filepath.Join(dir, "extra", "note.txt"), "one")
	put(t, filepath.Join(dir, "classpath.txt"), filepath.Join(dir, "lib", "dep.jar")+"\n"+filepath.Join(dir, "extra")+"\n")
	return &Manifest{Name: "shop", GoModule: "example.com/shop", Jar: "app.jar", ClasspathFile: "classpath.txt",
		SourceRoots: []string{"src"}, Decisions: "decisions.yaml", Output: "out", ReferenceConfigs: []ReferenceConfig{{Name: "default"}},
		Release: "17", dir: dir}, dir
}

// zipped is a zip of one entry, as a string.
func zipped(t *testing.T, name, body string) string {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, err := w.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte(body))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestIdentityInputsAreUnchangedThroughConversion: javac reads its
// inputs long after the identity is computed. If any of them is not
// then what was hashed, the conversion stops and names it (🎯T25
// review).
func TestIdentityInputsAreUnchangedThroughConversion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, want string
		change     func(t *testing.T, dir string)
	}{
		{"nothing changes", "", func(*testing.T, string) {}},
		{"a class-path jar is replaced", "linked.jar", func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, "lib", "dep.jar"), zipped(t, "other.txt", "two"))
		}},
		{"a class directory gains a file", "added.txt", func(t *testing.T, dir string) { put(t, filepath.Join(dir, "extra", "added.txt"), "two") }},
		{"the class-path list is rewritten", "classpath.txt", func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, "classpath.txt"), filepath.Join(dir, "lib", "linked.jar")+"\n")
		}},
		{"a source is added", "Line.java", func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, "src", "shop", "Line.java"), "package shop; public class Line {}")
		}},
		{"a source is edited", "Order.java", func(t *testing.T, dir string) {
			put(t, filepath.Join(dir, "src", "shop", "Order.java"), "package shop; public class Order { int n; }")
		}},
		// Changed and put back is not unchanged: javac may have read the
		// other bytes.
		{"a jar is rewritten with its own bytes", "linked.jar", func(t *testing.T, dir string) {
			p := filepath.Join(dir, "lib", "dep.jar")
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			put(t, p, string(data))
		}},
		{"a linked jar is pointed elsewhere and back", "linked.jar", func(t *testing.T, dir string) {
			link := filepath.Join(dir, "lib", "linked.jar")
			for _, target := range []string{"other.jar", "dep.jar"} {
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(dir, "lib", target), link); err != nil {
					t.Fatal(err)
				}
			}
		}},
		{"the application jar is replaced", "app.jar", func(t *testing.T, dir string) { put(t, filepath.Join(dir, "app.jar"), zipped(t, "x", "y")) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each case has a project of its own, and most of its time
			// is javac.
			t.Parallel()
			m, dir := tinyProject(t)
			if err := os.Symlink(filepath.Join(dir, "lib", "dep.jar"), filepath.Join(dir, "lib", "linked.jar")); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(dir, "classpath.txt"), filepath.Join(dir, "lib", "linked.jar")+"\n"+filepath.Join(dir, "extra")+"\n")
			st, err := newState(m, "test")
			if err != nil {
				t.Fatal(err)
			}
			tc.change(t, dir)
			_, err = frontEnd(st, filepath.Join(dir, "out.work"))
			switch {
			case tc.want == "" && err != nil:
				t.Fatal(err)
			case tc.want != "" && err == nil:
				t.Fatalf("converted with inputs that are not what identity %s was computed from", st.identity)
			case tc.want != "" && !strings.Contains(err.Error(), tc.want):
				t.Fatalf("error %q does not name %q", err, tc.want)
			}
		})
	}
}

// TestIdentityRefusesUnknownJavacInputs: javac_args can hand javac files
// the identity never sees. What jago does not know is refused by name
// (🎯T25 review).
func TestIdentityRefusesUnknownJavacInputs(t *testing.T) {
	for _, args := range [][]string{
		{"-processorpath", "/opt/processors.jar"}, {"--processor-path=/opt/processors.jar"},
		{"--module-path", "/opt/mods"}, {"-sourcepath", "/opt/src"}, {"--patch-module", "java.base=/opt/p"},
		{"-bootclasspath", "/opt/rt.jar"}, {"-cp", "/opt/a.jar"}, {"-J-javaagent:/opt/agent.jar"},
		{"-Xplugin:Other"}, {"@/opt/options"}, {"/opt/Extra.java"}, {"-d", "/opt/out"},
		{"-Ashop.template=templates/a.txt"}, {"-Ashop.template=/opt/nowhere/a.txt"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			m, _ := identityProject(t)
			m.JavacArgs = args
			id, err := Identity(m, "test", &decisions.File{})
			if err == nil {
				t.Fatalf("identity %s with javac arguments %q", id, args)
			}
			if !strings.Contains(err.Error(), args[0]) {
				t.Errorf("error %q does not name %q", err, args[0])
			}
		})
	}
	// The variables javac and its JVM read by themselves.
	for _, name := range []string{"JDK_JAVAC_OPTIONS", "JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "-Dshop=1")
			m, _ := identityProject(t)
			if _, err := Identity(m, "test", &decisions.File{}); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("got %v", err)
			}
		})
	}
	t.Run("ordinary options", func(t *testing.T) {
		m, _ := identityProject(t)
		m.JavacArgs = []string{"-parameters", "-g", "--enable-preview", "-Xlint:all", "-Amapstruct.defaultComponentModel=spring", "-Xmaxerrs", "20"}
		identityOf(t, m)
	})
}

// TestIdentityHashesFilesJavacReads: the files javac reads without the
// manifest listing them move the identity (🎯T25 review).
func TestIdentityHashesFilesJavacReads(t *testing.T) {
	t.Parallel()
	m, dir := identityProject(t)
	options := filepath.Join(t.TempDir(), "metadata")
	option := filepath.Join(options, "META-INF", "additional-spring-configuration-metadata.json")
	put(t, option, "one")
	m.JavacArgs = []string{"-Aorg.springframework.boot.configurationprocessor.additionalMetadataLocations=" + options}
	front := filepath.Join(dir, "lib", "front.jar")
	put(t, front, zipped(t, "META-INF/MANIFEST.MF", "Manifest-Version: 1.0\r\nClass-Path: hidden.jar absent.ja\r\n r\r\n\r\n"))
	put(t, filepath.Join(dir, "lib", "hidden.jar"), zipped(t, "a", "one"))
	put(t, filepath.Join(dir, "classpath.txt"), front+"\n")
	m.SourceRoots = []string{"project/src"}
	put(t, filepath.Join(dir, "project", "src", "shop", "Order.java"), "package shop; class Order {}")

	last := identityOf(t, m)
	changed := func(what string) {
		t.Helper()
		id := identityOf(t, m)
		if id == last {
			t.Errorf("%s left the identity unchanged", what)
		}
		last = id
	}
	put(t, option, "two")
	changed("a file a processor option names")
	put(t, filepath.Join(dir, "lib", "hidden.jar"), zipped(t, "a", "two"))
	changed("a jar a class-path jar's manifest names")
	put(t, filepath.Join(dir, "lib", "absent.jar"), zipped(t, "a", "b"))
	changed("a manifest-named jar arriving, over a continuation line")
	put(t, filepath.Join(dir, "project", "lombok.config"), "lombok.accessors.chain=true\n")
	changed("a lombok.config above a source root")

	put(t, filepath.Join(dir, "project", "lombok.config"), "import ../elsewhere.config\n")
	if _, err := Identity(m, "test", &decisions.File{}); err == nil || !strings.Contains(err.Error(), "lombok.config") {
		t.Errorf("a lombok.config that imports another file: %v", err)
	}
}

// TestIdentityCoversImportedConfiguration: a reference configuration can
// name configuration files the identity does not hash; such a build is
// refused, naming the file (🎯T25 review).
func TestIdentityCoversImportedConfiguration(t *testing.T) {
	t.Parallel()
	m, dir := tinyProject(t)
	outside := filepath.Join(t.TempDir(), "outside.properties")
	put(t, outside, "server.port=1\n")
	m.Facts = "facts"
	m.ReferenceConfigs[0].Args = []string{"--spring.config.additional-location=file:" + outside}
	st, err := newState(m, "test")
	if err != nil {
		t.Fatal(err)
	}
	_, err = loadReferences(st, filepath.Join(dir, "out.work"))
	if err == nil || !strings.Contains(err.Error(), outside) || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("got %v", err)
	}
}
