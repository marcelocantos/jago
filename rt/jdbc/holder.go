// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// connectionHolder is Spring's ConnectionHolder: the connection a
// thread works with for one data source, bound through
// TransactionSynchronizationManager.
type connectionHolder struct {
	con               *Connection
	transactionActive bool
	synchronized      bool
	rollbackOnly      bool
	deadline          *time.Time
	references        int
	savepointCounter  int
}

func (h *connectionHolder) isOpen() bool { return h.references > 0 }

// timeToLiveSeconds is ResourceHolderSupport.getTimeToLiveInSeconds:
// past the deadline it marks the transaction rollback-only and throws
// TransactionTimedOutException.
func (h *connectionHolder) timeToLiveSeconds(zone *time.Location) int32 {
	check := func(reached bool) {
		if reached {
			h.rollbackOnly = true
			// java.util.Date.toString.
			throwJava(tx.NewTransactionTimedOutException("Transaction timed out: deadline was " +
				h.deadline.In(zone).Format("Mon Jan 02 15:04:05 MST 2006")))
		}
	}
	millis := time.Until(*h.deadline).Milliseconds()
	check(millis <= 0)
	secs := int32(math.Ceil(float64(millis) / 1000))
	check(secs <= 0)
	return secs
}

// clear is ConnectionHolder.clear, at the end of a transaction.
func (h *connectionHolder) clear() {
	h.synchronized = false
	h.rollbackOnly = false
	h.deadline = nil
	h.transactionActive = false
	h.savepointCounter = 0
}

// reset is ResourceHolderSupport.reset.
func (h *connectionHolder) reset() {
	h.clear()
	h.references = 0
}

func holderOf(th *java.Thread, ds *DataSource) *connectionHolder {
	h, _ := tx.GetResource(th, ds).(*connectionHolder)
	return h
}

const failedToObtain = "Failed to obtain JDBC Connection"

// getConnection is DataSourceUtils.getConnection: the connection bound
// to the thread for this data source, or a new one from the pool. With
// transaction synchronisation active and no transaction, the new
// connection is bound for the rest of the scope.
func getConnection(th *java.Thread, ds *DataSource) *Connection {
	var con *Connection
	if thrown := catch(func() { con = doGetConnection(th, ds) }); thrown != nil {
		t := java.Caught(thrown)
		if sq := asSQLException(thrown); sq != nil {
			throwJava(dao.NewCause[CannotGetJdbcConnectionException](failedToObtain, sq))
		}
		if _, ok := t.(interface {
			As_IllegalStateException() *java.IllegalStateException
		}); ok {
			throwJava(dao.NewCause[CannotGetJdbcConnectionException](failedToObtain, t))
		}
		panic(thrown)
	}
	return con
}

func doGetConnection(th *java.Thread, ds *DataSource) *Connection {
	holder := holderOf(th, ds)
	if holder != nil && (holder.con != nil || holder.synchronized) {
		holder.references++
		if holder.con == nil {
			holder.con = ds.GetConnection(th)
		}
		return holder.con
	}
	con := ds.GetConnection(th)
	if tx.IsSynchronizationActive(th) {
		if thrown := catch(func() {
			use := holder
			if use == nil {
				use = &connectionHolder{con: con}
			} else {
				use.con = con
			}
			use.references++
			tx.RegisterSynchronization(th, &connectionSynchronization{holder: use, ds: ds, active: true})
			use.synchronized = true
			if use != holder {
				tx.BindResource(th, ds, use)
			}
		}); thrown != nil {
			releaseConnection(th, con, ds)
			panic(thrown)
		}
	}
	return con
}

// releaseConnection is DataSourceUtils.releaseConnection: a connection
// bound to the thread stays; any other goes back to the pool. Failures
// to close are swallowed, as Spring logs them.
func releaseConnection(th *java.Thread, con *Connection, ds *DataSource) {
	if con == nil {
		return
	}
	if holder := holderOf(th, ds); holder != nil && holder.con == con {
		holder.references--
		return
	}
	catch(func() { con.Close() })
}

// connectionSynchronization is DataSourceUtils.ConnectionSynchronization:
// it gives back, at the end of a synchronised scope, a connection that
// was fetched outside a transaction.
type connectionSynchronization struct {
	holder *connectionHolder
	ds     *DataSource
	active bool
}

// GetOrder is CONNECTION_SYNCHRONIZATION_ORDER.
func (s *connectionSynchronization) GetOrder() int32 { return 1000 }

