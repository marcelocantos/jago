// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx

import (
	"github.com/marcelocantos/jago/rt/java"
)

// ResourceManager is what a concrete transaction manager supplies to
// the propagation algorithm: the abstract methods of Spring's
// AbstractPlatformTransactionManager. Failures are Java throwables,
// thrown as panics.
type ResourceManager interface {
	// DoGetTransaction returns a transaction object for the current
	// thread state.
	DoGetTransaction(th *java.Thread) any
	// IsExistingTransaction says whether the object stands for a
	// transaction that is already running.
	IsExistingTransaction(th *java.Thread, transaction any) bool
	// DoBegin starts a new transaction with the definition's
	// attributes.
	DoBegin(th *java.Thread, transaction any, def *Definition, timeout int32)
	// DoSuspend detaches the current transaction's resources from the
	// thread and returns them.
	DoSuspend(th *java.Thread, transaction any) any
	// DoResume re-attaches suspended resources.
	DoResume(th *java.Thread, transaction any, suspended any)
	DoCommit(th *java.Thread, status *Status)
	DoRollback(th *java.Thread, status *Status)
	// DoSetRollbackOnly marks the running transaction, from a
	// participant, as one that may only roll back.
	DoSetRollbackOnly(th *java.Thread, status *Status)
	// DoCleanupAfterCompletion releases the resources of a completed
	// new transaction.
	DoCleanupAfterCompletion(th *java.Thread, transaction any)
}

// SavepointManager is implemented by a transaction object that
// supports savepoints (nested transactions).
type SavepointManager interface {
	CreateSavepoint(th *java.Thread) any
	RollbackToSavepoint(th *java.Thread, savepoint any)
	ReleaseSavepoint(th *java.Thread, savepoint any)
}

// SmartTransactionObject is implemented by a transaction object that
// knows whether its transaction was marked rollback-only by a
// participant.
type SmartTransactionObject interface {
	IsRollbackOnly() bool
	Flush(th *java.Thread)
}

// ManagerArgs configures a Manager.
type ManagerArgs struct {
	Resources ResourceManager
	// NestedTransactionAllowed permits PROPAGATION_NESTED, which uses
	// savepoints. A data source transaction manager allows it.
	NestedTransactionAllowed bool
	// DefaultTimeout, in seconds, applies to a transaction that
	// declares none (spring.transaction.default-timeout); nil for no
	// timeout. Zero is a timeout: the transaction expires at once.
	DefaultTimeout *int32
	// RollbackOnCommitFailure rolls back when the commit call fails
	// (spring.transaction.rollback-on-commit-failure).
	RollbackOnCommitFailure bool
	// CommitOnGlobalRollbackOnly is shouldCommitOnGlobalRollbackOnly:
	// a transaction a participant marked rollback-only still goes
	// through the commit path (synchronisations' beforeCommit
	// included), and the resource manager's commit rolls it back.
	// JpaTransactionManager sets it; DataSourceTransactionManager does
	// not.
	CommitOnGlobalRollbackOnly bool
}

// Manager is a PlatformTransactionManager: Spring's
// AbstractPlatformTransactionManager with its default settings
// (synchronisation always active, participation failures mark the
// whole transaction rollback-only, existing transactions not
// validated).
type Manager struct {
	java.Object
	rm                      ResourceManager
	nestedAllowed           bool
	defaultTimeout          int32
	rollbackOnCommitFailure bool
	commitOnGlobalRollback  bool
}

var managerClass = class("org.springframework.transaction.support.AbstractPlatformTransactionManager")

func (m *Manager) Class_() *java.Class { return managerClass }

// NewManager builds a transaction manager over a resource manager.
func NewManager(args *ManagerArgs) *Manager {
	m := &Manager{rm: args.Resources, nestedAllowed: args.NestedTransactionAllowed,
		defaultTimeout: TimeoutDefault, rollbackOnCommitFailure: args.RollbackOnCommitFailure,
		commitOnGlobalRollback: args.CommitOnGlobalRollbackOnly}
	m.SetSelf(m)
	if args.DefaultTimeout != nil {
		m.SetDefaultTimeout(*args.DefaultTimeout)
	}
	return m
}

// SetDefaultTimeout is setDefaultTimeout: the timeout, in seconds, of
// a transaction that declares none. Zero is a timeout that has already
// expired; TimeoutDefault is none.
func (m *Manager) SetDefaultTimeout(seconds int32) {
	if seconds < TimeoutDefault {
		e := java.New1((*InvalidTimeoutException).InitM, "Invalid default timeout")
		e.timeout = seconds
		panic(java.Throw(e, ""))
	}
	m.defaultTimeout = seconds
}

