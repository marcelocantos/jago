// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"sort"

	"github.com/marcelocantos/jago/internal/classfile"
)

type httpHandlers struct {
	annotations map[*classfile.Member][]*classfile.Annotation
	unresolved  []string
}

// httpHandlerMethods pairs every mapping declaration in the controller
// hierarchy with a concrete MVC handler. Erased signatures are evidence
// of a match only when the most-specific bridge forwards to that handler.
// This is the static counterpart of Spring's method introspection and
// bridge resolution; declarations left unmatched cannot attest discovery.
func (ix *Index) httpHandlerMethods(class string, methods []*classfile.Member) httpHandlers {
	handlers := httpHandlers{annotations: map[*classfile.Member][]*classfile.Annotation{}}
	concrete := map[string]*classfile.Member{}
	for _, m := range methods {
		if m.Access&classfile.AccAbstract == 0 {
			concrete[m.Name+m.Descriptor] = m
		}
	}
	hierarchy := append([]string{class}, ix.Supers(class)...)
	// Install the most-specific erased binding once. An invalid bridge
	// shadows inherited candidates just as the declaration itself does.
	bridges := map[string]*classfile.Member{}
	slots := map[string]bool{}
	for _, owner := range hierarchy {
		e := ix.App.Classes[owner]
		if e == nil {
			continue
		}
		for _, m := range e.Class.Methods {
			if m.Access&(classfile.AccStatic|classfile.AccPrivate) != 0 {
				continue
			}
			key := m.Name + m.Descriptor
			if slots[key] {
				continue
			}
			slots[key] = true
			if m.Access&classfile.AccBridge != 0 {
				bridges[key] = ix.bridgeTarget(class, m, concrete)
			}
		}
	}
	for _, owner := range hierarchy {
		e := ix.App.Classes[owner]
		if e == nil {
			continue
		}
		for _, m := range e.Class.Methods {
			if len(m.Annotations) == 0 {
				continue
			}
			key := m.Name + m.Descriptor
			if ix.Has(m.Annotations, "org/springframework/web/service/annotation/HttpExchange") {
				handlers.unresolved = append(handlers.unresolved, fmt.Sprintf("%s: %s.%s uses unsupported @HttpExchange registration", class, owner, key))
			}
			target := concrete[key]
			if real, ok := bridges[key]; ok {
				target = real
			}
			if m.Access&classfile.AccStatic != 0 || m.Access&classfile.AccPrivate != 0 && target != m {
				target = nil
			}
			if target == nil {
				if ix.Has(m.Annotations, AnnRequestMapping) {
					handlers.unresolved = append(handlers.unresolved, fmt.Sprintf("%s: %s.%s has a request mapping without a resolved concrete handler", class, owner, key))
				}
				continue
			}
			handlers.annotations[target] = append(handlers.annotations[target], m.Annotations...)
		}
	}
	sort.Strings(handlers.unresolved)
	return handlers
}

func (ix *Index) bridgeTarget(class string, bridge *classfile.Member, concrete map[string]*classfile.Member) *classfile.Member {
	if bridge.Code == nil || bridge.Code.Err != nil || !bridge.Code.IsForwardingBody() {
		return nil
	}
	var target *classfile.Member
	for _, ref := range bridge.Code.Refs {
		if !ref.IsInvoke() {
			continue
		}
		if target != nil || ref.Member.Name != bridge.Name || !ix.IsA(class, ref.Member.Owner) {
			return nil
		}
		target = concrete[ref.Member.Name+ref.Member.Descriptor]
		if target == nil {
			return nil
		}
	}
	return target
}
