// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Only the named test's own failure catches a fault: a timeout, a build
// that fails, another test's failure or a test that did not run is an
// error, never a catch. The outputs are go test's own.
func TestOnlyTheNamedTestCatches(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module m\n\ngo 1.24\n")
	write("m_test.go", `package m

import (
	"testing"
	"time"
)

func TestPass(t *testing.T)  {}
func TestFail(t *testing.T)  { t.Fatal("no") }
func TestPanic(t *testing.T) { panic("boom") }
func TestSkip(t *testing.T)  { t.Skip("no JVM") }
func TestSlow(t *testing.T)  { time.Sleep(time.Minute) }
func TestSub(t *testing.T)   { t.Run("one", func(t *testing.T) { t.Fail() }) }
func TestOther(t *testing.T) { go func() { panic("elsewhere") }(); time.Sleep(time.Second) }
`)
	write("broken/b_test.go", "package b\n\nfunc broken( {\n")
	for _, c := range []struct {
		pkg, test string
		args      []string
		want      string // "" for an error
	}{
		{".", "TestPass", nil, passed},
		{".", "TestFail", nil, failed},
		{".", "TestPanic", nil, failed},
		{".", "TestSub/one", nil, failed},
		{".", "TestSkip", nil, ""},
		{".", "TestAbsent", nil, ""},
		{".", "TestSlow", []string{"-timeout=2s"}, ""},
		{".", "TestPass", []string{"-timeout=1ns"}, ""},
		{".", "TestOther", nil, ""},
		{"./broken", "TestPass", nil, ""},
	} {
		got, err := goTest(dir, c.pkg, c.test, c.args...)
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s %s %v: %q, %v; want %q", c.pkg, c.test, c.args, got, err, c.want)
		}
	}
}
