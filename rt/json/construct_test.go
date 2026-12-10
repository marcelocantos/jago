// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/json/witness"
)

// TestBeansAreConstructedByTheTranslatedConstructor: Jackson builds a
// bean by calling its constructor, so a read leaves in every property
// the input does not name whatever the constructor and its field
// initialisers put there. The witness records that a default
// constructor exists and nothing of what it does, so the pack builds a
// bean only through a constructor function supplied at registration. A
// type registered without one is unreadable, by name; it can still be
// written. The recorded cases (testdata/cases/construct.txt, run by
// TestFixtures) hold the supplied constructors to Java's.
func TestBeansAreConstructedByTheTranslatedConstructor(t *testing.T) {
	dir := "testdata/fixtures/boot-3.5/default"
	dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
	if err != nil {
		t.Fatal(err)
	}
	build := func(strip bool) *witness.Built {
		acc := recorder.Accessors()
		if strip {
			acc.Beans["recorder.json.Init"].New = nil
		}
		built, err := witness.Build(dump, jsontest.JDK(), acc)
		if err != nil {
			t.Fatal(err)
		}
		return built
	}

	// With the constructor: the initialisers run.
	built := build(false)
	mapper, err := json.NewMapper(built.Config)
	if err != nil {
		t.Fatal(err)
	}
	init := built.Types["recorder.json.Init"]
	v, err := mapper.Read(init, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := mapper.Write(init, v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"zeta":"z","alpha":"a","count":7,"boxed":5,"tags":["t"],"flag":null,"renamed":"o"}`; string(out) != want {
		t.Errorf("a bean read from {} is written %s, Java writes %s", out, want)
	}

	// Without it: refused by name on read, writable.
	stripped := build(true)
	mapper, err = json.NewMapper(stripped.Config)
	if err != nil {
		t.Fatal(err)
	}
	init = stripped.Types["recorder.json.Init"]
	_, err = mapper.Read(init, []byte(`{}`))
	var unsupported *witness.Unsupported
	if !errors.As(err, &unsupported) || !strings.Contains(err.Error(), "no accessor for the default constructor") || !strings.Contains(err.Error(), "recorder.json.Init") {
		t.Fatalf("a bean type with no constructor function must be refused by name on read: %v", err)
	}
	if init.Unwritable != nil {
		t.Errorf("a type with no constructor can still be written: %v", init.Unwritable)
	}
	if _, err := mapper.Write(init, recorder.NewInit()); err != nil {
		t.Errorf("writing a bean without a constructor function: %v", err)
	}
	// A type that holds it is unreadable too.
	holder := stripped.Types["recorder.json.Holder"]
	if _, err := mapper.Read(holder, []byte(`{}`)); err == nil || !strings.Contains(err.Error(), "recorder.json.Init") {
		t.Errorf("a type that contains it is refused, naming it: %v", err)
	}
}

// TestHelperRequiresAConstructor: jsontest.Bean takes the translated
// constructor, and a nil one is no constructor.
func TestHelperRequiresAConstructor(t *testing.T) {
	type T struct{ A string }
	if acc := jsontest.Bean[T](nil, nil); acc.New != nil {
		t.Error("jsontest.Bean invents a constructor when none is given")
	}
	acc := jsontest.Bean(jsontest.Construct(func(v *T) { v.A = "init" }), nil)
	if got := acc.New().(*T).A; got != "init" {
		t.Errorf("the supplied constructor's initialiser did not run: %q", got)
	}
}
