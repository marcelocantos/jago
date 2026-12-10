// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package tx reproduces Spring's transaction abstraction (spring-tx):
// the propagation algorithm of AbstractPlatformTransactionManager,
// transaction synchronisation bound to the logical thread, rollback
// rules, TransactionTemplate, and the entry point a generated
// transactional proxy calls. The resource itself (a JDBC connection)
// is supplied by a ResourceManager; rt/jdbc has the one for a data
// source.
//
// Java exceptions are Go panics carrying Java throwables, as
// docs/design/encoding.md says.
package tx

import (
	"github.com/marcelocantos/jago/rt/java"
)

func class(name string) *java.Class { return java.JDKClass(name) }

// NestedRuntimeException is org.springframework.core.NestedRuntimeException,
// the root of Spring's unchecked exceptions.
type NestedRuntimeException struct{ java.RuntimeException }

var nestedRuntimeExceptionClass = class("org.springframework.core.NestedRuntimeException")

func (e *NestedRuntimeException) As_NestedRuntimeException() *NestedRuntimeException { return e }
func (e *NestedRuntimeException) Class_() *java.Class                                { return nestedRuntimeExceptionClass }

// GetRootCause is NestedRuntimeException.getRootCause: the innermost
// cause, or nil when there is none.
func (e *NestedRuntimeException) GetRootCause() java.Throwable {
	var root java.Throwable
	cause := e.GetCause()
	for cause != nil && cause != root {
		root = cause
		cause = cause.GetCause()
	}
	return root
}

// GetMostSpecificCause is getMostSpecificCause: the root cause, or
// this exception when it has none.
func (e *NestedRuntimeException) GetMostSpecificCause() java.Throwable {
	if root := e.GetRootCause(); root != nil {
		return root
	}
	return e.Self().(java.Throwable)
}

// Contains is NestedRuntimeException.contains(Class): whether this
// exception or one of its causes is of the given class.
func (e *NestedRuntimeException) Contains(exType *java.Class) bool {
	if exType == nil {
		return false
	}
	self := e.Self()
	if instanceOf(exType, self) {
		return true
	}
	cause := e.GetCause()
	if cause == nil || cause == self {
		return false
	}
	if nested, ok := cause.(NestedThrowable); ok {
		return nested.Contains(exType)
	}
	for cause != nil {
		if instanceOf(exType, cause) {
			return true
		}
		next := cause.GetCause()
		if next == cause {
			break
		}
		cause = next
	}
	return false
}

// instanceOf is Class.isInstance for a throwable: the class is the
// throwable's own or one its struct embeds (its superclasses).
func instanceOf(class *java.Class, x any) bool {
	if class.IsInstance(x) {
		return true
	}
	t, ok := x.(java.Throwable)
	if !ok {
		return false
	}
	for _, name := range classChain(t) {
		if name == class.GetName() {
			return true
		}
	}
	return false
}

// NestedThrowable is the Go type of an expression whose static type is
// NestedRuntimeException or one of its subclasses that add no
// accessors: every DataAccessException and TransactionException is
// one. A generated call of getRootCause, getMostSpecificCause or
// contains is a call of the interface's method.
type NestedThrowable interface {
	java.Throwable
	As_NestedRuntimeException() *NestedRuntimeException
	GetRootCause() java.Throwable
	GetMostSpecificCause() java.Throwable
	Contains(exType *java.Class) bool
}

// TransactionSystemThrowable is the Go type of an expression whose
// static type is TransactionSystemException.
type TransactionSystemThrowable interface {
	NestedThrowable
	As_TransactionSystemException() *TransactionSystemException
	GetApplicationException() java.Throwable
	GetOriginalException() java.Throwable
	InitApplicationException(ex java.Throwable)
}

// InvalidTimeoutThrowable is the Go type of an expression whose static
// type is InvalidTimeoutException.
type InvalidTimeoutThrowable interface {
	NestedThrowable
	As_InvalidTimeoutException() *InvalidTimeoutException
	GetTimeout() int32
}

// TransactionException is org.springframework.transaction.TransactionException.
type TransactionException struct{ NestedRuntimeException }

var transactionExceptionClass = class("org.springframework.transaction.TransactionException")

func (e *TransactionException) As_TransactionException() *TransactionException { return e }
func (e *TransactionException) Class_() *java.Class                            { return transactionExceptionClass }

