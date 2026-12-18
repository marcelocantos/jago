// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
)

// The keys under an entry property are read as Spring's binder reads
// them, from every source of the reference configuration.
func TestEntryKeysAreMatchedAsSpringBindsThem(t *testing.T) {
	const prefix = "spring.temporal.workers"
	for _, tc := range []struct {
		name, file, body string
		env, args        []string
		want             string // "set", "unset" or "undecided"
	}{
		{name: "indexed", file: "application.properties", body: "spring.temporal.workers[0].task-queue=q\n", want: "set"},
		{name: "mapped", file: "application.properties", body: "spring.temporal.workers.orders.task-queue = q\n", want: "set"},
		{name: "colon separator", file: "application.properties", body: "spring.temporal.workers[0].task-queue: q\n", want: "set"},
		{name: "continued line", file: "application.properties", body: "a=b\\\nc\nspring.temporal.workers.x.y=1\n", want: "set"},
		{name: "commented", file: "application.properties", body: "#spring.temporal.workers[0].task-queue=q\n!spring.temporal.workers.x=1\n", want: "unset"},
		{name: "discovery sibling", file: "application.properties", body: "spring.temporal.workers-auto-discovery.packages=p\n", want: "unset"},
		{name: "other namespace", file: "application.properties", body: "spring.temporal.namespace=n\nspring.temporal.worker=1\n", want: "unset"},
		{name: "yaml list", file: "application.yml", body: "spring:\n  temporal:\n    workers:\n      - task-queue: q\n", want: "set"},
		{name: "yaml map", file: "application.yaml", body: "spring:\n  temporal:\n    workers:\n      orders: {task-queue: q}\n", want: "set"},
		{name: "yaml flat key", file: "application.yaml", body: "spring.temporal.workers[0].task-queue: q\n", want: "set"},
		{name: "yaml second document", file: "application.yml", body: "server:\n  port: 1\n---\nspring:\n  temporal:\n    workers:\n      a:\n        task-queue: q\n", want: "set"},
		{name: "yaml discovery", file: "application.yml", body: "spring:\n  temporal:\n    workers-auto-discovery:\n      packages: [p]\n", want: "unset"},
		{name: "yaml that does not parse", file: "application.yml", body: "spring:\n  temporal:\n    workers:\n      - [unclosed\n", want: "undecided"},
		{name: "environment", env: []string{"SPRING_TEMPORAL_WORKERS_0_TASKQUEUE=orders"}, want: "set"},
		{name: "argument", args: []string{"--spring.temporal.workers[0].task-queue=orders"}, want: "set"},
		{name: "system property", env: []string{"JAVA_TOOL_OPTIONS=-Dspring.temporal.workers[0].task-queue=orders"}, want: "set"},
		{name: "application json", env: []string{`SPRING_APPLICATION_JSON={"spring":{"temporal":{"workers":[{"task-queue":"q"}]}}}`}, want: "set"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := map[string][]byte{}
			if tc.file != "" {
				res[tc.file] = []byte(tc.body)
			}
			ix := &Index{App: &appjar.App{Resources: res, Classes: map[string]*appjar.Entry{}},
				Reference: &ReferenceConfig{Environ: tc.env, Args: tc.args}}
			d, keys := ix.EntryKeys(prefix, "temporal")
			got := "undecided"
			if d.Decided {
				got = "unset"
				if len(keys) != 0 {
					got = "set"
				}
			}
			if got != tc.want {
				t.Fatalf("%s: %s (keys %s, why %q), want %s", prefix, got, strings.Join(keys, " "), d.Why, tc.want)
			}
		})
	}
	// With no reference nothing is decided, and the prefix is kept for
	// the run's gap.
	ix := &Index{App: &appjar.App{Resources: map[string][]byte{}, Classes: map[string]*appjar.Entry{}}}
	if d, _ := ix.EntryKeys(prefix, "temporal"); d.Decided || ix.OutsideEntries()[prefix] != "temporal" {
		t.Fatalf("no reference: decided=%v outside=%v", d.Decided, ix.OutsideEntries())
	}
}
