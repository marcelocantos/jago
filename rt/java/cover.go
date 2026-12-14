// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"os"
	"reflect"
	"sync"
	"unsafe"
)

// Method coverage for the JDK generators (internal/translate's
// TestJDKCoverage): code translated with Args.Cover calls CoverMethod
// at the start of each method body, and the first call of each method
// is appended to the file JAGO_COVER_OUT names, at once, so that the
// record survives os.Exit.

var (
	coverMu   sync.Mutex
	coverSeen = map[string]bool{}
	coverFile *os.File
	coverOff  bool
)

// CoverMethod records that the method key ran.
func CoverMethod(key string) {
	coverMu.Lock()
	defer coverMu.Unlock()
	if coverOff || coverSeen[key] {
		return
	}
	coverSeen[key] = true
	if coverFile == nil {
		path := os.Getenv("JAGO_COVER_OUT")
		if path == "" {
			coverOff = true
			return
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			coverOff = true
			return
		}
		coverFile = f
	}
	_, _ = coverFile.WriteString(key + "\n")
}

// Operation-level evidence (D82). Code translated with Args.Cover wraps
// every use of a modelled JDK member (a call, a field read, a
// constructor, a lambda the runtime calls through a JDK functional
// interface, an override the runtime calls) so that it records the
// member (JAGO_COVER_OUT, once per member) and so that one member can be
// mutated: with JAGO_MUTATE=<type.member> every use of it is skipped
// (JAGO_MUTATE_MODE=skip: the call is not made and the zero value is
// returned) or perturbed (perturb: the call is made and its result
// changed). A member has evidence when a generator's or a case's output
// changes under one of the two: its result, its effect or its exception
// reaches what is compared with the JVM.

var (
	mutateOnce sync.Once
	mutateRef  string
	mutateMode string
)

func mutating(ref string) (bool, string) {
	mutateOnce.Do(func() {
		mutateRef = os.Getenv("JAGO_MUTATE")
		mutateMode = os.Getenv("JAGO_MUTATE_MODE")
		if mutateMode == "" {
			mutateMode = "skip"
		}
	})
	return mutateRef != "" && mutateRef == ref, mutateMode
}

// CoverUse is a use of the member ref whose value is f's.
func CoverUse[T any](ref string, f func() T) T {
	CoverMethod("use " + ref)
	if on, mode := mutating(ref); on {
		var z T
		if mode == "skip" {
			return z
		}
		return perturb(f())
	}
	return f()
}

// CoverUseV is a use of the member ref that has no value.
func CoverUseV(ref string, f func()) {
	CoverMethod("use " + ref)
	if on, _ := mutating(ref); on {
		return
	}
	f()
}

// CoverOverride is the runtime's call of an application override of the
// member ref: skip tells the forwarder to return its zero value.
func CoverOverride(ref string) (skip bool) {
	CoverMethod("use " + ref)
	on, _ := mutating(ref)
	return on
}

// A coverage executable runs one case or seed, then exits. Retain one
// adapter per original closure for that run. Creating a new MakeFunc
// each time changes identity for repeated evaluations of a static lambda.
type coveredFunc struct {
	ref     string
	typ     reflect.Type
	closure unsafe.Pointer
}

var coveredFuncs sync.Map

// CoverFunc wraps a lambda or method reference converted to a JDK
// functional interface: each call of it is a use of the interface's
// method ref.
func CoverFunc[F any](ref string, fn F) F {
	v := reflect.ValueOf(fn)
	if !v.IsValid() || v.Kind() != reflect.Func || v.IsNil() {
		return fn
	}
	t := v.Type()
	box := any(fn)
	key := coveredFunc{ref, t, (*eface)(unsafe.Pointer(&box)).data}
	if previous, ok := coveredFuncs.Load(key); ok {
		return previous.(F)
	}
	wrapper := reflect.MakeFunc(t, func(args []reflect.Value) []reflect.Value {
		CoverMethod("use " + ref)
		if on, mode := mutating(ref); on {
			out := make([]reflect.Value, t.NumOut())
			if mode == "skip" {
				for i := range out {
					out[i] = reflect.Zero(t.Out(i))
				}
				return out
			}
			res := v.Call(args)
			for i := range res {
				res[i] = reflect.ValueOf(perturb(res[i].Interface())).Convert(t.Out(i))
			}
			return res
		}
		return v.Call(args)
	}).Interface()
	actual, _ := coveredFuncs.LoadOrStore(key, wrapper)
	return actual.(F)
}

// perturb changes a value: a number by one, a boolean to its negation, a
// string by an appended character, a reference to null.
func perturb[T any](v T) T {
	var out any
	switch x := any(v).(type) {
	case bool:
		out = !x
	case int8:
		out = x + 1
	case int16:
		out = x + 1
	case int32:
		out = x + 1
	case int64:
		out = x + 1
	case uint16:
		out = x + 1
	case float32:
		out = x + 1
	case float64:
		out = x + 1
	case string:
		if x == NullString {
			out = "x"
		} else {
			out = x + "?"
		}
	default:
		var z T
		return z
	}
	if r, ok := out.(T); ok {
		return r
	}
	var z T
	return z
}