// GetDefaultTimeout is getDefaultTimeout.
func (m *Manager) GetDefaultTimeout() int32 { return m.defaultTimeout }

// SetRollbackOnCommitFailure is setRollbackOnCommitFailure.
func (m *Manager) SetRollbackOnCommitFailure(on bool) { m.rollbackOnCommitFailure = on }

// IsRollbackOnCommitFailure is isRollbackOnCommitFailure.
func (m *Manager) IsRollbackOnCommitFailure() bool { return m.rollbackOnCommitFailure }

// IsNestedTransactionAllowed is isNestedTransactionAllowed.
func (m *Manager) IsNestedTransactionAllowed() bool { return m.nestedAllowed }

// Resources returns the resource manager.
func (m *Manager) Resources() ResourceManager { return m.rm }

// suspendedResources is SuspendedResourcesHolder.
type suspendedResources struct {
	resources any
	syncs     []Synchronization
	hasSyncs  bool
	name      string
	readOnly  bool
	isolation *int32
	wasActive bool
}

// GetTransaction is PlatformTransactionManager.getTransaction. A nil
// definition means the defaults.
func (m *Manager) GetTransaction(th *java.Thread, def *Definition) *Status {
	if def == nil {
		def = NewDefinition()
	}
	transaction := m.rm.DoGetTransaction(th)
	if m.rm.IsExistingTransaction(th, transaction) {
		return m.handleExistingTransaction(th, def, transaction)
	}
	if def.timeout < TimeoutDefault {
		e := java.New1((*InvalidTimeoutException).InitM, "Invalid transaction timeout")
		e.timeout = def.timeout
		panic(java.Throw(e, ""))
	}
	switch def.propagation {
	case PropagationMandatory:
		throw[IllegalTransactionStateException]("No existing transaction found for transaction marked with propagation 'mandatory'")
	case PropagationRequired, PropagationRequiresNew, PropagationNested:
		suspended := m.suspend(th, nil)
		var status *Status
		if thrown := catch(func() { status = m.startTransaction(th, def, transaction, false, suspended) }); thrown != nil {
			m.resume(th, nil, suspended)
			panic(thrown)
		}
		return status
	}
	// An "empty" transaction: no actual transaction, but potentially
	// synchronisation.
	return m.prepareTransactionStatus(th, def, nil, true, true, nil)
}

func (m *Manager) handleExistingTransaction(th *java.Thread, def *Definition, transaction any) *Status {
	switch def.propagation {
	case PropagationNever:
		throw[IllegalTransactionStateException]("Existing transaction found for transaction marked with propagation 'never'")
	case PropagationNotSupported:
		suspended := m.suspend(th, transaction)
		return m.prepareTransactionStatus(th, def, nil, false, true, suspended)
	case PropagationRequiresNew:
		suspended := m.suspend(th, transaction)
		var status *Status
		if thrown := catch(func() { status = m.startTransaction(th, def, transaction, false, suspended) }); thrown != nil {
			// resumeAfterBeginException: a failure to resume replaces
			// the begin failure.
			m.resume(th, transaction, suspended)
			panic(thrown)
		}
		return status
	case PropagationNested:
		if !m.nestedAllowed {
			throw[NestedTransactionNotSupportedException]("Transaction manager does not allow nested transactions by default - " +
				"specify 'nestedTransactionAllowed' property with value 'true'")
		}
		status := m.newTransactionStatus(th, def, transaction, false, false, true, nil)
		status.createAndHoldSavepoint(th)
		return status
	}
	// PROPAGATION_REQUIRED, SUPPORTS, MANDATORY: participate.
	return m.prepareTransactionStatus(th, def, transaction, false, true, nil)
}

func (m *Manager) startTransaction(th *java.Thread, def *Definition, transaction any, nested bool, suspended *suspendedResources) *Status {
	status := m.newTransactionStatus(th, def, transaction, true, true, nested, suspended)
	timeout := def.timeout
	if timeout == TimeoutDefault {
		timeout = m.defaultTimeout
	}
	m.rm.DoBegin(th, transaction, def, timeout)
	m.prepareSynchronization(th, status, def)
	return status
}

func (m *Manager) prepareTransactionStatus(th *java.Thread, def *Definition, transaction any, newTransaction, newSynchronization bool, suspended *suspendedResources) *Status {
	status := m.newTransactionStatus(th, def, transaction, newTransaction, newSynchronization, false, suspended)
	m.prepareSynchronization(th, status, def)
	return status
}

