// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/temporal/slice"
)

// TemporalRefusal is something a converted Temporal client operation
// needs that rt/temporal does not model, named for the report.
type TemporalRefusal struct {
	Name         string
	Class        string
	Member       string
	CrossCutting bool
}

// TemporalClientRefusals is what keeps any operation that uses the
// starter's root WorkflowClient on Java (docs/design/temporal.md section
// 4): an application bean that customises the client, and, against the
// reference configuration, every spring.temporal key rt/temporal/slice
// does not model. Without a reference configuration the keys are
// constrained at startup by rt/temporal.NewClient, which refuses the
// same set by name, so none is refused here.
func (ix *Index) TemporalClientRefusals() []TemporalRefusal {
	out := ix.temporalCustomisationRefusals()
	if ix.Reference == nil {
		return out
	}
	tree, d := ix.PropertyTree(slice.Prefix)
	if !d.Decided {
		return append(out, TemporalRefusal{Name: slice.Prefix + " (" + d.Why + ")", Class: referenceConfiguration, CrossCutting: true})
	}
	keys := make([]string, 0, len(tree))
	target := false
	for k := range tree {
		keys = append(keys, k)
		if slice.Flat(k) == "connection.target" {
			target = true
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if ok, why := slice.Key(k, tree[k]); !ok {
			out = append(out, TemporalRefusal{Name: why, Class: referenceConfiguration, CrossCutting: true})
		}
	}
	if !target {
		out = append(out, TemporalRefusal{Name: slice.NoTarget, Class: referenceConfiguration, CrossCutting: true})
	}
	return out
}

// temporalCustomisationRefusals names application components and bean
// methods whose type the starter applies to the root client.
func (ix *Index) temporalCustomisationRefusals() []TemporalRefusal {
	var out []TemporalRefusal
	for _, name := range ix.App.AppClasses() {
		c := ix.App.Classes[name].Class
		if c.Access&(classfile.AccInterface|classfile.AccAnnotation) == 0 && ix.Has(ix.ClassAnnotations(name), "org/springframework/stereotype/Component") {
			for _, t := range slice.ClientCustomisations {
				if ix.IsA(name, t) {
					out = append(out, TemporalRefusal{Name: fmt.Sprintf("application component %s is a %s", dotted(name), dotted(t)), Class: name, CrossCutting: true})
				}
			}
		}
		for _, m := range c.Methods {
			if !ix.Has(m.Annotations, AnnBean) {
				continue
			}
			_, ret := classfile.SplitDescriptor(m.Descriptor)
			if len(ret) < 3 || ret[0] != 'L' {
				continue
			}
			rt := ret[1 : len(ret)-1]
			if i := slices.IndexFunc(slice.ClientCustomisations, func(t string) bool { return ix.IsA(rt, t) }); i >= 0 {
				out = append(out, TemporalRefusal{Name: fmt.Sprintf("application bean %s.%s returns a %s", dotted(name), m.Name, dotted(slice.ClientCustomisations[i])), Class: name, Member: m.Name + m.Descriptor, CrossCutting: true})
			}
		}
	}
	return out
}

// TemporalStubCallRefusals judges one call on a workflow stub: the
// method must be the interface's @WorkflowMethod (signals, queries and
// updates are 🎯T41), and its parameters and result must be payload
// types rt/temporal holds to recorded fixtures.
func (ix *Index) TemporalStubCallRefusals(iface string, m *classfile.Member) []TemporalRefusal {
	var out []TemporalRefusal
	if ix.Find(m.Annotations, temporalWorkflowMethod) == nil {
		out = append(out, TemporalRefusal{Name: fmt.Sprintf("call of %s.%s on a workflow stub: only a @WorkflowMethod call is modelled", dotted(iface), m.Name), Class: iface, Member: m.Name + m.Descriptor})
	}
	params, ret := classfile.SplitDescriptor(m.Descriptor)
	for _, t := range append(params, ret) {
		if !slices.Contains(slice.PayloadTypes, t) {
			out = append(out, TemporalRefusal{Name: fmt.Sprintf("Temporal payload of type %s in %s.%s (recorded: %s)", t, dotted(iface), m.Name, slice.PayloadSummary), Class: iface, Member: m.Name + m.Descriptor})
		}
	}
	return out
}

// TemporalActivityRefusals is what rt/temporal does not model about an
// activity operation (🎯T40): a parameter or result outside the payload
// slice, named at the @ActivityInterface method.
func (ix *Index) TemporalActivityRefusals(op Operation) []TemporalRefusal {
	if op.Kind != "activity" {
		return nil
	}
	iface := op.Class
	for _, s := range ix.Supers(op.Class) {
		if e := ix.App.Classes[s]; e != nil && e.Class.Access&classfile.AccInterface != 0 && ix.Find(e.Class.Annotations, temporalActivityInterface) != nil {
			for _, m := range e.Class.Methods {
				if m.Name+m.Descriptor == op.Method {
					iface = s
				}
			}
		}
	}
	name, desc, _ := strings.Cut(op.Method, "(")
	params, ret := classfile.SplitDescriptor("(" + desc)
	var out []TemporalRefusal
	for _, t := range append(params, ret) {
		if !slices.Contains(slice.PayloadTypes, t) {
			out = append(out, TemporalRefusal{Name: fmt.Sprintf("Temporal payload of type %s in %s.%s (recorded: %s)", t, dotted(iface), name, slice.PayloadSummary), Class: iface, Member: op.Method})
		}
	}
	return out
}

// TemporalWorkflowType is the workflow type name a stub of iface starts
// for method m: @WorkflowMethod(name), or the interface's simple name,
// as io.temporal.common.metadata.POJOWorkflowInterfaceMetadata decides
// it. temporalCandidates names the workflow operations the same way.
func TemporalWorkflowType(ix *Index, iface string, m *classfile.Member) string {
	if ann := ix.Find(m.Annotations, temporalWorkflowMethod); ann != nil {
		if name := ann.Attrs.String("name"); name != "" {
			return name
		}
	}
	return iface[strings.LastIndexAny(iface, "/$")+1:]
}