// CannotCreateTransactionException: the resource could not be obtained.
type CannotCreateTransactionException struct{ TransactionException }

var cannotCreateTransactionExceptionClass = class("org.springframework.transaction.CannotCreateTransactionException")

func (e *CannotCreateTransactionException) As_CannotCreateTransactionException() *CannotCreateTransactionException {
	return e
}
func (e *CannotCreateTransactionException) Class_() *java.Class {
	return cannotCreateTransactionExceptionClass
}

// TransactionUsageException: the transaction API was used wrongly.
type TransactionUsageException struct{ TransactionException }

var transactionUsageExceptionClass = class("org.springframework.transaction.TransactionUsageException")

func (e *TransactionUsageException) As_TransactionUsageException() *TransactionUsageException {
	return e
}
func (e *TransactionUsageException) Class_() *java.Class { return transactionUsageExceptionClass }

// IllegalTransactionStateException: propagation rules were violated.
type IllegalTransactionStateException struct{ TransactionUsageException }

var illegalTransactionStateExceptionClass = class("org.springframework.transaction.IllegalTransactionStateException")

func (e *IllegalTransactionStateException) As_IllegalTransactionStateException() *IllegalTransactionStateException {
	return e
}
func (e *IllegalTransactionStateException) Class_() *java.Class {
	return illegalTransactionStateExceptionClass
}

// NoTransactionException: no aspect-managed transaction in scope.
type NoTransactionException struct{ TransactionUsageException }

var noTransactionExceptionClass = class("org.springframework.transaction.NoTransactionException")

func (e *NoTransactionException) As_NoTransactionException() *NoTransactionException { return e }
func (e *NoTransactionException) Class_() *java.Class                                { return noTransactionExceptionClass }

// InvalidTimeoutException: a timeout below TIMEOUT_DEFAULT.
type InvalidTimeoutException struct {
	TransactionUsageException
	timeout int32
}

var invalidTimeoutExceptionClass = class("org.springframework.transaction.InvalidTimeoutException")

func (e *InvalidTimeoutException) As_InvalidTimeoutException() *InvalidTimeoutException { return e }
func (e *InvalidTimeoutException) Class_() *java.Class                                  { return invalidTimeoutExceptionClass }

// GetTimeout is getTimeout.
func (e *InvalidTimeoutException) GetTimeout() int32 { return e.timeout }

// InitTimeout is new InvalidTimeoutException(msg, timeout).
func (e *InvalidTimeoutException) InitTimeout(message string, timeout int32) {
	e.InitM(message)
	e.timeout = timeout
}

// InvalidIsolationLevelException: an isolation level the resource
// cannot provide.
type InvalidIsolationLevelException struct{ TransactionUsageException }

var invalidIsolationLevelExceptionClass = class("org.springframework.transaction.InvalidIsolationLevelException")

func (e *InvalidIsolationLevelException) As_InvalidIsolationLevelException() *InvalidIsolationLevelException {
	return e
}
func (e *InvalidIsolationLevelException) Class_() *java.Class {
	return invalidIsolationLevelExceptionClass
}

// NestedTransactionNotSupportedException: no savepoint support.
type NestedTransactionNotSupportedException struct {
	CannotCreateTransactionException
}

var nestedTransactionNotSupportedExceptionClass = class("org.springframework.transaction.NestedTransactionNotSupportedException")

func (e *NestedTransactionNotSupportedException) As_NestedTransactionNotSupportedException() *NestedTransactionNotSupportedException {
	return e
}
func (e *NestedTransactionNotSupportedException) Class_() *java.Class {
	return nestedTransactionNotSupportedExceptionClass
}

// UnexpectedRollbackException: a commit found the transaction marked
// rollback-only.
type UnexpectedRollbackException struct{ TransactionException }

var unexpectedRollbackExceptionClass = class("org.springframework.transaction.UnexpectedRollbackException")

func (e *UnexpectedRollbackException) As_UnexpectedRollbackException() *UnexpectedRollbackException {
	return e
}
func (e *UnexpectedRollbackException) Class_() *java.Class { return unexpectedRollbackExceptionClass }

// TransactionTimedOutException: the transaction's deadline passed.
type TransactionTimedOutException struct{ TransactionException }

var transactionTimedOutExceptionClass = class("org.springframework.transaction.TransactionTimedOutException")

