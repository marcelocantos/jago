// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/rt/temporal/slice"
)

// ActivityDiscovery reports whether the starter, under env, registers
// auto-discovered activity beans on workers it starts (🎯T40): a binary
// that runs converted activities runs them only where the JVM would.
// It follows WorkersAutoDiscoveryProperties (1.38.0): the deprecated
// packages may not stand beside enabled, workflow-packages,
// register-activity-beans or register-nexus-service-beans; activity
// beans are registered when register-activity-beans is true, or, unset,
// when enabled is true or packages is not empty. Explicit
// spring.temporal.workers and start-workers other than true change
// which workers exist or whether they start, and the Go worker does not
// model them: they are refused by name.
func ActivityDiscovery(env Env) error {
	props, err := env.Bind(slice.Prefix)
	if err != nil {
		return fmt.Errorf("rt/temporal: %s: %w", slice.Prefix, err)
	}
	const d = "workersautodiscovery."
	var packages, set []string
	value := map[string]string{}
	for k, v := range props {
		f := slice.Flat(k)
		switch {
		case f == "workers" || strings.HasPrefix(f, "workers.") || strings.HasPrefix(f, "workers["):
			return fmt.Errorf("rt/temporal: %s.%s: workers configured in spring.temporal.workers are not modelled for converted activities", slice.Prefix, k)
		case f == "startworkers" && !strings.EqualFold(strings.TrimSpace(v), "true"):
			return fmt.Errorf("rt/temporal: %s.%s=%s: start-workers other than true is not modelled for converted activities", slice.Prefix, k, v)
		case f == d+"packages" || strings.HasPrefix(f, d+"packages["):
			for _, p := range strings.Split(v, ",") {
				if strings.TrimSpace(p) != "" {
					packages = append(packages, p)
				}
			}
		case strings.HasPrefix(f, d):
			name, _, _ := strings.Cut(strings.TrimPrefix(f, d), "[")
			set = append(set, name)
			value[name] = strings.TrimSpace(v)
		}
	}
	for _, s := range set {
		if len(packages) > 0 && (s == "enabled" || s == "workflowpackages" || s == "registeractivitybeans" || s == "registernexusservicebeans") {
			return fmt.Errorf("rt/temporal: %s.workers-auto-discovery.packages is set beside %s, which the starter refuses", slice.Prefix, s)
		}
	}
	register := len(packages) > 0 || strings.EqualFold(value["enabled"], "true")
	if v, ok := value["registeractivitybeans"]; ok {
		register = strings.EqualFold(v, "true")
	}
	if !register {
		return fmt.Errorf("rt/temporal: %s.workers-auto-discovery registers no activity beans under this configuration (none of register-activity-beans, enabled or packages turns it on), but this binary runs converted activities", slice.Prefix)
	}
	return nil
}
