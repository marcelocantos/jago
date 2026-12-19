// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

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
)

// A key held in a local variable on its way to the Environment is the
// key the condition reads, and one a branch may have changed is not
// known. The Environment is a stub of the one interface the reader
// recognises.
func TestConditionKeyHeldInALocalVariable(t *testing.T) {
	t.Parallel()
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	sources := map[string]string{
		"org/springframework/core/env/PropertyResolver.java": `package org.springframework.core.env;
public interface PropertyResolver { String getProperty(String key); }`,
		"cond/Held.java": `package cond;
import org.springframework.core.env.PropertyResolver;
public class Held {
  public boolean matches(PropertyResolver env) { String key = "feature.on"; return env.getProperty(key) != null; }
}`,
		"cond/Branched.java": `package cond;
import org.springframework.core.env.PropertyResolver;
public class Branched {
  public boolean matches(PropertyResolver env, boolean other) {
    String key = "feature.on";
    if (other) key = "feature.other";
    return env.getProperty(key) != null;
  }
}`,
	}
	var files []string
	for name, text := range sources {
		path := filepath.Join(dir, "src", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, path)
	}
	out := filepath.Join(dir, "classes")
	if msg, err := child.Command(javac, append([]string{"-d", out, "-g:none", "--release", "17"}, files...)...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, msg)
	}
	app, err := appjar.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	ix := &spring.Index{App: app}
	held := ConditionReads(ix, "cond/Held", nil)
	if !held.Derived || !slices.Equal(held.Keys, []string{"feature.on"}) {
		t.Errorf("a constant key held in a local: derived=%v keys=%v why=%q", held.Derived, held.Keys, held.Why)
	}
	branched := ConditionReads(ix, "cond/Branched", nil)
	if branched.Derived || !strings.Contains(branched.Why, "computed at run time") {
		t.Errorf("a key a branch may have changed: derived=%v keys=%v why=%q", branched.Derived, branched.Keys, branched.Why)
	}
}
