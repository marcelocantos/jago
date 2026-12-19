// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

// greetingTemplate is a GreetingService whose operation (GET /greeting)
// reaches each kind of code a fingerprint might miss: a field
// initialiser, a superclass method, a constant two calls deep, a string
// concatenation recipe (invokedynamic), a resource read by name, and an
// annotation value on the handler; %USE% changes how the injected
// greeting is used. Each %X% is changed alone between two variants.
const greetingTemplate = `package seed.service;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;
import seed.config.Punctuation;

%COMMENT%
@Service
public class GreetingService extends BaseGreeter {
    private final String greeting;
    private final Punctuation punctuation;
    private final StringBuilder kind = new StringBuilder("%FIELD%");

    public GreetingService(@Value("${seed.greeting:Hi}") String greeting, Punctuation punctuation) {
        this.greeting = greeting;
        this.punctuation = punctuation;
    }

    public String greet(String name) {
        return greeting%USE% + ", " + name + punctuation.mark() + kind + suffix() + Helper.first() + ("x" + name.length() + "%CONCAT%") + Loader.read();
    }
}

class BaseGreeter {
    protected String suffix() { return "%SUPER%"; }
}

class Helper {
    static String first() { return second(); }
    static String second() { return "%DEEP%"; }
}

class Loader {
    static String read() {
        try (var in = GreetingService.class.getResourceAsStream("greeting.txt")) {
            return in == null ? "" : new String(in.readAllBytes());
        } catch (Exception e) {
            return "";
        }
    }
}
`

const controllerTemplate = `package seed.web;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import seed.service.GreetingService;

@RestController
public class GreetingController {
    private final GreetingService service;

    public GreetingController(GreetingService service) {
        this.service = service;
    }

    @GetMapping("/greeting")
    public Greeting greeting(@RequestParam(defaultValue = "%ANN%") String name) {
        return new Greeting(service.greet(name));
    }
}
`

// variantJar compiles the templates with the given substitutions
// against the seed's class path and writes a copy of the seed jar with
// the classes (and the resource) replaced.
func variantJar(t *testing.T, name string, subst map[string]string, resource string) string {
	t.Helper()
	home, err := java21()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(seed.dir, "variants", name)
	src := filepath.Join(dir, "src")
	out := filepath.Join(dir, "classes")
	fill := func(tmpl string) string {
		for _, k := range []string{"COMMENT", "FIELD", "CONCAT", "SUPER", "DEEP", "ANN", "USE"} {
			v, ok := subst[k]
			if !ok {
				v = map[string]string{"COMMENT": "", "ANN": "world"}[k]
				if v == "" && k != "COMMENT" && k != "USE" {
					v = "a"
				}
			}
			tmpl = strings.ReplaceAll(tmpl, "%"+k+"%", v)
		}
		return tmpl
	}
	files := map[string]string{
		"seed/service/GreetingService.java": fill(greetingTemplate),
		"seed/web/GreetingController.java":  fill(controllerTemplate),
	}
	var paths []string
	for rel, body := range files {
		p := filepath.Join(src, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	base := filepath.Join(seed.dir, "build", "classes", "java", "main")
	cpData, err := os.ReadFile(seed.cp)
	if err != nil {
		t.Fatal(err)
	}
	cp := base + string(os.PathListSeparator) + strings.Join(strings.Fields(string(cpData)), string(os.PathListSeparator))
	os.MkdirAll(out, 0o755)
	args := append([]string{"--release", "17", "-parameters", "-cp", cp, "-d", out}, paths...)
	if data, err := child.Command(filepath.Join(home, "bin", "javac"), args...).CombinedOutput(); err != nil {
		t.Fatalf("javac %s: %v\n%s", name, err, data)
	}
	// The jar: every entry of the seed's, with the variant's classes and
	// the resource in place of (or beside) the originals.
	replace := map[string][]byte{"BOOT-INF/classes/seed/service/greeting.txt": []byte(resource)}
	filepath.WalkDir(out, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(out, p)
			data, _ := os.ReadFile(p)
			replace["BOOT-INF/classes/"+filepath.ToSlash(rel)] = data
		}
		return nil
	})
	zr, err := zip.OpenReader(seed.jar)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		if _, ok := replace[f.Name]; ok {
			continue
		}
		// Stored entries (nested jars) are copied as they are.
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method, Modified: f.Modified})
		if err != nil {
			t.Fatal(err)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(w, r)
		r.Close()
	}
	for _, n := range sortedKeys(replace) {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate})
		w.Write(replace[n])
	}
	zw.Close()
	jar := filepath.Join(dir, "seedapp-1.0.jar")
	if err := os.WriteFile(jar, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return jar
}

