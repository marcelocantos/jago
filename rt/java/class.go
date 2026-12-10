// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"reflect"
	"strings"
	"sync"
)

// Class is java.lang.Class, as far as translated code can observe it:
// names, kind and the module text the JVM puts in a
// ClassCastException.
type Class struct {
	Object
	name   string // binary name with dots: p.Outer$Inner
	simple string
	kind   ClassKind
	jdk    bool
	values func() []any // enum constants, for an enum class
	enumOf *Class       // the enum, for the class of a constant with a body
	// For an application class, what the translator knows of it: its
	// instance test and its superclass. This is where a reflection
	// metadata table would attach (fields, methods, annotations).
	isInstance func(any) bool
	super      func() *Class
}

// ClassKind says what a Class describes.
type ClassKind int

const (
	KindClass ClassKind = iota
	KindInterface
	KindEnum
	KindRecord
	KindPrimitive
	KindArray
)

var (
	classMu    sync.Mutex
	classNames = map[string]*Class{}
)

// NewClass registers an application class. simple is its simple name
// ("" for an anonymous class).
func NewClass(name, simple string, kind ClassKind) *Class {
	return register(name, simple, kind, false)
}

func register(name, simple string, kind ClassKind, jdk bool) *Class {
	classMu.Lock()
	defer classMu.Unlock()
	if c, ok := classNames[name]; ok {
		return c
	}
	c := &Class{name: name, simple: simple, kind: kind, jdk: jdk}
	c.SetSelf(c)
	classNames[name] = c
	return c
}

func jdkClass(name string, kind ClassKind) *Class {
	simple := name[strings.LastIndexAny(name, ".$")+1:]
	return register(name, simple, kind, true)
}

// JDKClass returns the Class of a JDK or framework type by binary name
// ("java.lang.String"); a `T.class` literal for a type that is not an
// application class is this.
func JDKClass(name string) *Class {
	switch name {
	case "int", "long", "boolean", "double", "float", "char", "byte", "short", "void":
		return register(name, name, KindPrimitive, true)
	}
	return jdkClass(name, KindClass)
}

// JDKInterface is JDKClass for an interface.
func JDKInterface(name string) *Class { return jdkClass(name, KindInterface) }

var (
	objectClass     = jdkClass("java.lang.Object", KindClass)
	stringClass     = jdkClass("java.lang.String", KindClass)
	integerClass    = jdkClass("java.lang.Integer", KindClass)
	longClass       = jdkClass("java.lang.Long", KindClass)
	booleanClass    = jdkClass("java.lang.Boolean", KindClass)
	characterClass  = jdkClass("java.lang.Character", KindClass)
	byteClass       = jdkClass("java.lang.Byte", KindClass)
	shortClass      = jdkClass("java.lang.Short", KindClass)
	doubleClass     = jdkClass("java.lang.Double", KindClass)
	floatClass      = jdkClass("java.lang.Float", KindClass)
	numberClass     = jdkClass("java.lang.Number", KindClass)
	classClass      = jdkClass("java.lang.Class", KindClass)
	comparableClass = jdkClass("java.lang.Comparable", KindInterface)
	lambdaClass     = jdkClass("java.lang.invoke.LambdaForm$Lambda", KindClass)
)

// Class_ is the class of a Class object.
func (c *Class) Class_() *Class { return classClass }

// GetName is Class.getName.
func (c *Class) GetName() string { return c.name }

// GetSimpleName is Class.getSimpleName.
func (c *Class) GetSimpleName() string { return c.simple }

// GetTypeName is Class.getTypeName.
func (c *Class) GetTypeName() string {
	if c.kind == KindArray {
		return arrayTypeName(c.name)
	}
	return c.name
}

// IsInterface is Class.isInterface.
func (c *Class) IsInterface() bool { return c.kind == KindInterface }

// IsEnum is Class.isEnum.
func (c *Class) IsEnum() bool { return c.kind == KindEnum }

// IsArray is Class.isArray.
func (c *Class) IsArray() bool { return c.kind == KindArray }

// IsPrimitive is Class.isPrimitive.
func (c *Class) IsPrimitive() bool { return c.kind == KindPrimitive }

// IsRecord is Class.isRecord.
func (c *Class) IsRecord() bool { return c.kind == KindRecord }

// ToString is Class.toString.
func (c *Class) ToString() string {
	switch c.kind {
	case KindInterface:
		return "interface " + c.name
	case KindPrimitive:
		return c.name
	}
	return "class " + c.name
}

// Equals is identity: there is one Class per name.
func (c *Class) Equals(other any) bool { return other == any(c) }

// module is the text the JVM uses for the class's module and loader.
func (c *Class) module() string {
	if c.jdk || c.kind == KindArray || c.kind == KindPrimitive {
		return "module java.base of loader 'bootstrap'"
	}
	return "unnamed module of loader 'app'"
}

