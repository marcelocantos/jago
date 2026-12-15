// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"slices"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/witness"
)

// A destroyMethod element must never discard a preceding initMethod.
// Both orders are legal, including when inferred destruction is disabled.
func TestIndependentFactoryPhases(t *testing.T) {
	stubs := classDir(t, compiled(t, map[string]string{
		"org/springframework/context/annotation/Bean.java": `package org.springframework.context.annotation;
			@java.lang.annotation.Retention(java.lang.annotation.RetentionPolicy.RUNTIME) public @interface Bean { String initMethod(); String destroyMethod(); }`,
	}, ""))
	app := classDir(t, compiled(t, map[string]string{
		"a/First.java":    `package a; class First { public void start() {} }`,
		"a/Last.java":     `package a; class Last { public void start() {} }`,
		"a/Inferred.java": `package a; class Inferred { public void close() {} }`,
		"a/Config.java": `package a; import org.springframework.context.annotation.Bean;
			class Config {
				@Bean(initMethod="start", destroyMethod="") First first() { return new First(); }
				@Bean(destroyMethod="", initMethod="start") Last last() { return new Last(); }
				@Bean(destroyMethod="(inferred)", initMethod="") Inferred inferred() { return new Inferred(); }
			}`,
	}, stubs))
	participants := participantsOf(sweepJar(t, app))
	for _, host := range []string{"a/First", "a/Last", "a/Inferred"} {
		if participants[host] != "lifecycle" {
			t.Errorf("%s lost its lifecycle method: %v", host, participants)
		}
	}
}

func TestLifecycleRoles(t *testing.T) {
	s := &sweeper{
		app:       &appjar.App{Classes: map[string]*appjar.Entry{"framework/Base": {}}},
		kept:      map[string]bool{"app/A": true, "app/B": true, "app/C": true, "lib/D": true},
		lifecycle: map[string][]factoryCallback{"lib/D": {{"destroy", "close"}}},
	}
	p := []Participant{
		{Class: "app/A", Kind: "definition-phase", Kinds: []string{"definition-phase", "annotated-callback"}, Via: []string{preDestroy}},
		{Class: "app/B", Kind: "lifecycle", Via: []string{initializing}},
		{Class: "lib/D", Kind: "lifecycle", Via: []string{beanAnnotation}},
	}
	boot := Boot{Config: "one", Lifecycle: &witness.Lifecycle{Problems: []string{}, Callbacks: []witness.Callback{
		{Class: "app.A", Source: "annotation", Phase: "destroy", Method: "stop"},
		{Class: "app.A", Source: "annotation", Phase: "init", Method: "start"},
		{Class: "app.B", Source: "annotation", Phase: "init", Method: "start"},
		{Class: "app.B", Bean: "b", Source: "interface", Phase: "destroy", Method: "destroy"},
		{Class: "app.C", Bean: "c", Source: "interface", Phase: "init", Method: "afterPropertiesSet"},
		{Class: "lib.D", Bean: "d", Source: "adapter", Phase: "destroy", Method: "close"},
		{Class: "lib.D", Bean: "e", Source: "definition", Phase: "init", Method: "init"},
		{Class: "framework.Base", Bean: "base", Source: "adapter", Phase: "destroy", Method: "close"},
		{Class: "generated.Proxy", Bean: "proxy", Source: "adapter", Phase: "destroy", Method: "close"},
	}}}
	got := s.compareLifecycle(p, boot)
	var statuses []string
	for _, row := range got.Observed {
		statuses = append(statuses, row.Status)
	}
	want := []string{"matched", "missing-role", "wrong-kind", "missing-role", "missing-participant", "matched", "missing-factory-method"}
	if !slices.Equal(statuses, want) || !slices.Equal(got.Unconfirmed, []ExpectedCallback{{Class: "app/B", Role: initializing}}) ||
		got.OutsideScope != 1 || len(got.Unresolved) != 1 || len(got.Problems) != 0 {
		t.Fatalf("wrong comparison: %+v", got)
	}
	if boot.Lifecycle.Callbacks[0].Class != "app.A" {
		t.Fatal("comparison changed the original recording")
	}
	for _, incomplete := range []*witness.Lifecycle{
		nil, {}, {Problems: []string{}, Callbacks: []witness.Callback{{}}},
		{Problems: []string{"missing disposal metadata"}, Callbacks: []witness.Callback{}},
	} {
		got := s.compareLifecycle(p, Boot{Lifecycle: incomplete})
		if len(got.Problems) == 0 || len(got.Unconfirmed) != 0 {
			t.Fatalf("reported absence on incomplete evidence: %+v", got)
		}
	}
}

func TestLifecyclePartialMatchOnSameHost(t *testing.T) {
	s := &sweeper{
		kept:      map[string]bool{"app/A": true, "lib/D": true},
		lifecycle: map[string][]factoryCallback{"lib/D": {{"init", "start"}, {"destroy", "close"}}},
	}
	participants := []Participant{
		{Class: "app/A", Kind: "annotated-callback", Via: []string{postConstruct, preDestroy}},
		{Class: "lib/D", Kind: "lifecycle", Via: []string{beanAnnotation}},
	}
	boot := Boot{Config: "partial", Lifecycle: &witness.Lifecycle{Problems: []string{}, Callbacks: []witness.Callback{
		{Class: "app.A", Source: "annotation", Phase: "init", Method: "init"},
		{Class: "lib.D", Bean: "d", Source: "definition", Phase: "init", Method: "start"},
	}}}
	got := s.compareLifecycle(participants, boot)
	want := []ExpectedCallback{
		{Class: "app/A", Role: preDestroy},
		{Class: "lib/D", Role: beanAnnotation, Phase: "destroy", Method: "close"},
	}
	if !slices.Equal(got.Unconfirmed, want) || got.summary() != (LifecycleSummary{Config: "partial", Matched: 2, Unconfirmed: 2}) {
		t.Fatalf("partial matches hid a callback: %+v", got)
	}
}
