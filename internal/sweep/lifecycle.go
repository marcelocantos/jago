// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"cmp"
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
	Scheduled *witness.Scheduled
}

// LifecycleComparison covers application and kept library hosts. The
// witness retains the original names of out-of-scope and generated types.
type LifecycleComparison struct {
	Config       string             `json:"config"`
	Observed     []Registration     `json:"observed"`
	OutsideScope int                `json:"outside_scope"`
	Unresolved   []witness.Callback `json:"unresolved_hosts,omitempty"`
	Unconfirmed  []ExpectedCallback `json:"unconfirmed,omitempty"`
	Problems     []string           `json:"problems,omitempty"`
}

// ExpectedCallback identifies one static obligation. Annotation and
// interface participants expose a role. Factory products expose both
// the phase and the method. A match cannot consume a sibling obligation.
type ExpectedCallback struct {
	Class  string `json:"class"`
	Role   string `json:"role"`
	Phase  string `json:"phase,omitempty"`
	Method string `json:"method,omitempty"`
}

type LifecycleSummary struct {
	Config            string         `json:"config"`
	Matched           int            `json:"matched"`
	Uncertain         int            `json:"uncertain"`
	UncertainByReason map[string]int `json:"uncertain_by_reason,omitempty"`
	Mismatches        int            `json:"mismatches"`
	Unconfirmed       int            `json:"unconfirmed"`
	OutsideScope      int            `json:"outside_scope"`
	Unresolved        int            `json:"unresolved_hosts"`
	Problems          int            `json:"problems"`
}

func (c LifecycleComparison) summary() LifecycleSummary {
	s := LifecycleSummary{Config: c.Config, OutsideScope: c.OutsideScope,
		Unconfirmed: len(c.Unconfirmed), Unresolved: len(c.Unresolved), Problems: len(c.Problems)}
	for _, row := range c.Observed {
		switch row.Status {
		case "matched":
			s.Matched++
		case "uncertain":
			s.Uncertain++
			if s.UncertainByReason == nil {
				s.UncertainByReason = make(map[string]int)
			}
			s.UncertainByReason[row.Uncertainty]++
		default:
			s.Mismatches++
		}
	}
	return s
}

// Registration carries the evidence and the result of looking up its host
// and role. A matching participant does not establish a call happened.
type Registration struct {
	witness.Callback
	ExpectedKind string `json:"expected_kind"`
	Status       string `json:"status"`
	Uncertainty  string `json:"uncertainty,omitempty"`
}

const (
	initializing        = "org/springframework/beans/factory/InitializingBean"
	disposable          = "org/springframework/beans/factory/DisposableBean"
	postConstruct       = "jakarta/annotation/PostConstruct"
	preDestroy          = "jakarta/annotation/PreDestroy"
	legacyPostConstruct = "javax/annotation/PostConstruct"
	legacyPreDestroy    = "javax/annotation/PreDestroy"
)

// The recording alone identifies the candidate role. Never pick a
// plausible role from the static participant.
func lifecycleRole(c witness.Callback) (kind, role string) {
	switch c.Source {
	case "interface":
		if c.Phase == "init" && c.Method == "afterPropertiesSet" {
			return "lifecycle", initializing
		}
		if c.Phase == "destroy" && c.Method == "destroy" {
			return "lifecycle", disposable
		}
	case "annotation":
		role = strings.ReplaceAll(c.Annotation, ".", "/")
		if c.Phase == "init" || c.Phase == "destroy" {
			if c.Phase == "init" && (role == postConstruct || role == legacyPostConstruct) ||
				c.Phase == "destroy" && (role == preDestroy || role == legacyPreDestroy) {
				return "annotated-callback", role
			}
			return "annotated-callback", ""
		}
	case "definition":
		if c.Phase == "init" {
			return "lifecycle", beanAnnotation
		}
	case "adapter":
		if c.Phase == "destroy" {
			return "lifecycle", beanAnnotation
		}
	}
	return "", ""
}

// The same positive identity requirement applies to every init source.
// Older "singleton" rows also covered beans the observer never saw.
func lifecycleUncertainty(c witness.Callback, role string) string {
	if role == "" {
		return "annotation-identity"
	}
	if c.Phase != "init" {
		return ""
	}
	switch c.InitOrigin {
	case "observed-singleton", "observed-target":
		return ""
	case "singleton":
		return "legacy-singleton"
	case "proxy-target", "wrapper-interface", "missing-init-observer", "missing-init-observation",
		"incomplete-init-observation", "cleared-init-observation", "ambiguous-init-observation",
		"init-identity-changed", "exposed-identity-changed":
		return c.InitOrigin
	default:
		return "unknown-init-origin"
	}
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
	unconfirmed := map[ExpectedCallback]bool{}
	for _, p := range participants {
		byClass[p.Class] = p
		for _, via := range p.Via {
			switch via {
			case initializing, disposable, postConstruct, preDestroy, legacyPostConstruct, legacyPreDestroy:
				unconfirmed[ExpectedCallback{Class: p.Class, Role: via}] = true
			}
		}
		for _, callback := range s.lifecycle[p.Class] {
			unconfirmed[ExpectedCallback{p.Class, beanAnnotation, callback.phase, callback.method}] = true
		}
	}
	out.Observed = []Registration{}
	for i, c := range life.Callbacks {
		kind, role := lifecycleRole(c)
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
		row := Registration{Callback: c, ExpectedKind: kind, Uncertainty: lifecycleUncertainty(c, role)}
		key := ExpectedCallback{Class: c.Class, Role: role}
		if key.Role == beanAnnotation {
			key.Phase, key.Method = c.Phase, c.Method
		}
		switch {
		case row.Uncertainty != "":
			row.Status = "uncertain"
		case !found:
			row.Status = "missing-participant"
		case p.Kind != kind && !slices.Contains(p.Kinds, kind):
			row.Status = "wrong-kind"
		case !slices.Contains(p.Via, role):
			row.Status = "missing-role"
		case key.Role == beanAnnotation && !slices.Contains(s.lifecycle[c.Class], factoryCallback{c.Phase, c.Method}):
			row.Status = "missing-factory-method"
		default:
			row.Status = "matched"
			delete(unconfirmed, key)
		}
		out.Observed = append(out.Observed, row)
	}
	// A failed observation cannot even give negative information.
	if len(out.Problems) == 0 {
		for key := range unconfirmed {
			out.Unconfirmed = append(out.Unconfirmed, key)
		}
		slices.SortFunc(out.Unconfirmed, func(a, b ExpectedCallback) int {
			return cmp.Or(cmp.Compare(a.Class, b.Class), cmp.Compare(a.Role, b.Role),
				cmp.Compare(a.Phase, b.Phase), cmp.Compare(a.Method, b.Method))
		})
	}
	return out
}