func (s *connectionSynchronization) Suspend(th *java.Thread) {
	if s.active {
		tx.UnbindResource(th, s.ds)
		if s.holder.con != nil && !s.holder.isOpen() {
			// Release the connection on suspend if the application
			// doesn't keep a handle to it anymore.
			releaseConnection(th, s.holder.con, s.ds)
			s.holder.con = nil
		}
	}
}

func (s *connectionSynchronization) Resume(th *java.Thread) {
	if s.active {
		tx.BindResource(th, s.ds, s.holder)
	}
}

func (s *connectionSynchronization) BeforeCompletion(th *java.Thread) {
	// Release the connection early if the holder is not open anymore,
	// to avoid holding it through the rest of the completion.
	if !s.holder.isOpen() {
		tx.UnbindResource(th, s.ds)
		s.active = false
		if s.holder.con != nil {
			con := s.holder.con
			releaseConnection(th, con, s.ds)
		}
	}
}

func (s *connectionSynchronization) AfterCompletion(th *java.Thread, status int32) {
	if s.active {
		tx.UnbindResourceIfPossible(th, s.ds)
		s.active = false
		if s.holder.con != nil {
			releaseConnection(th, s.holder.con, s.ds)
			s.holder.con = nil
		}
	}
	s.holder.reset()
}

// transactionObject is DataSourceTransactionManager's transaction
// object.
type transactionObject struct {
	holder                 *connectionHolder
	newHolder              bool
	mustRestoreAutoCommit  bool
	previousIsolationLevel *int32
	readOnly               bool
	ds                     *DataSource
}

// ToString is Object.toString for the transaction object, which
// appears in some of Spring's messages.
func (o *transactionObject) ToString() string {
	return "org.springframework.jdbc.datasource.DataSourceTransactionManager$DataSourceTransactionObject@" +
		strconv.FormatInt(int64(java.IdentityHashCode(o)), 16)
}

// IsRollbackOnly is SmartTransactionObject.isRollbackOnly.
func (o *transactionObject) IsRollbackOnly() bool { return o.holder != nil && o.holder.rollbackOnly }

// Flush is SmartTransactionObject.flush.
func (o *transactionObject) Flush(th *java.Thread) { tx.TriggerFlush(th) }

// CreateSavepoint is JdbcTransactionObjectSupport.createSavepoint.
func (o *transactionObject) CreateSavepoint(th *java.Thread) any {
	if o.holder == nil {
		throwJava(tx.NewTransactionUsageException("Cannot create nested transaction when not exposing a JDBC transaction"))
	}
	if o.holder.rollbackOnly {
		throwJava(tx.NewCannotCreateTransactionException("Cannot create savepoint for transaction which is already marked as rollback-only", nil))
	}
	var sp *Savepoint
	if thrown := catch(func() {
		o.holder.savepointCounter++
		sp = o.holder.con.SetSavepoint("SAVEPOINT_" + strconv.Itoa(o.holder.savepointCounter))
	}); thrown != nil {
		if sq := asSQLException(thrown); sq != nil {
			throwJava(tx.NewCannotCreateTransactionException("Could not create JDBC savepoint", sq))
		}
		panic(thrown)
	}
	return sp
}

// RollbackToSavepoint is rollbackToSavepoint.
func (o *transactionObject) RollbackToSavepoint(th *java.Thread, savepoint any) {
	if thrown := catch(func() {
		o.holder.con.RollbackToSavepoint(savepoint.(*Savepoint))
		o.holder.rollbackOnly = false
	}); thrown != nil {
		throwJava(tx.NewTransactionSystemException("Could not roll back to JDBC savepoint", java.Caught(thrown)))
	}
}

// ReleaseSavepoint is JdbcTransactionObjectSupport.releaseSavepoint.
// Spring ignores a driver that cannot release savepoints
// (SQLFeatureNotSupportedException, SQL state 3B001, or a message that
// says so) and raises TransactionSystemException for any other
// failure, such as releasing in a transaction a failed statement has
// aborted. Fixtures: tx/review-savepoint-release-order,
// tx/savepoint-failures.
func (o *transactionObject) ReleaseSavepoint(th *java.Thread, savepoint any) {
	thrown := catch(func() { o.holder.con.ReleaseSavepoint(savepoint.(*Savepoint)) })
	if thrown == nil {
		return
	}
	failure := java.Caught(thrown)
	if sq := asSQLException(thrown); sq != nil {
		if isFeatureNotSupported(failure) || sq.GetSQLState() == "3B001" {
			return
		}
		message := failure.GetMessage()
		if message != java.NullString && (strings.Contains(message, "not supported") || strings.Contains(message, "3B001")) {
			return
		}
	}
	throwJava(tx.NewTransactionSystemException("Could not explicitly release JDBC savepoint", failure))
}

