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
func (e *Enum) CompareTo(other any) int32 {
	o, ok := nonNullArg(other).(EnumValue)
	if !ok || o.GetDeclaringClass() != e.self.(EnumValue).GetDeclaringClass() {
		panic(classCast(other, e.self.(EnumValue).GetDeclaringClass()))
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

// NewEnumMap is `new EnumMap<>(Class)`: ordered by ordinal.
func NewEnumMap(c *Class) *TreeMap {
	return NewTreeMapWith(func(a, b any) int32 {
		return nonNullArg(a).(EnumValue).Ordinal() - nonNullArg(b).(EnumValue).Ordinal()
	})
}

func enumOrder(a, b any) int32 {
	return nonNullArg(a).(EnumValue).Ordinal() - nonNullArg(b).(EnumValue).Ordinal()
}

// EnumSetNoneOf is EnumSet.noneOf.
func EnumSetNoneOf(c *Class) *TreeSet {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	s := NewTreeSetWith(enumOrder)
	s.enum = c
	return s
}

// EnumSetAllOf is EnumSet.allOf.
func EnumSetAllOf(c *Class) *TreeSet {
	s := EnumSetNoneOf(c)
	for _, v := range c.GetEnumConstants() {
		s.Add(v)
	}
	return s
}

// EnumSetOf is EnumSet.of(first, rest...).
func EnumSetOf(elems []any) *TreeSet {
	s := NewTreeSetWith(enumOrder)
	for _, v := range elems {
		if v == nil {
			panic(NewNullPointerException(NullString))
		}
		if s.enum == nil {
			s.enum = v.(EnumValue).GetDeclaringClass()
		}
		s.Add(v)
	}
	return s
}

// EnumSetCopyOf is EnumSet.copyOf(Collection).
func EnumSetCopyOf(c Collection) *TreeSet {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	s := NewTreeSetWith(enumOrder)
	if src, ok := c.(*TreeSet); ok && src.enum != nil {
		s.enum = src.enum
	} else if c.IsEmpty() {
		panic(NewIllegalArgumentException("Collection is empty"))
	} else {
		s.enum = c.Iterator().Next().(EnumValue).GetDeclaringClass()
	}
	s.AddAll(c)
	return s
}

// EnumSetComplementOf is EnumSet.complementOf.
func EnumSetComplementOf(src *TreeSet) *TreeSet {
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	s := NewTreeSetWith(enumOrder)
	s.enum = src.enum
	if src.enum == nil {
		return s
	}
	for _, v := range src.enum.GetEnumConstants() {
		if !src.Contains(v) {
			s.Add(v)
		}
	}
	return s
}

// EnumSetRange is EnumSet.range.
func EnumSetRange(from, to any) *TreeSet {
	s := NewTreeSetWith(enumOrder)
	f, t := from.(EnumValue), to.(EnumValue)
	s.enum = f.GetDeclaringClass()
	if f.Ordinal() > t.Ordinal() {
		panic(NewIllegalArgumentException(f.Name() + " > " + t.Name()))
	}
	for _, v := range f.GetDeclaringClass().GetEnumConstants() {
		if o := v.(EnumValue).Ordinal(); o >= f.Ordinal() && o <= t.Ordinal() {
			s.Add(v)
		}
	}
	return s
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
