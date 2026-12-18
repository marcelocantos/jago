// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"sort"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
)

// The tripwire (TestOnePropertyReader) trusts resources.go, so its
// refusal is tested here: no reader in it hands out a Boot configuration
// file, wherever Boot would read one from, and every other resource
// still reads.
func TestResourceReadersRefuseBootConfiguration(t *testing.T) {
	config := []string{
		"application.properties", "application.yml", "application.yaml",
		"application-prod.properties", "application-prod.yml",
		"config/application.properties", "config/application-prod.yaml",
		"bootstrap.yml", "bootstrap.properties",
	}
	other := []string{"jndi.properties", "META-INF/spring.factories", "static/index.html", "messages.properties"}
	app := &appjar.App{Resources: map[string][]byte{}, LibMeta: map[string][]appjar.LibFile{}, LibResources: map[string]bool{}}
	for _, n := range append(append([]string(nil), config...), other...) {
		app.Resources[n] = []byte("fixture.on=true\n")
		app.LibMeta[n] = []appjar.LibFile{{Data: []byte("fixture.on=true\n")}}
	}
	for _, n := range config {
		if data, ok := resourceData(app, n); ok || data != nil {
			t.Errorf("resourceData handed out %s", n)
		}
		if files := libMetaFiles(app, n); files != nil {
			t.Errorf("libMetaFiles handed out %s", n)
		}
		if !hasResource(app, n) {
			t.Errorf("hasResource hid %s: presence is not content", n)
		}
	}
	for _, n := range other {
		if _, ok := resourceData(app, n); !ok {
			t.Errorf("resourceData refused %s, which is not configuration", n)
		}
		if libMetaFiles(app, n) == nil {
			t.Errorf("libMetaFiles refused %s, which is not configuration", n)
		}
	}
	var seen, seenLib []string
	eachResource(app, func(name string, _ []byte) { seen = append(seen, name) })
	eachLibMeta(app, func(name string, _ []appjar.LibFile) { seenLib = append(seenLib, name) })
	sort.Strings(seen)
	sort.Strings(seenLib)
	want := append([]string(nil), other...)
	sort.Strings(want)
	if !equalStrings(seen, want) || !equalStrings(seenLib, want) {
		t.Errorf("eachResource gave %v and eachLibMeta %v; want only %v", seen, seenLib, want)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
