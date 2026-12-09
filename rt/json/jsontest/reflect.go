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
// forms with a lower-case first letter, as in getxCoord). init sets a
// new instance's defaults after every String field has been set to
// null; extra adds or overrides accessors.
//
// A generator emits one closure per accessor instead; reflection here
// only saves the tests from spelling them all out.
func Bean[T any](init func(*T), extra *witness.BeanAccessors) *witness.BeanAccessors {
	rt := reflect.TypeFor[T]()
	acc := &witness.BeanAccessors{
		GoType:   reflect.PointerTo(rt),
		Creators: map[string]func([]any) any{},
		Getters:  map[string]func(any) any{},
		Setters:  map[string]func(any, any){},
	}
	acc.New = func() any {
		v := new(T)
		InitNulls(v)
		if init != nil {
			init(v)
		}
		return v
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