func (m *Manager) newTransactionStatus(th *java.Thread, def *Definition, transaction any, newTransaction, newSynchronization, nested bool, suspended *suspendedResources) *Status {
	s := &Status{name: def.name, transaction: transaction, newTransaction: newTransaction,
		newSynchronization: newSynchronization && !IsSynchronizationActive(th),
		nested:             nested, readOnly: def.readOnly, suspended: suspended}
	s.SetSelf(s)
	return s
}

func (m *Manager) prepareSynchronization(th *java.Thread, status *Status, def *Definition) {
	if status.newSynchronization {
		SetActualTransactionActive(th, status.HasTransaction())
		var level *int32
		if def.isolation != IsolationDefault {
			level = java.BoxInt(def.isolation)
		}
		SetCurrentTransactionIsolationLevel(th, level)
		SetCurrentTransactionReadOnly(th, def.readOnly)
		SetCurrentTransactionName(th, def.name)
		InitSynchronization(th)
	}
}

func (m *Manager) suspend(th *java.Thread, transaction any) *suspendedResources {
	if IsSynchronizationActive(th) {
		syncs := m.doSuspendSynchronization(th)
		var held *suspendedResources
		if thrown := catch(func() {
			var resources any
			if transaction != nil {
				resources = m.rm.DoSuspend(th, transaction)
			}
			held = &suspendedResources{resources: resources, syncs: syncs, hasSyncs: true,
				name: GetCurrentTransactionName(th), readOnly: IsCurrentTransactionReadOnly(th),
				isolation: GetCurrentTransactionIsolationLevel(th), wasActive: IsActualTransactionActive(th)}
			SetCurrentTransactionName(th, java.NullString)
			SetCurrentTransactionReadOnly(th, false)
			SetCurrentTransactionIsolationLevel(th, nil)
			SetActualTransactionActive(th, false)
		}); thrown != nil {
			// doSuspend failed: the original transaction is still
			// active.
			m.doResumeSynchronization(th, syncs)
			panic(thrown)
		}
		return held
	}
	if transaction != nil {
		// Transaction active but no synchronisation active.
		return &suspendedResources{resources: m.rm.DoSuspend(th, transaction)}
	}
	return nil
}

func (m *Manager) resume(th *java.Thread, transaction any, held *suspendedResources) {
	if held == nil {
		return
	}
	if held.resources != nil {
		m.rm.DoResume(th, transaction, held.resources)
	}
	if held.hasSyncs {
		SetActualTransactionActive(th, held.wasActive)
		SetCurrentTransactionIsolationLevel(th, held.isolation)
		SetCurrentTransactionReadOnly(th, held.readOnly)
		SetCurrentTransactionName(th, held.name)
		m.doResumeSynchronization(th, held.syncs)
	}
}

func (m *Manager) doSuspendSynchronization(th *java.Thread) []Synchronization {
	syncs := synchronizations(th)
	for _, s := range syncs {
		syncSuspend(th, s)
	}
	ClearSynchronization(th)
	return syncs
}

func (m *Manager) doResumeSynchronization(th *java.Thread, syncs []Synchronization) {
	InitSynchronization(th)
	for _, s := range syncs {
		syncResume(th, s)
		RegisterSynchronization(th, s)
	}
}

const alreadyCompleted = "Transaction is already completed - do not call commit or rollback more than once per transaction"

// Commit is PlatformTransactionManager.commit.
func (m *Manager) Commit(th *java.Thread, status *Status) {
	if status.completed {
		throw[IllegalTransactionStateException](alreadyCompleted)
	}
	if status.rollbackOnly {
		m.processRollback(th, status, false)
		return
	}
	if !m.commitOnGlobalRollback && status.isGlobalRollbackOnly() {
		m.processRollback(th, status, true)
		return
	}
	m.processCommit(th, status)
}

func isA[I any](thrown any) bool {
	_, ok := java.Caught(thrown).(I)
	return ok
}

