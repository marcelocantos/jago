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
	// component is the element class of an array class.
	component *Class
	// ifaces are the binary names of the interfaces an application
	// class declares (Interfaces).
	ifaces []string
	// assignable caches IsAssignableFrom answers by target class.
	assignable sync.Map
	// comparableSelf: the class declares "implements Comparable<itself>".
	comparableSelf bool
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

// jdkClassFacts is what the JDK says of one of its classes
// (jdk_classes.go, written by gen/classes/Gen.java).
type jdkClassFacts struct {
	kind   ClassKind
	super  string   // "" for an interface and for Object
	ifaces []string // every interface, direct or inherited
}

func jdkClass(name string, kind ClassKind) *Class {
	simple := name[strings.LastIndexAny(name, ".$")+1:]
	if f, ok := jdkClassTable[name]; ok {
		kind = f.kind
	}
	return register(name, simple, kind, true)
}

// JDKClass returns the Class of a JDK or framework type by binary name
// ("java.lang.String"); a `T.class` literal for a type that is not an
// application class is this.
func JDKClass(name string) *Class {
	if strings.HasPrefix(name, "[") {
		return ArrayClass(name)
	}
	switch name {
	case "int", "long", "boolean", "double", "float", "char", "byte", "short", "void":
		return register(name, name, KindPrimitive, true)
	}
	return jdkClass(name, KindClass)
}

// jdkFacts is the table's entry for a JDK class, or nil.
func (c *Class) jdkFacts() *jdkClassFacts {
	if !c.jdk {
		return nil
	}
	if f, ok := jdkClassTable[c.name]; ok {
		return &f
	}
	return nil
}

