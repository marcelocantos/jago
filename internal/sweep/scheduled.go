// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/witness"
)

const scheduledAnnotation = "org/springframework/scheduling/annotation/Scheduled"

// Each static obligation is a callback method. Several triggers may
// install it. No claim about trigger expressions or timing follows.
func (s *sweeper) scheduledMethods() []witness.ScheduledMethod {
	seen := map[witness.ScheduledMethod]bool{}
	var methods []witness.ScheduledMethod
	for host := range s.kept {
		for _, owner := range append([]string{host}, s.supers(host)...) {
			for _, body := range s.bodies(owner) {
				for _, m := range body.Methods {
					if len(m.Annotations) == 0 || !s.hasSchedule(m.Annotations, map[string]bool{}) {
						continue
					}
					key := witness.ScheduledMethod{Class: host, Method: m.Name, Descriptor: m.Descriptor}
					if !seen[key] {
						seen[key] = true
						methods = append(methods, key)
					}
				}
			}
		}
	}
	slices.SortFunc(methods, func(a, b witness.ScheduledMethod) int {
		return cmp.Or(cmp.Compare(a.Class, b.Class), cmp.Compare(a.Method, b.Method), cmp.Compare(a.Descriptor, b.Descriptor))
	})
	return methods
}

// Only annotations on this method and their composition count. Looking
// up the enclosing participant would let one method confirm a sibling.
func (s *sweeper) hasSchedule(annotations []*classfile.Annotation, seen map[string]bool) bool {
	for _, a := range annotations {
		name := a.TypeName()
		if !a.Visible || strings.HasPrefix(name, "java/lang/annotation/") {
			continue
		}
		if name == scheduledAnnotation || s.hasSchedule(nestedAnnotations(a), seen) {
			return true
		}
		if !seen[name] {
			seen[name] = true
			for _, decl := range s.bodies(name) {
				if s.hasSchedule(decl.Annotations, seen) {
					return true
				}
			}
		}
	}
	return false
}

type ScheduledComparison struct {
	Config      string                    `json:"config"`
	Holders     []string                  `json:"holders"`
	Observed    []ScheduledRegistration   `json:"observed"`
	Unconfirmed []witness.ScheduledMethod `json:"unconfirmed,omitempty"`
	Problems    []string                  `json:"problems,omitempty"`
}

type ScheduledRegistration struct {
	witness.ScheduledTask
	Status string `json:"status"`
}

type ScheduledSummary struct {
	Config       string `json:"config"`
	Holders      int    `json:"holders"`
	Runnables    int    `json:"runnables"`
	Matched      int    `json:"matched"`
	Mismatches   int    `json:"mismatches"`
	Unconfirmed  int    `json:"unconfirmed"`
	OutsideScope int    `json:"outside_scope"`
	Unresolved   int    `json:"unresolved_hosts"`
	Problems     int    `json:"problems"`
}

func (c ScheduledComparison) summary() ScheduledSummary {
	s := ScheduledSummary{Config: c.Config, Holders: len(c.Holders), Unconfirmed: len(c.Unconfirmed), Problems: len(c.Problems)}
	for _, row := range c.Observed {
		switch row.Status {
		case "runnable":
			s.Runnables++
		case "matched":
			s.Matched++
		case "outside-scope":
			s.OutsideScope++
		case "unresolved-host":
			s.Unresolved++
		default:
			s.Mismatches++
		}
	}
	return s
}

func (s *sweeper) compareScheduled(rep *Report, boot Boot) ScheduledComparison {
	out := ScheduledComparison{Config: boot.Config}
	record := boot.Scheduled
	if record == nil || record.Holders == nil || record.Tasks == nil || record.Problems == nil {
		out.Unconfirmed = slices.Clone(rep.ScheduledMethods)
		out.Problems = []string{"missing or incomplete scheduled task record"}
		return out
	}
	out.Holders = slices.Clone(record.Holders)
	out.Problems = slices.Clone(record.Problems)
	out.Observed = []ScheduledRegistration{}
	byClass := map[string]Participant{}
	for _, p := range rep.Participants {
		byClass[p.Class] = p
	}
	confirmed := map[witness.ScheduledMethod]bool{}
	for _, key := range rep.ScheduledMethods {
		confirmed[key] = false
	}
	for i, task := range record.Tasks {
		holder := task.Holder != "" && slices.Contains(record.Holders, task.Holder)
		if holder && (task.Kind == "anonymous-runnable" || task.Kind == "synthetic-runnable") &&
			task.ScheduledMethod == (witness.ScheduledMethod{}) {
			out.Observed = append(out.Observed, ScheduledRegistration{ScheduledTask: task, Status: "runnable"})
			continue
		}
		if !holder || task.Kind != "" || task.Class == "" || task.Method == "" || task.Descriptor == "" {
			out.Problems = append(out.Problems, fmt.Sprintf("invalid scheduled registration at index %d", i))
			continue
		}
		task.Class = strings.ReplaceAll(task.Class, ".", "/")
		p, found := byClass[task.Class]
		_, listed := confirmed[task.ScheduledMethod]
		row := ScheduledRegistration{ScheduledTask: task}
		switch {
		case !s.kept[task.Class] && s.app.Classes[task.Class] == nil:
			row.Status = "unresolved-host"
		case !s.kept[task.Class] && s.frameworkOf(task.Class) == "" && !jdkPackage(task.Class):
			row.Status = "unkept-host"
		case !s.kept[task.Class]:
			row.Status = "outside-scope"
		case !found:
			row.Status = "missing-participant"
		case p.Kind != "annotated-callback" && !slices.Contains(p.Kinds, "annotated-callback"):
			row.Status = "wrong-kind"
		case !slices.Contains(p.Via, scheduledAnnotation):
			row.Status = "missing-role"
		case !listed:
			row.Status = "missing-method"
		default:
			row.Status = "matched"
			confirmed[task.ScheduledMethod] = true
		}
		out.Observed = append(out.Observed, row)
	}
	// Unconfirmed means no positive match, even when observation was partial.
	for _, key := range rep.ScheduledMethods {
		if !confirmed[key] {
			out.Unconfirmed = append(out.Unconfirmed, key)
		}
	}
	return out
}
