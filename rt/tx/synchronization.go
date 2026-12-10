// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx

import (
	"math"
	"sort"

	"github.com/marcelocantos/jago/rt/java"
)

// Completion statuses passed to afterCompletion
// (TransactionSynchronization.STATUS_*).
const (
	StatusCommitted  int32 = 0
	StatusRolledBack int32 = 1
	StatusUnknown    int32 = 2
)

// Synchronization is a TransactionSynchronization: any value with some
// of the callbacks below. Each callback is optional, as Java's are
// default methods, and may take the logical thread first:
//
//	GetOrder() int32
//	Suspend(th), Resume(th), Flush(th)
//	BeforeCommit(th, readOnly bool)
//	BeforeCompletion(th)
//	AfterCommit(th)
//	AfterCompletion(th, status int32)
//
// The forms without th are accepted too. A value with none of them is
// a synchronization that does nothing.
type Synchronization = any

// lowestPrecedence is Ordered.LOWEST_PRECEDENCE, the order of a
// synchronization that declares none.
const lowestPrecedence = math.MaxInt32

func syncOrder(s Synchronization) int32 {
	if o, ok := s.(interface{ GetOrder() int32 }); ok {
		return o.GetOrder()
	}
	return lowestPrecedence
}

func syncSuspend(th *java.Thread, s Synchronization) {
	switch v := s.(type) {
	case interface{ Suspend(*java.Thread) }:
		v.Suspend(th)
	case interface{ Suspend() }:
		v.Suspend()
	}
}

func syncResume(th *java.Thread, s Synchronization) {
	switch v := s.(type) {
	case interface{ Resume(*java.Thread) }:
		v.Resume(th)
	case interface{ Resume() }:
		v.Resume()
	}
}

func syncFlush(th *java.Thread, s Synchronization) {
	switch v := s.(type) {
	case interface{ Flush(*java.Thread) }:
		v.Flush(th)
	case interface{ Flush() }:
		v.Flush()
	}
}

func syncBeforeCommit(th *java.Thread, s Synchronization, readOnly bool) {
	switch v := s.(type) {
	case interface{ BeforeCommit(*java.Thread, bool) }:
		v.BeforeCommit(th, readOnly)
	case interface{ BeforeCommit(bool) }:
		v.BeforeCommit(readOnly)
	}
}

func syncBeforeCompletion(th *java.Thread, s Synchronization) {
	switch v := s.(type) {
	case interface{ BeforeCompletion(*java.Thread) }:
		v.BeforeCompletion(th)
	case interface{ BeforeCompletion() }:
		v.BeforeCompletion()
	}
}

func syncAfterCommit(th *java.Thread, s Synchronization) {
	switch v := s.(type) {
	case interface{ AfterCommit(*java.Thread) }:
		v.AfterCommit(th)
	case interface{ AfterCommit() }:
		v.AfterCommit()
	}
}

func syncAfterCompletion(th *java.Thread, s Synchronization, status int32) {
	switch v := s.(type) {
	case interface{ AfterCompletion(*java.Thread, int32) }:
		v.AfterCompletion(th, status)
	case interface{ AfterCompletion(int32) }:
		v.AfterCompletion(status)
	}
}

// threadState is what TransactionSynchronizationManager and
// TransactionAspectSupport keep in thread-locals.
type threadState struct {
	resources    map[any]any
	syncActive   bool
	syncs        []Synchronization
	name         string
	readOnly     bool
	isolation    *int32
	actualActive bool
	info         *transactionInfo
}

type stateKey struct{}

func state(th *java.Thread) *threadState {
	if s, ok := th.Get(stateKey{}).(*threadState); ok {
		return s
	}
	s := &threadState{resources: map[any]any{}, name: java.NullString}
	th.Set(stateKey{}, s)
	return s
}

func illegalState(message string) {
	panic(java.Throw(java.NewIllegalStateException(message), ""))
}

// GetResource is TransactionSynchronizationManager.getResource: the
// value bound to the thread for key, or nil.
func GetResource(th *java.Thread, key any) any { return state(th).resources[key] }

// HasResource is hasResource.
func HasResource(th *java.Thread, key any) bool { return state(th).resources[key] != nil }

// BindResource is bindResource.
func BindResource(th *java.Thread, key, value any) {
	s := state(th)
	if old := s.resources[key]; old != nil {
		illegalState("Already value [" + java.Str(old) + "] for key [" + java.Str(key) + "] bound to thread")
	}
	s.resources[key] = value
}

// UnbindResource is unbindResource.
func UnbindResource(th *java.Thread, key any) any {
	s := state(th)
	value := s.resources[key]
	if value == nil {
		illegalState("No value for key [" + java.Str(key) + "] bound to thread")
	}
	delete(s.resources, key)
	return value
}

// UnbindResourceIfPossible is unbindResourceIfPossible.
func UnbindResourceIfPossible(th *java.Thread, key any) any {
	s := state(th)
	value := s.resources[key]
	delete(s.resources, key)
	return value
}

// IsSynchronizationActive is isSynchronizationActive.
func IsSynchronizationActive(th *java.Thread) bool { return state(th).syncActive }

// InitSynchronization is initSynchronization.
func InitSynchronization(th *java.Thread) {
	s := state(th)
	if s.syncActive {
		illegalState("Cannot activate transaction synchronization - already active")
	}
	s.syncActive = true
	s.syncs = nil
}

