// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/web"
)

func valueAnnotation(expr string) []*classfile.Annotation {
	return []*classfile.Annotation{{
		Type:     "Lorg/springframework/beans/factory/annotation/Value;",
		Visible:  true,
		Elements: []classfile.Element{{Name: "value", Value: classfile.ElementValue{Tag: 's', Const: expr}}},
	}}
}

// TestValueSpELIsTheWebPacksAllowlist: the generator accepts an @Value
// SpEL expression exactly when rt/web resolves it (one list, in rt/web,
// held to the Tomcat recording), and refuses every other by name.
func TestValueSpELIsTheWebPacksAllowlist(t *testing.T) {
	ix := &spring.Index{App: &appjar.App{Classes: map[string]*appjar.Entry{}}}
	for _, expr := range web.SpELExpressions() {
		if _, err := injectionOf(ix, "a.C", "f", "Ljava/lang/String;", "", valueAnnotation(expr)); err != nil {
			t.Errorf("%s is resolved by the pack but the generator refuses it: %v", expr, err)
		}
	}
	for _, expr := range []string{
		"#{servletContext.getContextPath()}", "#{1+1}", "#{systemProperties['user.home']}",
		"x#{servletContext.contextPath}", "#{servletContext.contextPath}/x", "#{@bean}",
	} {
		_, err := injectionOf(ix, "a.C", "f", "Ljava/lang/String;", "", valueAnnotation(expr))
		if err == nil || !strings.Contains(err.Error(), expr) {
			t.Errorf("%s: want a refusal naming the expression, got %v", expr, err)
		}
	}
	// A property placeholder is not SpEL and is not refused.
	if _, err := injectionOf(ix, "a.C", "f", "Ljava/lang/String;", "", valueAnnotation("${server.port}")); err != nil {
		t.Errorf("a placeholder was refused: %v", err)
	}
}

// TestEmittedValueResolvesThroughTheWebPack compiles and runs the
// helpers the generator emits into jago_wiring.go, as the generated
// program would: @Value("#{servletContext.contextPath}") with
// server.servlet.context-path "/petclinic/" must give "/petclinic" (the
// value Tomcat stored), by way of web.ResolveSpEL and nothing the
// emitter wrote itself.
func TestEmittedValueResolvesThroughTheWebPack(t *testing.T) {
	e := &emitter{a: &EmitArgs{Module: "github.com/marcelocantos/jago", Model: &packs.Model{}, Wiring: &WiringPlan{}}, imports: map[string]bool{}}
	var b strings.Builder
	e.factories(&b)
	helpers := b.String()
	for _, banned := range []string{"context-path", "TrimRight", "ServletContextPath", "#{"} {
		if strings.Contains(helpers, banned) {
			t.Errorf("the emitted helpers spell %q themselves; the context path is the web pack's", banned)
		}
	}
	if !strings.Contains(helpers, "web.ResolveSpEL(env, expr)") {
		t.Errorf("the emitted @Value does not resolve SpEL through web.ResolveSpEL")
	}
	if t.Failed() {
		return
	}
	dir, err := os.MkdirTemp(".", "zz_emitrun_")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	src := `package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/wiring"
)

var _ = errors.New
var _ = fmt.Sprint
var _ = strconv.Itoa
var _ = strings.TrimSpace
var _ = java.As[string]
var _ = web.SpELSupported
var _ wiring.Factory

func main() {
	for _, c := range []string{"/petclinic/", "/petclinic", "/"} {
		env, err := config.Load(&config.Args{Environ: []string{"SERVER_SERVLET_CONTEXT_PATH=" + c}})
		if err != nil {
			panic(err)
		}
		fmt.Printf("%q=%q\n", c, jagoValue[string](env, "#{servletContext.contextPath}"))
	}
}

` + helpers
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := child.Command("go", "run", "./"+dir)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v\n%s", err, out)
	}
	if want := "\"/petclinic/\"=\"/petclinic\"\n\"/petclinic\"=\"/petclinic\"\n\"/\"=\"\"\n"; string(out) != want {
		t.Fatalf("emitted @Value gave\n%swant\n%s", out, want)
	}
}
