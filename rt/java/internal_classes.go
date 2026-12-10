// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The JDK classes of the runtime's internal objects: iterators, entries,
// views. A ClassCastException names them and getClass().getName() returns
// them (round 3, maps 112: the message named *java.unmodifiableEntry).
// Each was measured on JDK 21 (TestRuntimeObjectsHaveJavaClasses finds a
// struct without one; the case jdk_internal_classes compares the names
// with the JVM's).

var (
	absItrClass          = jdkClass("java.util.AbstractList$Itr", KindClass)
	absListItrClass      = jdkClass("java.util.AbstractList$ListItr", KindClass)
	absSubListItrClass   = jdkClass("java.util.AbstractList$SubList$1", KindClass)
	arraySubListItrClass = jdkClass("java.util.ArrayList$SubList$1", KindClass)
	llDescItrClass       = jdkClass("java.util.LinkedList$DescendingIterator", KindClass)
	llItrClass           = jdkClass("java.util.LinkedList$ListItr", KindClass)
	enumSetItrClass      = jdkClass("java.util.RegularEnumSet$EnumSetIterator", KindClass)
	immItrClass          = jdkClass("java.util.ImmutableCollections$ListItr", KindClass)
	revDescItrClass      = jdkClass("java.util.ReverseOrderListView$DescendingIterator", KindClass)
	revListItrClass      = jdkClass("java.util.ReverseOrderListView$DescendingListIterator", KindClass)
	singletonItrClass    = jdkClass("java.util.Collections$1", KindClass)
	unmodItrClass        = jdkClass("java.util.Collections$UnmodifiableCollection$1", KindClass)
	unmodListItrClass    = jdkClass("java.util.Collections$UnmodifiableList$1", KindClass)
	simpleEntryClass     = jdkClass("java.util.AbstractMap$SimpleEntry", KindClass)
	nullableKVClass      = jdkClass("jdk.internal.util.NullableKeyValueHolder", KindClass)
	mathContextClass     = jdkClass("java.math.MathContext", KindClass)
	refIterClass         = jdkClass("java.util.Spliterators$1Adapter", KindClass)
)

func (*absItr) Class_() *Class          { return absItrClass }
func (*absListItr) Class_() *Class      { return absListItrClass }
func (*absSubListItr) Class_() *Class   { return absSubListItrClass }
func (*arraySubListItr) Class_() *Class { return arraySubListItrClass }
func (*descendingItr) Class_() *Class   { return llDescItrClass }
func (*llItr) Class_() *Class           { return llItrClass }
func (*enumSetIter) Class_() *Class     { return enumSetItrClass }
func (*immItr) Class_() *Class          { return immItrClass }
func (*revDescItr) Class_() *Class      { return revDescItrClass }
func (*revListItr) Class_() *Class      { return revListItrClass }
func (*singletonItr) Class_() *Class    { return singletonItrClass }
func (*unmodItr) Class_() *Class        { return unmodItrClass }
func (*unmodListItr) Class_() *Class    { return unmodListItrClass }
func (*keyValueHolder) Class_() *Class  { return nullableKVClass }
func (*MathContext) Class_() *Class     { return mathContextClass }
func (*funcIterator) Class_() *Class    { return refIterClass }
func (it *mappedIter) Class_() *Class   { return it.cls }

func (e *MapEntryObject) Class_() *Class {
	if e.immutable {
		return keyValueHolderClass
	}
	return simpleEntryClass
}

func (it *enumMapIter) Class_() *Class {
	name := [...]string{"Key", "Value", "Entry"}[kindIndex(it.kind)]
	return jdkClass("java.util.EnumMap$"+name+"Iterator", KindClass)
}

// sliceIterator is only ever wrapped (noRemoveIter): it is never a Java
// object on its own.
func (*sliceIterator) Class_() *Class { panic("jago: sliceIterator escaped its wrapper") }