// RegisterSynchronization is registerSynchronization.
func RegisterSynchronization(th *java.Thread, sync Synchronization) {
	if sync == nil {
		panic(java.Throw(java.NewIllegalArgumentException("TransactionSynchronization must not be null"), ""))
	}
	s := state(th)
	if !s.syncActive {
		illegalState("Transaction synchronization is not active")
	}
	for _, existing := range s.syncs {
		if java.Same(existing, sync) {
			return // a LinkedHashSet in Spring
		}
	}
	s.syncs = append(s.syncs, sync)
}

// synchronizations is getSynchronizations: a sorted snapshot.
func synchronizations(th *java.Thread) []Synchronization {
	s := state(th)
	if !s.syncActive {
		illegalState("Transaction synchronization is not active")
	}
	out := append([]Synchronization(nil), s.syncs...)
	if len(out) > 1 {
		sort.SliceStable(out, func(i, j int) bool { return syncOrder(out[i]) < syncOrder(out[j]) })
	}
	return out
}

// GetSynchronizations is getSynchronizations, as an unmodifiable list.
func GetSynchronizations(th *java.Thread) java.List {
	return java.CollectionsUnmodifiableList(java.ListOf(synchronizations(th)))
}

// ClearSynchronization is clearSynchronization.
func ClearSynchronization(th *java.Thread) {
	s := state(th)
	if !s.syncActive {
		illegalState("Cannot deactivate transaction synchronization - not active")
	}
	s.syncActive = false
	s.syncs = nil
}

// GetCurrentTransactionName is getCurrentTransactionName;
// java.NullString when there is none.
func GetCurrentTransactionName(th *java.Thread) string { return state(th).name }

// SetCurrentTransactionName is setCurrentTransactionName.
func SetCurrentTransactionName(th *java.Thread, name string) { state(th).name = name }

// IsCurrentTransactionReadOnly is isCurrentTransactionReadOnly.
func IsCurrentTransactionReadOnly(th *java.Thread) bool { return state(th).readOnly }

// SetCurrentTransactionReadOnly is setCurrentTransactionReadOnly.
func SetCurrentTransactionReadOnly(th *java.Thread, readOnly bool) { state(th).readOnly = readOnly }

// GetCurrentTransactionIsolationLevel is
// getCurrentTransactionIsolationLevel: nil when none was specified.
func GetCurrentTransactionIsolationLevel(th *java.Thread) *int32 { return state(th).isolation }

// SetCurrentTransactionIsolationLevel is
// setCurrentTransactionIsolationLevel.
func SetCurrentTransactionIsolationLevel(th *java.Thread, level *int32) { state(th).isolation = level }

// IsActualTransactionActive is isActualTransactionActive.
func IsActualTransactionActive(th *java.Thread) bool { return state(th).actualActive }

// SetActualTransactionActive is setActualTransactionActive.
func SetActualTransactionActive(th *java.Thread, active bool) { state(th).actualActive = active }

// Clear is TransactionSynchronizationManager.clear.
func Clear(th *java.Thread) {
	s := state(th)
	s.syncActive = false
	s.syncs = nil
	s.name = java.NullString
	s.readOnly = false
	s.isolation = nil
	s.actualActive = false
}

// TransactionSynchronizationUtils.

func triggerBeforeCommit(th *java.Thread, readOnly bool) {
	for _, s := range synchronizations(th) {
		syncBeforeCommit(th, s, readOnly)
	}
}

func triggerBeforeCompletion(th *java.Thread) {
	for _, s := range synchronizations(th) {
		// Spring logs and swallows what beforeCompletion throws.
		catch(func() { syncBeforeCompletion(th, s) })
	}
}

func triggerAfterCommit(th *java.Thread) {
	for _, s := range synchronizations(th) {
		syncAfterCommit(th, s)
	}
}

func invokeAfterCompletion(th *java.Thread, syncs []Synchronization, status int32) {
	for _, s := range syncs {
		// Spring logs and swallows what afterCompletion throws.
		catch(func() { syncAfterCompletion(th, s, status) })
	}
}

// TriggerFlush is TransactionSynchronizationUtils.triggerFlush.
func TriggerFlush(th *java.Thread) {
	for _, s := range synchronizations(th) {
		syncFlush(th, s)
	}
}

// The methods of TransactionSynchronization called on a value, for
// generated code that calls one: each does what the transaction
// manager does when it reaches the synchronization, which is nothing
// for a method the object does not define (the interface's default).

// SyncGetOrder is getOrder.
func SyncGetOrder(s Synchronization) int32 { return syncOrder(s) }

// SyncSuspend is suspend.
func SyncSuspend(th *java.Thread, s Synchronization) { syncSuspend(th, s) }

// SyncResume is resume.
func SyncResume(th *java.Thread, s Synchronization) { syncResume(th, s) }

// SyncFlush is flush.
func SyncFlush(th *java.Thread, s Synchronization) { syncFlush(th, s) }

// SyncBeforeCommit is beforeCommit.
func SyncBeforeCommit(th *java.Thread, s Synchronization, readOnly bool) {
	syncBeforeCommit(th, s, readOnly)
}

// SyncBeforeCompletion is beforeCompletion.
func SyncBeforeCompletion(th *java.Thread, s Synchronization) { syncBeforeCompletion(th, s) }

// SyncAfterCommit is afterCommit.
func SyncAfterCommit(th *java.Thread, s Synchronization) { syncAfterCommit(th, s) }

// SyncAfterCompletion is afterCompletion.
func SyncAfterCompletion(th *java.Thread, s Synchronization, status int32) {
	syncAfterCompletion(th, s, status)
}
