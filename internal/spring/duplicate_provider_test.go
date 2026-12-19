// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/appjar/appjartest"
)

// A provider class that a second jar also holds is one class, whichever
// way the question reaches the app's duplicate-class rule: resolving the
// dotted name spring.factories or an .imports file gives, and the route
// check of the provider's own code.
func TestProviderCopiesFollowTheClassDefinitionRule(t *testing.T) {
	inner := func(note string) map[string][]byte {
		return map[string][]byte{
			"com/acme/Mod$Inner.class": appjartest.NestedClassBytes("com/acme/Mod$Inner", "com/acme/Mod", note),
			"com/acme/Prov.class":      appjartest.ClassBytes("com/acme/Prov", note),
		}
	}
	for _, tc := range []struct {
		name          string
		indexed       bool
		first, second string
		resolves      bool // the nested provider resolves, the route check passes
	}{
		{"identical copies, no index", false, "a", "a", true},
		{"differing copies, index orders them", true, "a", "b", true},
		{"differing copies, no index", false, "a", "b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := appjartest.BootArchive(t, tc.indexed, inner(tc.first), inner(tc.second))
			app, err := appjar.LoadArchive(data)
			if err != nil {
				t.Fatal(err)
			}
			c := &registrationChannels{ix: &Index{App: app}}
			got := c.springProviderClass("com/acme/Mod/Inner")
			if resolved := got == "com/acme/Mod$Inner"; resolved != tc.resolves {
				t.Fatalf("springProviderClass = %q, want resolved=%v", got, tc.resolves)
			}
			effect := c.routeEffect("com/acme/Prov", "liba.jar")
			if tc.resolves && effect != "" {
				t.Fatalf("route check refused one definition: %s", effect)
			}
			if !tc.resolves {
				for _, want := range []string{"com/acme/Prov", "liba.jar", "libb.jar", appjar.ShortDigest(appjartest.ClassBytes("com/acme/Prov", "a")), appjar.ShortDigest(appjartest.ClassBytes("com/acme/Prov", "b"))} {
					if !strings.Contains(effect, want) {
						t.Fatalf("route refusal %q does not name %q", effect, want)
					}
				}
			}
		})
	}
}
