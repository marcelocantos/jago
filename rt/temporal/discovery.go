// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/rt/temporal/slice"
)

// discovery is what WorkersAutoDiscoveryProperties (1.38.0) decides
// under a configuration.
type discovery struct {
	packages, workflowPackages []string
	value                      map[string]string
}

// readDiscovery reads spring.temporal's auto-discovery settings. The
// deprecated packages may not stand beside enabled, workflow-packages,
// register-activity-beans or register-nexus-service-beans, as the
// starter refuses. Explicit spring.temporal.workers and start-workers
// other than true change which workers exist or whether they start, and
// the Go workers do not model them: they are refused by name.
func readDiscovery(env Env, what string) (*discovery, error) {
	props, err := env.Bind(slice.Prefix)
	if err != nil {
		return nil, fmt.Errorf("rt/temporal: %s: %w", slice.Prefix, err)
	}
	const d = "workersautodiscovery."
	out := &discovery{value: map[string]string{}}
	var set []string
	list := func(v string) (l []string) {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				l = append(l, p)
			}
		}
		return l
	}
	for k, v := range props {
		f := slice.Flat(k)
		switch {
		case f == "workers" || strings.HasPrefix(f, "workers.") || strings.HasPrefix(f, "workers["):
			return nil, fmt.Errorf("rt/temporal: %s.%s: workers configured in spring.temporal.workers are not modelled for converted %s", slice.Prefix, k, what)
		case f == "startworkers" && !strings.EqualFold(strings.TrimSpace(v), "true"):
			return nil, fmt.Errorf("rt/temporal: %s.%s=%s: start-workers other than true is not modelled for converted %s", slice.Prefix, k, v, what)
		case f == d+"packages" || strings.HasPrefix(f, d+"packages["):
			out.packages = append(out.packages, list(v)...)
		case f == d+"workflowpackages" || strings.HasPrefix(f, d+"workflowpackages["):
			out.workflowPackages = append(out.workflowPackages, list(v)...)
			set = append(set, "workflowpackages")
		case strings.HasPrefix(f, d):
			name, _, _ := strings.Cut(strings.TrimPrefix(f, d), "[")
			set = append(set, name)
			out.value[name] = strings.TrimSpace(v)
		}
	}
	for _, s := range set {
		if len(out.packages) > 0 && (s == "enabled" || s == "workflowpackages" || s == "registeractivitybeans" || s == "registernexusservicebeans") {
			return nil, fmt.Errorf("rt/temporal: %s.workers-auto-discovery.packages is set beside %s, which the starter refuses", slice.Prefix, s)
		}
	}
	return out, nil
}

// ActivityDiscovery reports whether the starter, under env, registers
// auto-discovered activity beans on workers it starts (🎯T40): a binary
// that runs converted activities runs them only where the JVM would.
// Activity beans are registered when register-activity-beans is true,
// or, unset, when enabled is true or packages is not empty.
func ActivityDiscovery(env Env) error {
	d, err := readDiscovery(env, "activities")
	if err != nil {
		return err
	}
	register := len(d.packages) > 0 || strings.EqualFold(d.value["enabled"], "true")
	if v, ok := d.value["registeractivitybeans"]; ok {
		register = strings.EqualFold(v, "true")
	}
	if !register {
		return fmt.Errorf("rt/temporal: %s.workers-auto-discovery registers no activity beans under this configuration (none of register-activity-beans, enabled or packages turns it on), but this binary runs converted activities", slice.Prefix)
	}
	return nil
}

// WorkflowDiscovery reports whether the starter, under env, registers
// the @WorkflowImpl classes of package pkg (dotted) (🎯T39): it scans
// the class path under each of packages and workflow-packages, so a
// class is registered when one of them is its package or an enclosing
// one.
func WorkflowDiscovery(env Env, pkg string) error {
	d, err := readDiscovery(env, "workflows")
	if err != nil {
		return err
	}
	roots := append(append([]string{}, d.packages...), d.workflowPackages...)
	for _, r := range roots {
		if pkg == r || strings.HasPrefix(pkg, r+".") {
			return nil
		}
	}
	return fmt.Errorf("rt/temporal: %s.workers-auto-discovery scans %v under this configuration, which does not cover package %s, but this binary runs its converted workflows", slice.Prefix, roots, pkg)
}
