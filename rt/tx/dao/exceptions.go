// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package dao is Spring's data access exception hierarchy
// (org.springframework.dao). Each class embeds its superclass, so a
// catch of a supertype matches as in Java.
package dao

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx"
)

// DataAccessException: the root of Spring's data access exceptions.
type DataAccessException struct{ tx.NestedRuntimeException }

var dataAccessExceptionClass = java.JDKClass("org.springframework.dao.DataAccessException")

func (e *DataAccessException) As_DataAccessException() *DataAccessException { return e }
func (e *DataAccessException) Class_() *java.Class                          { return dataAccessExceptionClass }

// NonTransientDataAccessException: a failure that a retry would repeat.
type NonTransientDataAccessException struct{ DataAccessException }

var nonTransientDataAccessExceptionClass = java.JDKClass("org.springframework.dao.NonTransientDataAccessException")

func (e *NonTransientDataAccessException) As_NonTransientDataAccessException() *NonTransientDataAccessException {
	return e
}
func (e *NonTransientDataAccessException) Class_() *java.Class {
	return nonTransientDataAccessExceptionClass
}

// TransientDataAccessException: a failure that a retry might not repeat.
type TransientDataAccessException struct{ DataAccessException }

var transientDataAccessExceptionClass = java.JDKClass("org.springframework.dao.TransientDataAccessException")

func (e *TransientDataAccessException) As_TransientDataAccessException() *TransientDataAccessException {
	return e
}
func (e *TransientDataAccessException) Class_() *java.Class { return transientDataAccessExceptionClass }

// RecoverableDataAccessException: a failure that recovery steps and a retry of the whole transaction might overcome.
type RecoverableDataAccessException struct{ DataAccessException }

var recoverableDataAccessExceptionClass = java.JDKClass("org.springframework.dao.RecoverableDataAccessException")

func (e *RecoverableDataAccessException) As_RecoverableDataAccessException() *RecoverableDataAccessException {
	return e
}
func (e *RecoverableDataAccessException) Class_() *java.Class {
	return recoverableDataAccessExceptionClass
}

// CleanupFailureDataAccessException: a failure to clean up after a data access operation that itself went well.
type CleanupFailureDataAccessException struct {
	NonTransientDataAccessException
}

var cleanupFailureDataAccessExceptionClass = java.JDKClass("org.springframework.dao.CleanupFailureDataAccessException")

func (e *CleanupFailureDataAccessException) As_CleanupFailureDataAccessException() *CleanupFailureDataAccessException {
	return e
}
func (e *CleanupFailureDataAccessException) Class_() *java.Class {
	return cleanupFailureDataAccessExceptionClass
}

// DataIntegrityViolationException: a write that violated an integrity constraint.
type DataIntegrityViolationException struct {
	NonTransientDataAccessException
}

var dataIntegrityViolationExceptionClass = java.JDKClass("org.springframework.dao.DataIntegrityViolationException")

func (e *DataIntegrityViolationException) As_DataIntegrityViolationException() *DataIntegrityViolationException {
	return e
}
func (e *DataIntegrityViolationException) Class_() *java.Class {
	return dataIntegrityViolationExceptionClass
}

// DuplicateKeyException: a write that violated a primary key or unique constraint.
type DuplicateKeyException struct {
	DataIntegrityViolationException
}

var duplicateKeyExceptionClass = java.JDKClass("org.springframework.dao.DuplicateKeyException")

func (e *DuplicateKeyException) As_DuplicateKeyException() *DuplicateKeyException { return e }
func (e *DuplicateKeyException) Class_() *java.Class                              { return duplicateKeyExceptionClass }

// DataRetrievalFailureException: data that could not be retrieved.
type DataRetrievalFailureException struct {
	NonTransientDataAccessException
}

var dataRetrievalFailureExceptionClass = java.JDKClass("org.springframework.dao.DataRetrievalFailureException")

func (e *DataRetrievalFailureException) As_DataRetrievalFailureException() *DataRetrievalFailureException {
	return e
}
func (e *DataRetrievalFailureException) Class_() *java.Class {
	return dataRetrievalFailureExceptionClass
}

// IncorrectResultSizeDataAccessException: a result that did not have the expected number of rows.
type IncorrectResultSizeDataAccessException struct {
	DataRetrievalFailureException
	expected, actual int32
}