// resourceManager is DataSourceTransactionManager (and
// JdbcTransactionManager, when translate is set) behind rt/tx's
// propagation algorithm.
type resourceManager struct {
	ds *DataSource
	// translating is JdbcTransactionManager: a failed commit or
	// rollback is translated like any other SQLException.
	translating bool
	// defaultReadOnly is the pool's own read-only setting, learned
	// from the first connection of a read-only transaction.
	defaultReadOnly *bool
}

func (m *resourceManager) DoGetTransaction(th *java.Thread) any {
	return &transactionObject{holder: holderOf(th, m.ds), ds: m.ds}
}

func (m *resourceManager) IsExistingTransaction(th *java.Thread, transaction any) bool {
	o := transaction.(*transactionObject)
	return o.holder != nil && o.holder.transactionActive
}

func (m *resourceManager) DoBegin(th *java.Thread, transaction any, def *tx.Definition, timeout int32) {
	o := transaction.(*transactionObject)
	var con *Connection
	if thrown := catch(func() {
		if o.holder == nil || o.holder.synchronized {
			newCon := m.ds.GetConnection(th)
			if def.IsReadOnly() && m.defaultReadOnly == nil {
				ro := newCon.IsReadOnly()
				m.defaultReadOnly = &ro
			}
			o.holder = &connectionHolder{con: newCon}
			o.newHolder = true
		}
		o.holder.synchronized = true
		con = o.holder.con

		// DataSourceUtils.prepareConnectionForTransaction.
		setReadOnly := def.IsReadOnly() && !(m.defaultReadOnly != nil && *m.defaultReadOnly)
		if setReadOnly {
			con.SetReadOnly(true)
		}
		if level := def.GetIsolationLevel(); level != tx.IsolationDefault {
			current := con.GetTransactionIsolation()
			if current != level {
				o.previousIsolationLevel = &current
				con.SetTransactionIsolation(level)
			}
		}
		o.readOnly = def.IsReadOnly()

		// Switch to manual commit if necessary.
		if con.GetAutoCommit() {
			o.mustRestoreAutoCommit = true
			con.SetAutoCommit(false)
		}
		o.holder.transactionActive = true
		if timeout != tx.TimeoutDefault {
			deadline := time.Now().Add(time.Duration(timeout) * time.Second)
			o.holder.deadline = &deadline
		}
		if o.newHolder {
			tx.BindResource(th, m.ds, o.holder)
		}
	}); thrown != nil {
		if o.newHolder {
			releaseConnection(th, con, m.ds)
			o.holder = nil
			o.newHolder = false
		}
		throwJava(tx.NewCannotCreateTransactionException("Could not open JDBC Connection for transaction", java.Caught(thrown)))
	}
}

func (m *resourceManager) DoSuspend(th *java.Thread, transaction any) any {
	transaction.(*transactionObject).holder = nil
	return tx.UnbindResource(th, m.ds)
}

func (m *resourceManager) DoResume(th *java.Thread, transaction any, suspended any) {
	tx.BindResource(th, m.ds, suspended)
}

func (m *resourceManager) translate(task string, thrown any) {
	sq := asSQLException(thrown)
	if sq == nil {
		panic(thrown)
	}
	if m.translating {
		if t := translateOrNil(task, java.NullString, sq); t != nil {
			throwJava(t)
		}
	}
	throwJava(tx.NewTransactionSystemException(task+" failed", sq))
}

func (m *resourceManager) DoCommit(th *java.Thread, status *tx.Status) {
	con := status.Transaction().(*transactionObject).holder.con
	if thrown := catch(con.Commit); thrown != nil {
		m.translate("JDBC commit", thrown)
	}
}

func (m *resourceManager) DoRollback(th *java.Thread, status *tx.Status) {
	con := status.Transaction().(*transactionObject).holder.con
	if thrown := catch(con.Rollback); thrown != nil {
		m.translate("JDBC rollback", thrown)
	}
}

func (m *resourceManager) DoSetRollbackOnly(th *java.Thread, status *tx.Status) {
	status.Transaction().(*transactionObject).holder.rollbackOnly = true
}