func (e *TransactionTimedOutException) As_TransactionTimedOutException() *TransactionTimedOutException {
	return e
}
func (e *TransactionTimedOutException) Class_() *java.Class { return transactionTimedOutExceptionClass }

// TransactionSystemException: the resource failed on commit or
// rollback.
type TransactionSystemException struct {
	TransactionException
	applicationException java.Throwable
}

var transactionSystemExceptionClass = class("org.springframework.transaction.TransactionSystemException")

func (e *TransactionSystemException) As_TransactionSystemException() *TransactionSystemException {
	return e
}
func (e *TransactionSystemException) Class_() *java.Class { return transactionSystemExceptionClass }

// InitApplicationException is initApplicationException: records the
// application exception this one overrode.
func (e *TransactionSystemException) InitApplicationException(ex java.Throwable) {
	if e.applicationException != nil {
		panic(java.Throw(java.NewIllegalStateException("Already holding an application exception: "+e.applicationException.ToString()), ""))
	}
	e.applicationException = ex
}

// GetApplicationException is getApplicationException.
func (e *TransactionSystemException) GetApplicationException() java.Throwable {
	return e.applicationException
}

// GetOriginalException is getOriginalException: the application
// exception if there is one, else the cause.
func (e *TransactionSystemException) GetOriginalException() java.Throwable {
	if e.applicationException != nil {
		return e.applicationException
	}
	return e.GetCause()
}

// UndeclaredThrowableException is
// java.lang.reflect.UndeclaredThrowableException, which
// TransactionTemplate raises for a checked exception from its callback.
type UndeclaredThrowableException struct{ java.RuntimeException }

var undeclaredThrowableExceptionClass = class("java.lang.reflect.UndeclaredThrowableException")

func (e *UndeclaredThrowableException) As_UndeclaredThrowableException() *UndeclaredThrowableException {
	return e
}
func (e *UndeclaredThrowableException) Class_() *java.Class { return undeclaredThrowableExceptionClass }

// GetUndeclaredThrowable is getUndeclaredThrowable.
func (e *UndeclaredThrowableException) GetUndeclaredThrowable() java.Throwable { return e.GetCause() }

// throw panics with a new exception of class T carrying message.
func throw[T any, P interface {
	*T
	SetSelf(any)
	InitM(string)
	java.Throwable
}](message string) {
	e := P(new(T))
	e.SetSelf(e)
	e.InitM(message)
	panic(java.Throw(e, ""))
}

// NewTransactionSystemException is new TransactionSystemException(msg, cause).
func NewTransactionSystemException(message string, cause java.Throwable) *TransactionSystemException {
	return java.New2((*TransactionSystemException).InitMC, message, cause)
}

// NewCannotCreateTransactionException is new
// CannotCreateTransactionException(msg, cause).
func NewCannotCreateTransactionException(message string, cause java.Throwable) *CannotCreateTransactionException {
	return java.New2((*CannotCreateTransactionException).InitMC, message, cause)
}

// NewTransactionTimedOutException is new TransactionTimedOutException(msg).
func NewTransactionTimedOutException(message string) *TransactionTimedOutException {
	return java.New1((*TransactionTimedOutException).InitM, message)
}

// NewTransactionUsageException is new TransactionUsageException(msg).
func NewTransactionUsageException(message string) *TransactionUsageException {
	return java.New1((*TransactionUsageException).InitM, message)
}

// NewNestedTransactionNotSupportedException is new
// NestedTransactionNotSupportedException(msg).
func NewNestedTransactionNotSupportedException(message string) *NestedTransactionNotSupportedException {
	return java.New1((*NestedTransactionNotSupportedException).InitM, message)
}

// catch runs f and returns what it threw, nil when it returned.
func catch(f func()) (thrown any) {
	defer func() {
		if r := recover(); r != nil {
			thrown = r
		}
	}()
	f()
	return nil
}

// IsUnchecked reports whether a thrown value is a RuntimeException or
// an Error. A Go panic that is not a Java throwable counts as an
// Error.
func IsUnchecked(thrown any) bool {
	t := java.Caught(thrown)
	if t == nil {
		return true
	}
	switch t.(type) {
	case interface {
		As_RuntimeException() *java.RuntimeException
	}:
		return true
	case interface{ As_Error() *java.Error }:
		return true
	}
	return false
}
