// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package java is the Java-semantics runtime that translated
// application code runs on: object identity and virtual dispatch,
// strings with Java's null and UTF-16 indexing, boxing, exceptions
// with the JVM's messages, collections with Java's iteration orders
// and hash codes, and the JDK value types service code uses.
// docs/design/encoding.md is the contract; internal/translate/README.md
// lists what is supported.
//
// Representation rules. A Java reference held in a Go `any` is one of:
// nil (null), a string (never NullString), a boxed primitive in
// pointer form (*int32 for Integer and so on), the most-derived
// pointer of an application object (its self pointer), a runtime
// object of this package, a slice (an array) or a func (a functional
// interface). A typed nil pointer is never stored in an interface: the
// helpers Up, Ref, SAny and their inverses guard every crossing.
package java

import (
	"reflect"
	"sync/atomic"
	"unsafe"
)

// Object is embedded, by value, at the root of every class. It holds
// the self pointer: the most-derived object, set once at construction,
// through which virtual calls, casts and identity go.
type Object struct {
	self any
	hash int32
	// mon is the object's monitor (*Monitor), created when the object
	// is first synchronized on. It is read and set atomically.
	mon unsafe.Pointer
}

// SetSelf records the most-derived object. Constructors call it once,
// before any initialiser runs.
func (o *Object) SetSelf(self any) { o.self = self }

// Self returns the most-derived object.
func (o *Object) Self() any { return o.self }

// InitObject is java.lang.Object's constructor.
func (o *Object) InitObject() {}

// As_Object lets `new Object()` be allocated like any other class.
func (o *Object) As_Object() *Object { return o }

// Equals is Object.equals: identity.
func (o *Object) Equals(other any) bool { return Same(o.self, other) }

var identitySeq atomic.Uint32

// HashCode is Object.hashCode: an identity hash, stable for the
// object's life. The JVM's value is arbitrary per run, so nothing
// reproducible can depend on it.
func (o *Object) HashCode() int32 {
	// It differs between processes, so a workflow that hashes by
	// identity (a HashMap of such keys, an enum key, a default
	// toString) does not replay as it ran.
	nondeterministic("Object.hashCode (an identity hash)")
	if o.hash == 0 {
		n := identitySeq.Add(1)
		// A fixed odd multiplier spreads consecutive objects over buckets.
		h := int32((n * 0x9E3779B1) >> 1)
		if h == 0 {
			h = 1
		}
		o.hash = h
	}
	return o.hash
}

// ToString is Object.toString: class name, '@', identity hash in hex.
func (o *Object) ToString() string {
	return GetClass(o.self).GetName() + "@" + IntToHexString(HashCode(o.self))
}

// Class_ is the class of a plain java.lang.Object.
func (o *Object) Class_() *Class { return objectClass }

// NewObject is `new Object()`.
func NewObject() *Object {
	o := &Object{}
	o.self = o
	return o
}

// Selfer is satisfied by every pointer to an application class and by
// the runtime's own classes.
type Selfer interface{ Self() any }

// Up converts a class-typed pointer to an interface value: nil for a
// nil pointer, otherwise the most-derived object.
func Up[P interface {
	comparable
	Selfer
}](p P) any {
	var zero P
	if p == zero {
		return nil
	}
	return p.Self()
}

// UpTo is Up followed by the (always successful) assertion to an
// interface the object's class implements.
func UpTo[I any, P interface {
	comparable
	Selfer
}](p P) I {
	var zero P
	if p == zero {
		var z I
		return z
	}
	return p.Self().(I)
}

// Ref converts a pointer that has no self pointer (a boxed primitive,
// a runtime value type) to an interface value, keeping null as nil.
func Ref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return p
}

// RefTo is Ref followed by the assertion to interface I.
func RefTo[I any, T any](p *T) I {
	if p == nil {
		var z I
		return z
	}
	return any(p).(I)
}

// ArrAny converts an array to an interface value, keeping null as nil.
func ArrAny[T any](a []T) any {
	if a == nil {
		return nil
	}
	return a
}