func (m *resourceManager) DoCleanupAfterCompletion(th *java.Thread, transaction any) {
	o := transaction.(*transactionObject)
	// Remove the connection holder from the thread, if exposed.
	if o.newHolder {
		tx.UnbindResource(th, m.ds)
	}
	con := o.holder.con
	// Reset the connection; Spring logs and ignores a failure here.
	catch(func() {
		if o.mustRestoreAutoCommit {
			con.SetAutoCommit(true)
		}
		if o.previousIsolationLevel != nil {
			con.SetTransactionIsolation(*o.previousIsolationLevel)
		}
		if o.readOnly && !(m.defaultReadOnly != nil && *m.defaultReadOnly) {
			con.SetReadOnly(false)
		}
	})
	if o.newHolder {
		releaseConnection(th, con, m.ds)
	}
	o.holder.clear()
}

// daoKeys is what Spring Boot binds below spring.dao.
var daoKeys = &keyTable{prefix: "spring.dao", implemented: []string{"exceptiontranslation.enabled"}}

// transactionKeys is what the pack knows below spring.transaction
// (Spring Boot's TransactionProperties).
var transactionKeys = &keyTable{
	prefix:      "spring.transaction",
	implemented: []string{"default-timeout", "rollback-on-commit-failure"},
}

// TransactionManagerArgs configures NewTransactionManagerArgs.
type TransactionManagerArgs struct {
	DataSource *DataSource
	// Env supplies spring.transaction.default-timeout and
	// spring.transaction.rollback-on-commit-failure; may be nil.
	Env Properties
	// Plain makes a DataSourceTransactionManager, which reports a
	// failed commit or rollback as TransactionSystemException.
	// Spring Boot configures a JdbcTransactionManager, which
	// translates it like any other SQLException; that is the default.
	Plain bool
}

// NewTransactionManager builds the transaction manager Spring Boot
// configures for a single data source: a JdbcTransactionManager.
func NewTransactionManager(ds *DataSource, env Properties) (*tx.Manager, error) {
	return NewTransactionManagerArgs(&TransactionManagerArgs{DataSource: ds, Env: env})
}

// NewTransactionManagerArgs is NewTransactionManager with options.
func NewTransactionManagerArgs(args *TransactionManagerArgs) (*tx.Manager, error) {
	rm := &resourceManager{ds: args.DataSource, translating: !args.Plain}
	margs := &tx.ManagerArgs{Resources: rm, NestedTransactionAllowed: true}
	if args.Env != nil {
		// Boot creates a JdbcTransactionManager unless exception
		// translation is switched off
		// (DataSourceTransactionManagerAutoConfiguration reads the one
		// property; nothing else under spring.dao is bound).
		dao, err := daoKeys.bind(args.Env)
		if err != nil {
			return nil, err
		}
		if v, ok := dao.get("exceptiontranslation.enabled"); ok && strings.TrimSpace(v) != "" {
			on, ok := springBool(v)
			if !ok {
				return nil, fmtError("spring.dao.exceptiontranslation.enabled=%s is not a boolean", v)
			}
			// false: Boot registers a plain DataSourceTransactionManager
			// (fixture tx/review-commit-exception).
			rm.translating = on
		}
		conf, err := transactionKeys.bind(args.Env)
		if err != nil {
			return nil, err
		}
		if v, ok := conf.get("default-timeout"); ok && strings.TrimSpace(v) != "" {
			// TransactionProperties: the whole seconds of the
			// duration, so half a second is a timeout of zero, which
			// expires at once.
			secs, err := springSeconds(v)
			if err != nil {
				return nil, err
			}
			if secs < tx.TimeoutDefault {
				return nil, fmtError("spring.transaction.default-timeout=%s: Invalid default timeout", v)
			}
			margs.DefaultTimeout = &secs
		}
		if margs.RollbackOnCommitFailure, err = conf.boolean("rollback-on-commit-failure", false); err != nil {
			return nil, err
		}
	}
	return tx.NewManager(margs), nil
}

// DataSourceOf returns the data source a transaction manager built
// here manages, nil for another kind.
func DataSourceOf(m *tx.Manager) *DataSource {
	if rm, ok := m.Resources().(*resourceManager); ok {
		return rm.ds
	}
	return nil
}

// isFeatureNotSupported reports whether a throwable is a
// java.sql.SQLFeatureNotSupportedException or a subclass.
func isFeatureNotSupported(t java.Throwable) bool {
	_, ok := t.(interface {
		As_SQLFeatureNotSupportedException() *SQLFeatureNotSupportedException
	})
	return ok
}