// GetExpectedSize is getExpectedSize.
func (e *IncorrectResultSizeDataAccessException) GetExpectedSize() int32 { return e.expected }

// GetActualSize is getActualSize.
func (e *IncorrectResultSizeDataAccessException) GetActualSize() int32 { return e.actual }

var incorrectResultSizeDataAccessExceptionClass = java.JDKClass("org.springframework.dao.IncorrectResultSizeDataAccessException")

func (e *IncorrectResultSizeDataAccessException) As_IncorrectResultSizeDataAccessException() *IncorrectResultSizeDataAccessException {
	return e
}
func (e *IncorrectResultSizeDataAccessException) Class_() *java.Class {
	return incorrectResultSizeDataAccessExceptionClass
}

// EmptyResultDataAccessException: a result expected to have at least one row that had none.
type EmptyResultDataAccessException struct {
	IncorrectResultSizeDataAccessException
}

var emptyResultDataAccessExceptionClass = java.JDKClass("org.springframework.dao.EmptyResultDataAccessException")

func (e *EmptyResultDataAccessException) As_EmptyResultDataAccessException() *EmptyResultDataAccessException {
	return e
}
func (e *EmptyResultDataAccessException) Class_() *java.Class {
	return emptyResultDataAccessExceptionClass
}

// InvalidDataAccessApiUsageException: incorrect use of the API.
type InvalidDataAccessApiUsageException struct {
	NonTransientDataAccessException
}

var invalidDataAccessApiUsageExceptionClass = java.JDKClass("org.springframework.dao.InvalidDataAccessApiUsageException")

func (e *InvalidDataAccessApiUsageException) As_InvalidDataAccessApiUsageException() *InvalidDataAccessApiUsageException {
	return e
}
func (e *InvalidDataAccessApiUsageException) Class_() *java.Class {
	return invalidDataAccessApiUsageExceptionClass
}

// InvalidDataAccessResourceUsageException: incorrect use of the data access resource, such as bad SQL.
type InvalidDataAccessResourceUsageException struct {
	NonTransientDataAccessException
}

var invalidDataAccessResourceUsageExceptionClass = java.JDKClass("org.springframework.dao.InvalidDataAccessResourceUsageException")

func (e *InvalidDataAccessResourceUsageException) As_InvalidDataAccessResourceUsageException() *InvalidDataAccessResourceUsageException {
	return e
}
func (e *InvalidDataAccessResourceUsageException) Class_() *java.Class {
	return invalidDataAccessResourceUsageExceptionClass
}

// IncorrectUpdateSemanticsDataAccessException: an update that did something unintended.
type IncorrectUpdateSemanticsDataAccessException struct {
	InvalidDataAccessResourceUsageException
}

var incorrectUpdateSemanticsDataAccessExceptionClass = java.JDKClass("org.springframework.dao.IncorrectUpdateSemanticsDataAccessException")

func (e *IncorrectUpdateSemanticsDataAccessException) As_IncorrectUpdateSemanticsDataAccessException() *IncorrectUpdateSemanticsDataAccessException {
	return e
}
func (e *IncorrectUpdateSemanticsDataAccessException) Class_() *java.Class {
	return incorrectUpdateSemanticsDataAccessExceptionClass
}

// TypeMismatchDataAccessException: a mismatch between a Java type and a database type.
type TypeMismatchDataAccessException struct {
	InvalidDataAccessResourceUsageException
}

var typeMismatchDataAccessExceptionClass = java.JDKClass("org.springframework.dao.TypeMismatchDataAccessException")

func (e *TypeMismatchDataAccessException) As_TypeMismatchDataAccessException() *TypeMismatchDataAccessException {
	return e
}
func (e *TypeMismatchDataAccessException) Class_() *java.Class {
	return typeMismatchDataAccessExceptionClass
}

// NonTransientDataAccessResourceException: a resource that failed and will keep failing.
type NonTransientDataAccessResourceException struct {
	NonTransientDataAccessException
}

var nonTransientDataAccessResourceExceptionClass = java.JDKClass("org.springframework.dao.NonTransientDataAccessResourceException")

func (e *NonTransientDataAccessResourceException) As_NonTransientDataAccessResourceException() *NonTransientDataAccessResourceException {
	return e
}
func (e *NonTransientDataAccessResourceException) Class_() *java.Class {
	return nonTransientDataAccessResourceExceptionClass
}

