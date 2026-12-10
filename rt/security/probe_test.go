// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// TestProbeTranslatesAndBuilds runs the real translator over a probe
// (testdata/probe: the pilot's configuration member for member, and
// the members a configuration, a login endpoint and a service commonly
// use), compiled against real Spring Security 7.0, and builds the Go it
// emits against this pack. A model template that names something the
// pack lacks, or passes the wrong type, fails here and not in a
// converted service.
func TestProbeTranslatesAndBuilds(t *testing.T) {
	if _, err := jdk.Home(); err != nil {
		t.Fatalf("the translator's front end needs a JDK: %v", err)
	}
	lib, err := sectest.RecorderLib(filepath.Join("testdata", "recorder"), "4.0.2")
	if err != nil {
		t.Fatal(err)
	}
	jars, err := filepath.Glob(filepath.Join(lib, "*.jar"))
	if err != nil {
		t.Fatal(err)
	}
	var cp []string
	for _, j := range jars {
		if filepath.Base(j) != "recorder.jar" {
			cp = append(cp, j)
		}
	}
	work := t.TempDir()
	out := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{filepath.Join("testdata", "probe", "src")}, Classpath: cp, OutDir: out, WorkDir: filepath.Join(work, "javac"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("javac left %d expressions unresolved: %v", len(sum.Unresolved), sum.Unresolved)
	}
	units, err := frontend.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
	if err != nil {
		t.Fatal(err)
	}
	m := model.Build(app, units)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, "probe/") && m.Classes[n].Tree != nil {
			classes = append(classes, n)
		}
	}
	sort.Strings(classes)
	if len(classes) == 0 {
		t.Fatal("no probe classes in the model")
	}
	args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Package: "app", Classes: classes}
	res, err := translate.Translate(args)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("translate: %s:%d %s.%s: %s: %s", d.File, d.Line, d.Class, d.Method, d.Kind, d.Message)
	}
	scratch, err := os.MkdirTemp("", "jago-security-probe-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(scratch)
	diags, err := translate.CheckBuild(args, res, filepath.Join("..", ".."), scratch)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		t.Errorf("go build: %s:%d %s.%s: %s", d.File, d.Line, d.Class, d.Method, d.Message)
	}
	if os.Getenv("JAGO_SECURITY_PROBE_OUT") != "" {
		for name, src := range res.Files {
			_ = os.WriteFile(filepath.Join(os.Getenv("JAGO_SECURITY_PROBE_OUT"), name), src, 0o644)
		}
	}
	t.Logf("%d probe classes translated to %d files", len(classes), len(res.Files))
}
