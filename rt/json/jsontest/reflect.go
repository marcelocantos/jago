// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jsontest

import (
	"reflect"
	"unicode"

	"github.com/marcelocantos/jago/rt/json/witness"
)

// Bean derives the accessors of a Go struct that mirrors a Java class,
// for tests. A Go field Foo answers to the members the witness may name
// for the Java property: field foo, getFoo, isFoo, setFoo (and the
// forms with a lower-case first letter, as in getxCoord); extra adds or
// overrides accessors.
//
// construct is the class's translated default constructor, and it is
// required: Jackson builds a bean by calling the constructor, so its
// field initialisers and its code run before any property is set, and
// the witness records only that a default constructor exists, never
// what it does. A bean type registered with a nil construct has no
// default constructor in Go and is refused on read, by name ("no
// accessor for the default constructor"); it can still be written. A
// generator supplies the translated constructor; a test writes the
// constructor of the Java class it mirrors (Construct covers a class
// whose constructor assigns nothing but defaults).
func Bean[T any](construct func() *T, extra *witness.BeanAccessors) *witness.BeanAccessors {
	rt := reflect.TypeFor[T]()
	acc := &witness.BeanAccessors{
		GoType:   reflect.PointerTo(rt),
		Creators: map[string]func([]any) any{},
		Getters:  map[string]func(any) any{},
		Setters:  map[string]func(any, any){},
	}
	if construct != nil {
		acc.New = func() any { return construct() }
	}
	for _, f := range reflect.VisibleFields(rt) {
		if f.Anonymous || !f.IsExported() {
			continue
		}
		index := f.Index
		get := func(bean any) any {
			return reflect.ValueOf(bean).Elem().FieldByIndex(index).Interface()
		}
		ft := f.Type
		set := func(bean any, v any) {
			field := reflect.ValueOf(bean).Elem().FieldByIndex(index)
			switch {
			case v == nil && ft.Kind() == reflect.String:
				field.SetString(NullString)
			case v == nil:
				field.SetZero()
			default:
				field.Set(reflect.ValueOf(v))
			}
		}
		lower := lowerFirst(f.Name)
		for _, name := range []string{f.Name, lower} {
			acc.Getters["field:"+name] = get
			acc.Getters["method:get"+name] = get
			acc.Getters["method:is"+name] = get
			acc.Getters["method:"+name] = get
			acc.Setters["field:"+name] = set
			acc.Setters["method:set"+name] = set
		}
	}
	if extra != nil {
		for k, v := range extra.Creators {
			acc.Creators[k] = v
		}
		for k, v := range extra.Getters {
			acc.Getters[k] = v
		}
		for k, v := range extra.Setters {
			acc.Setters[k] = v
		}
	}
	return acc
}

func lowerFirst(s string) string {
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

// Construct is the translation of a Java default constructor that
// assigns no field but the ones init sets: every String field starts as
// Java's null and then init runs (the class's field initialisers). A
// class with a constructor that does more writes its own function.
func Construct[T any](init func(*T)) func() *T {
	return func() *T {
		v := new(T)
		InitNulls(v)
		if init != nil {
			init(v)
		}
		return v
	}
}

// InitNulls sets every String field of the struct p points to (and of
// the structs it embeds) to Java's null, as a Java constructor leaves
// them.
func InitNulls(p any) {
	initNulls(reflect.ValueOf(p).Elem())
}

func initNulls(v reflect.Value) {
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		switch {
		case f.Kind() == reflect.String && f.CanSet():
			f.SetString(NullString)
		case f.Kind() == reflect.Struct && v.Type().Field(i).Anonymous:
			initNulls(f)
		}
	}
}

// Str converts a value that crossed rt/json as a String (a string, or
// nil for null) to the field form.
func Str(v any) string {
	if v == nil {
		return NullString
	}
	return v.(string)
}

// Concat is Java string concatenation of possibly-null Strings.
func Concat(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == NullString {
			p = "null"
		}
		out += p
	}
	return out
}

// Ptr boxes a value.
func Ptr[T any](v T) *T { return &v }
