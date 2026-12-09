// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx

import (
	"reflect"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// Attributes are the attributes of one @Transactional method, as a
// generated proxy states them. The zero value is Spring's default:
// REQUIRED, default isolation, no timeout, read-write, roll back on
// unchecked exceptions and errors.
type Attributes struct {
	// Method identifies the advised method the way Spring names the
	// transaction: the target class's binary name, a dot and the
	// method name ("com.example.TransferService.transfer").
	Method string
	// Propagation is one of the Propagation constants.
	Propagation int32
	// Isolation is one of the Isolation constants; 0 means
	// IsolationDefault.
	Isolation int32
	// Timeout is in seconds; 0 or TimeoutDefault means none. (An
	// annotation that declares a timeout of zero seconds cannot be
	// expressed; a generator must refuse it.)
	Timeout  int32
	ReadOnly bool
	// The rollback rules, in the order Spring evaluates them. Each
	// *For entry is the binary name of an exception class and matches
	// that class or a subclass; each *ForClassName entry is a pattern
	// that matches when a class name in the exception's superclass
	// chain contains it.
	RollbackFor            []string
	RollbackForClassName   []string
	NoRollbackFor          []string
	NoRollbackForClassName []string
}

func (a *Attributes) definition() *Definition {
	d := NewDefinition()
	d.propagation = a.Propagation
	if a.Isolation != 0 {
		d.isolation = a.Isolation
	}
	if a.Timeout != 0 {
		d.timeout = a.Timeout
	}
	d.readOnly = a.ReadOnly
	if a.Method != "" {
		d.name = a.Method
	}
	return d
}

// classChain returns the binary names of an exception's class and its
// superclasses, most derived first, ending at java.lang.Throwable.
// Classes embed their superclass (docs/design/encoding.md), so the
// chain is read from the struct.
func classChain(t java.Throwable) []string {
	var chain []string
	v := reflect.ValueOf(t.Self())
	if !v.IsValid() || v.Kind() != reflect.Pointer {
		return []string{t.Class_().GetName()}
	}
	throwable := reflect.TypeFor[interface {
		As_Throwable() *java.ThrowableObject
	}]()
	classed := reflect.TypeFor[interface{ Class_() *java.Class }]()
	typ := v.Type().Elem()
	for typ != nil && typ.Kind() == reflect.Struct {
		ptr := reflect.PointerTo(typ)
		if ptr.Implements(classed) {
			name := className(reflect.New(typ).Interface().(interface{ Class_() *java.Class }))
			if name != "" && (len(chain) == 0 || chain[len(chain)-1] != name) {
				chain = append(chain, name)
			}
		}
		var next reflect.Type
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if f.Anonymous && f.Type.Kind() == reflect.Struct && reflect.PointerTo(f.Type).Implements(throwable) {
				next = f.Type
				break
			}
		}
		typ = next
	}
	return chain
}

func className(c interface{ Class_() *java.Class }) (name string) {
	defer func() {
		if recover() != nil {
			name = ""
		}
	}()
	return c.Class_().GetName()
}

// RollbackOn is RuleBasedTransactionAttribute.rollbackOn: the rule
// that matches closest to the exception's own class wins; with no
// matching rule, unchecked exceptions and errors roll back.
func (a *Attributes) RollbackOn(thrown any) bool {
	t := java.Caught(thrown)
	if t == nil {
		return true
	}
	chain := classChain(t)
	depthOf := func(match func(name string) bool) int {
		for depth, name := range chain {
			if match(name) {
				return depth
			}
		}
		return -1
	}
	deepest := int(^uint(0) >> 1)
	found, rollback := false, false
	consider := func(depth int, isRollback bool) {
		if depth >= 0 && depth < deepest {
			deepest, found, rollback = depth, true, isRollback
		}
	}
	for _, c := range a.RollbackFor {
		consider(depthOf(func(n string) bool { return n == c }), true)
	}
	for _, p := range a.RollbackForClassName {
		consider(depthOf(func(n string) bool { return strings.Contains(n, p) }), true)
	}
	for _, c := range a.NoRollbackFor {
		consider(depthOf(func(n string) bool { return n == c }), false)
	}
	for _, p := range a.NoRollbackForClassName {
		consider(depthOf(func(n string) bool { return strings.Contains(n, p) }), false)
	}
	if !found {
		return IsUnchecked(thrown)
	}
	return rollback
}

// transactionInfo is TransactionAspectSupport.TransactionInfo.
type transactionInfo struct {
	status *Status
	old    *transactionInfo
}