// FnAny converts a functional-interface value (a Go func) to an
// interface value, keeping null as nil.
func FnAny[F any](f F) any {
	v := reflect.ValueOf(f)
	if !v.IsValid() || v.IsNil() {
		return nil
	}
	return f
}

// Any converts a typed Go value to an interface value under the
// representation rules: a null String, a nil pointer, array or func
// become nil, and an object becomes its most-derived pointer. Generic
// pack code uses it where the translator would pick the specific
// helper.
func Any[T any](v T) any {
	switch x := any(v).(type) {
	case nil:
		return nil
	case string:
		if x == NullString {
			return nil
		}
		return x
	case Selfer:
		if rv := reflect.ValueOf(x); rv.Kind() == reflect.Pointer && rv.IsNil() {
			return nil
		}
		return x.Self()
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Func, reflect.Map, reflect.Interface:
		if rv.IsNil() {
			return nil
		}
	}
	return v
}

// SAny converts a String to an interface value: null becomes nil.
func SAny(s string) any {
	if s == NullString {
		return nil
	}
	return s
}

// AStr is the checkcast to String: null becomes NullString.
func AStr(x any) string {
	if x == nil {
		return NullString
	}
	s, ok := x.(string)
	if !ok {
		panic(classCast(x, stringClass))
	}
	return s
}

// Is is instanceof for a type that is tested by a Go type assertion.
// It is false for null.
func Is[I any](x any) bool {
	if x == nil {
		return false
	}
	_, ok := x.(I)
	return ok
}

// Cast is checkcast to a type whose Go spelling is T and whose
// instanceof test is the assertion to Check. Null passes. class is
// the target's binary name, for the ClassCastException message.
func Cast[T any, Check any](x any, class string) T {
	if x == nil {
		var z T
		return z
	}
	if _, ok := x.(Check); !ok {
		panic(classCast(x, JDKClass(class)))
	}
	return x.(T)
}

// CastTo is checkcast to a type that is tested by asserting its own
// Go type T: an interface, a boxed primitive, an array, a func.
func CastTo[T any](x any, class string) T {
	if x == nil {
		var z T
		return z
	}
	v, ok := x.(T)
	if !ok {
		panic(classCast(x, JDKClass(class)))
	}
	return v
}

// CastIf is checkcast to a type tested by a predicate (Number,
// Comparable, CharSequence: sets of unrelated Go types).
func CastIf(x any, is func(any) bool, class string) any {
	if x != nil && !is(x) {
		panic(classCast(x, JDKClass(class)))
	}
	return x
}

// IsNumber is `instanceof Number`.
func IsNumber(x any) bool {
	switch x.(type) {
	case *int32, *int64, *float64, *float32, *int16, *int8, *BigDecimal, *BigInteger, *AtomicInteger, *AtomicLong, *LongAdder:
		return true
	}
	return false
}

// IsComparable is `instanceof Comparable`.
func IsComparable(x any) bool {
	switch x.(type) {
	case string, *int32, *int64, *bool, *uint16, *int8, *int16, *float64, *float32, interface{ CompareTo(any) int32 }:
		return true
	}
	return false
}

// IsCharSequence is `instanceof CharSequence`.
func IsCharSequence(x any) bool {
	switch x.(type) {
	case string, *StringBuilder:
		return true
	case interface {
		CharAt(int32) uint16
		Length() int32
	}:
		return true
	}
	return false
}

// IsIterable is `instanceof Iterable`.
func IsIterable(x any) bool {
	_, ok := x.(Iterable)
	return ok
}

// CastFail raises the ClassCastException for value x and target class.
func CastFail(x any, class *Class) Throwable { return classCast(x, class) }

