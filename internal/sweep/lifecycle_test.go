// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"reflect"
	"slices"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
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
	loaded, err := appjar.Load(app, nil)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	rep := RunWithFacts(loaded, cat, &packs.Model{}, Facts{Boots: []Boot{{
		Config: "empty", Lifecycle: &witness.Lifecycle{Callbacks: []witness.Callback{}, Problems: []string{}},
	}}})
	want := []ExpectedCallback{
		{"a/First", beanAnnotation, "init", "start"},
		{"a/Inferred", beanAnnotation, "destroy", "close"},
		{"a/Last", beanAnnotation, "init", "start"},
	}
	if !slices.Equal(rep.Lifecycle[0].Unconfirmed, want) {
		t.Fatalf("got obligations %+v, want %+v", rep.Lifecycle[0].Unconfirmed, want)
	}
	participants := participantsOf(rep)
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
		{Class: "app.A", Source: "annotation", Annotation: "jakarta.annotation.PreDestroy", Phase: "destroy", Method: "stop"},
		{Class: "app.A", Source: "annotation", InitOrigin: "observed-singleton", Annotation: "jakarta.annotation.PostConstruct", Phase: "init", Method: "start"},
		{Class: "app.B", Source: "annotation", InitOrigin: "observed-singleton", Annotation: "jakarta.annotation.PostConstruct", Phase: "init", Method: "start"},
		{Class: "app.B", Bean: "b", Source: "interface", Phase: "destroy", Method: "destroy"},
		{Class: "app.C", Bean: "c", Source: "interface", InitOrigin: "observed-singleton", Phase: "init", Method: "afterPropertiesSet"},
		{Class: "lib.D", Bean: "d", Source: "adapter", Phase: "destroy", Method: "close"},
		{Class: "lib.D", Bean: "e", Source: "definition", InitOrigin: "observed-singleton", Phase: "init", Method: "init"},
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
		{Class: "app.A", Source: "annotation", InitOrigin: "observed-singleton", Annotation: "jakarta.annotation.PostConstruct", Phase: "init", Method: "init"},
		{Class: "lib.D", Bean: "d", Source: "definition", InitOrigin: "observed-singleton", Phase: "init", Method: "start"},
	}}}
	got := s.compareLifecycle(participants, boot)
	want := []ExpectedCallback{
		{Class: "app/A", Role: preDestroy},
		{Class: "lib/D", Role: beanAnnotation, Phase: "destroy", Method: "close"},
	}
	if !slices.Equal(got.Unconfirmed, want) || !reflect.DeepEqual(got.summary(), LifecycleSummary{Config: "partial", Matched: 2, Unconfirmed: 2}) {
		t.Fatalf("partial matches hid a callback: %+v", got)
	}
}

func TestLifecycleProvenance(t *testing.T) {
	s := &sweeper{
		kept:      map[string]bool{"app/A": true, "app/Hidden": true},
		lifecycle: map[string][]factoryCallback{"app/Hidden": {{"init", "start"}}},
	}
	participants := []Participant{
		{Class: "app/A", Kind: "annotated-callback", Via: []string{postConstruct, legacyPostConstruct}},
		{Class: "app/Hidden", Kind: "lifecycle", Via: []string{initializing, beanAnnotation}},
	}
	boot := Boot{Config: "provenance", Lifecycle: &witness.Lifecycle{Problems: []string{}, Callbacks: []witness.Callback{
		{Class: "app.A", Source: "annotation", InitOrigin: "observed-singleton", Phase: "init", Method: "init", Annotation: "javax.annotation.PostConstruct"},
		{Class: "app.A", Source: "annotation", Phase: "init", Method: "other"},
		{Class: "app.Hidden", Bean: "factoryProxy", Source: "interface", Phase: "init", Method: "afterPropertiesSet", InitOrigin: "proxy-target"},
		{Class: "app.Hidden", Bean: "wrapped", Source: "definition", Phase: "init", Method: "start", InitOrigin: "proxy-target"},
		{Class: "app.Hidden", Bean: "legacy", Source: "interface", Phase: "init", Method: "afterPropertiesSet"},
	}}}
	got := s.compareLifecycle(participants, boot)
	want := []ExpectedCallback{
		{Class: "app/A", Role: postConstruct},
		{Class: "app/Hidden", Role: initializing},
		{Class: "app/Hidden", Role: beanAnnotation, Phase: "init", Method: "start"},
	}
	summary := LifecycleSummary{Config: "provenance", Matched: 1, Uncertain: 4, Unconfirmed: 3,
		UncertainByReason: map[string]int{"proxy-target": 2, "unknown-init-origin": 1, "annotation-identity": 1}}
	if !slices.Equal(got.Unconfirmed, want) || !reflect.DeepEqual(got.summary(), summary) {
		t.Fatalf("unsupported confirmation: %+v", got)
	}
}

func TestLifecycleRequiresPositiveInitIdentity(t *testing.T) {
	s := &sweeper{
		kept:      map[string]bool{"app/A": true},
		lifecycle: map[string][]factoryCallback{"app/A": {{"init", "start"}}},
	}
	participants := []Participant{{
		Class: "app/A", Kind: "lifecycle", Kinds: []string{"annotated-callback"},
		Via: []string{initializing, beanAnnotation, postConstruct},
	}}
	for _, tc := range []struct{ origin, reason string }{
		{"", "unknown-init-origin"}, {"unrecognized", "unknown-init-origin"},
		{"singleton", "legacy-singleton"},
		{"missing-init-observer", "missing-init-observer"},
		{"missing-init-observation", "missing-init-observation"},
		{"incomplete-init-observation", "incomplete-init-observation"},
		{"cleared-init-observation", "cleared-init-observation"},
		{"ambiguous-init-observation", "ambiguous-init-observation"},
		{"init-identity-changed", "init-identity-changed"},
		{"exposed-identity-changed", "exposed-identity-changed"},
	} {
		boot := Boot{Lifecycle: &witness.Lifecycle{Problems: []string{}, Callbacks: []witness.Callback{
			{Class: "app.A", Bean: "a", Source: "interface", Phase: "init", Method: "afterPropertiesSet", InitOrigin: tc.origin},
			{Class: "app.A", Bean: "a", Source: "definition", Phase: "init", Method: "start", InitOrigin: tc.origin},
			{Class: "app.A", Source: "annotation", Phase: "init", Method: "init", Annotation: "jakarta.annotation.PostConstruct", InitOrigin: tc.origin},
		}}}
		got := s.compareLifecycle(participants, boot)
		want := LifecycleSummary{Uncertain: 3, Unconfirmed: 3, UncertainByReason: map[string]int{tc.reason: 3}}
		if !reflect.DeepEqual(got.summary(), want) {
			t.Errorf("origin %q: %+v, want %+v", tc.origin, got, want)
		}
	}
}
