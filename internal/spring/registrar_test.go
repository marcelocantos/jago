// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/wiring"
)

func TestPartialRegistrar(t *testing.T) {
	const name = "demo/Registrar"
	const origin = "registrar-1.jar"
	const unknown = "repository scan"
	p := &packs.Participants{Imports: map[string]*packs.Participant{name: {
		Origins:   map[string]string{name: origin},
		Residue:   unknown,
		Registers: []packs.Registration{{UniqueBase: "generated", Type: "demo/Product"}},
	}}}
	for _, tc := range []struct {
		name, jar                  string
		collision, duplicate, want bool
	}{
		{"matched", origin, false, false, true},
		{"other version", "registrar-2.jar", false, false, false},
		{"duplicate body", origin, false, true, false},
		{"possible collision", origin, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appjar.App{Classes: map[string]*appjar.Entry{
				name: {Origin: tc.jar, Class: &classfile.Class{Interfaces: []string{"org/springframework/context/annotation/ImportBeanDefinitionRegistrar"}}},
			}}
			if tc.duplicate {
				app.Variants = map[string][]*appjar.Variant{name: {{Label: "other"}}}
			}
			u := &Universe{}
			b := &universeBuilder{ix: &Index{App: app, Participants: p}, u: u}
			b.importTarget(name, "demo/Config", nil, []wiring.Guard{{Kind: wiring.OnGate, Gate: "demo/Config"}})
			if tc.collision {
				b.add(&wiring.Candidate{Name: "generated#0", Source: "demo/Config#other"})
			}
			before := len(u.Candidates)
			for _, pending := range b.pending {
				pending()
			}
			if len(u.Dynamic) != 1 || u.Dynamic[0].Modelled || u.Dynamic[0].Why == "" {
				t.Fatalf("lost open participant: %+v", u.Dynamic)
			}
			if !tc.want {
				if len(u.Candidates) != before {
					t.Fatal("guessed a contribution outside the partial model")
				}
				return
			}
			if len(u.Candidates) != 1 || u.Dynamic[0].Why != unknown {
				t.Fatalf("unexpected partial model: %+v", u)
			}
			c := u.Candidates[0]
			if c.Name != "generated#0" || c.Source != name || len(c.Guards) != 1 || c.Guards[0].Gate != "demo/Config" {
				t.Fatalf("wrong registration: %+v", c)
			}
		})
	}
}