// As converts a value produced by a pack, which may be typed or an
// interface value, to the Go type R the translated code expects. It is
// lenient where the casts are strict: it exists for pack templates
// whose declared result is a type variable and for element-wise array
// conversion. An application object held as its most-derived pointer
// is narrowed to R through its As_ method.
func As[R any](x any) R {
	var z R
	if x == nil {
		if _, ok := any(z).(string); ok {
			return any(NullString).(R)
		}
		return z
	}
	if r, ok := x.(R); ok {
		return r
	}
	rt := reflect.TypeFor[R]()
	if rt.Kind() == reflect.Pointer && rt.Elem().Kind() == reflect.Struct {
		if m := reflect.ValueOf(x).MethodByName("As_" + rt.Elem().Name()); m.IsValid() && m.Type().NumIn() == 0 && m.Type().NumOut() == 1 {
			if r, ok := m.Call(nil)[0].Interface().(R); ok {
				return r
			}
		}
	}
	panic(classCast(x, classOfGoType(rt)))
}

// Equals is a.equals(b). The caller has checked a for null.
func Equals(a, b any) bool {
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case *int32:
		y, ok := b.(*int32)
		return ok && *x == *y
	case *int64:
		y, ok := b.(*int64)
		return ok && *x == *y
	case *bool:
		y, ok := b.(*bool)
		return ok && *x == *y
	case *uint16:
		y, ok := b.(*uint16)
		return ok && *x == *y
	case *int8:
		y, ok := b.(*int8)
		return ok && *x == *y
	case *int16:
		y, ok := b.(*int16)
		return ok && *x == *y
	case *float64:
		y, ok := b.(*float64)
		return ok && DoubleToLongBits(*x) == DoubleToLongBits(*y)
	case *float32:
		y, ok := b.(*float32)
		return ok && FloatToIntBits(*x) == FloatToIntBits(*y)
	case interface{ Equals(any) bool }:
		checkOverride(a, "equals")
		return x.Equals(b)
	case nil:
		panic(NewNullPointerException(NullString))
	}
	checkOverride(a, "equals")
	return Same(a, b)
}

// eface is the layout of an interface value: its dynamic type and its
// data word.
type eface struct{ typ, data unsafe.Pointer }

// zerobase is where Go puts every zero-sized allocation: an empty slice
// made with capacity 0 points there whoever made it.
var zerobase = reflect.ValueOf(make([]byte, 0)).Pointer()

// Same is reference equality (Java's == on references) between two
// interface values (D87). A Java object is a pointer and compares as
// one. An array is a slice: two are the same array when they share
// their first element's address and their length; every empty array the
// translator and the runtime's array factories make has storage of its
// own (capacity 1), and two empty arrays without it (made where nothing
// gave them storage) cannot be told apart, which is refused by name.
// A lambda or method reference is a func: two are the same when they
// are the same closure (Go allocates one per evaluation of a capturing
// lambda, a bound method reference or a per-site adapter; a
// non-capturing lambda is one static closure per expression, as HotSpot
// caches one instance per call site). A String has no identity (D27).
func Same(a, b any) bool {
	ea, eb := (*eface)(unsafe.Pointer(&a)), (*eface)(unsafe.Pointer(&b))
	if ea.typ != eb.typ {
		return false
	}
	if ea.typ == nil {
		return true
	}
	t := reflect.TypeOf(a)
	switch t.Kind() {
	case reflect.Pointer, reflect.Chan, reflect.UnsafePointer:
		return ea.data == eb.data
	case reflect.Func, reflect.Map:
		// The data word of a func is its closure; of a map, its header.
		return ea.data == eb.data
	case reflect.Slice:
		va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
		pa, pb := va.Pointer(), vb.Pointer()
		if va.Len() != vb.Len() || pa != pb {
			return false
		}
		if va.Len() == 0 && pa == zerobase && va.Cap() == 0 && vb.Cap() == 0 {
			panic(&Unsupported{What: "== on two empty arrays the runtime made without storage of their own (" + t.String() + "): their identity is not kept", Decision: "D87"})
		}
		return true
	case reflect.String:
		return a == b // same:ok
	}
	if t.Comparable() {
		return a == b // same:ok
	}
	return ea.data == eb.data
}