func (m *Manager) processCommit(th *java.Thread, status *Status) {
	defer m.cleanupAfterCompletion(th, status)

	beforeCompletionInvoked := false
	thrown := catch(func() {
		unexpectedRollback := false
		m.triggerBeforeCommit(th, status)
		m.triggerBeforeCompletion(th, status)
		beforeCompletionInvoked = true
		if status.HasSavepoint() {
			unexpectedRollback = status.isGlobalRollbackOnly()
			status.releaseHeldSavepoint(th)
		} else if status.IsNewTransaction() {
			unexpectedRollback = status.isGlobalRollbackOnly()
			m.rm.DoCommit(th, status)
		}
		// Throw UnexpectedRollbackException if we have a global
		// rollback-only marker but still didn't get a corresponding
		// exception from commit.
		if unexpectedRollback {
			throw[UnexpectedRollbackException]("Transaction silently rolled back because it has been marked as rollback-only")
		}
	})
	if thrown != nil {
		switch {
		case isA[interface {
			As_UnexpectedRollbackException() *UnexpectedRollbackException
		}](thrown):
			m.triggerAfterCompletion(th, status, StatusRolledBack)
		case isA[interface {
			As_TransactionException() *TransactionException
		}](thrown):
			if m.rollbackOnCommitFailure {
				m.doRollbackOnCommitException(th, status)
			} else {
				m.triggerAfterCompletion(th, status, StatusUnknown)
			}
		default:
			if !beforeCompletionInvoked {
				m.triggerBeforeCompletion(th, status)
			}
			m.doRollbackOnCommitException(th, status)
		}
		panic(thrown)
	}

	// Trigger afterCommit callbacks, with an exception thrown there
	// propagated to callers but the transaction still considered as
	// committed.
	func() {
		defer m.triggerAfterCompletion(th, status, StatusCommitted)
		m.triggerAfterCommit(th, status)
	}()
}

// Rollback is PlatformTransactionManager.rollback.
func (m *Manager) Rollback(th *java.Thread, status *Status) {
	if status.completed {
		throw[IllegalTransactionStateException](alreadyCompleted)
	}
	m.processRollback(th, status, false)
}

func (m *Manager) processRollback(th *java.Thread, status *Status, unexpected bool) {
	defer m.cleanupAfterCompletion(th, status)

	unexpectedRollback := unexpected
	if thrown := catch(func() {
		m.triggerBeforeCompletion(th, status)
		switch {
		case status.HasSavepoint():
			status.rollbackToHeldSavepoint(th)
		case status.IsNewTransaction():
			m.rm.DoRollback(th, status)
		default:
			// Participating in a larger transaction: mark it
			// rollback-only.
			if status.HasTransaction() {
				m.rm.DoSetRollbackOnly(th, status)
			}
			// Raise UnexpectedRollbackException only at the
			// outermost boundary.
			unexpectedRollback = false
		}
	}); thrown != nil {
		m.triggerAfterCompletion(th, status, StatusUnknown)
		panic(thrown)
	}
	m.triggerAfterCompletion(th, status, StatusRolledBack)
	if unexpectedRollback {
		throw[UnexpectedRollbackException]("Transaction rolled back because it has been marked as rollback-only")
	}
}

func (m *Manager) doRollbackOnCommitException(th *java.Thread, status *Status) {
	if thrown := catch(func() {
		if status.IsNewTransaction() {
			m.rm.DoRollback(th, status)
		} else if status.HasTransaction() {
			m.rm.DoSetRollbackOnly(th, status)
		}
	}); thrown != nil {
		m.triggerAfterCompletion(th, status, StatusUnknown)
		panic(thrown)
	}
	m.triggerAfterCompletion(th, status, StatusRolledBack)
}

func (m *Manager) triggerBeforeCommit(th *java.Thread, status *Status) {
	if status.newSynchronization {
		triggerBeforeCommit(th, status.readOnly)
	}
}

func (m *Manager) triggerBeforeCompletion(th *java.Thread, status *Status) {
	if status.newSynchronization {
		triggerBeforeCompletion(th)
	}
}

func (m *Manager) triggerAfterCommit(th *java.Thread, status *Status) {
	if status.newSynchronization {
		triggerAfterCommit(th)
	}
}

func (m *Manager) triggerAfterCompletion(th *java.Thread, status *Status, completion int32) {
	if !status.newSynchronization {
		return
	}
	syncs := synchronizations(th)
	ClearSynchronization(th)
	if !status.HasTransaction() || status.IsNewTransaction() {
		invokeAfterCompletion(th, syncs, completion)
	} else if len(syncs) > 0 {
		// Synchronisation was started while participating in an
		// existing transaction this manager does not control the end
		// of: Spring calls back at once with an unknown outcome.
		invokeAfterCompletion(th, syncs, StatusUnknown)
	}
}

func (m *Manager) cleanupAfterCompletion(th *java.Thread, status *Status) {
	status.completed = true
	if status.newSynchronization {
		Clear(th)
	}
	if status.IsNewTransaction() {
		m.rm.DoCleanupAfterCompletion(th, status.transaction)
	}
	if status.suspended != nil {
		var transaction any
		if status.HasTransaction() {
			transaction = status.transaction
		}
		m.resume(th, transaction, status.suspended)
	}
}

