// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
)

// remoteStub handles a call whose receiver is a Temporal stub: a value
// WorkflowClient.newWorkflowStub or Workflow.newActivityStub (or a
// sibling factory) returned for an application interface the matching
// Temporal annotation marks. The server runs the implementation, in a
// worker, as an operation of its own (docs/design/temporal.md section 2:
// the task queue is the cut), so the caller's closure holds the
// interface's declaration and the called method's, not any
// implementation. It reports false, leaving the call to the ordinary
// rule, when the receiver is not known to be such a stub: an injected
// bean or an allocated implementation of the same interface is a local
// call and keeps its implementation in the closure.
func (w *walker) remoteStub(r *classfile.Ref, at sweep.Where) bool {
	if r.RecvCall == nil || (r.Op != classfile.OpInvokeinterface && r.Op != classfile.OpInvokevirtual) {
		return false
	}
	owner := r.Member.Owner
	iface := spring.TemporalStubInterface(r.RecvCall)
	if iface == "" || !w.a.kept[iface] || !w.a.kept[owner] {
		return false
	}
	e := w.a.App.Classes[iface]
	if e == nil || e.Class.Access&classfile.AccInterface == 0 || !w.a.Ix.IsA(iface, owner) {
		return false
	}
	want := spring.TemporalStubAnnotation(r.RecvCall)
	if !w.a.Ix.Has(e.Class.Annotations, want) {
		return false
	}
	w.class(iface)
	w.class(owner)
	f := w.a.findMethod(owner, r.Member.Name, r.Member.Descriptor, true)
	if f == nil || !strings.HasPrefix(r.Member.Descriptor, "(") {
		return false
	}
	// The declaration the stub implements: its descriptor and annotations
	// (@WorkflowMethod, @ActivityMethod) are the caller's; no override is.
	w.enqueue(f.class, f.method)
	if want == spring.TemporalWorkflowInterfaceAnnotation {
		for _, r := range w.a.Ix.TemporalStubCallRefusals(f.class, f.method) {
			w.block(Blocker{Kind: BlockFeature, Name: r.Name, Framework: "temporal", Where: at})
		}
	}
	return true
}

// temporalClientPrefix is the package of the Temporal client types; a
// closure that uses any of them uses the starter's root WorkflowClient.
const temporalClientPrefix = "io/temporal/client/"

// temporalBlockers adds what rt/temporal does not model about the
// starter's client to an operation whose closure uses it
// (docs/design/temporal.md section 4). The client's types are modelled,
// so without these an operation would close on its code alone.
func (w *walker) temporalBlockers() {
	ix := w.a.Ix
	if w.a.Config != nil {
		ix = w.a.Config
	}
	for _, r := range ix.TemporalClientRefusals() {
		cross := w.cross
		w.cross = r.CrossCutting
		w.block(Blocker{Kind: BlockFeature, Name: r.Name, Framework: "temporal",
			Where: sweep.Where{Class: r.Class, Member: r.Member}})
		w.cross = cross
	}
}