// Unsupported is a refusal at run time of something the runtime cannot
// reproduce: a Go panic outside Java's exception hierarchy, which no
// catch reaches; the process stops with exit status 2 (D83, D87).
type Unsupported struct{ What, Decision string }

func (u *Unsupported) Error() string {
	return "jago: " + u.What + " is not supported (" + u.Decision + ")"
}

// ObjectsEquals is java.util.Objects.equals.
func ObjectsEquals(a, b any) bool {
	return Same(a, b) || (a != nil && Equals(a, b))
}

// HashCode is x.hashCode(). The caller has checked x for null.
func HashCode(x any) int32 {
	switch v := x.(type) {
	case string:
		return StringHashCode(v)
	case *int32:
		return *v
	case *int64:
		return LongHashCode(*v)
	case *bool:
		return BooleanHashCode(*v)
	case *uint16:
		return int32(*v)
	case *int8:
		return int32(*v)
	case *int16:
		return int32(*v)
	case *float64:
		return DoubleHashCode(*v)
	case *float32:
		return FloatToIntBits(*v)
	case interface{ HashCode() int32 }:
		checkOverride(x, "hashCode")
		return v.HashCode()
	case nil:
		panic(NewNullPointerException(NullString))
	}
	checkOverride(x, "hashCode")
	return identityHash(x)
}

// ObjectsHashCode is java.util.Objects.hashCode: 0 for null.
func ObjectsHashCode(x any) int32 {
	if x == nil {
		return 0
	}
	return HashCode(x)
}

// ObjectsHash is java.util.Objects.hash(Object...): Arrays.hashCode.
func ObjectsHash(values []any) int32 {
	if values == nil {
		return 0
	}
	h := int32(1)
	for _, v := range values {
		h = 31*h + ObjectsHashCode(v)
	}
	return h
}

// IdentityHashCode is System.identityHashCode.
func IdentityHashCode(x any) int32 {
	if x == nil {
		return 0
	}
	if o, ok := x.(interface{ As_Object() *Object }); ok {
		return o.As_Object().HashCode()
	}
	return identityHash(x)
}

func identityHash(x any) int32 {
	nondeterministic("an identity hash")
	v := reflect.ValueOf(x)
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return int32(uint32(v.Pointer()>>3) & 0x7fffffff)
	case reflect.Func:
		// The closure, not the code: two captures of one lambda differ.
		return int32(uint32(uintptr((*eface)(unsafe.Pointer(&x)).data)>>3) & 0x7fffffff)
	}
	return 0
}

// ToString is x.toString(). The caller has checked x for null.
func ToString(x any) string {
	switch v := x.(type) {
	case string:
		return v
	case *int32:
		return IntToString(*v)
	case *int64:
		return LongToString(*v)
	case *bool:
		return BooleanToString(*v)
	case *uint16:
		return CharToString(*v)
	case *int8:
		return IntToString(int32(*v))
	case *int16:
		return IntToString(int32(*v))
	case *float64:
		return DoubleToString(*v)
	case *float32:
		return FloatToString(*v)
	case interface{ ToString() string }:
		checkOverride(x, "toString")
		return v.ToString()
	case nil:
		panic(NewNullPointerException(NullString))
	}
	checkOverride(x, "toString")
	return GetClass(x).GetName() + "@" + IntToHexString(identityHash(x))
}

// Str is String.valueOf(Object): "null" for null.
func Str(x any) string {
	if x == nil {
		return "null"
	}
	return ToString(x)
}

