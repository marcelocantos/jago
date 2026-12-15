// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"fmt"
	"slices"
	"strings"

	"github.com/marcelocantos/jago/internal/witness"
)

// Facts keeps the union of witnessed beans for reachability and each
// individual boot for comparison. A callback in one configuration says
// nothing about whether another configuration installed it.
type Facts struct {
	Beans []Witnessed
	Boots []Boot
}

type Boot struct {
	Config    string
	Lifecycle *witness.Lifecycle
}

// LifecycleComparison covers application and kept library hosts. The
// witness retains the original names of out-of-scope and generated types.
type LifecycleComparison struct {
	Config       string             `json:"config"`
	Observed     []Registration     `json:"observed"`
	OutsideScope int                `json:"outside_scope"`
	Unresolved   []witness.Callback `json:"unresolved_hosts,omitempty"`
	Unconfirmed  []string           `json:"unconfirmed_hosts,omitempty"`
	Problems     []string           `json:"problems,omitempty"`
}

// Registration carries the evidence and the result of looking up its host
// and role. A matching participant does not establish a call happened.
type Registration struct {
	witness.Callback
	ExpectedKind string `json:"expected_kind"`
	Status       string `json:"status"`
}

const (
	initializing        = "org/springframework/beans/factory/InitializingBean"
	disposable          = "org/springframework/beans/factory/DisposableBean"
	postConstruct       = "jakarta/annotation/PostConstruct"
	preDestroy          = "jakarta/annotation/PreDestroy"
	legacyPostConstruct = "javax/annotation/PostConstruct"
	legacyPreDestroy    = "javax/annotation/PreDestroy"
)

// A listener is also a lifecycle participant and an event handler is
// also an annotated callback. Neither suffices to explain a destroy hook.
func lifecycleRole(c witness.Callback) (string, []string) {
	switch c.Source {
	case "interface":
		if c.Phase == "init" && c.Method == "afterPropertiesSet" {
			return "lifecycle", []string{initializing}
		}
		if c.Phase == "destroy" && c.Method == "destroy" {
			return "lifecycle", []string{disposable}
		}
	case "annotation":
		switch c.Phase {
		case "init":
			return "annotated-callback", []string{postConstruct, legacyPostConstruct}
		case "destroy":
			return "annotated-callback", []string{preDestroy, legacyPreDestroy}
		}
	case "definition", "adapter":
		if c.Source == "definition" && c.Phase == "init" || c.Source == "adapter" && c.Phase == "destroy" {
			return "lifecycle", []string{beanAnnotation}
		}
	}
	return "", nil
}

func (s *sweeper) compareLifecycle(participants []Participant, boot Boot) LifecycleComparison {
	out := LifecycleComparison{Config: boot.Config}
	life := boot.Lifecycle
	if life == nil {
		out.Problems = []string{"this boot did not record lifecycle registrations"}
		return out
	}
	out.Problems = slices.Clone(life.Problems)
	if life.Callbacks == nil || life.Problems == nil {
		out.Problems = append(out.Problems, "incomplete lifecycle record")
	}
	byClass := make(map[string]Participant, len(participants))
	unconfirmed := map[string]bool{}
	for _, p := range participants {
		byClass[p.Class] = p
		for _, via := range p.Via {
			switch via {
			case initializing, disposable, postConstruct, preDestroy, legacyPostConstruct, legacyPreDestroy:
				unconfirmed[p.Class] = true
			}
		}
		if len(s.lifecycle[p.Class]) != 0 {
			unconfirmed[p.Class] = true
		}
	}
	out.Observed = []Registration{}
	for i, c := range life.Callbacks {
		kind, reasons := lifecycleRole(c)
		if c.Class == "" || c.Method == "" || kind == "" || c.Bean == "" && c.Source != "annotation" {
			out.Problems = append(out.Problems, fmt.Sprintf("invalid lifecycle callback at index %d", i))
			continue
		}
		c.Class = strings.ReplaceAll(c.Class, ".", "/")
		if !s.kept[c.Class] {
			if s.app.Classes[c.Class] == nil {
				out.Unresolved = append(out.Unresolved, c)
			} else {
				out.OutsideScope++
			}
			continue
		}
		p, found := byClass[c.Class]
		row := Registration{Callback: c, ExpectedKind: kind}
		switch {
		case !found:
			row.Status = "missing-participant"
		case p.Kind != kind && !slices.Contains(p.Kinds, kind):
			row.Status = "wrong-kind"
		case !slices.ContainsFunc(reasons, func(reason string) bool { return slices.Contains(p.Via, reason) }):
			row.Status = "missing-role"
		case reasons[0] == beanAnnotation && !slices.Contains(s.lifecycle[c.Class], factoryCallback{c.Phase, c.Method}):
			row.Status = "missing-factory-method"
		default:
			row.Status = "matched"
			delete(unconfirmed, c.Class)
		}
		out.Observed = append(out.Observed, row)
	}
	// A failed observation cannot even give negative information.
	if len(out.Problems) == 0 {
		out.Unconfirmed = sortedKeys(unconfirmed)
	}
	return out
}
