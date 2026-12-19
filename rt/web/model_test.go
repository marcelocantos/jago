// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/web"
)

// The model files of this pack (packs/models/spring-web.yaml,
// jackson.yaml, validation.yaml) are held to two things here, on each
// Spring line the fixtures are recorded for:
//
//   - every type and member they name exists in the real libraries
//     (by reflection, in a JVM), on at least one line;
//   - a probe class that uses every member with a Go template
//     (testdata/modelprobe) translates without a diagnostic, and the Go
//     the translator emits compiles against rt/web and rt/java.
//
// The libraries are the jars Gradle downloaded for the recorder
// (~/.gradle/caches); without them, or without a JDK, the tests skip.

var modelPacks = map[string]bool{"spring-web": true, "jackson": true, "validation": true}

// line is one Spring line: the artifacts of its class path.
type line struct {
	name      string
	artifacts [][3]string // group, artifact, version
}

var lines = []line{
	{"spring-6.2", [][3]string{
		{"org.springframework", "spring-web", "6.2.19"}, {"org.springframework", "spring-webmvc", "6.2.19"},
		{"org.springframework", "spring-core", "6.2.19"}, {"org.springframework", "spring-beans", "6.2.19"},
		{"org.springframework", "spring-context", "6.2.19"}, {"org.springframework", "spring-jcl", "6.2.19"},
		{"jakarta.validation", "jakarta.validation-api", "3.0.2"}, {"org.apache.tomcat.embed", "tomcat-embed-core", "10.1.55"},
		{"com.fasterxml.jackson.core", "jackson-annotations", "2.21"}, {"com.fasterxml.jackson.core", "jackson-databind", "2.21.4"},
		{"com.fasterxml.jackson.core", "jackson-core", "2.21.4"},
	}},
	{"spring-7.0", [][3]string{
		{"org.springframework", "spring-web", "7.0.3"}, {"org.springframework", "spring-webmvc", "7.0.3"},
		{"org.springframework", "spring-core", "7.0.3"}, {"org.springframework", "spring-beans", "7.0.3"},
		{"org.springframework", "spring-context", "7.0.3"}, {"commons-logging", "commons-logging", "1.3.5"},
		{"org.jspecify", "jspecify", "1.0.0"},
		{"jakarta.validation", "jakarta.validation-api", "3.1.1"}, {"org.apache.tomcat.embed", "tomcat-embed-core", "11.0.15"},
		{"com.fasterxml.jackson.core", "jackson-annotations", "2.20"}, {"tools.jackson.core", "jackson-databind", "3.0.4"},
		{"tools.jackson.core", "jackson-core", "3.0.4"},
	}},
}

// classpath finds a line's jars in the Gradle cache.
func classpath(t *testing.T, l line) []string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	var cp []string
	for _, a := range l.artifacts {
		pattern := filepath.Join(home, ".gradle/caches/modules-2/files-2.1", a[0], a[1], a[2]+"*", "*", a[1]+"-"+a[2]+"*.jar")
		found, _ := filepath.Glob(pattern)
		var jars []string
		for _, f := range found {
			if !strings.Contains(f, "-sources") && !strings.Contains(f, "-javadoc") {
				jars = append(jars, f)
			}
		}
		if len(jars) == 0 {
			t.Skipf("%s: %s:%s:%s is not in the Gradle cache (build the recorder: cv web-recorder)", l.name, a[0], a[1], a[2])
		}
		sort.Strings(jars)
		cp = append(cp, jars[0])
	}
	return cp
}

// checker reports, for "class<TAB>member" lines on standard input, the
// classes and members that do not exist on its class path.
const checker = `
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.ArrayDeque;
import java.util.Deque;
import java.util.HashSet;
import java.util.Set;

public class ModelCheck {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in));
        String line;
        while ((line = in.readLine()) != null) {
            String[] parts = line.split("\t", -1);
            Class<?> c;
            try {
                c = Class.forName(parts[0].replace('/', '.'), false, ModelCheck.class.getClassLoader());
            } catch (Throwable t) {
                System.out.println(parts[0] + "\t");
                continue;
            }
            if (parts.length > 1 && !parts[1].isEmpty() && !has(c, parts[1])) {
                System.out.println(parts[0] + "\t" + parts[1]);
            }
        }
    }

    static boolean has(Class<?> c, String key) {
        int paren = key.indexOf('(');
        String name = paren < 0 ? key : key.substring(0, paren);
        String desc = paren < 0 ? null : key.substring(paren);
        if (name.equals("<init>")) {
            for (Constructor<?> k : c.getDeclaredConstructors()) {
                if (MethodType.methodType(void.class, k.getParameterTypes()).toMethodDescriptorString().equals(desc)) {
                    return true;
                }
            }
            return false;
        }
        Set<Class<?>> seen = new HashSet<>();
        Deque<Class<?>> todo = new ArrayDeque<>();
        todo.add(c);
        if (c.isInterface()) {
            todo.add(Object.class);
        }
        while (!todo.isEmpty()) {
            Class<?> k = todo.poll();
            if (k == null || !seen.add(k)) {
                continue;
            }
            for (Method m : k.getDeclaredMethods()) {
                if (m.getName().equals(name) && (desc == null
                        || MethodType.methodType(m.getReturnType(), m.getParameterTypes()).toMethodDescriptorString().equals(desc))) {
                    return true;
                }
            }
            if (desc == null) {
                for (Field f : k.getDeclaredFields()) {
                    if (f.getName().equals(name)) {
                        return true;
                    }
                }
            }
            if (k.getSuperclass() != null) {
                todo.add(k.getSuperclass());
            }
            for (Class<?> i : k.getInterfaces()) {
                todo.add(i);
            }
        }
        return false;
    }
}
`