func arrayTypeName(name string) string {
	dims := strings.Count(name, "[")
	elem := name[dims:]
	switch elem {
	case "I":
		elem = "int"
	case "J":
		elem = "long"
	case "Z":
		elem = "boolean"
	case "D":
		elem = "double"
	case "F":
		elem = "float"
	case "C":
		elem = "char"
	case "B":
		elem = "byte"
	case "S":
		elem = "short"
	default:
		elem = strings.TrimSuffix(strings.TrimPrefix(elem, "L"), ";")
	}
	return elem + strings.Repeat("[]", dims)
}

// GetClass is x.getClass(). The caller has checked x for null.
func GetClass(x any) *Class {
	switch v := x.(type) {
	case string:
		return stringClass
	case *int32:
		return integerClass
	case *int64:
		return longClass
	case *bool:
		return booleanClass
	case *uint16:
		return characterClass
	case *int8:
		return byteClass
	case *int16:
		return shortClass
	case *float64:
		return doubleClass
	case *float32:
		return floatClass
	case interface{ Class_() *Class }:
		return v.Class_()
	case nil:
		panic(NewNullPointerException(NullString))
	}
	return classOfGoType(reflect.TypeOf(x))
}

// classOfGoType names the class of a value that has no Class_ method:
// an array or a lambda.
func classOfGoType(t reflect.Type) *Class {
	switch t.Kind() {
	case reflect.Slice:
		name := arrayClassName(t)
		return register(name, arrayTypeName(name)[strings.LastIndex(arrayTypeName(name), ".")+1:], KindArray, true)
	case reflect.Func:
		return lambdaClass
	case reflect.String:
		return stringClass
	case reflect.Interface:
		return objectClass
	case reflect.Pointer:
		if z, ok := reflect.Zero(t).Interface().(interface{ Class_() *Class }); ok {
			if c := safeClass(z); c != nil {
				return c
			}
		}
		switch t.Elem().Kind() {
		case reflect.Int32:
			return integerClass
		case reflect.Int64:
			return longClass
		case reflect.Bool:
			return booleanClass
		case reflect.Uint16:
			return characterClass
		case reflect.Int8:
			return byteClass
		case reflect.Int16:
			return shortClass
		case reflect.Float64:
			return doubleClass
		case reflect.Float32:
			return floatClass
		}
	}
	return register(t.String(), t.Name(), KindClass, true)
}

func safeClass(z interface{ Class_() *Class }) (c *Class) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return z.Class_()
}

func arrayClassName(t reflect.Type) string {
	if t.Kind() != reflect.Slice {
		switch t.Kind() {
		case reflect.Int32:
			return "I"
		case reflect.Int64:
			return "J"
		case reflect.Bool:
			return "Z"
		case reflect.Float64:
			return "D"
		case reflect.Float32:
			return "F"
		case reflect.Uint16:
			return "C"
		case reflect.Int8:
			return "B"
		case reflect.Int16:
			return "S"
		case reflect.String:
			return "Ljava.lang.String;"
		case reflect.Interface:
			return "Ljava.lang.Object;"
		}
		return "L" + classOfGoType(t).name + ";"
	}
	return "[" + arrayClassName(t.Elem())
}

// Describe records what Class.isInstance and getSuperclass need of an
// application class: the instance test (the instanceof of the class)
// and the superclass, given lazily because class objects are created
// in no particular order. Generated code calls it once per class.
func (c *Class) Describe(isInstance func(any) bool, super func() *Class) *Class {
	c.isInstance, c.super = isInstance, super
	return c
}

// IsInstance is Class.isInstance. For a JDK class the test is known
// for the types the runtime represents specially; for any other it is
// the class of the object being exactly this one.
func (c *Class) IsInstance(x any) bool {
	if x == nil {
		return false
	}
	if c.isInstance != nil {
		return c.isInstance(x)
	}
	switch c {
	case objectClass:
		return true
	case stringClass:
		_, ok := x.(string)
		return ok
	case numberClass:
		return IsNumber(x)
	case comparableClass:
		return IsComparable(x)
	}
	switch c.name {
	case "java.lang.CharSequence":
		return IsCharSequence(x)
	case "java.lang.Iterable":
		return IsIterable(x)
	case "java.util.Collection":
		_, ok := x.(Collection)
		return ok
	case "java.util.List":
		_, ok := x.(List)
		return ok
	case "java.util.Map":
		_, ok := x.(Map)
		return ok
	case "java.lang.Throwable":
		_, ok := x.(Throwable)
		return ok
	}
	for k := GetClass(x); k != nil; k = k.GetSuperclass() {
		if k == c {
			return true
		}
	}
	return false
}

// GetSuperclass is Class.getSuperclass, known for application classes.
func (c *Class) GetSuperclass() *Class {
	if c.super != nil {
		return c.super()
	}
	if c == objectClass || c.kind == KindInterface || c.kind == KindPrimitive {
		return nil
	}
	if c.jdk {
		return nil
	}
	return objectClass
}

// Cast is Class.cast.
func (c *Class) Cast(x any) any {
	if x != nil && !c.IsInstance(x) {
		panic(New1((*ClassCastException).InitM, "Cannot cast "+GetClass(x).GetName()+" to "+c.name))
	}
	return x
}
