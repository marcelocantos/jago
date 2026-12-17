// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"sort"
	"strings"
	"testing"
)

func TestEntryPropertyKeysAreMatchedAsSpringBindsThem(t *testing.T) {
	const prefix = "spring.temporal.workers"
	for _, tc := range []struct {
		name, file, body string
		want             bool
	}{
		{"indexed", "application.properties", "spring.temporal.workers[0].task-queue=q\n", true},
		{"mapped", "application.properties", "spring.temporal.workers.orders.task-queue = q\n", true},
		{"colon separator", "application.properties", "spring.temporal.workers[0].task-queue: q\n", true},
		{"continued line", "application.properties", "a=b\\\nc\nspring.temporal.workers.x.y=1\n", true},
		{"commented", "application.properties", "#spring.temporal.workers[0].task-queue=q\n!spring.temporal.workers.x=1\n", false},
		{"discovery sibling", "application.properties", "spring.temporal.workers-auto-discovery.packages=p\n", false},
		{"other namespace", "application.properties", "spring.temporal.namespace=n\nspring.temporal.worker=1\n", false},
		{"yaml list", "application.yml", "spring:\n  temporal:\n    workers:\n      - task-queue: q\n", true},
		{"yaml map", "application.yaml", "spring:\n  temporal:\n    workers:\n      orders: {task-queue: q}\n", true},
		{"yaml flat key", "application.yaml", "spring.temporal.workers[0].task-queue: q\n", true},
		{"yaml second document", "application.yml", "server:\n  port: 1\n---\nspring:\n  temporal:\n    workers:\n      a: {}\n", true},
		{"yaml discovery", "application.yml", "spring:\n  temporal:\n    workers-auto-discovery:\n      packages: [p]\n", false},
		{"yaml that does not parse", "application.yml", "spring:\n  temporal:\n    workers:\n      - [unclosed\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := false
			keys := configKeys(tc.file, []byte(tc.body))
			for _, key := range keys {
				got = got || keyBelow(key, prefix)
			}
			if got != tc.want {
				sort.Strings(keys)
				t.Fatalf("keys %s: below %s = %v, want %v", strings.Join(keys, " "), prefix, got, tc.want)
			}
		})
	}
}