// CompareTo is a.compareTo(b) on a Comparable. The caller has checked
// a for null.
func CompareTo(a, b any) int32 {
	switch x := a.(type) {
	case string:
		return StringCompareTo(x, AStr(nonNullArg(b)))
	case *int32:
		return IntCompare(*x, *castBox[int32](b, integerClass))
	case *int64:
		return LongCompare(*x, *castBox[int64](b, longClass))
	case *bool:
		return BooleanCompare(*x, *castBox[bool](b, booleanClass))
	case *uint16:
		return int32(*x) - int32(*castBox[uint16](b, characterClass))
	case *int8:
		return int32(*x) - int32(*castBox[int8](b, byteClass))
	case *int16:
		return int32(*x) - int32(*castBox[int16](b, shortClass))
	case *float64:
		return DoubleCompare(*x, *castBox[float64](b, doubleClass))
	case *float32:
		return FloatCompare(*x, *castBox[float32](b, floatClass))
	case interface{ CompareTo(any) int32 }:
		return x.CompareTo(b)
	case nil:
		panic(NewNullPointerException(NullString))
	}
	panic(classCast(a, comparableClass))
}

func nonNullArg(b any) any {
	if b == nil {
		panic(NewNullPointerException(NullString))
	}
	return b
}

func castBox[T any](b any, class *Class) *T {
	if b == nil {
		panic(NewNullPointerException(NullString))
	}
	p, ok := b.(*T)
	if !ok {
		panic(classCast(b, class))
	}
	return p
}

// Ev returns its argument. Translated code wraps an operand in it when
// a later operand of the same expression has side effects: Go orders
// calls left to right but not plain reads, and Java orders both.
func Ev[T any](v T) T { return v }

// RequireNonNull is Objects.requireNonNull(x).
func RequireNonNull(x any) any {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	return x
}

// RequireNonNullMsg is Objects.requireNonNull(x, message).
func RequireNonNullMsg(x any, message string) any {
	if x == nil {
		panic(NewNullPointerException(message))
	}
	return x
}

// NotTranslated is the panic value of a method the translator did not
// emit. It is not a Java throwable: no catch block sees it.
type NotTranslated struct{ What string }

func (n *NotTranslated) Error() string { return "jago: not translated: " + n.What }

// AsPtr applies as to a non-null x: the view of an object as an
// embeddable runtime class it extends (java.lang.Thread), null staying
// null.
func AsPtr[I comparable, T any](x I, as func(I) *T) *T {
	var zero I
	if Same(x, zero) {
		return nil
	}
	return as(x)
}

// ObjectsToStringOr is Objects.toString(Object, String).
func ObjectsToStringOr(x any, def string) string {
	if x == nil {
		return def
	}
	return Str(x)
}

// CastFn is checkcast to a functional interface whose Go type is a
// func: the value is a func of that type, or an object whose class
// implements the interface, which adapt turns into the func.
func CastFn[F any](x any, class string, adapt func(any) (F, bool)) F {
	if x == nil {
		var z F
		return z
	}
	if f, ok := x.(F); ok {
		return f
	}
	if f, ok := adapt(x); ok {
		return f
	}
	panic(classCast(x, JDKClass(class)))
}

// IsRecord is `instanceof Record`.
func IsRecord(x any) bool {
	if x == nil {
		return false
	}
	c := GetClass(x)
	return c != nil && c.IsRecord()
}

// resetHeader makes a copied object header a new object's: its own
// self pointer, no identity hash yet, no monitor.
func (o *Object) resetHeader(self any) {
	o.self, o.hash, o.mon = self, 0, nil
}

// Clone is Object.clone(): a shallow copy of the most-derived object,
// for a class that implements Cloneable.
func (o *Object) Clone() any { return Clone(o.self) }

// Clone is Object.clone() on any object: an array is copied; an
// application object is copied field for field when its class
// implements Cloneable.
func Clone(x any) any {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	v := reflect.ValueOf(x)
	switch v.Kind() {
	case reflect.Slice:
		c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		reflect.Copy(c, v)
		return c.Interface()
	case reflect.Pointer:
		if _, ok := x.(interface{ Cloneable_() }); ok && v.Elem().Kind() == reflect.Struct {
			c := reflect.New(v.Elem().Type())
			c.Elem().Set(v.Elem())
			fresh := c.Interface()
			if h, ok := fresh.(interface{ resetHeader(any) }); ok {
				h.resetHeader(fresh)
			}
			return fresh
		}
	}
	panic(New1((*CloneNotSupportedException).InitM, GetClass(x).GetName()))
}

