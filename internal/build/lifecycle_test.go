// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"maps"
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
	t.Setenv("SPRING_AOP_PROXY_TARGET_CLASS", "false")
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
		if strings.HasPrefix(c.Class, prefix) || c.Bean == "lifecycleConfig" || c.Bean == "privateInit" {
			got = append(got, c)
		}
	}
	want := []witness.Callback{
		{Class: prefix + "PrivateInit", Phase: "init", Method: "init", Source: "annotation", Annotation: "jakarta.annotation.PostConstruct", InitOrigin: "observed-singleton"},
		{Class: prefix + "Added", Bean: "addedInterface", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "wrapper-interface"},
		{Class: prefix + "Early", Bean: "ahead", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "init-identity-changed"},
		{Class: prefix + "Worker", Bean: "asyncWorker", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "observed-target"},
		{Class: prefix + "CgFactory", Bean: "cglibFactory", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "proxy-target"},
		{Class: prefix + "Cg", Bean: "cglibWrapped", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "observed-target"},
		{Class: prefix + "Cg", Bean: "cglibWrapped", Phase: "init", Method: "start", Source: "definition", InitOrigin: "observed-target"},
		{Class: prefix + "Direct", Bean: "directDestroy", Phase: "destroy", Method: "destroy", Source: "interface"},
		{Class: prefix + "Exposed", Bean: "exposedProxy", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "observed-target"},
		{Class: prefix + "Hidden", Bean: "factoryProxy", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "proxy-target"},
		{Class: "seed.LifecycleConfig", Bean: "lifecycleConfig", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "observed-singleton"},
		{Class: prefix + "Target", Bean: "proxiedCounter", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "observed-target"},
		{Class: prefix + "Target", Bean: "proxiedCounter", Phase: "init", Method: "start", Source: "definition", InitOrigin: "observed-target"},
		{Class: prefix + "Raw", Bean: "relay", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "init-identity-changed"},
		{Class: prefix + "Unseen", Bean: "unseen", Phase: "init", Method: "afterPropertiesSet", Source: "interface", InitOrigin: "missing-init-observation"},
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
	confirmed := 0
	for _, row := range comparison.Observed {
		switch row.Bean {
		case "factoryProxy", "cglibFactory", "addedInterface", "ahead", "relay", "unseen":
			if row.Status != "uncertain" {
				t.Errorf("unproven identity treated as certain: %+v", row)
			}
		case "cglibWrapped", "exposedProxy", "asyncWorker", "proxiedCounter":
			if row.Status != "matched" {
				t.Errorf("initialized target was not confirmed: %+v", row)
			}
			confirmed++
		}
	}
	counts := report.Summary.Lifecycle[0]
	t.Logf("proxy fixture lifecycle counts %+v", counts)
	reasons := map[string]int{"proxy-target": 2, "wrapper-interface": 1, "init-identity-changed": 2, "missing-init-observation": 1}
	if confirmed != 6 || counts.Uncertain != 6 || !maps.Equal(counts.UncertainByReason, reasons) {
		t.Errorf("confirmed %d post-init rows, counts %+v", confirmed, counts)
	}
	for _, host := range []string{"Hidden", "Early", "Raw", "Unseen"} {
		want := sweep.ExpectedCallback{Class: "seed/LifecycleConfig$" + host, Role: "org/springframework/beans/factory/InitializingBean"}
		if !slices.Contains(comparison.Unconfirmed, want) {
			t.Errorf("%s missing from unconfirmed: %+v", host, comparison.Unconfirmed)
		}
	}
}
