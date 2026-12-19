// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
)

// For POST /base with {"detail":{}}, binding constructs Detail via a
// public field on Base. No instruction in the handler reads the field.
// Keep package, operation and member names fixed across compilations.
const inheritedInput = `package sample;
public class Api {
    public static class Base { public Detail detail; }
    public static class Input extends Base {}
    public static class Detail {
        public Detail() { result = "TOKEN"; }
    }
    static String result;
    public String search(Input body) { return result; }
}`

func TestInheritedFieldAffectsClosure(t *testing.T) {
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	op := spring.Operation{Name: "POST /base", Kind: "http", Class: "sample/Api", Method: "search(Lsample/Api$Input;)Ljava/lang/String;"}
	fingerprint := func(token string) string {
		t.Helper()
		dir := t.TempDir()
		src := filepath.Join(dir, "Api.java")
		body := strings.Replace(inheritedInput, "TOKEN", token, 1)
		if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := child.Command(javac, "-proc:none", "-g:none", "-d", dir, src)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("javac: %v\n%s", err, out)
		}
		app, err := appjar.Load(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := New(app, catalog, model).Analyze(op)
		if !got.Closes || !slices.Contains(got.Methods, "sample/Api$Detail.<init>()V") {
			t.Errorf("%s with %q: closes=%v, methods=%v, blockers=%v", op.Name, token, got.Closes, got.Methods, got.Blockers)
		}
		return got.Fingerprint
	}
	first := fingerprint("alpha")
	if again := fingerprint("alpha"); again != first {
		t.Fatalf("unchanged input changed fingerprint: %s and %s", first, again)
	}
	if changed := fingerprint("beta"); changed == first {
		t.Fatalf("binding changed the response but %s kept fingerprint %s", op.Name, first)
	}
}
