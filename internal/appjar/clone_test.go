// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package appjar_test

import (
	"reflect"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/appjar/appjartest"
)

// A clone answers as the loaded application does, and changing it (the
// build adopts modules into the application it loads) leaves the
// original as loaded.
func TestCloneAnswersAsTheOriginalAndSharesNoChange(t *testing.T) {
	first, second := appjartest.ClassBytes("demo/Two", "one"), appjartest.ClassBytes("demo/Two", "two")
	app := bootArchive(t, map[string][]byte{"demo/Two.class": first, "demo/Only.class": appjartest.ClassBytes("demo/Only", "x")},
		map[string][]byte{"demo/Two.class": second})
	c := app.Clone()
	for name, e := range app.Classes {
		if got := c.Classes[name]; got == e || !reflect.DeepEqual(got, e) {
			t.Errorf("class %s: clone %+v, original %+v (must be an equal copy)", name, got, e)
		}
	}
	if len(c.Classes) != len(app.Classes) || !reflect.DeepEqual(c.Jars, app.Jars) || !reflect.DeepEqual(c.Resources, app.Resources) {
		t.Fatal("the clone differs from the original")
	}
	for _, name := range []string{"demo/Two", "demo/Only"} {
		if a, b := app.ClassIssue(name), c.ClassIssue(name); a != b {
			t.Errorf("ClassIssue(%s): original %q, clone %q", name, a, b)
		}
		if a, b := app.ClassConflict(name), c.ClassConflict(name); a != b {
			t.Errorf("ClassConflict(%s): original %q, clone %q", name, a, b)
		}
		if a, b := len(app.AllBodies(name)), len(c.AllBodies(name)); a != b {
			t.Errorf("AllBodies(%s): original %d, clone %d", name, a, b)
		}
	}
	before := app.Classes["demo/Only"].Origin
	adopted := c.AdoptModules(func(jar string, _ []string) bool { return true })
	if len(adopted) == 0 || c.Classes["demo/Only"].Origin != appjar.OriginApp {
		t.Fatalf("the clone did not adopt: %v", adopted)
	}
	if app.Classes["demo/Only"].Origin != before || len(app.Modules) != 0 || app.Classes["demo/Only"].Module != "" {
		t.Fatal("adopting modules into the clone changed the original")
	}
}
