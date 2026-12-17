// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"sort"
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/internal/classfile"
)

const (
	temporalWorkflowImpl      = "io/temporal/spring/boot/WorkflowImpl"
	temporalActivityImpl      = "io/temporal/spring/boot/ActivityImpl"
	temporalWorkflowInterface = "io/temporal/workflow/WorkflowInterface"
	temporalActivityInterface = "io/temporal/activity/ActivityInterface"
	temporalWorkflowMethod    = "io/temporal/workflow/WorkflowMethod"
	temporalActivityMethod    = "io/temporal/activity/ActivityMethod"
)

// temporalCandidates inventories the starter's annotation declarations.
// A worker's packages, namespace, task queue and registration are not
// established by these declarations, so none issues a receipt.
func (ix *Index) temporalCandidates() []AssessedOperation {
	var out []AssessedOperation
	seen := map[[3]string]bool{}
	for name, entry := range ix.App.Classes {
		class := entry.Class
		if class.Access&(classfile.AccAbstract|classfile.AccInterface|classfile.AccEnum) != 0 {
			continue
		}
		workflow := hasDirectAnnotation(class, temporalWorkflowImpl)
		activity := hasDirectAnnotation(class, temporalActivityImpl)
		if !workflow && !activity {
			continue
		}
		implementations := map[string]bool{}
		for _, method := range ix.declaredAndInherited(name) {
			if method.Access&classfile.AccPublic != 0 && method.Access&(classfile.AccAbstract|classfile.AccStatic) == 0 {
				implementations[method.Name+method.Descriptor] = true
			}
		}
		for _, contract := range ix.Supers(name) {
			entry := ix.App.Classes[contract]
			if entry == nil || entry.Class.Access&classfile.AccInterface == 0 {
				continue
			}
			iface := entry.Class
			activityType := ix.Find(iface.Annotations, temporalActivityInterface)
			for _, method := range iface.Methods {
				signature := method.Name + method.Descriptor
				if !implementations[signature] || method.Access&(classfile.AccStatic|classfile.AccPrivate|classfile.AccSynthetic) != 0 {
					continue
				}
				var kind, remoteName string
				switch {
				case workflow && hasDirectAnnotation(iface, temporalWorkflowInterface):
					ann := ix.Find(method.Annotations, temporalWorkflowMethod)
					if ann == nil {
						continue
					}
					kind, remoteName = "workflow", ann.Attrs.String("name")
					if remoteName == "" {
						remoteName = contract[strings.LastIndexAny(contract, "/$")+1:]
					}
				case activity && activityType != nil:
					kind = "activity"
					if ann := ix.Find(method.Annotations, temporalActivityMethod); ann != nil {
						remoteName = ann.Attrs.String("name")
					}
					if remoteName == "" {
						letters := []rune(method.Name)
						letters[0] = unicode.ToUpper(letters[0])
						remoteName = activityType.Attrs.String("namePrefix") + string(letters)
					}
				default:
					continue
				}
				label := "temporal " + kind + " " + remoteName
				key := [3]string{label, name, signature}
				if !seen[key] {
					seen[key] = true
					out = append(out, AssessedOperation{Operation: Operation{
						Name: label, Kind: kind, Class: name, Method: signature,
					}})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Operation, out[j].Operation
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		return a.Method < b.Method
	})
	return out
}
