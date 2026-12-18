// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

type propsEnv map[string]string

func (m propsEnv) Get(k string) (string, bool) { v, ok := m[k]; return v, ok }
func (propsEnv) AcceptsProfiles(string) bool   { return false }

type exprCase struct{ name, expr, props string }

func readExprCases(t *testing.T) ([]exprCase, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "expressions.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var out []exprCase
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		f := strings.SplitN(line, "\t", 3)
		out = append(out, exprCase{f[0], f[1], f[2]})
	}
	return out, data
}

func (c exprCase) env() propsEnv {
	env := propsEnv{}
	if c.props != "-" {
		for _, kv := range strings.Split(c.props, ";") {
			k, v, _ := strings.Cut(kv, "=")
			env[k] = v
		}
	}
	return env
}

// TestExpressionMatchesJVM evaluates each case in Go and compares it
// with Boot's OnExpressionCondition, as ExpressionRecorder.java recorded
// it on Boot 4.0.2: the same match, or an error on both sides. A case
// named refused-… is one Go must refuse whatever Boot answers: at plan
// time (the bean stays on Java) or at start (an error naming it). Any
// case Boot fails on may be refused at plan time too.
func TestExpressionMatchesJVM(t *testing.T) {
	cases, _ := readExprCases(t)
	data, err := os.ReadFile(filepath.Join("testdata", "expressions.jvm.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	jvm := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		k, v, _ := strings.Cut(line, "\t")
		jvm[k] = v
	}
	for _, c := range cases {
		want, ok := jvm[c.name]
		if !ok {
			t.Errorf("%s: no JVM recording (rerun ExpressionRecorder)", c.name)
			continue
		}
		if strings.HasPrefix(want, "error") {
			want = "error"
		}
		refused := strings.HasPrefix(c.name, "refused-")
		e, err := ParseExpression(c.expr)
		if err != nil {
			if !refused && want != "error" {
				t.Errorf("%s: %q is outside the slice, JVM %s: %v", c.name, c.expr, want, err)
			}
			continue
		}
		v, err := e.Eval(c.env())
		got := "false"
		if err != nil {
			got = "error"
		} else if v {
			got = "true"
		}
		if refused {
			want = "error"
		}
		if got != want {
			t.Errorf("%s: Go %s, JVM %s (%v)", c.name, got, want, err)
		}
	}
}

// TestExpressionRecordingIsCurrent reruns the recorder when a class
// path with Boot is given (JAGO_SPRING_CLASSPATH), so the recording
// cannot drift from the cases or from Boot.
func TestExpressionRecordingIsCurrent(t *testing.T) {
	cp := os.Getenv("JAGO_SPRING_CLASSPATH")
	if cp == "" {
		t.Skip("JAGO_SPRING_CLASSPATH is not set")
	}
	_, in := readExprCases(t)
	cmd := child.Command("java", "-cp", cp, "ExpressionRecorder.java")
	cmd.Dir = "testdata"
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("recorder: %v", err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "expressions.jvm.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, want) {
		t.Fatalf("the JVM now answers\n%s\nthe recording says\n%s", out, want)
	}
}

// TestExpressionOutsideSlice lists expressions Go does not evaluate:
// each stays Boot's opaque OnExpressionCondition.
func TestExpressionOutsideSlice(t *testing.T) {
	for _, s := range []string{
		"@bean.enabled()",
		"'${a:}'.isEmpty()",
		"${a:${b:false}}",
		"${a:false} ||",
		"${a:false} | true",
		"${a:false} = true",
		"${a} matches 'x'",
		"T(Boolean).TRUE",
		"1.5 > 1",
		"0x10 > 1",
		"10L > 1",
		"1 < 2 < 3",
		"--1 > 0",
		"+1 > 0",
		"#{a} and #{b}",
		"\\${a:true}",
		"(${a:false}",
		"${a:false} + 1",
		"'${a:}'.length() > x",
		"${}",
	} {
		if _, err := ParseExpression(s); err == nil {
			t.Errorf("%q parsed", s)
		}
	}
}

// TestExpressionKeys names the properties the region classifies.
func TestExpressionKeys(t *testing.T) {
	e, err := ParseExpression("${spring.temporal.test-server.enabled:false} || '${spring.temporal.connection.target:}'.length() > 0")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(e.Keys(), ","); got != "spring.temporal.test-server.enabled,spring.temporal.connection.target" {
		t.Fatalf("keys %s", got)
	}
}