type modelEntry struct{ class, member string }

// entries are the types and members of this pack's model files.
func entries(t *testing.T) (*packs.Model, []modelEntry) {
	t.Helper()
	m, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var out []modelEntry
	for name, mt := range m.Types {
		if !modelPacks[m.Pack[name]] {
			continue
		}
		out = append(out, modelEntry{name, ""})
		for key := range mt.Members {
			out = append(out, modelEntry{name, strings.TrimPrefix(key, "lambda:")})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].class+"\t"+out[i].member < out[j].class+"\t"+out[j].member })
	return m, out
}

// missing runs the checker on a class path.
func missing(t *testing.T, cp []string, in []modelEntry) map[modelEntry]bool {
	t.Helper()
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Skipf("needs a JDK: %v", err)
	}
	java, _ := jdk.Tool("java")
	dir := t.TempDir()
	src := filepath.Join(dir, "ModelCheck.java")
	if err := os.WriteFile(src, []byte(checker), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := child.Command(javac, "-d", dir, src).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	var stdin bytes.Buffer
	for _, e := range in {
		fmt.Fprintf(&stdin, "%s\t%s\n", e.class, e.member)
	}
	cmd := child.Command(java, "-cp", strings.Join(append([]string{dir}, cp...), string(os.PathListSeparator)), "ModelCheck")
	cmd.Stdin = &stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ModelCheck: %v\n%s", err, stderr.String())
	}
	gone := map[modelEntry]bool{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l == "" {
			continue
		}
		class, member, _ := strings.Cut(l, "\t")
		gone[modelEntry{class, member}] = true
	}
	return gone
}

// absent are the model entries whose library is not on the test's class
// path: the OpenAPI annotations, which ship in swagger-annotations.
func absent(class string) bool { return strings.HasPrefix(class, "io/swagger/") }

// existence is what each line lacks, computed once.
func existence(t *testing.T) (m *packs.Model, all []modelEntry, gone map[string]map[modelEntry]bool) {
	t.Helper()
	m, all = entries(t)
	gone = map[string]map[modelEntry]bool{}
	for _, l := range lines {
		gone[l.name] = missing(t, classpath(t, l), all)
	}
	return m, all, gone
}

