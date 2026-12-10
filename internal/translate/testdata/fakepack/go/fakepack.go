// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package fakepack is the Go side of the fake framework the
// translator's tests use to exercise the generic pack mechanism. It
// follows the runtime-pack rules: standard library and rt/java only.
package fakepack

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

type entriesKey struct{}

// Ledger is fakepack.Ledger.
type Ledger struct {
	name  string
	Limit int32
}

// Default is the static field Ledger.DEFAULT.
var Default = NewLedger("default")

// NewLedger is `new Ledger(name)`.
func NewLedger(name string) *Ledger { return &Ledger{name: name, Limit: 10} }

// Entries is Ledger.entries(): the thread's list, created on first use.
func Entries(th *java.Thread) java.List {
	if l, ok := th.Lookup(entriesKey{}); ok {
		return l.(java.List)
	}
	l := java.NewArrayList()
	th.Set(entriesKey{}, l)
	return l
}

// Clear is Ledger.clear().
func Clear(th *java.Thread) { Entries(th).Clear() }

// Record is Ledger.record(entry).
func (l *Ledger) Record(th *java.Thread, entry string) {
	Entries(th).Add(java.SAny(java.Concat(l.name, ":", entry)))
}

// Name is Ledger.name().
func (l *Ledger) Name() string { return l.name }

// Convert is Ledger.convert(value, type): a typed result.
func Convert[T any](l *Ledger, value any, class *java.Class) T {
	return java.As[T](value)
}

// Pick is Ledger.pick(a, b, first): an erased result.
func Pick(a, b any, first bool) any {
	if first {
		return a
	}
	return b
}

// RowFn is fakepack.RowFn<T>.
type RowFn[T any] func(key string, n int32) T

// Query is Ledger.query(key, fn).
func Query[T any](l *Ledger, key string, fn RowFn[T]) T {
	return fn(key, java.StringLength(key))
}

// QueryAll is Ledger.queryAll(fn, keys...): an erased List.
func QueryAll[T any](l *Ledger, fn RowFn[T], keys []string) java.List {
	out := java.NewArrayList()
	for _, k := range keys {
		out.Add(java.Any(fn(k, java.StringLength(k))))
	}
	return out
}

// Describe is Ledger.describe(parts...).
func (l *Ledger) Describe(parts []any) string {
	var b strings.Builder
	b.WriteString(l.name)
	for _, p := range parts {
		b.WriteString("|" + java.Str(p))
	}
	return b.String()
}

// Sub is Ledger.sub(a, b).
func (l *Ledger) Sub(a, b int32) int32 { return a - b }

// Hook is fakepack.Hook: its method is thread-bound.
type Hook func(th *java.Thread, s string)

// Each is Ledger.each(n, hook).
func (l *Ledger) Each(th *java.Thread, n int32, hook Hook) {
	if hook == nil {
		panic(java.NewNullPointerException(`Cannot invoke "fakepack.Hook.fire(String)" because "hook" is null`).Self())
	}
	for i := int32(0); i < n; i++ {
		hook(th, java.Concat(l.name, java.IntToString(i)))
	}
}

// Check is Ledger.check(ok).
func (l *Ledger) Check(ok bool) {
	if !ok {
		panic(java.New2((*LedgerException).Init, java.Concat("check failed in ", l.name), int32(7)).Self())
	}
}

// LedgerException is fakepack.LedgerException.
type LedgerException struct {
	java.RuntimeException
	code int32
}

var ledgerExceptionClass = java.JDKClass("fakepack.LedgerException")

// As_LedgerException is the instanceof test.
func (e *LedgerException) As_LedgerException() *LedgerException { return e }

// Class_ is the class.
func (e *LedgerException) Class_() *java.Class { return ledgerExceptionClass }

// Init is LedgerException(String, int).
func (e *LedgerException) Init(message string, code int32) {
	e.InitM(message)
	e.code = code
}

// GetCode is getCode().
func (e *LedgerException) GetCode() int32 { return e.code }

// LedgerThrowable is the static Go type of a LedgerException
// expression.
type LedgerThrowable interface {
	java.Throwable
	As_LedgerException() *LedgerException
	GetCode() int32
}

// Template is fakepack.Template: an application class extends it.
type Template struct {
	java.Object
	prefix string
}

// As_Template is the instanceof test.
func (t *Template) As_Template() *Template { return t }

// Init is Template(String).
func (t *Template) Init(prefix string) { t.prefix = prefix }

// TemplateValue is the static Go type of a Template expression: the
// methods an application subclass supplies are reached through it.
type TemplateValue interface {
	java.Selfer
	As_Template() *Template
	Transform(input string) string
	Suffix() string
}

// Run is Template.run(input): final, dispatching to the subclass.
func (t *Template) Run(input string) string {
	self := t.Self().(TemplateValue)
	return java.Concat(t.prefix, "[", self.Transform(input), "]", self.Suffix())
}

// Suffix is Template.suffix(), which a subclass may override.
func (t *Template) Suffix() string { return "." }

// Prefix is Template.prefix().
func (t *Template) Prefix() string { return t.prefix }

// Visitor is fakepack.Visitor: a callback interface. The method takes
// the thread token and has the capitalised Java name, which is what a
// translated class that implements it provides.
type Visitor interface {
	Visit(th *java.Thread, key string, n int32) any
}

// VisitorFunc adapts a lambda to Visitor.
type VisitorFunc func(th *java.Thread, key string, n int32) any

// Visit calls the func.
func (f VisitorFunc) Visit(th *java.Thread, key string, n int32) any { return f(th, key, n) }

// Walk is Ledger.walk(visitor, keys...).
func Walk(th *java.Thread, v Visitor, keys []string) java.List {
	if v == nil {
		panic(java.NewNullPointerException(`Cannot invoke "fakepack.Visitor.visit(String, int)" because "visitor" is null`).Self())
	}
	out := java.NewArrayList()
	for _, k := range keys {
		out.Add(v.Visit(th, k, java.StringLength(k)))
	}
	return out
}

// Extractor is fakepack.Extractor: an abstract class an application
// class extends. It implements Visitor and calls back into the
// subclass.
type Extractor struct {
	java.Object
}

// As_Extractor is the instanceof test.
func (e *Extractor) As_Extractor() *Extractor { return e }

// Init is Extractor().
func (e *Extractor) Init() {}

// ExtractorValue is the static Go type of an Extractor expression:
// the callbacks a subclass supplies are reached through it.
type ExtractorValue interface {
	java.Selfer
	Visitor
	As_Extractor() *Extractor
	MapKey(th *java.Thread, key string) any
	Keep(th *java.Thread, value any) bool
}

// Visit is Extractor.visit: final, dispatching to the subclass.
func (e *Extractor) Visit(th *java.Thread, key string, n int32) any {
	self := e.Self().(ExtractorValue)
	out := java.NewArrayList()
	for i := int32(0); i < n; i++ {
		v := self.MapKey(th, java.Concat(key, java.IntToString(i)))
		if self.Keep(th, v) {
			out.Add(v)
		}
	}
	return out
}

// Keep is Extractor.keep, which a subclass may override.
func (e *Extractor) Keep(th *java.Thread, value any) bool { return true }