// What a decision's fingerprint covers (finding
// F-fingerprint-ignores-concat-recipe and the brief's list): each pair
// of variants differs in one thing; the fingerprint of GET /greeting
// must change for the code it covers and is documented not to change
// for the rest (internal/gen/DECISIONS.md G18).
func TestT9FingerprintCoverage(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fp := func(name string, subst map[string]string, resource string) string {
		jar := variantJar(t, name, subst, resource)
		m, _ := manifest(t, jar, "")
		st, err := MakePlan(m, "test")
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range st.Plan.Operations {
			if op.Name == "GET /greeting" {
				return op.Fingerprint
			}
		}
		t.Fatalf("%s: no GET /greeting", name)
		return ""
	}
	base := fp("base", nil, "one")
	for _, c := range []struct {
		name    string
		subst   map[string]string
		res     string
		changes bool
	}{
		{"field-initialiser", map[string]string{"FIELD": "b"}, "one", true},
		{"superclass-method", map[string]string{"SUPER": "b"}, "one", true},
		{"constant-two-calls-deep", map[string]string{"DEEP": "b"}, "one", true},
		{"concatenation-recipe", map[string]string{"CONCAT": "b"}, "one", true},
		{"annotation-value", map[string]string{"ANN": "earth"}, "one", true},
		{"comment-above-class", map[string]string{"COMMENT": "// a comment\n// over two lines"}, "one", false},
		// Any change to the application's own resources voids an
		// operation's decisions (second review, finding 4; G18).
		{"resource-content", nil, "two", true},
	} {
		got := fp(c.name, c.subst, c.res)
		if (got != base) != c.changes {
			t.Errorf("%s: fingerprint changed=%v, want %v", c.name, got != base, c.changes)
		}
	}
}

// TestT9KeyDecisionCoversTheCodeThatUsesTheValue: a constrain
// decision's fingerprint covers the closure of every converted
// operation whose wiring reads its key, so a change to how the value is
// used voids it (second review, finding 4). The review changed the
// constructor assignment of the injected value; this changes its use
// in another method (greet), and checks that a resource change, which
// voids operation decisions, leaves the key's fingerprint alone.
func TestT9KeyDecisionCoversTheCodeThatUsesTheValue(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	keyFP := func(name string, subst map[string]string, resource string) string {
		jar := variantJar(t, name, subst, resource)
		m, _ := manifest(t, jar, decisionsFile(`  - id: key:seed.greeting
    kind: constrain
    fingerprint: x
    answer: {allowed: [Hi]}
    by: build_test
    reason: probe
`))
		// The variants change no bean: the seed's facts, re-stamped
		// with the variant jar's digest, are its facts.
		var facts map[string]any
		data, _ := os.ReadFile(filepath.Join(seed.facts, "default.json"))
		json.Unmarshal(data, &facts)
		jarSum, err := fileSum(jar)
		if err != nil {
			t.Fatal(err)
		}
		facts["jar_sha256"] = jarSum
		m.Facts = t.TempDir()
		data, _ = json.Marshal(facts)
		os.WriteFile(filepath.Join(m.Facts, "default.json"), data, 0o644)
		_, err = Build(m, &Options{Version: "test", NoCheck: true, Provisional: true})
		var qe *QuestionsError
		if !errors.As(err, &qe) {
			t.Fatalf("%s: want open questions, got %v", name, err)
		}
		q := questionByID(qe.Questions, "key:seed.greeting")
		if q == nil {
			t.Fatalf("%s: no question for key:seed.greeting", name)
		}
		return q.Fingerprint
	}
	base := keyFP("key-base", nil, "one")
	if keyFP("key-use", map[string]string{"USE": ".toUpperCase()"}, "one") == base {
		t.Error("a change to how the injected value is used left the key decision's fingerprint unchanged")
	}
	if keyFP("key-resource", nil, "two") != base {
		t.Error("a resource change changed the key decision's fingerprint")
	}
}
