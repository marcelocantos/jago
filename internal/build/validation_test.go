// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"fmt"
	"sort"
	"testing"

	"github.com/marcelocantos/jago/rt/web"
)

// TestValidatedClassesFollowCascades: the validation dump the binary
// gets holds the classes the converted handlers' types name and what
// they cascade to, and not a class only other operations validate
// (petclinic's PetDto, whose PetAgeValidator no converted operation
// runs, refused the start).
func TestValidatedClassesFollowCascades(t *testing.T) {
	t.Parallel()
	vd := &web.ValidationDump{Types: map[string]*web.ValidatedClass{
		"a.OwnerFields": {Properties: map[string]*web.ValidatedProperty{"name": {Type: "java.lang.String"}}},
		"a.Visit":       {Properties: map[string]*web.ValidatedProperty{"date": {Type: "java.time.LocalDate", Cascaded: true}}},
		"a.Pet":         {Properties: map[string]*web.ValidatedProperty{"owner": {Type: "a.OwnerFields"}}},
		"a.Holder": {Properties: map[string]*web.ValidatedProperty{
			"pets":  {Type: "java.util.List<a.Pet>", Elements: []web.ElementInfo{{Container: "java.util.List", Cascaded: true}}},
			"other": {Type: "a.Other"},
		}},
		"a.Other": {},
	}}
	for _, c := range []struct {
		roots []string
		want  string
	}{
		{[]string{"org.springframework.http.ResponseEntity<a.OwnerFields>", "java.lang.Integer"}, "[a.OwnerFields]"},
		{[]string{"a.Visit"}, "[a.Visit]"},
		// A cascaded container element reaches the element's class, and
		// that class's uncascaded property reaches nothing.
		{[]string{"a.Holder"}, "[a.Holder a.Pet]"},
		{[]string{"java.util.List<a.Unknown>"}, "[]"},
	} {
		var got []string
		for n := range validatedClasses(vd, c.roots) {
			got = append(got, n)
		}
		sort.Strings(got)
		if fmt.Sprint(got) != c.want {
			t.Errorf("%v: %v, want %s", c.roots, got, c.want)
		}
	}
}