// DataAccessResourceFailureException: a resource that failed completely, such as a lost connection.
type DataAccessResourceFailureException struct {
	NonTransientDataAccessResourceException
}

var dataAccessResourceFailureExceptionClass = java.JDKClass("org.springframework.dao.DataAccessResourceFailureException")

func (e *DataAccessResourceFailureException) As_DataAccessResourceFailureException() *DataAccessResourceFailureException {
	return e
}
func (e *DataAccessResourceFailureException) Class_() *java.Class {
	return dataAccessResourceFailureExceptionClass
}

// PermissionDeniedDataAccessException: an operation the credentials do not allow.
type PermissionDeniedDataAccessException struct {
	NonTransientDataAccessException
}

var permissionDeniedDataAccessExceptionClass = java.JDKClass("org.springframework.dao.PermissionDeniedDataAccessException")

func (e *PermissionDeniedDataAccessException) As_PermissionDeniedDataAccessException() *PermissionDeniedDataAccessException {
	return e
}
func (e *PermissionDeniedDataAccessException) Class_() *java.Class {
	return permissionDeniedDataAccessExceptionClass
}

// UncategorizedDataAccessException: a failure that could not be classified.
type UncategorizedDataAccessException struct {
	NonTransientDataAccessException
}

var uncategorizedDataAccessExceptionClass = java.JDKClass("org.springframework.dao.UncategorizedDataAccessException")

func (e *UncategorizedDataAccessException) As_UncategorizedDataAccessException() *UncategorizedDataAccessException {
	return e
}
func (e *UncategorizedDataAccessException) Class_() *java.Class {
	return uncategorizedDataAccessExceptionClass
}

// ConcurrencyFailureException: a concurrency failure.
type ConcurrencyFailureException struct{ TransientDataAccessException }

var concurrencyFailureExceptionClass = java.JDKClass("org.springframework.dao.ConcurrencyFailureException")

func (e *ConcurrencyFailureException) As_ConcurrencyFailureException() *ConcurrencyFailureException {
	return e
}
func (e *ConcurrencyFailureException) Class_() *java.Class { return concurrencyFailureExceptionClass }

// OptimisticLockingFailureException: an optimistic locking violation.
type OptimisticLockingFailureException struct{ ConcurrencyFailureException }

var optimisticLockingFailureExceptionClass = java.JDKClass("org.springframework.dao.OptimisticLockingFailureException")

func (e *OptimisticLockingFailureException) As_OptimisticLockingFailureException() *OptimisticLockingFailureException {
	return e
}
func (e *OptimisticLockingFailureException) Class_() *java.Class {
	return optimisticLockingFailureExceptionClass
}

// PessimisticLockingFailureException: a pessimistic locking violation.
type PessimisticLockingFailureException struct{ ConcurrencyFailureException }

var pessimisticLockingFailureExceptionClass = java.JDKClass("org.springframework.dao.PessimisticLockingFailureException")

func (e *PessimisticLockingFailureException) As_PessimisticLockingFailureException() *PessimisticLockingFailureException {
	return e
}
func (e *PessimisticLockingFailureException) Class_() *java.Class {
	return pessimisticLockingFailureExceptionClass
}

// CannotAcquireLockException: a lock that could not be acquired, or a serialization failure.
type CannotAcquireLockException struct {
	PessimisticLockingFailureException
}

var cannotAcquireLockExceptionClass = java.JDKClass("org.springframework.dao.CannotAcquireLockException")

func (e *CannotAcquireLockException) As_CannotAcquireLockException() *CannotAcquireLockException {
	return e
}
func (e *CannotAcquireLockException) Class_() *java.Class { return cannotAcquireLockExceptionClass }

// CannotSerializeTransactionException: a transaction that could not be completed in serialized mode.
type CannotSerializeTransactionException struct {
	PessimisticLockingFailureException
}

var cannotSerializeTransactionExceptionClass = java.JDKClass("org.springframework.dao.CannotSerializeTransactionException")

func (e *CannotSerializeTransactionException) As_CannotSerializeTransactionException() *CannotSerializeTransactionException {
	return e
}
func (e *CannotSerializeTransactionException) Class_() *java.Class {
	return cannotSerializeTransactionExceptionClass
}

// DeadlockLoserDataAccessException: the transaction chosen as the victim of a deadlock.
type DeadlockLoserDataAccessException struct {
	PessimisticLockingFailureException
}

