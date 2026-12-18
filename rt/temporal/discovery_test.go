// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"strings"
	"testing"
)

type mapEnv map[string]string

func (m mapEnv) Bind(prefix string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range m {
		if rest, ok := strings.CutPrefix(k, prefix+"."); ok {
			out[rest] = v
		}
	}
	return out, nil
}

// A converted activity runs only where the starter would register its
// bean: WorkersAutoDiscoveryProperties.isRegisterActivityBeans (1.38.0)
// and WorkersAutoDiscoveryProperties' refusal of packages beside the
// newer switches. Anything the Go worker does not model is refused by
// name: explicit workers and start-workers other than true.
func TestActivityDiscovery(t *testing.T) {
	const d = "spring.temporal.workers-auto-discovery."
	for _, tc := range []struct {
		name string
		env  mapEnv
		ok   bool
		why  string
	}{
		{"packages", mapEnv{d + "packages": "a.b"}, true, ""},
		{"indexed packages, relaxed", mapEnv{"spring.temporal.workersAutoDiscovery.packages[0]": "a.b"}, true, ""},
		{"register-activity-beans", mapEnv{d + "workflow-packages": "a.b", d + "register-activity-beans": "true"}, true, ""},
		{"enabled", mapEnv{d + "enabled": "TRUE"}, true, ""},
		{"start-workers true", mapEnv{d + "packages": "a.b", "spring.temporal.start-workers": "true"}, true, ""},
		{"nothing set", mapEnv{}, false, "registers no activity beans"},
		{"workflow-packages alone", mapEnv{d + "workflow-packages": "a.b"}, false, "registers no activity beans"},
		{"switched off", mapEnv{d + "enabled": "true", d + "register-activity-beans": "false"}, false, "registers no activity beans"},
		{"packages beside enabled", mapEnv{d + "packages": "a.b", d + "enabled": "true"}, false, "the starter refuses"},
		{"empty packages", mapEnv{d + "packages": ""}, false, "registers no activity beans"},
		{"start-workers false", mapEnv{d + "packages": "a.b", "spring.temporal.start-workers": "false"}, false, "start-workers"},
		{"explicit workers", mapEnv{d + "packages": "a.b", "spring.temporal.workers[0].task-queue": "q"}, false, "spring.temporal.workers"},
	} {
		err := ActivityDiscovery(tc.env)
		switch {
		case tc.ok && err != nil:
			t.Errorf("%s: refused: %v", tc.name, err)
		case !tc.ok && err == nil:
			t.Errorf("%s: accepted", tc.name)
		case !tc.ok && !strings.Contains(err.Error(), tc.why):
			t.Errorf("%s: %v does not say %q", tc.name, err, tc.why)
		}
	}
}

// A converted workflow runs only where the starter's class path scan
// would find its class: under packages or workflow-packages.
func TestWorkflowDiscovery(t *testing.T) {
	const d = "spring.temporal.workers-auto-discovery."
	for _, tc := range []struct {
		name string
		env  mapEnv
		ok   bool
		why  string
	}{
		{"workflow-packages", mapEnv{d + "workflow-packages": "a.b"}, true, ""},
		{"enclosing package", mapEnv{d + "workflow-packages": "a"}, true, ""},
		{"packages", mapEnv{d + "packages": "x, a.b"}, true, ""},
		{"indexed, relaxed", mapEnv{"spring.temporal.workersAutoDiscovery.workflowPackages[1]": "a.b"}, true, ""},
		{"a prefix that is not a package", mapEnv{d + "workflow-packages": "a.bc"}, false, "does not cover"},
		{"nothing set", mapEnv{}, false, "does not cover"},
		{"another package", mapEnv{d + "workflow-packages": "a.c"}, false, "does not cover"},
		{"packages beside workflow-packages", mapEnv{d + "packages": "a.b", d + "workflow-packages": "a.b"}, false, "the starter refuses"},
		{"start-workers false", mapEnv{d + "workflow-packages": "a.b", "spring.temporal.start-workers": "false"}, false, "start-workers"},
		{"explicit workers", mapEnv{d + "workflow-packages": "a.b", "spring.temporal.workers[0].task-queue": "q"}, false, "spring.temporal.workers"},
	} {
		err := WorkflowDiscovery(tc.env, "a.b")
		switch {
		case tc.ok && err != nil:
			t.Errorf("%s: refused: %v", tc.name, err)
		case !tc.ok && err == nil:
			t.Errorf("%s: accepted", tc.name)
		case !tc.ok && !strings.Contains(err.Error(), tc.why):
			t.Errorf("%s: %v does not say %q", tc.name, err, tc.why)
		}
	}
}
