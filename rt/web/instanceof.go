// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"reflect"

	"github.com/marcelocantos/jago/rt/java"
)

// ExceptionInstanceOf reports whether ex is an instance of the named
// class. rt/web's own exceptions are tested first. A Java throwable is
// tested by the classes its struct embeds, then by Class.getSuperclass.
// instanceof does not throw: getSuperclass of a JDK class this runtime
// has no facts for panics, and that panic means the class is not known
// to be a superclass, so the test is false.
func ExceptionInstanceOf(ex any, class string) bool {
	if InstanceOf(ex, class) {
		return true
	}
	t := java.Caught(ex)
	if t == nil {
		return false
	}
	if class == "java.lang.Throwable" {
		return true
	}
	for _, c := range ExceptionClassChain(t) {
		if c == class {
			return true
		}
	}
	for k := java.GetClass(t); k != nil; {
		if k.GetName() == class {
			return true
		}
		sup, known := knownSuperclass(k)
		if !known {
			return false
		}
		k = sup
	}
	return false
}

// ExceptionClassChain is an exception's class and superclasses, most
// derived first. Translated classes embed their superclass, so the
// chain is the struct (as rt/tx reads it for rollback rules).
func ExceptionClassChain(t java.Throwable) []string {
	var chain []string
	v := reflect.ValueOf(t.Self())
	if !v.IsValid() || v.Kind() != reflect.Pointer {
		return []string{t.Class_().GetName()}
	}
	throwable := reflect.TypeFor[interface {
		As_Throwable() *java.ThrowableObject
	}]()
	classed := reflect.TypeFor[interface{ Class_() *java.Class }]()
	typ := v.Type().Elem()
	for typ != nil && typ.Kind() == reflect.Struct {
		if reflect.PointerTo(typ).Implements(classed) {
			name := func() (name string) {
				defer func() {
					if recover() != nil {
						name = ""
					}
				}()
				return reflect.New(typ).Interface().(interface{ Class_() *java.Class }).Class_().GetName()
			}()
			if name != "" && (len(chain) == 0 || chain[len(chain)-1] != name) {
				chain = append(chain, name)
			}
		}
		var next reflect.Type
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if f.Anonymous && f.Type.Kind() == reflect.Struct && reflect.PointerTo(f.Type).Implements(throwable) {
				next = f.Type
				break
			}
		}
		typ = next
	}
	return chain
}

// knownSuperclass is Class.getSuperclass. known is false when this
// runtime has no facts for the class: that call panics, and the panic
// is not a failure of instanceof.
func knownSuperclass(k *java.Class) (sup *java.Class, known bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(*java.UnsupportedOperationException); ok {
				known = false
				return
			}
			panic(r)
		}
	}()
	return k.GetSuperclass(), true
}