var deadlockLoserDataAccessExceptionClass = java.JDKClass("org.springframework.dao.DeadlockLoserDataAccessException")

func (e *DeadlockLoserDataAccessException) As_DeadlockLoserDataAccessException() *DeadlockLoserDataAccessException {
	return e
}
func (e *DeadlockLoserDataAccessException) Class_() *java.Class {
	return deadlockLoserDataAccessExceptionClass
}

// QueryTimeoutException: a query that timed out or was cancelled.
type QueryTimeoutException struct{ TransientDataAccessException }

var queryTimeoutExceptionClass = java.JDKClass("org.springframework.dao.QueryTimeoutException")

func (e *QueryTimeoutException) As_QueryTimeoutException() *QueryTimeoutException { return e }
func (e *QueryTimeoutException) Class_() *java.Class                              { return queryTimeoutExceptionClass }

// TransientDataAccessResourceException: a resource that failed temporarily.
type TransientDataAccessResourceException struct{ TransientDataAccessException }

var transientDataAccessResourceExceptionClass = java.JDKClass("org.springframework.dao.TransientDataAccessResourceException")

func (e *TransientDataAccessResourceException) As_TransientDataAccessResourceException() *TransientDataAccessResourceException {
	return e
}
func (e *TransientDataAccessResourceException) Class_() *java.Class {
	return transientDataAccessResourceExceptionClass
}

// New builds an exception of class T with a message and no cause.
func New[T any, P interface {
	*T
	SetSelf(any)
	InitM(string)
}](message string) P {
	e := P(new(T))
	e.SetSelf(e)
	e.InitM(message)
	return e
}

// NewCause builds an exception of class T with a message and a cause.
func NewCause[T any, P interface {
	*T
	SetSelf(any)
	InitMC(string, java.Throwable)
}](message string, cause java.Throwable) P {
	e := P(new(T))
	e.SetSelf(e)
	e.InitMC(message, cause)
	return e
}

// InitSize is IncorrectResultSizeDataAccessException(int expectedSize).
func (e *IncorrectResultSizeDataAccessException) InitSize(expected int32) {
	e.InitM("Incorrect result size: expected " + java.IntToString(expected))
	e.expected, e.actual = expected, -1
}

// InitSizes is IncorrectResultSizeDataAccessException(int expectedSize,
// int actualSize).
func (e *IncorrectResultSizeDataAccessException) InitSizes(expected, actual int32) {
	e.InitM(incorrectSize(expected, actual))
	e.expected, e.actual = expected, actual
}

// InitMessageSize is IncorrectResultSizeDataAccessException(String
// msg, int expectedSize).
func (e *IncorrectResultSizeDataAccessException) InitMessageSize(message string, expected int32) {
	e.InitM(message)
	e.expected, e.actual = expected, -1
}

// InitExpected is EmptyResultDataAccessException(int expectedSize).
func (e *EmptyResultDataAccessException) InitExpected(expected int32) { e.InitSizes(expected, 0) }

// InitMessageExpected is EmptyResultDataAccessException(String msg, int
// expectedSize).
func (e *EmptyResultDataAccessException) InitMessageExpected(message string, expected int32) {
	e.InitM(message)
	e.expected, e.actual = expected, 0
}

// NewIncorrectResultSize is new
// IncorrectResultSizeDataAccessException(expectedSize, actualSize).
func NewIncorrectResultSize(expected, actual int32) *IncorrectResultSizeDataAccessException {
	e := New[IncorrectResultSizeDataAccessException](incorrectSize(expected, actual))
	e.expected, e.actual = expected, actual
	return e
}

// NewEmptyResult is new EmptyResultDataAccessException(expectedSize).
func NewEmptyResult(expected int32) *EmptyResultDataAccessException {
	e := New[EmptyResultDataAccessException](incorrectSize(expected, 0))
	e.expected, e.actual = expected, 0
	return e
}

func incorrectSize(expected, actual int32) string {
	return "Incorrect result size: expected " + java.IntToString(expected) + ", actual " + java.IntToString(actual)
}

// IncorrectResultSizeThrowable is the Go type of an expression whose
// static type is IncorrectResultSizeDataAccessException or
// EmptyResultDataAccessException.
type IncorrectResultSizeThrowable interface {
	tx.NestedThrowable
	As_IncorrectResultSizeDataAccessException() *IncorrectResultSizeDataAccessException
	GetExpectedSize() int32
	GetActualSize() int32
}