// Status is DefaultTransactionStatus: the handle on one transaction
// scope.
type Status struct {
	java.Object
	name               string
	transaction        any
	newTransaction     bool
	newSynchronization bool
	nested             bool
	readOnly           bool
	suspended          *suspendedResources
	rollbackOnly       bool
	completed          bool
	savepoint          any
}

var statusClass = class("org.springframework.transaction.support.DefaultTransactionStatus")

func (s *Status) Class_() *java.Class { return statusClass }

// Transaction returns the resource manager's transaction object, nil
// for a scope with no actual transaction.
func (s *Status) Transaction() any { return s.transaction }

// GetTransactionName is getTransactionName; "" in Java when there is
// no name.
func (s *Status) GetTransactionName() string {
	if s.name == java.NullString {
		return ""
	}
	return s.name
}

// HasTransaction is hasTransaction: whether an actual transaction is
// active for this scope.
func (s *Status) HasTransaction() bool { return s.transaction != nil }

// IsNewTransaction is isNewTransaction.
func (s *Status) IsNewTransaction() bool { return s.HasTransaction() && s.newTransaction }

// IsNested is isNested.
func (s *Status) IsNested() bool { return s.nested }

// IsReadOnly is isReadOnly.
func (s *Status) IsReadOnly() bool { return s.readOnly }

// SetRollbackOnly is setRollbackOnly.
func (s *Status) SetRollbackOnly() {
	if s.completed {
		illegalState("Transaction completed")
	}
	s.rollbackOnly = true
}

// IsRollbackOnly is isRollbackOnly: marked here or, by a participant,
// on the whole transaction.
func (s *Status) IsRollbackOnly() bool { return s.rollbackOnly || s.isGlobalRollbackOnly() }

func (s *Status) isGlobalRollbackOnly() bool {
	if smart, ok := s.transaction.(SmartTransactionObject); ok {
		return smart.IsRollbackOnly()
	}
	return false
}

// IsCompleted is isCompleted.
func (s *Status) IsCompleted() bool { return s.completed }

// HasSavepoint is hasSavepoint.
func (s *Status) HasSavepoint() bool { return s.savepoint != nil }

// Flush is flush.
func (s *Status) Flush(th *java.Thread) {
	if smart, ok := s.transaction.(SmartTransactionObject); ok {
		smart.Flush(th)
	}
}

func (s *Status) savepointManager() SavepointManager {
	if sm, ok := s.transaction.(SavepointManager); ok {
		return sm
	}
	text := "null"
	if s.transaction != nil {
		text = java.Str(s.transaction)
	}
	panic(java.Throw(NewNestedTransactionNotSupportedException("Transaction object ["+text+"] does not support savepoints"), ""))
}

// CreateSavepoint is SavepointManager.createSavepoint on the status.
func (s *Status) CreateSavepoint(th *java.Thread) any {
	return s.savepointManager().CreateSavepoint(th)
}

// RollbackToSavepoint is rollbackToSavepoint.
func (s *Status) RollbackToSavepoint(th *java.Thread, savepoint any) {
	s.savepointManager().RollbackToSavepoint(th, savepoint)
}

// ReleaseSavepoint is releaseSavepoint.
func (s *Status) ReleaseSavepoint(th *java.Thread, savepoint any) {
	s.savepointManager().ReleaseSavepoint(th, savepoint)
}

func (s *Status) createAndHoldSavepoint(th *java.Thread) {
	s.savepoint = s.savepointManager().CreateSavepoint(th)
}

func (s *Status) rollbackToHeldSavepoint(th *java.Thread) {
	savepoint := s.savepoint
	if savepoint == nil {
		panic(java.Throw(NewTransactionUsageException("Cannot roll back to savepoint - no savepoint associated with current transaction"), ""))
	}
	s.savepointManager().RollbackToSavepoint(th, savepoint)
	s.savepointManager().ReleaseSavepoint(th, savepoint)
	s.savepoint = nil
}

func (s *Status) releaseHeldSavepoint(th *java.Thread) {
	savepoint := s.savepoint
	if savepoint == nil {
		panic(java.Throw(NewTransactionUsageException("Cannot release savepoint - no savepoint associated with current transaction"), ""))
	}
	s.savepointManager().ReleaseSavepoint(th, savepoint)
	s.savepoint = nil
}
