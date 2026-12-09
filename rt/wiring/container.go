// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import (
	"fmt"
	"sort"
	"strings"
)

// Factory builds one bean. It asks the container for its dependencies.
type Factory func(c *Container) (any, error)

// Container instantiates the registered candidates that Go implements,
// lazily and once each, resolving dependencies as Spring does: by
// type, then primary, then by name.
type Container struct {
	ctx       *Context
	factories map[string]Factory // by candidate source
	beans     map[*Candidate]any
	building  map[*Candidate]bool
	// Order is the order beans were finished in, for shutdown.
	Order []*Candidate
}

// RegionError reports a configuration outside the supported region: a
// bean that the configuration selects and that Go does not implement.
type RegionError struct {
	// Need is what was asked for; Candidate is what the configuration
	// selected to provide it.
	Need      string
	Candidate *Candidate
	// Keys are the configuration keys consulted by the guards that
	// selected it, with the values that keep the configuration inside
	// the region where known.
	Keys []string
}

func (e *RegionError) Error() string {
	msg := fmt.Sprintf("configuration outside the supported region: %s would be provided by %s (%s), which this binary does not implement", e.Need, e.Candidate.Name, e.Candidate.Source)
	if len(e.Keys) > 0 {
		msg += "; it is selected by: " + strings.Join(e.Keys, "; ")
	}
	return msg
}

// NewContainer prepares a container over an evaluated context.
func NewContainer(ctx *Context, factories map[string]Factory) *Container {
	return &Container{ctx: ctx, factories: factories, beans: map[*Candidate]any{}, building: map[*Candidate]bool{}}
}

// Select returns the registered candidate that satisfies an injection
// point of the given type, parameter name and optional qualifier, or
// nil when none is registered.
func (c *Container) Select(typ, name, qualifier string) (*Candidate, error) {
	found := c.ctx.OfType(typ)
	if qualifier != "" {
		var q []*Candidate
		for _, f := range found {
			if f.Name == qualifier {
				q = append(q, f)
			}
		}
		found = q
	}
	switch len(found) {
	case 0:
		return nil, nil
	case 1:
		return found[0], nil
	}
	var primary, regular []*Candidate
	for _, f := range found {
		if f.Primary {
			primary = append(primary, f)
		}
		if !f.Fallback {
			regular = append(regular, f)
		}
	}
	switch {
	case len(primary) == 1:
		return primary[0], nil
	case len(primary) > 1:
		return nil, fmt.Errorf("wiring: more than one primary bean of type %s: %s", dotted(typ), names(primary))
	case len(regular) == 1:
		return regular[0], nil
	}
	for _, f := range found {
		if f.Name == name {
			return f, nil
		}
	}
	return nil, fmt.Errorf("wiring: expected a single bean of type %s but found %d: %s", dotted(typ), len(found), names(found))
}

func names(cs []*Candidate) string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Name
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func dotted(s string) string { return strings.ReplaceAll(s, "/", ".") }

// Get builds (once) and returns the bean for an injection point. A
// missing bean is an error unless optional is set, in which case nil
// is returned.
func (c *Container) Get(typ, name, qualifier string, optional bool) (any, error) {
	cand, err := c.Select(typ, name, qualifier)
	if err != nil {
		return nil, err
	}
	if cand == nil {
		if optional {
			return nil, nil
		}
		return nil, fmt.Errorf("wiring: no bean of type %s is registered for %q under this configuration", dotted(typ), name)
	}
	return c.Build(cand, "a bean of type "+dotted(typ))
}

// All builds and returns every registered bean of a type, in
// registration order (an injected List<T>).
func (c *Container) All(typ string) ([]any, error) {
	var out []any
	for _, cand := range c.ctx.OfType(typ) {
		b, err := c.Build(cand, "a bean of type "+dotted(typ))
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// Build instantiates one registered candidate.
func (c *Container) Build(cand *Candidate, need string) (any, error) {
	if b, ok := c.beans[cand]; ok {
		return b, nil
	}
	f := c.factories[cand.Source]
	if f == nil {
		return nil, &RegionError{Need: need, Candidate: cand, Keys: c.keysOf(cand)}
	}
	if c.building[cand] {
		return nil, fmt.Errorf("wiring: bean %s depends on itself through its constructor", cand.Name)
	}
	c.building[cand] = true
	defer delete(c.building, cand)
	b, err := f(c)
	if err != nil {
		return nil, err
	}
	c.beans[cand] = b
	c.Order = append(c.Order, cand)
	return b, nil
}

// ByName builds the registered candidate with the given bean name.
func (c *Container) ByName(name string) (any, error) {
	cand := c.ctx.byName[name]
	if cand == nil {
		return nil, fmt.Errorf("wiring: no bean named %q is registered under this configuration", name)
	}
	return c.Build(cand, "bean "+name)
}

// keysOf describes the guards that let a candidate in.
func (c *Container) keysOf(cand *Candidate) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(gs []Guard)
	walk = func(gs []Guard) {
		for _, g := range gs {
			switch g.Kind {
			case OnGate:
				if seen[g.Gate] {
					continue
				}
				seen[g.Gate] = true
				if gate := c.ctx.Gates[g.Gate]; gate != nil {
					walk(gate.Guards)
					for _, imp := range gate.Importers {
						walk([]Guard{{Kind: OnGate, Gate: imp}})
					}
				}
			case OnProperty, OnProfile, OnThreading, OnWebApplication, OnNotWebApplication, Custom, Asserted:
				if g.Why != "" && !seen[g.Why] {
					seen[g.Why] = true
					out = append(out, g.Why)
				}
			}
		}
	}
	walk(cand.Guards)
	return out
}