// ObjectRetrievalFailureException is Spring's exception of that name
// (org.springframework.orm, in spring-orm): an object that could not
// be found by its identifier. Fixture: jdbc/object-retrieval-failure.
type ObjectRetrievalFailureException struct {
	DataRetrievalFailureException
	// persistentClass is a *java.Class or a class name; nil when the
	// exception was made from a message.
	persistentClass any
	identifier      any
}

var objectRetrievalFailureExceptionClass = java.JDKClass("org.springframework.orm.ObjectRetrievalFailureException")

func (e *ObjectRetrievalFailureException) As_ObjectRetrievalFailureException() *ObjectRetrievalFailureException {
	return e
}
func (e *ObjectRetrievalFailureException) Class_() *java.Class {
	return objectRetrievalFailureExceptionClass
}

// ObjectRetrievalFailureThrowable is the Go type of an expression
// whose static type is ObjectRetrievalFailureException.
type ObjectRetrievalFailureThrowable interface {
	tx.NestedThrowable
	As_ObjectRetrievalFailureException() *ObjectRetrievalFailureException
	GetPersistentClass() *java.Class
	GetPersistentClassName() string
	GetIdentifier() any
}

func notFound(class string, identifier any) string {
	return "Object of class [" + class + "] with identifier [" + java.ToString(identifier) + "]: not found"
}

// InitClassIdentifier is ObjectRetrievalFailureException(Class<?>
// persistentClass, Object identifier).
func (e *ObjectRetrievalFailureException) InitClassIdentifier(persistentClass *java.Class, identifier any) {
	e.InitM(notFound(persistentClass.GetName(), identifier))
	e.persistentClass, e.identifier = persistentClass, identifier
}

// InitClassIdentifierMessageCause is ObjectRetrievalFailureException(
// Class<?> persistentClass, Object identifier, String msg, Throwable
// cause).
func (e *ObjectRetrievalFailureException) InitClassIdentifierMessageCause(persistentClass *java.Class, identifier any,
	message string, cause java.Throwable) {
	e.initMessageCause(message, cause)
	e.persistentClass, e.identifier = persistentClass, identifier
}

// InitNameIdentifier is ObjectRetrievalFailureException(String
// persistentClassName, Object identifier).
func (e *ObjectRetrievalFailureException) InitNameIdentifier(persistentClassName string, identifier any) {
	e.InitM(notFound(persistentClassName, identifier))
	e.persistentClass, e.identifier = persistentClassName, identifier
}

// InitNameIdentifierMessageCause is ObjectRetrievalFailureException(
// String persistentClassName, Object identifier, String msg, Throwable
// cause).
func (e *ObjectRetrievalFailureException) InitNameIdentifierMessageCause(persistentClassName string, identifier any,
	message string, cause java.Throwable) {
	e.initMessageCause(message, cause)
	if persistentClassName != java.NullString {
		e.persistentClass = persistentClassName
	}
	e.identifier = identifier
}

func (e *ObjectRetrievalFailureException) initMessageCause(message string, cause java.Throwable) {
	if cause != nil {
		e.InitMC(message, cause)
	} else {
		e.InitM(message)
	}
}

// GetPersistentClass is getPersistentClass: nil when the exception
// names the class by a string.
func (e *ObjectRetrievalFailureException) GetPersistentClass() *java.Class {
	class, _ := e.persistentClass.(*java.Class)
	return class
}

// GetPersistentClassName is getPersistentClassName; java.NullString
// when there is none.
func (e *ObjectRetrievalFailureException) GetPersistentClassName() string {
	switch c := e.persistentClass.(type) {
	case *java.Class:
		return c.GetName()
	case string:
		return c
	}
	return java.NullString
}

// GetIdentifier is getIdentifier.
func (e *ObjectRetrievalFailureException) GetIdentifier() any { return e.identifier }

// NewObjectRetrievalFailure is new
// ObjectRetrievalFailureException(persistentClass, identifier).
func NewObjectRetrievalFailure(persistentClass *java.Class, identifier any) *ObjectRetrievalFailureException {
	e := &ObjectRetrievalFailureException{}
	e.SetSelf(e)
	e.InitClassIdentifier(persistentClass, identifier)
	return e
}
