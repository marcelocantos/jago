// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// Enum is java.lang.Enum's state. Every enum class embeds it.
type Enum struct {
	Object
	name    string
	ordinal int32
}

// EnumValue is the Go type of an expression whose static type is
// java.lang.Enum.
type EnumValue interface {
	Selfer
	As_Enum() *Enum
	Name() string
	Ordinal() int32
	ToString() string
	CompareTo(other any) int32
	Class_() *Class
	GetDeclaringClass() *Class
}

// InitEnum is Enum(String, int).
func (e *Enum) InitEnum(name string, ordinal int32) { e.name, e.ordinal = name, ordinal }

// As_Enum is the instanceof Enum test.
func (e *Enum) As_Enum() *Enum { return e }

// Name is Enum.name.
func (e *Enum) Name() string { return e.name }

// Ordinal is Enum.ordinal.
func (e *Enum) Ordinal() int32 { return e.ordinal }

// ToString is Enum.toString: the name, unless the enum overrides it.
func (e *Enum) ToString() string { return e.name }

// CompareTo is Enum.compareTo: by ordinal, within one enum class.
//
// The bridge compareTo(Object) casts the argument to Enum (a
// ClassCastException naming java.lang.Enum); a null is the
// NullPointerException of other.getClass(); an enum of another class
// is a ClassCastException without a message.
func (e *Enum) CompareTo(other any) int32 {
	if other == nil {
		panic(NewNullPointerException(`Cannot invoke "Object.getClass()" because "other" is null`))
	}
	o, ok := other.(EnumValue)
	if !ok {
		panic(classCast(other, JDKClass("java.lang.Enum")))
	}
	self := e.self.(EnumValue)
	if GetClass(self) != GetClass(o) && self.GetDeclaringClass() != o.GetDeclaringClass() {
		panic(New0((*ClassCastException).Init0))
	}
	return e.ordinal - o.Ordinal()
}

// GetDeclaringClass is Enum.getDeclaringClass: the enum class, also
// for a constant with a body.
func (e *Enum) GetDeclaringClass() *Class {
	c := GetClass(e.self)
	if c.enumOf != nil {
		return c.enumOf
	}
	return c
}

// NewEnumClass registers an enum class with the function that returns
// its constants (Class.getEnumConstants, EnumSet.allOf,
// Enum.valueOf).
func NewEnumClass(name, simple string, values func() []any) *Class {
	c := NewClass(name, simple, KindEnum)
	c.values = values
	return c
}

// NewEnumBodyClass registers the class of an enum constant that has a
// body: its getDeclaringClass is the enum.
func NewEnumBodyClass(name string, enum *Class) *Class {
	c := NewClass(name, "", KindClass)
	c.enumOf = enum
	return c
}

// GetEnumConstants is Class.getEnumConstants as an Object[] (null for
// a class that is not an enum).
func (c *Class) GetEnumConstants() []any {
	if c.values == nil {
		return nil
	}
	return c.values()
}

// EnumValueOf is Enum.valueOf(Class, String) and the body of every
// enum's static valueOf.
func EnumValueOf(c *Class, name string) any {
	if name == NullString {
		panic(NewNullPointerException("Name is null"))
	}
	for _, v := range c.GetEnumConstants() {
		if v.(EnumValue).Name() == name {
			return v
		}
	}
	panic(NewIllegalArgumentException("No enum constant " + canonicalName(c.name) + "." + name))
}

// canonicalName is Class.getCanonicalName for a nested class: dots
// for dollars.
func canonicalName(binary string) string {
	out := []byte(binary)
	for i := range out {
		if out[i] == '$' {
			out[i] = '.'
		}
	}
	return string(out)
}

// GetCanonicalName is Class.getCanonicalName.
func (c *Class) GetCanonicalName() string {
	if c.kind == KindArray {
		cn := c.component.GetCanonicalName()
		if cn == NullString {
			return NullString
		}
		return cn + "[]"
	}
	if c.simple == "" {
		return NullString
	}
	// A local class (Outer$1Local) has no canonical name.
	for i := 0; i+1 < len(c.name); i++ {
		if c.name[i] == '$' && c.name[i+1] >= '0' && c.name[i+1] <= '9' {
			return NullString
		}
	}
	return canonicalName(c.name)
}

// rtEnum declares one of the runtime's own enum classes.
func rtEnum[T any, P interface {
	*T
	SetSelf(any)
	InitEnum(string, int32)
}](names ...string) []P {
	out := make([]P, len(names))
	for i, n := range names {
		p := P(new(T))
		p.SetSelf(p)
		p.InitEnum(n, int32(i))
		out[i] = p
	}
	return out
}

func enumAnys[P any](vs []P) func() []any {
	return func() []any {
		out := make([]any, len(vs))
		for i, v := range vs {
			out[i] = v
		}
		return out
	}
}

func jdkEnumClass(name string, values func() []any) *Class {
	c := jdkClass(name, KindEnum)
	c.values = values
	return c
}
