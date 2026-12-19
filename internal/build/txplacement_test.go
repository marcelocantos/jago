// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx"
)

// recordedFileNotFound stands in for java.io.FileNotFoundException,
// which the runtime does not otherwise construct; its superclass is
// IOException, as in the JDK.
type recordedFileNotFound struct{ java.IOException }

func (e *recordedFileNotFound) Class_() *java.Class {
	return java.JDKClass("java.io.FileNotFoundException")
}

// placementRecording is rt/jdbc/testdata/t29record/recorded.json: what
// Spring's AnnotationTransactionAttributeSource says of every method of
// Placement.java, and whether a CGLIB proxy intercepts it.
type placementRecording struct {
	Placement []struct {
		Class       string          `json:"class"`
		Method      string          `json:"method"`
		DeclaredIn  string          `json:"declaredIn"`
		Attribute   *string         `json:"attribute"`
		Propagation int32           `json:"propagation"`
		ReadOnly    bool            `json:"readOnly"`
		Rollback    map[string]bool `json:"rollback"`
	} `json:"placement"`
	Proxied []struct {
		Class       string `json:"class"`
		Method      string `json:"method"`
		Intercepted bool   `json:"intercepted"`
	} `json:"proxied"`
}

func loadPlacementRecording(t *testing.T) *placementRecording {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "rt", "jdbc", "testdata", "t29record", "recorded.json"))
	if err != nil {
		t.Fatal(err)
	}
	rec := &placementRecording{}
	if err := json.Unmarshal(data, rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

// censusJars returns the jars of the census application's class path
// whose file names start with one of the prefixes.
func censusJars(t *testing.T, prefixes ...string) []string {
	t.Helper()
	root := os.Getenv("JAGO_PILOT_INPUTS")
	if root == "" {
		root = "/Volumes/Storage/worktrees/jago-census"
	}
	cp, err := os.ReadFile(filepath.Join(root, "spring-petclinic-rest", "cp.txt"))
	if err != nil {
		t.Fatalf("%v (set JAGO_PILOT_INPUTS to the census inputs)", err)
	}
	var jars []string
	for _, p := range strings.Split(strings.TrimSpace(string(cp)), string(os.PathListSeparator)) {
		base := filepath.Base(p)
		for _, pre := range prefixes {
			if strings.HasPrefix(base, pre) {
				jars = append(jars, p)
			}
		}
	}
	if len(jars) != len(prefixes) {
		t.Fatalf("found %v for %v on the census class path", jars, prefixes)
	}
	return jars
}

// placementIndex compiles the fixture the recording was made from and
// indexes it, with the annotation jars as libraries.
func placementIndex(t *testing.T) *spring.Index {
	t.Helper()
	jars := censusJars(t, "spring-tx-", "jakarta.transaction-api-")
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join("..", "..", "rt", "jdbc", "testdata", "t29record", "Placement.java")
	cmd := child.Command(javac, "-proc:none", "-d", dir, "-cp", strings.Join(jars, string(os.PathListSeparator)), src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	app, err := appjar.Load(dir, jars)
	if err != nil {
		t.Fatal(err)
	}
	return &spring.Index{App: app}
}

var propagationNames = map[string]string{
	"PropagationRequired": "REQUIRED", "PropagationSupports": "SUPPORTS", "PropagationMandatory": "MANDATORY",
	"PropagationRequiresNew": "REQUIRES_NEW", "PropagationNotSupported": "NOT_SUPPORTED", "PropagationNever": "NEVER", "PropagationNested": "NESTED",
}

var propagationValues = map[string]int32{
	"PropagationRequired": tx.PropagationRequired, "PropagationSupports": tx.PropagationSupports, "PropagationMandatory": tx.PropagationMandatory,
	"PropagationRequiresNew": tx.PropagationRequiresNew, "PropagationNotSupported": tx.PropagationNotSupported, "PropagationNever": tx.PropagationNever, "PropagationNested": tx.PropagationNested,
}

// attributesFromLiteral reads the Go the generator writes for a
// method's transaction (gen.TxLiteral) back into the runtime's
// Attributes, and spells it as Spring's attribute text.
func attributesFromLiteral(t *testing.T, lit string) (*tx.Attributes, string) {
	t.Helper()
	expr, err := parser.ParseExpr(lit)
	if err != nil {
		t.Fatalf("%s: %v", lit, err)
	}
	comp := expr.(*ast.UnaryExpr).X.(*ast.CompositeLit)
	attrs := &tx.Attributes{}
	propagation := "REQUIRED"
	list := func(e ast.Expr) []string {
		var out []string
		for _, el := range e.(*ast.CompositeLit).Elts {
			s, err := strconv.Unquote(el.(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	for _, el := range comp.Elts {
		kv := el.(*ast.KeyValueExpr)
		switch kv.Key.(*ast.Ident).Name {
		case "Method":
		case "Propagation":
			name := kv.Value.(*ast.SelectorExpr).Sel.Name
			attrs.Propagation = propagationValues[name]
			propagation = propagationNames[name]
		case "ReadOnly":
			attrs.ReadOnly = true
		case "RollbackFor":
			attrs.RollbackFor = list(kv.Value)
		case "RollbackForClassName":
			attrs.RollbackForClassName = list(kv.Value)
		case "NoRollbackFor":
			attrs.NoRollbackFor = list(kv.Value)
		case "NoRollbackForClassName":
			attrs.NoRollbackForClassName = list(kv.Value)
		default:
			t.Fatalf("the literal sets %s, which the placement fixtures never do: %s", kv.Key, lit)
		}
	}
	text := "PROPAGATION_" + propagation + ",ISOLATION_DEFAULT"
	if attrs.ReadOnly {
		text += ",readOnly"
	}
	for _, c := range append(append([]string{}, attrs.RollbackFor...), attrs.RollbackForClassName...) {
		text += ",-" + c
	}
	for _, c := range append(append([]string{}, attrs.NoRollbackFor...), attrs.NoRollbackForClassName...) {
		text += ",+" + c
	}
	return attrs, text
}

// TestTransactionPlacementFollowsSpring asks the generator, for every
// method of Placement.java, whether it is advised and under which
// attributes, and compares that with Spring's own answer recorded on the
// JVM. It covers where jakarta.transaction.Transactional and Spring's
// own annotation may sit (method, class, interface, superclass), which
// wins, the visibilities a proxy can intercept, and the rollback and
// propagation values the generated Go literal carries.
func TestTransactionPlacementFollowsSpring(t *testing.T) {
	t.Parallel()
	rec := loadPlacementRecording(t)
	ix := placementIndex(t)
	intercepted := map[string]bool{}
	for _, p := range rec.Proxied {
		intercepted[p.Class+"."+p.Method] = p.Intercepted
	}
	thrown := map[string]java.Throwable{
		"java.lang.RuntimeException":      java.New1((*java.RuntimeException).InitM, "r"),
		"java.lang.IllegalStateException": java.NewIllegalStateException("i"),
		"java.lang.Exception":             java.New1((*java.Exception).InitM, "e"),
		"java.io.IOException":             java.New1((*java.IOException).InitM, "io"),
		"java.io.FileNotFoundException":   java.New1((*recordedFileNotFound).InitM, "fnf"),
		"java.lang.Error":                 java.New1((*java.Error).InitM, "err"),
		"java.lang.OutOfMemoryError":      java.NewOutOfMemoryError("oom"),
	}
	checked := 0
	for _, row := range rec.Placement {
		if row.DeclaredIn != row.Class {
			// The generator advises a method on its declaring class.
			continue
		}
		name := row.Class + "." + row.Method
		key := "jago/t29/Placement$" + row.Class + "." + row.Method + "()V"
		want := row.Attribute
		if ok, listed := intercepted[name]; listed && !ok {
			want = nil // a proxy cannot intercept it, whatever the attribute source says
		}
		got := advisedIn(ix, []string{key}, false)
		var gotTx *gen.TxAttributes
		if len(got) == 1 {
			gotTx = got[0].Tx
		}
		if want == nil {
			if gotTx != nil {
				t.Errorf("%s: advised %+v, Spring advises nothing", name, gotTx)
			}
			continue
		}
		if gotTx == nil {
			t.Errorf("%s: not advised; Spring: %s", name, *want)
			continue
		}
		attrs, text := attributesFromLiteral(t, gen.TxLiteral(gotTx))
		if text != *want {
			t.Errorf("%s: generated %s; Spring: %s", name, text, *want)
		}
		if attrs.Propagation != row.Propagation || attrs.ReadOnly != row.ReadOnly {
			t.Errorf("%s: propagation %d readOnly %v; Spring: %d %v", name, attrs.Propagation, attrs.ReadOnly, row.Propagation, row.ReadOnly)
		}
		for exception, rollsBack := range row.Rollback {
			if g := attrs.RollbackOn(thrown[exception]); g != rollsBack {
				t.Errorf("%s: rollback on %s is %v; Spring: %v", name, exception, g, rollsBack)
			}
		}
		checked++
	}
	if checked < 20 {
		t.Fatalf("only %d advised methods were compared", checked)
	}
}
