// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/packs"
)

// javac returns the Java compiler, or fails the test: the seeded jar
// is compiled from source so that what the sweep reads is real javac
// output.
func javac(t *testing.T) string {
	t.Helper()
	if home := os.Getenv("JAVA_HOME"); home != "" {
		return filepath.Join(home, "bin", "javac")
	}
	if out, err := child.Command("/usr/libexec/java_home", "-v", "21").Output(); err == nil {
		return filepath.Join(strings.TrimSpace(string(out)), "bin", "javac")
	}
	p, err := exec.LookPath("javac")
	if err != nil {
		t.Fatal("javac not found: set JAVA_HOME")
	}
	return p
}

func compile(t *testing.T, srcDir, outDir string, classpath string) {
	t.Helper()
	var srcs []string
	filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".java") {
			srcs = append(srcs, p)
		}
		return err
	})
	args := []string{"-d", outDir, "-g", "--release", "17"}
	if classpath != "" {
		args = append(args, "-cp", classpath)
	}
	out, err := child.Command(javac(t), append(args, srcs...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
}

func zipDir(t *testing.T, w *zip.Writer, dir, prefix string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		f, err := w.Create(prefix + filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// seededJar builds a Boot-layout jar from testdata/seeded.
func seededJar(t *testing.T) string {
	t.Helper()
	return jarOf(t, "testdata/seeded/app")
}

// jarOf builds a Boot-layout jar from the application sources in
// appDir, compiled against testdata/seeded/stubs.
func jarOf(t *testing.T, appDir string) string {
	t.Helper()
	tmp := t.TempDir()
	stubs := filepath.Join(tmp, "stubs")
	app := filepath.Join(tmp, "app")
	compile(t, "testdata/seeded/stubs", stubs, "")
	compile(t, appDir, app, stubs)

	var lib bytes.Buffer
	lw := zip.NewWriter(&lib)
	zipDir(t, lw, stubs, "")
	if err := lw.Close(); err != nil {
		t.Fatal(err)
	}
	var jar bytes.Buffer
	jw := zip.NewWriter(&jar)
	zipDir(t, jw, app, "BOOT-INF/classes/")
	f, err := jw.CreateHeader(&zip.FileHeader{Name: "BOOT-INF/lib/spring-stubs.jar", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	f.Write(lib.Bytes())
	if err := jw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tmp, "seeded.jar")
	if err := os.WriteFile(path, jar.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, jar string, model *packs.Model) *Report {
	t.Helper()
	app, err := appjar.Load(jar, nil)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return Run(app, cat, model)
}

func TestSeededSitesAreReported(t *testing.T) {
	jar := seededJar(t)
	// A model that covers Assert and the annotations but not
	// StringUtils, so the test shows both sides of the match.
	model := &packs.Model{
		Types: map[string]packs.ModelType{
			"org/springframework/util/Assert":                    {Members: map[string]packs.ModelMember{"notNull": {}}},
			"org/springframework/stereotype/Service":             {AllMembers: true},
			"org/springframework/context/annotation/Conditional": {AllMembers: true},
		},
		Pack: map[string]string{
			"org/springframework/util/Assert":                    "test",
			"org/springframework/stereotype/Service":             "test",
			"org/springframework/context/annotation/Conditional": "test",
		},
	}
	rep := run(t, jar, model)

	prim := map[string]Primitive{}
	for _, p := range rep.Primitives {
		prim[p.Member+" "+p.Primitive] = p
	}
	check := func(key, status, value string) {
		t.Helper()
		p, ok := prim[key]
		if !ok {
			t.Errorf("primitive %q not reported; have %v", key, rep.Primitives)
			return
		}
		if p.Status != status || p.Value != value {
			t.Errorf("primitive %q: status %q value %q, want %q %q", key, p.Status, p.Value, status, value)
		}
	}
	check("load(Ljava/lang/String;)Ljava/lang/Object; java/lang/Class.forName", StatusOpen, "")
	check("load(Ljava/lang/String;)Ljava/lang/Object; java/lang/Class.getDeclaredConstructor", StatusOpen, "")
	check("load(Ljava/lang/String;)Ljava/lang/Object; java/lang/reflect/Constructor.newInstance", StatusOpen, "")
	check("fixed()Ljava/lang/Class; java/lang/Class.forName", StatusStatic, "java.util.ArrayList")
	check("heldInLocal()Ljava/lang/Class; java/lang/Class.forName", StatusStatic, "java.util.ArrayList")
	check("fieldsOfLocal()[Ljava/lang/reflect/Field; java/lang/Class.getDeclaredFields", StatusStatic, "java/util/ArrayList")
	check("heldAcrossBranch(Z)Ljava/lang/Class; java/lang/Class.forName", StatusOpen, "")
	check("either(Z)Ljava/lang/Class; java/lang/Class.forName", StatusOpen, "")
	// Found by the T4 review (docs/reviews/T4-review.md).
	check("withLoader(Ljava/lang/ClassLoader;)Ljava/lang/Class; java/lang/Class.forName", StatusOpen, "")
	check("reference()Ljava/util/concurrent/Callable; java/lang/Class.forName (method reference)", StatusOpen, "")
	check("lookup([Ljava/lang/Class;)Ljava/lang/Object; java/lang/Class.getMethod", StatusOpen, "")

	var cond *Participant
	for i := range rep.Participants {
		if rep.Participants[i].Class == "demo/OnFlag" {
			cond = &rep.Participants[i]
		}
	}
	if cond == nil || cond.Kind != "definition-phase" {
		t.Errorf("custom condition demo/OnFlag not reported as a definition-phase participant: %+v", rep.Participants)
	}

	status := map[string]string{}
	for _, m := range rep.SeamMembers {
		status[m.Member] = m.Status
	}
	if got := status["org/springframework/util/StringUtils.hasText(Ljava/lang/String;)Z"]; got != StatusOpen {
		t.Errorf("unmodelled framework call StringUtils.hasText: status %q, want open", got)
	}
	if got := status["org/springframework/util/Assert.notNull(Ljava/lang/Object;Ljava/lang/String;)V"]; got != StatusPack {
		t.Errorf("modelled framework call Assert.notNull: status %q, want pack", got)
	}
	types := map[string]string{}
	for _, st := range rep.SeamTypes {
		types[st.Type] = st.Status
	}
	for name, want := range map[string]string{
		"org/springframework/util/StringUtils":               StatusOpen,
		"org/springframework/context/annotation/Condition":   StatusOpen,
		"org/springframework/context/annotation/Conditional": StatusPack,
		"org/springframework/stereotype/Service":             StatusPack,
		"org/springframework/util/Assert":                    StatusPack,
	} {
		if types[name] != want {
			t.Errorf("seam type %s: status %q, want %q", name, types[name], want)
		}
	}
}

// With no model at all, every framework reference is open: the sweep
// never treats an unknown reference as harmless.
func TestDefaultDeny(t *testing.T) {
	rep := run(t, seededJar(t), &packs.Model{Types: map[string]packs.ModelType{}, Pack: map[string]string{}})
	if len(rep.SeamTypes) == 0 || len(rep.SeamMembers) == 0 {
		t.Fatal("no seam reported")
	}
	for _, st := range rep.SeamTypes {
		if st.Status != StatusOpen {
			t.Errorf("seam type %s is %s with an empty model", st.Type, st.Status)
		}
	}
	for _, m := range rep.SeamMembers {
		if m.Status != StatusOpen {
			t.Errorf("seam member %s is %s with an empty model", m.Member, m.Status)
		}
	}
}

func TestTwoRunsAreByteIdentical(t *testing.T) {
	jar := seededJar(t)
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(run(t, jar, model))
	b, _ := json.Marshal(run(t, jar, model))
	if !bytes.Equal(a, b) {
		t.Error("two runs on the same jar differ")
	}
}

// An argument that can name code resolves a modelled member only when it
// is a constant at every site. A constant held in a local variable is
// one; a local a branch may have changed is not.
func TestDynamicArgumentHeldInALocal(t *testing.T) {
	model := &packs.Model{
		Types: map[string]packs.ModelType{
			"org/springframework/util/Assert": {Members: map[string]packs.ModelMember{"notNull": {Dynamic: []int{1}}}},
		},
		Pack: map[string]string{"org/springframework/util/Assert": "test"},
	}
	status := func(body string) string {
		t.Helper()
		src := t.TempDir()
		writeSources(t, src, map[string]string{"demo/Held.java": `package demo;
import org.springframework.util.Assert;
public class Held {
  public void check(Object x, boolean b) {
    ` + body + `
  }
}`})
		rep := run(t, jarOf(t, src), model)
		for _, m := range rep.SeamMembers {
			if strings.HasSuffix(m.Member, ".notNull") || strings.Contains(m.Member, "Assert") && strings.Contains(m.Member, "notNull") {
				return m.Status
			}
		}
		t.Fatalf("Assert.notNull is not in the report: %+v", rep.SeamMembers)
		return ""
	}
	if got := status(`String m = "x"; Assert.notNull(x, m);`); got != StatusPack {
		t.Errorf("a constant held in a local: status %q, want %q", got, StatusPack)
	}
	if got := status(`String m = "x"; if (b) m = "y"; Assert.notNull(x, m);`); got != StatusOpen {
		t.Errorf("a local a branch may have changed: status %q, want %q", got, StatusOpen)
	}
}