// ArrayClass is the class of an array type, by its binary name as
// Class.getName gives it ("[Ljava.lang.String;", "[[I"): the class of a
// `T[].class` literal and of an array's getClass(). Its component is
// the class of the element type; an application class is found by the
// name it registered.
func ArrayClass(name string) *Class {
	classMu.Lock()
	c, ok := classNames[name]
	classMu.Unlock()
	if ok {
		return c
	}
	var comp *Class
	elem := name[1:]
	switch {
	case strings.HasPrefix(elem, "["):
		comp = ArrayClass(elem)
	case strings.HasPrefix(elem, "L") && strings.HasSuffix(elem, ";"):
		cn := elem[1 : len(elem)-1]
		classMu.Lock()
		comp = classNames[cn]
		classMu.Unlock()
		if comp == nil {
			comp = JDKClass(cn)
		}
	default:
		comp = JDKClass(arrayTypeName("[" + elem)[:len(arrayTypeName("["+elem))-2])
	}
	simple := comp.simple + "[]"
	if comp.simple == "" {
		simple = "[]"
	}
	c = register(name, simple, KindArray, true)
	c.component = comp
	return c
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
func (c *Class) Equals(other any) bool { return Same(other, any(c)) }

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
		return ArrayClass(arrayClassName(t))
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

// Interfaces records the interfaces an application class or interface
// declares, by binary name. Generated code calls it once per class.
func (c *Class) Interfaces(names ...string) *Class {
	c.ifaces = names
	return c
}

// ComparableSelf records that an application class declares
// "implements Comparable<itself>" (HashMap.comparableClassFor).
func (c *Class) ComparableSelf() *Class {
	c.comparableSelf = true
	return c
}

// classByName is the registered class of a binary name, or the JDK
// class of that name.
func classByName(name string) *Class {
	classMu.Lock()
	k, ok := classNames[name]
	classMu.Unlock()
	if ok {
		return k
	}
	return JDKClass(name)
}

// supertypes names every class and interface o is assignable to, and
// whether the list is complete: a JDK class the table does not have, or
// a lambda's hidden class, leaves it incomplete.
func (o *Class) supertypes() (map[string]bool, bool) {
	out := map[string]bool{}
	complete := true
	var walk func(k *Class)
	walk = func(k *Class) {
		if k == nil || out[k.name] {
			return
		}
		out[k.name] = true
		if k.jdk {
			f := k.jdkFacts()
			if f == nil {
				if k != objectClass {
					complete = false
				}
				return
			}
			if f.super != "" {
				walk(JDKClass(f.super))
			}
			for _, i := range f.ifaces {
				out[i] = true
			}
			return
		}
		switch {
		case k.super != nil:
			walk(k.super())
		case k.kind == KindEnum:
			walk(JDKClass("java.lang.Enum"))
		case k.kind == KindRecord:
			walk(JDKClass("java.lang.Record"))
		case k.kind != KindInterface:
			walk(objectClass)
		}
		for _, n := range k.ifaces {
			walk(classByName(n))
		}
	}
	walk(o)
	return out, complete
}

// instanceOfJDK is `x instanceof <name>` for a JDK class or interface
// whose Go type does not decide it (several Java types share one Go
// type): from what the JDK says each class implements.
func instanceOfJDK(x any, name string) bool {
	if x == nil {
		return false
	}
	return classByName(name).IsAssignableFrom(GetClass(x))
}

// IsSet is `instanceof java.util.Set`.
func IsSet(x any) bool { return instanceOfJDK(x, "java.util.Set") }

// IsSequencedCollection is `instanceof java.util.SequencedCollection`.
func IsSequencedCollection(x any) bool { return instanceOfJDK(x, "java.util.SequencedCollection") }

// IsSequencedSet is `instanceof java.util.SequencedSet`.
func IsSequencedSet(x any) bool { return instanceOfJDK(x, "java.util.SequencedSet") }

// IsSequencedMap is `instanceof java.util.SequencedMap`.
func IsSequencedMap(x any) bool { return instanceOfJDK(x, "java.util.SequencedMap") }

// IsSortedSet is `instanceof java.util.SortedSet`.
func IsSortedSet(x any) bool { return instanceOfJDK(x, "java.util.SortedSet") }

// IsNavigableSet is `instanceof java.util.NavigableSet`.
func IsNavigableSet(x any) bool { return instanceOfJDK(x, "java.util.NavigableSet") }

// IsSortedMap is `instanceof java.util.SortedMap`.
func IsSortedMap(x any) bool { return instanceOfJDK(x, "java.util.SortedMap") }

// IsNavigableMap is `instanceof java.util.NavigableMap`.
func IsNavigableMap(x any) bool { return instanceOfJDK(x, "java.util.NavigableMap") }

// IsTreeMap is `instanceof java.util.TreeMap`.
func IsTreeMap(x any) bool { return instanceOfJDK(x, "java.util.TreeMap") }

// IsTreeSet is `instanceof java.util.TreeSet`.
func IsTreeSet(x any) bool { return instanceOfJDK(x, "java.util.TreeSet") }

// IsEnumMap is `instanceof java.util.EnumMap`.
func IsEnumMap(x any) bool { return instanceOfJDK(x, "java.util.EnumMap") }

// IsEnumSet is `instanceof java.util.EnumSet`.
func IsEnumSet(x any) bool { return instanceOfJDK(x, "java.util.EnumSet") }

// IsQueue is `instanceof java.util.Queue`.
func IsQueue(x any) bool { return instanceOfJDK(x, "java.util.Queue") }

// IsDeque is `instanceof java.util.Deque`.
func IsDeque(x any) bool { return instanceOfJDK(x, "java.util.Deque") }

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
	if c.kind == KindArray {
		return c.IsAssignableFrom(GetClass(x))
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
	if t, ok := x.(Throwable); ok {
		// A throwable a runtime pack defines (a Spring exception) has a
		// class the JDK table does not know; its superclasses are the
		// structs its struct embeds, down to one the table does.
		if sup, complete := throwableSupertypes(t); sup[c.name] {
			return true
		} else if complete {
			return false
		}
	}
	return c.IsAssignableFrom(GetClass(x))
}

// throwableSupertypes is the classes a throwable is assignable to, read
// from its Go struct's chain of embedded throwables, and whether that
// reached a class whose supertypes are all known.
func throwableSupertypes(t Throwable) (map[string]bool, bool) {
	out := map[string]bool{}
	v := reflect.ValueOf(t.Self())
	if !v.IsValid() || v.Kind() != reflect.Pointer {
		return out, false
	}
	throwable := reflect.TypeFor[interface{ As_Throwable() *ThrowableObject }]()
	classed := reflect.TypeFor[interface{ Class_() *Class }]()
	for typ := v.Type().Elem(); typ != nil && typ.Kind() == reflect.Struct; {
		if ptr := reflect.PointerTo(typ); ptr.Implements(classed) {
			k := reflect.New(typ).Interface().(interface{ Class_() *Class }).Class_()
			if k != nil {
				sup, complete := k.supertypes()
				for n := range sup {
					out[n] = true
				}
				if complete {
					return out, true
				}
			}
		}
		var next reflect.Type
		for i := 0; i < typ.NumField(); i++ {
			if f := typ.Field(i); f.Anonymous && f.Type.Kind() == reflect.Struct && reflect.PointerTo(f.Type).Implements(throwable) {
				next = f.Type
				break
			}
		}
		typ = next
	}
	return out, false
}

// IsAssignableFrom is Class.isAssignableFrom where the runtime knows
// the answer: identical classes, Object for any reference type, the
// superclass chains of application classes, and arrays by their
// components (a reference array is an Object[], a String[] is not an
// Integer[]). Between two JDK classes it knows only identity and the
// types IsInstance tests specially; anything else throws, so that an
// answer is never guessed.
func (c *Class) IsAssignableFrom(o *Class) bool {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	if c == o {
		return true
	}
	if c.kind == KindPrimitive || o.kind == KindPrimitive {
		return false
	}
	if c == objectClass {
		return true
	}
	if c.kind == KindArray {
		if o.kind != KindArray {
			return false
		}
		if c.component.kind == KindPrimitive || o.component.kind == KindPrimitive {
			return c.component == o.component
		}
		return c.component.IsAssignableFrom(o.component)
	}
	if o.kind == KindArray {
		// Arrays are Object, Cloneable and Serializable only.
		return c.name == "java.lang.Cloneable" || c.name == "java.io.Serializable"
	}
	if v, ok := c.assignable.Load(o); ok {
		return v.(bool)
	}
	sup, complete := o.supertypes()
	if sup[c.name] {
		c.assignable.Store(o, true)
		return true
	}
	if complete || (!c.jdk && c.kind != KindInterface) {
		// An application class is assignable only from itself and its
		// subclasses, whose superclass chains are all known.
		c.assignable.Store(o, false)
		return false
	}
	panic(NewUnsupportedOperationException("Class.isAssignableFrom: whether " + o.name + " is a " + c.name + " is not known to this runtime"))
}

// GetSuperclass is Class.getSuperclass, known for application classes.
func (c *Class) GetSuperclass() *Class {
	if c.super != nil {
		return c.super()
	}
	if c.kind == KindArray {
		return objectClass
	}
	if c == objectClass || c.kind == KindInterface || c.kind == KindPrimitive {
		return nil
	}
	if c.jdk {
		if f := c.jdkFacts(); f != nil {
			if f.super == "" {
				return nil
			}
			return JDKClass(f.super)
		}
		panic(NewUnsupportedOperationException("Class.getSuperclass of " + c.name + " is not known to this runtime"))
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