// Run is what a generated proxy for an @Transactional method calls:
// Spring's TransactionAspectSupport.invokeWithinTransaction. It obtains
// a transaction according to the attributes, runs the body, and
// commits or rolls back according to how the body ended and the
// rollback rules. Whatever the body threw is thrown again, unless
// completing the transaction threw something itself.
func Run(th *java.Thread, m *Manager, attrs *Attributes, body func() any) any {
	if attrs == nil {
		attrs = &Attributes{}
	}
	info := &transactionInfo{status: m.GetTransaction(th, attrs.definition())}
	st := state(th)
	info.old = st.info
	st.info = info
	restore := func() { state(th).info = info.old }

	var result any
	if thrown := catch(func() { result = body() }); thrown != nil {
		func() {
			defer restore()
			completeAfterThrowing(th, m, attrs, info, thrown)
		}()
		panic(thrown)
	}
	restore()
	m.Commit(th, info.status)
	return result
}

func completeAfterThrowing(th *java.Thread, m *Manager, attrs *Attributes, info *transactionInfo, thrown any) {
	var failure any
	if attrs.RollbackOn(thrown) {
		failure = catch(func() { m.Rollback(th, info.status) })
	} else {
		// We don't roll back on this exception. Will still roll back
		// if the status is rollback-only.
		failure = catch(func() { m.Commit(th, info.status) })
	}
	if failure != nil {
		if tse, ok := java.Caught(failure).(interface {
			As_TransactionSystemException() *TransactionSystemException
		}); ok {
			if app := java.Caught(thrown); app != nil {
				tse.As_TransactionSystemException().InitApplicationException(app)
			}
		}
		panic(failure)
	}
}

// CurrentTransactionStatus is
// TransactionAspectSupport.currentTransactionStatus: the status of the
// innermost proxied transactional method on this thread.
func CurrentTransactionStatus(th *java.Thread) *Status {
	info := state(th).info
	if info == nil || info.status == nil {
		throw[NoTransactionException]("No transaction aspect-managed TransactionStatus in scope")
	}
	return info.status
}

// Template is TransactionTemplate: a definition and the manager to run
// callbacks under.
type Template struct {
	Definition
	manager *Manager
}

var templateClass = class("org.springframework.transaction.support.TransactionTemplate")

func (t *Template) Class_() *java.Class { return templateClass }

// NewTemplate is new TransactionTemplate(transactionManager).
func NewTemplate(m *Manager) *Template {
	t := &Template{manager: m}
	t.SetSelf(t)
	t.Init()
	return t
}

// NewTemplateWithDefinition is new TransactionTemplate(manager,
// definition).
func NewTemplateWithDefinition(m *Manager, def *Definition) *Template {
	t := NewTemplate(m)
	t.propagation, t.isolation, t.timeout, t.readOnly, t.name = def.propagation, def.isolation, def.timeout, def.readOnly, def.name
	return t
}

// GetTransactionManager is getTransactionManager.
func (t *Template) GetTransactionManager() *Manager { return t.manager }

// SetTransactionManager is setTransactionManager.
func (t *Template) SetTransactionManager(m *Manager) { t.manager = m }

// Callback is TransactionCallback.doInTransaction.
type Callback = func(th *java.Thread, status *Status) any

// Execute is TransactionTemplate.execute.
func (t *Template) Execute(th *java.Thread, action Callback) any {
	if t.manager == nil {
		illegalState("No PlatformTransactionManager set")
	}
	status := t.manager.GetTransaction(th, &t.Definition)
	var result any
	if thrown := catch(func() { result = action(th, status) }); thrown != nil {
		t.rollbackOnException(th, status, thrown)
		if !IsUnchecked(thrown) {
			cause := java.Caught(thrown)
			panic(java.Throw(java.New2((*UndeclaredThrowableException).InitMC,
				"TransactionCallback threw undeclared checked exception", cause), ""))
		}
		panic(thrown)
	}
	t.manager.Commit(th, status)
	return result
}

// ExecuteWithoutResult is TransactionOperations.executeWithoutResult.
func (t *Template) ExecuteWithoutResult(th *java.Thread, action func(th *java.Thread, status *Status)) {
	t.Execute(th, func(th *java.Thread, status *Status) any {
		action(th, status)
		return nil
	})
}

func (t *Template) rollbackOnException(th *java.Thread, status *Status, thrown any) {
	if failure := catch(func() { t.manager.Rollback(th, status) }); failure != nil {
		if tse, ok := java.Caught(failure).(interface {
			As_TransactionSystemException() *TransactionSystemException
		}); ok {
			if app := java.Caught(thrown); app != nil {
				tse.As_TransactionSystemException().InitApplicationException(app)
			}
		}
		panic(failure)
	}
}
