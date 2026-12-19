// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package classfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

// compileOne compiles one Java source with the JDK's javac and
// returns the parsed class.
func compileOne(t *testing.T, class, source string) *Class {
	t.Helper()
	javac := "javac"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		javac = filepath.Join(home, "bin", "javac")
	} else if out, err := child.Command("/usr/libexec/java_home", "-v", "21").Output(); err == nil {
		javac = filepath.Join(strings.TrimSpace(string(out)), "bin", "javac")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, class+".java")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := child.Command(javac, "-d", dir, "--release", "17", src).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, class+".class"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func digestOf(t *testing.T, c *Class, method string) [32]byte {
	t.Helper()
	for _, m := range c.Methods {
		if m.Name == method && m.Code != nil {
			return m.Code.Digest
		}
	}
	t.Fatalf("no method %s with code", method)
	return [32]byte{}
}

// The constants of a string concatenation and the target of a lambda
// are arguments of a bootstrap method, not operands of an
// instruction. A decision's fingerprint is built from method digests,
// so an edit there must change the digest. Found by the review of the
// build pipeline (F-fingerprint-ignores-concat-recipe): the class
// file lists its bootstrap methods after its methods, and the digest
// was taken before they were read.
func TestDigestCoversBootstrapArguments(t *testing.T) {
	const template = `class Load {
	static Class<?> load(String name) throws Exception { return Class.forName("PREFIX" + name); }
	static java.util.function.Supplier<String> pick() { return TARGET; }
	static String a() { return "a"; }
	static String b() { return "b"; }
	static String same(String x) { return x.trim(); }
}`
	variant := func(prefix, target string) *Class {
		return compileOne(t, "Load", strings.NewReplacer("PREFIX", prefix, "TARGET", target).Replace(template))
	}
	base := variant("java.lang.", "Load::a")
	again := variant("java.lang.", "Load::a")
	otherPrefix := variant("java.util.", "Load::a")
	otherTarget := variant("java.lang.", "Load::b")

	for _, m := range []string{"load", "pick", "same"} {
		if digestOf(t, base, m) != digestOf(t, again, m) {
			t.Errorf("%s: the same source gave two digests", m)
		}
	}
	if digestOf(t, base, "load") == digestOf(t, otherPrefix, "load") {
		t.Error("load: changing the concatenated constant left the digest unchanged")
	}
	if digestOf(t, base, "pick") == digestOf(t, otherTarget, "pick") {
		t.Error("pick: changing the method reference's target left the digest unchanged")
	}
	if digestOf(t, base, "same") != digestOf(t, otherPrefix, "same") {
		t.Error("same: a method that was not edited changed its digest")
	}
	if digestOf(t, base, "pick") != digestOf(t, otherPrefix, "pick") {
		t.Error("pick: an edit to another method's bootstrap arguments changed its digest")
	}
}