// TestModelNamesRealMembers: an entry must exist on some recorded line.
func TestModelNamesRealMembers(t *testing.T) {
	_, all, gone := existence(t)
	skipped := 0
	for _, e := range all {
		if absent(e.class) {
			skipped++
			continue
		}
		everywhere := true
		for _, l := range lines {
			if !gone[l.name][e] && !gone[l.name][modelEntry{e.class, ""}] {
				everywhere = false
			}
		}
		if everywhere {
			t.Errorf("%s %s exists on no recorded Spring line", e.class, e.member)
		}
	}
	t.Logf("%d entries checked on %d lines; %d OpenAPI annotation types not checked (their jar is not a dependency of the recorder)", len(all)-skipped, len(lines), skipped)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestModelProbe translates the probe on each line and builds the Go.
func TestModelProbe(t *testing.T) {
	if _, err := jdk.Home(); err != nil {
		t.Skipf("the translator's front end needs a JDK for javac: %v", err)
	}
	pm, all, gone := existence(t)
	used := map[string]bool{}        // "owner.name+descriptor" and "owner.name"
	implemented := map[string]bool{} // "interface.name"
	for _, l := range lines {
		t.Run(l.name, func(t *testing.T) {
			cp := classpath(t, l)
			work := t.TempDir()
			src := filepath.Join(work, "src", "probe")
			if err := os.MkdirAll(src, 0o755); err != nil {
				t.Fatal(err)
			}
			files, _ := filepath.Glob("testdata/modelprobe/probe/*.java")
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(src, filepath.Base(f)), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// The HttpStatus constants this line has.
			var statuses []string
			for _, e := range all {
				if e.class == "org/springframework/http/HttpStatus" && e.member != "" && !strings.Contains(e.member, "(") && !gone[l.name][e] {
					statuses = append(statuses, "HttpStatus."+e.member)
				}
			}
			constants := "package probe;\n\nimport org.springframework.http.HttpStatus;\n\n" +
				"/** Every HttpStatus constant the model declares and this Spring line has. */\n" +
				"@SuppressWarnings(\"deprecation\")\npublic class Statuses {\n    static HttpStatus[] all() {\n        return new HttpStatus[] {" +
				strings.Join(statuses, ", ") + "};\n    }\n}\n"
			if err := os.WriteFile(filepath.Join(src, "Statuses.java"), []byte(constants), 0o644); err != nil {
				t.Fatal(err)
			}

			trees := filepath.Join(work, "trees")
			sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{filepath.Join(work, "src")}, Classpath: cp, OutDir: trees, WorkDir: filepath.Join(work, "javac"), Release: "17"})
			if err != nil {
				t.Fatal(err)
			}
			if len(sum.Unresolved) > 0 {
				t.Fatalf("javac left %d expressions unresolved: %v", len(sum.Unresolved), sum.Unresolved)
			}
			units, err := frontend.Load(trees)
			if err != nil {
				t.Fatal(err)
			}
			app, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
			if err != nil {
				t.Fatal(err)
			}
			m := model.Build(app, units)
			var classes []string
			for _, n := range m.Names {
				if strings.HasPrefix(n, "probe/") && m.Classes[n].Tree != nil {
					classes = append(classes, n)
				}
			}
			args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Classes: classes}
			res, err := translate.Translate(args)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range res.Diagnostics {
				t.Errorf("translate: %s", d)
			}
			if len(res.Diagnostics) > 0 {
				return
			}
			diags, err := translate.CheckBuild(args, res, repoRoot(t), work)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range diags {
				t.Errorf("go build: %s", d)
			}
			// What the probe referred to, for the coverage check.
			for _, n := range classes {
				entry := app.Classes[n]
				if entry == nil {
					continue
				}
				for _, iface := range entry.Class.Interfaces {
					for _, meth := range entry.Class.Methods {
						implemented[iface+"."+meth.Name] = true
					}
				}
				for _, meth := range entry.Class.Methods {
					if meth.Code == nil {
						continue
					}
					for _, ref := range meth.Code.Refs {
						if ref.Member.Owner != "" {
							used[ref.Member.Owner+"."+ref.Member.Name+ref.Member.Descriptor] = true
							used[ref.Member.Owner+"."+ref.Member.Name] = true
						}
					}
				}
			}
		})
	}
	if t.Failed() {
		return
	}
	// Every member with a template is used by the probe on some line.
	for _, e := range all {
		if e.member == "" {
			continue
		}
		name, _, _ := strings.Cut(e.member, "(")
		if !used[e.class+"."+e.member] && !implemented[e.class+"."+name] {
			t.Errorf("the probe does not use %s %s: add a use to testdata/modelprobe", e.class, e.member)
		}
	}
}

// TestConvertersAreChecked: the dump's message converters are checked
// against the ones the pack models, by name; every recorded profile
// that lists them has only modelled ones.
func TestConvertersAreChecked(t *testing.T) {
	files, _ := filepath.Glob("testdata/fixtures/boot-*/*/witness-mvc.json")
	listed := 0
	for _, f := range files {
		d, err := web.LoadMVCDump(f)
		if err != nil {
			t.Fatal(err)
		}
		if d.MessageConverters != nil {
			listed++
		}
		// converters and problemnegc are recorded with -Pconverters, which
		// installs the YAML and JAXB converters. Every other recorded
		// application has the modelled ones.
		err = d.ConverterRefusal()
		if strings.Contains(f, "/converters/") || strings.Contains(f, "/problemnegc/") {
			if err == nil {
				t.Errorf("%s: the YAML and JAXB converters should be refused by name", f)
			}
		} else if err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if listed != len(files) {
		t.Errorf("%d of %d recorded dumps list the message converters", listed, len(files))
	}
	// A dump with no inventory is refused: absence of evidence is not evidence.
	if err := (&web.MVCDump{}).ConverterRefusal(); err == nil || !strings.Contains(err.Error(), "does not list") {
		t.Errorf("a dump without the inventory should be refused: %v", err)
	}
	for _, class := range []string{
		"org.springframework.http.converter.xml.MappingJackson2XmlHttpMessageConverter",
		"org.springframework.http.converter.xml.Jaxb2RootElementHttpMessageConverter",
		"org.springframework.http.converter.xml.SourceHttpMessageConverter",
		"org.springframework.http.converter.json.GsonHttpMessageConverter",
	} {
		d := &web.MVCDump{MessageConverters: []web.MVCConverter{{Class: "org.springframework.http.converter.StringHttpMessageConverter"}, {Class: class, MediaTypes: []string{"application/xml"}}}}
		if err := d.ConverterRefusal(); err == nil || !strings.Contains(err.Error(), class) {
			t.Errorf("%s should be refused by name: %v", class, err)
		}
	}
}
