// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/witness"
)

// The fixture refuses to reach ApplicationReadyEvent unless the exposed
// bean is a JDK proxy hiding InitializingBean and all three init hooks
// ran exactly once. Compare the entire set, including any extra proxy row.
func TestLifecycleProxyAndPrivateInit(t *testing.T) {
	seedApp(t)
	var fixture seedVariant
	fixture.build(t, "lifecycle")
	data, err := os.ReadFile(filepath.Join(fixture.facts, "default.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f witness.Facts
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Lifecycle == nil || len(f.Lifecycle.Problems) != 0 {
		t.Fatalf("incomplete lifecycle evidence: %+v", f.Lifecycle)
	}
	const prefix = "seed.LifecycleConfig$"
	var got []witness.Callback
	for _, c := range f.Lifecycle.Callbacks {
		if strings.HasPrefix(c.Class, prefix) || c.Bean == "proxiedCounter" || c.Bean == "privateInit" || c.Bean == "directDestroy" {
			got = append(got, c)
		}
	}
	want := []witness.Callback{
		{Class: prefix + "PrivateInit", Phase: "init", Method: "init", Source: "annotation"},
		{Class: prefix + "Direct", Bean: "directDestroy", Phase: "destroy", Method: "destroy", Source: "interface"},
		{Class: prefix + "Target", Bean: "proxiedCounter", Phase: "init", Method: "afterPropertiesSet", Source: "interface"},
		{Class: prefix + "Target", Bean: "proxiedCounter", Phase: "init", Method: "start", Source: "definition"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	t.Logf("JVM verified proxy and initialization counts, witness recorded %+v", got)
}