// IsObjectArray is `instanceof Object[]`: any array of references.
func IsObjectArray(x any) bool {
	if x == nil {
		return false
	}
	t := reflect.TypeOf(x)
	if t.Kind() != reflect.Slice {
		return false
	}
	switch t.Elem().Kind() {
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint16, reflect.Float32, reflect.Float64, reflect.Bool:
		return false
	}
	return true
}

// CastObjectArray is checkcast to Object[]. An array of Objects is
// itself; an array of a narrower type (a String[] that reached an
// Object) cannot be seen as an Object[] here, where slices are not
// covariant, and a copy would lose the write-through and the
// ArrayStoreException, so it is an UnsupportedOperationException.
func CastObjectArray(x any) []any {
	if x == nil {
		return nil
	}
	if a, ok := x.([]any); ok {
		return a
	}
	if !IsObjectArray(x) {
		panic(classCast(x, JDKClass("[Ljava.lang.Object;")))
	}
	panic(NewUnsupportedOperationException("array covariance: a " + GetClass(x).GetTypeName() + " cannot be seen as an Object[] by this runtime"))
}

// ObjectsCompare is Objects.compare.
func ObjectsCompare(a, b any, c Comparator) int32 {
	if Same(a, b) {
		return 0
	}
	return c(a, b)
}

// ObjectsRequireNonNullElse is Objects.requireNonNullElse.
func ObjectsRequireNonNullElse(x, def any) any {
	if x != nil {
		return x
	}
	if def == nil {
		panic(NewNullPointerException("defaultObj"))
	}
	return def
}

// ObjectsRequireNonNullElseGet is Objects.requireNonNullElseGet.
func ObjectsRequireNonNullElseGet(x any, s Supplier) any {
	if x != nil {
		return x
	}
	if s == nil {
		panic(NewNullPointerException("supplier"))
	}
	v := s()
	if v == nil {
		panic(NewNullPointerException("supplier.get()"))
	}
	return v
}

// MatchAccess reads one component of a record for a record pattern. An
// exception the accessor throws is wrapped in a MatchException whose
// message is the throwable's toString and whose cause it is, as javac's
// translation of the pattern does (JLS 14.30.2).
func MatchAccess[T any](read func() T) T {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		ex := Caught(r)
		if ex == nil {
			panic(r)
		}
		panic(New2((*MatchException).InitMC, ex.ToString(), ex).Self())
	}()
	return read()
}

// After returns p once its first argument has been evaluated: the
// static member a Java program names through an expression (`q().x`,
// `q().x++`) is reached only after the expression is evaluated and its
// value discarded (JLS 15.11.1, 15.12.4.1). The qualifier's value is not
// null-checked: a static access through null does not throw.
func After[Q, T any](_ Q, p *T) *T { return p }

// DeniedObjectOverrides is the deny table of D83 (for its test).
func DeniedObjectOverrides() map[string]bool { return deniedObjectOverrides }

// checkOverride refuses a JDK class's override of an Object method that
// the model prunes for want of evidence, on the routes the translator
// cannot see (D83).
func checkOverride(x any, m string) {
	if len(deniedObjectOverrides) == 0 {
		return
	}
	if c, ok := x.(interface{ Class_() *Class }); ok {
		n := c.Class_().name
		// The model records Clock's overrides on the abstract class.
		if _, clock := x.(*Clock); clock {
			n = clockClass.name
		}
		if deniedObjectOverrides[n+"#"+m] {
			panic(&NotModelled{What: n + "." + m + "()"})
		}
	}
}

// NotModelled is the panic value of a JDK member the model prunes,
// reached through dynamic dispatch the translator could not refuse
// (D83). Like NotTranslated it is not a Java throwable.
type NotModelled struct{ What string }

func (n *NotModelled) Error() string {
	return "jago: " + n.What + " has no evidence and is not modelled (D83); the program reached it through dynamic dispatch"
}
