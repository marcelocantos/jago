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

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
)

// The same exposed proxy shape hides two different histories. The JVM
// runner checks two calls on the wrapped target, none on the target
// wrapped by the factory, and exactly one private init.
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
		if strings.HasPrefix(c.Class, prefix) || c.Bean == "lifecycleConfig" || c.Bean == "proxiedCounter" || c.Bean == "factoryProxy" || c.Bean == "privateInit" || c.Bean == "directDestroy" {
			got = append(got, c)
		}
	}
	want := []witness.Callback{
		{Class: prefix + "PrivateInit", Phase: "init", Method: "init", Source: "annotation", Annotation: "jakarta.annotation.PostConstruct"},
		{Class: prefix + "Direct", Bean: "directDestroy", Phase: "destroy", Method: "destroy", Source: "interface"},
		{Class: prefix + "Hidden", Bean: "factoryProxy", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "proxy-target"},
		{Class: "seed.LifecycleConfig", Bean: "lifecycleConfig", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "singleton"},
		{Class: prefix + "Target", Bean: "proxiedCounter", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "proxy-target"},
		{Class: prefix + "Target", Bean: "proxiedCounter", Phase: "init", Method: "start", Source: "definition", InitOrigin: "proxy-target"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	t.Logf("JVM verified proxy and initialization counts, witness recorded %+v", got)
	app, err := appjar.Load(fixture.jar, nil)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	report := sweep.RunWithFacts(app, cat, model, sweep.Facts{Boots: []sweep.Boot{{Config: f.Config, Lifecycle: f.Lifecycle}}})
	comparison := report.Lifecycle[0]
	uncertain := 0
	for _, row := range comparison.Observed {
		if row.Bean == "factoryProxy" || row.Bean == "proxiedCounter" {
			if row.Status != "uncertain" {
				t.Errorf("proxy target treated as certain: %+v", row)
			}
			uncertain++
		}
	}
	hidden := sweep.ExpectedCallback{Class: "seed/LifecycleConfig$Hidden", Role: "org/springframework/beans/factory/InitializingBean"}
	if uncertain != 3 || !slices.Contains(comparison.Unconfirmed, hidden) {
		t.Errorf("got %d proxy rows and unconfirmed %+v", uncertain, comparison.Unconfirmed)
	}
}
