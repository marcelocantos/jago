// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// JpaTransactionManager for operations that use only JDBC.
//
// A service with spring-boot-starter-data-jpa and an entity gets
// Spring Boot's HibernateJpaConfiguration#transactionManager, a
// JpaTransactionManager over the EntityManagerFactory and the
// DataSource, instead of DataSourceTransactionManager. Its JDBC work
// (JdbcTemplate, NamedParameterJdbcTemplate, JdbcClient) runs on the
// connection of the transaction's Hibernate session, which Spring
// exposes as the DataSource's ConnectionHolder. What is reproduced here
// is that path: the session's logical connection
// (LogicalConnectionManagedImpl with Boot's
// DELAYED_ACQUISITION_AND_HOLD), its JDBC resource transaction
// (JdbcResourceLocalTransactionCoordinatorImpl), HibernateJpaDialect's
// begin and clean-up, and JpaTransactionManager's transaction object.
// Ported from the source of Spring Framework 6.2.19 / 7.1.0
// (spring-orm) and Hibernate ORM 6.6.53; fixtures
// rt/tx/testdata/fixtures-jpa/, recorded with Hibernate 6.6.53 (Boot
// 3.5) and 7.4.15 (Boot 4.2). The two lines send the same statements
// in the scenarios below, and different ones while the provider
// starts (jpa_provider.go, DECISIONS D34).
//
// Where it differs from DataSourceTransactionManager on the wire or in
// what the application sees (rt/tx/README.md, "JpaTransactionManager"):
//   - after a successful commit or rollback the session switches the
//     connection back to auto-commit at once, so JDBC work in
//     afterCommit and afterCompletion callbacks commits statement by
//     statement instead of in a transaction committed at clean-up;
//   - a transaction a participant marked rollback-only still runs the
//     commit path (shouldCommitOnGlobalRollbackOnly): beforeCommit
//     callbacks run, the session rolls back, and the exception says
//     "silently rolled back";
//   - a timeout reached between statements marks only the
//     ConnectionHolder, which JpaTransactionManager does not consult, so
//     the transaction commits;
//   - nested transactions and savepoints are refused
//     (NestedTransactionNotSupportedException: HibernateJpaDialect has
//     no savepoint manager; on Spring 7 nested transactions are not
//     allowed by default);
//   - a failed commit or rollback is a Hibernate TransactionException,
//     translated by SQLExceptionSubclassTranslator ("Hibernate
//     transaction: Unable to commit against JDBC Connection; ...") or
//     wrapped in JpaSystemException;
//   - a failure to get a connection is wrapped in Hibernate's
//     JDBCConnectionException, and begin failures say "Could not open
//     JPA EntityManager for transaction";
//   - a TransactionException thrown before the commit (from a
//     beforeCommit callback) leaves the session's transaction active:
//     Hibernate defers closing the session until a completion that
//     never comes, so the connection stays checked out of the pool with
//     its transaction open, as it does in Java.
//
// Anything that needs the EntityManager itself (entities, JPA
// repositories, @PersistenceContext, JPQL, entity listeners, the
// second-level cache) is not implemented: the generator has no model
// for those types and refuses them.

// The exceptions of Hibernate and spring-orm that the JDBC-only path
// raises.

// PersistenceException is jakarta.persistence.PersistenceException.
type PersistenceException struct{ java.RuntimeException }

var persistenceExceptionClass = java.JDKClass("jakarta.persistence.PersistenceException")

func (e *PersistenceException) As_PersistenceException() *PersistenceException { return e }
func (e *PersistenceException) Class_() *java.Class                            { return persistenceExceptionClass }

// HibernateException is org.hibernate.HibernateException.
type HibernateException struct{ PersistenceException }

var hibernateExceptionClass = java.JDKClass("org.hibernate.HibernateException")

func (e *HibernateException) As_HibernateException() *HibernateException { return e }
func (e *HibernateException) Class_() *java.Class                        { return hibernateExceptionClass }

// HibernateTransactionException is org.hibernate.TransactionException.
type HibernateTransactionException struct{ HibernateException }

var hibernateTransactionExceptionClass = java.JDKClass("org.hibernate.TransactionException")

func (e *HibernateTransactionException) As_HibernateTransactionException() *HibernateTransactionException {
	return e
}
func (e *HibernateTransactionException) Class_() *java.Class {
	return hibernateTransactionExceptionClass
}

// JDBCException is org.hibernate.JDBCException.
type JDBCException struct{ HibernateException }

var jdbcExceptionClass = java.JDKClass("org.hibernate.JDBCException")

func (e *JDBCException) As_JDBCException() *JDBCException { return e }
func (e *JDBCException) Class_() *java.Class              { return jdbcExceptionClass }

// JDBCConnectionException is org.hibernate.exception.JDBCConnectionException.
type JDBCConnectionException struct{ JDBCException }

var jdbcConnectionExceptionClass = java.JDKClass("org.hibernate.exception.JDBCConnectionException")

func (e *JDBCConnectionException) As_JDBCConnectionException() *JDBCConnectionException { return e }
func (e *JDBCConnectionException) Class_() *java.Class                                  { return jdbcConnectionExceptionClass }

// JpaSystemException is org.springframework.orm.jpa.JpaSystemException.
type JpaSystemException struct {
	dao.UncategorizedDataAccessException
}

var jpaSystemExceptionClass = java.JDKClass("org.springframework.orm.jpa.JpaSystemException")

func (e *JpaSystemException) As_JpaSystemException() *JpaSystemException { return e }
func (e *JpaSystemException) Class_() *java.Class                        { return jpaSystemExceptionClass }

// The messages that differ between the Spring lines.
func preBoundConnectionMessage() string {
	if springMajor >= 7 {
		return "Pre-bound JDBC Connection found! JpaTransactionManager does not support running within " +
			"another transaction manager that exposes a JDBC Connection for the same DataSource " +
			"(or after a leaked Connection binding) if told to manage the DataSource itself. " +
			"Use a single JpaTransactionManager for all transactions on a single DataSource."
	}
	return "Pre-bound JDBC Connection found! JpaTransactionManager does not support " +
		"running within DataSourceTransactionManager if told to manage the DataSource itself. " +
		"It is recommended to use a single JpaTransactionManager for all transactions " +
		"on a single DataSource, no matter whether JPA or JDBC access."
}

// Hibernate's TransactionStatus, for the session's JDBC resource
// transaction.
type hibernateStatus int

const (
	statusNotActive hibernateStatus = iota
	statusActive
	statusCommitted
	statusRolledBack
	statusFailedCommit
	statusFailedRollback
)

// jpaSession is the Hibernate session of one transaction: its logical
// connection and resource-local transaction.
type jpaSession struct {
	ds *DataSource
	// con is the physical connection, acquired on first need and held
	// until the session closes (DELAYED_ACQUISITION_AND_HOLD).
	con *Connection
	// status is the JDBC resource transaction's; rollbackOnly is the
	// transaction driver's mark.
	status              hibernateStatus
	rollbackOnly        bool
	initiallyAutoCommit bool
	// What HibernateJpaDialect prepared on the connection and resets at
	// clean-up (SessionTransactionData).
	prepared          bool
	previousIsolation *int32
	readOnly          bool
}

// connection is LogicalConnectionManagedImpl.getPhysicalConnection: a
// failure to get one is converted by Hibernate's SqlExceptionHelper.
func (s *jpaSession) connection(th *java.Thread) *Connection {
	if s.con != nil {
		return s.con
	}
	if thrown := catch(func() { s.con = s.ds.GetConnection(th) }); thrown != nil {
		sq := asSQLException(thrown)
		if sq == nil {
			panic(thrown)
		}
		message := "Unable to acquire JDBC Connection [" + nullText(sq.GetMessage()) + "] [n/a]"
		state := sq.As_SQLException().sqlState
		_, transient := sq.(interface {
			As_SQLTransientConnectionException() *SQLTransientConnectionException
		})
		if transient || strings.HasPrefix(state, "08") {
			throwJava(java.New2((*JDBCConnectionException).InitMC, message, java.Throwable(sq)))
		}
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: JpaTransactionManager: Hibernate's conversion of a failure to get a connection with SQL state " +
			nullText(state) + " is not implemented: " + nullText(sq.GetMessage())))
	}
	return s.con
}

// active is TransactionDriver.isActive(true): the transaction may still
// commit or roll back.
func (s *jpaSession) active() bool { return s.rollbackOnly || s.status == statusActive }

// begin is AbstractLogicalConnectionImplementor.begin.
func (s *jpaSession) begin(th *java.Thread) {
	con := s.connection(th)
	s.initiallyAutoCommit = con.GetAutoCommit()
	if thrown := catch(func() { con.SetAutoCommit(false) }); thrown != nil {
		sq := asSQLException(thrown)
		if sq == nil {
			panic(thrown)
		}
		throwJava(java.New2((*HibernateTransactionException).InitMC, "JDBC begin transaction failed: ", java.Throwable(sq)))
	}
	s.status = statusActive
}

// afterCompletion is LogicalConnectionManagedImpl.afterCompletion:
// auto-commit goes back on at once, a failure to switch it ignored.
func (s *jpaSession) afterCompletion() {
	if s.initiallyAutoCommit {
		if catch(func() { s.con.SetAutoCommit(true) }) == nil {
			s.status = statusNotActive
		}
	}
	s.initiallyAutoCommit = false
}

// commit is the transaction driver's commit: a transaction marked
// rollback-only rolls back instead, silently; a failed commit is
// thrown as Hibernate's TransactionException and not rolled back.
func (s *jpaSession) commit() {
	if s.rollbackOnly {
		s.rollback()
		return
	}
	if thrown := catch(s.con.Commit); thrown != nil {
		sq := asSQLException(thrown)
		if sq == nil {
			panic(thrown)
		}
		s.status = statusFailedCommit
		throwJava(java.New2((*HibernateTransactionException).InitMC, "Unable to commit against JDBC Connection", java.Throwable(sq)))
	}
	s.status = statusCommitted
	s.afterCompletion()
}

// rollback is the transaction driver's rollback.
func (s *jpaSession) rollback() {
	defer func() { s.rollbackOnly = false }()
	if !s.rollbackOnly && s.status != statusActive {
		return
	}
	if thrown := catch(s.con.Rollback); thrown != nil {
		sq := asSQLException(thrown)
		if sq == nil {
			panic(thrown)
		}
		s.status = statusFailedRollback
		throwJava(java.New2((*HibernateTransactionException).InitMC, "Unable to rollback against JDBC Connection", java.Throwable(sq)))
	}
	s.status = statusRolledBack
	s.afterCompletion()
}

// close is SessionImpl.close under JPA bootstrap: with its transaction
// still active the session waits for a completion (prepareForAutoClose)
// and keeps the connection; otherwise the connection goes back to the
// pool.
func (s *jpaSession) close() {
	if s.status == statusActive && !s.rollbackOnly {
		return
	}
	if s.con != nil {
		con := s.con
		s.con = nil
		catch(con.Close)
	}
}

// entityManagerHolder is EntityManagerHolder.
type entityManagerHolder struct {
	session           *jpaSession
	transactionActive bool
	synchronized      bool
}

// entityManagerFactory stands for the EntityManagerFactory bean: the
// key its EntityManagerHolder is bound under.
type entityManagerFactory struct{ java.Object }

// jpaTransactionObject is JpaTransactionManager.JpaTransactionObject.
type jpaTransactionObject struct {
	em               *entityManagerHolder
	newEM            bool
	holder           *connectionHolder
	savepointAllowed bool
}

// ToString is Object.toString for the transaction object.
func (o *jpaTransactionObject) ToString() string {
	return "org.springframework.orm.jpa.JpaTransactionManager$JpaTransactionObject@" +
		strconv.FormatInt(int64(java.IdentityHashCode(o)), 16)
}

// IsRollbackOnly is isRollbackOnly: the EntityTransaction's mark, not
// the ConnectionHolder's.
func (o *jpaTransactionObject) IsRollbackOnly() bool {
	return o.em != nil && o.em.session.rollbackOnly
}

// Flush is flush: EntityManager.flush, which has nothing to write when
// only JDBC was used. Unlike DataSourceTransactionManager it does not
// call the synchronisations' flush.
func (o *jpaTransactionObject) Flush(th *java.Thread) {}

// savepointManager is getSavepointManager: HibernateJpaDialect
// provides none.
func (o *jpaTransactionObject) savepointManager() {
	if !o.savepointAllowed {
		throwJava(tx.NewNestedTransactionNotSupportedException("Transaction manager does not allow nested transactions"))
	}
	throwJava(tx.NewNestedTransactionNotSupportedException("JpaDialect does not support savepoints - check your JPA provider's capabilities"))
}

// CreateSavepoint is createSavepoint.
func (o *jpaTransactionObject) CreateSavepoint(th *java.Thread) any {
	o.savepointManager()
	return nil
}

// RollbackToSavepoint is rollbackToSavepoint.
func (o *jpaTransactionObject) RollbackToSavepoint(th *java.Thread, savepoint any) {
	o.savepointManager()
}

// ReleaseSavepoint is releaseSavepoint.
func (o *jpaTransactionObject) ReleaseSavepoint(th *java.Thread, savepoint any) { o.savepointManager() }

// jpaResourceManager is JpaTransactionManager with HibernateJpaDialect
// behind rt/tx's propagation algorithm.
type jpaResourceManager struct {
	ds            *DataSource
	emf           *entityManagerFactory
	nestedAllowed bool
	openInView    bool
}

func (m *jpaResourceManager) DoGetTransaction(th *java.Thread) any {
	o := &jpaTransactionObject{savepointAllowed: m.nestedAllowed}
	if h, ok := tx.GetResource(th, m.emf).(*entityManagerHolder); ok {
		o.em = h
	}
	o.holder = holderOf(th, m.ds)
	return o
}

func (m *jpaResourceManager) IsExistingTransaction(th *java.Thread, transaction any) bool {
	o := transaction.(*jpaTransactionObject)
	return o.em != nil && o.em.transactionActive
}

func (m *jpaResourceManager) DoBegin(th *java.Thread, transaction any, def *tx.Definition, timeout int32) {
	o := transaction.(*jpaTransactionObject)
	if o.holder != nil && !o.holder.synchronized {
		throwJava(java.New1((*tx.IllegalTransactionStateException).InitM, preBoundConnectionMessage()))
	}
	thrown := catch(func() {
		if o.em == nil || o.em.synchronized {
			o.em = &entityManagerHolder{session: &jpaSession{ds: m.ds}}
			o.newEM = true
		}
		s := o.em.session

		// HibernateJpaDialect.beginTransaction: the connection is
		// prepared before the session's transaction begins.
		isolation := def.GetIsolationLevel()
		if isolation != tx.IsolationDefault || def.IsReadOnly() {
			con := s.connection(th)
			s.prepared = true
			s.readOnly = def.IsReadOnly()
			if def.IsReadOnly() {
				setReadOnlyIfPossible(con)
			}
			if isolation != tx.IsolationDefault {
				if current := con.GetTransactionIsolation(); current != isolation {
					s.previousIsolation = &current
					con.SetTransactionIsolation(isolation)
				}
			}
		}
		s.begin(th)
		o.em.transactionActive = true

		// The session's connection, exposed for JDBC access.
		h := &connectionHolder{con: s.con}
		if timeout != tx.TimeoutDefault {
			deadline := time.Now().Add(time.Duration(timeout) * time.Second)
			h.deadline = &deadline
		}
		tx.BindResource(th, m.ds, h)
		o.holder = h
		if o.newEM {
			tx.BindResource(th, m.emf, o.em)
		}
		o.em.synchronized = true
	})
	if thrown == nil {
		return
	}
	// closeEntityManagerAfterFailedBegin.
	if o.newEM {
		s := o.em.session
		if s.active() {
			catch(s.rollback)
		}
		s.close()
		o.em, o.newEM = nil, false
	}
	if _, ok := java.Caught(thrown).(interface {
		As_TransactionException() *tx.TransactionException
	}); ok {
		panic(thrown)
	}
	throwJava(tx.NewCannotCreateTransactionException("Could not open JPA EntityManager for transaction", java.Caught(thrown)))
}

// setReadOnlyIfPossible is DataSourceUtils.setReadOnlyIfPossible: a
// failure is ignored unless it is a timeout.
func setReadOnlyIfPossible(con *Connection) {
	thrown := catch(func() { con.SetReadOnly(true) })
	if thrown == nil {
		return
	}
	for t := java.Caught(thrown); t != nil; t = t.GetCause() {
		if strings.Contains(className(t.Self()), "Timeout") {
			panic(thrown)
		}
	}
}

type jpaSuspended struct {
	em     any
	holder any
}

func (m *jpaResourceManager) DoSuspend(th *java.Thread, transaction any) any {
	o := transaction.(*jpaTransactionObject)
	o.em, o.newEM = nil, false
	em := tx.UnbindResource(th, m.emf)
	o.holder = nil
	var holder any
	if tx.HasResource(th, m.ds) {
		holder = tx.UnbindResource(th, m.ds)
	}
	return &jpaSuspended{em: em, holder: holder}
}

func (m *jpaResourceManager) DoResume(th *java.Thread, transaction any, suspended any) {
	held := suspended.(*jpaSuspended)
	tx.BindResource(th, m.emf, held.em)
	if held.holder != nil {
		tx.BindResource(th, m.ds, held.holder)
	}
}

// translate is HibernateJpaDialect.convertHibernateAccessException for
// the session's TransactionException: its SQLException through
// SQLExceptionSubclassTranslator, or JpaSystemException.
func (m *jpaResourceManager) translate(hex *HibernateTransactionException) {
	if sq, ok := hex.GetCause().(SQLThrowable); ok {
		if t := translateOrNil("Hibernate transaction: "+hex.GetMessage(), java.NullString, sq); t != nil {
			throwJava(t)
		}
	}
	throwJava(java.New2((*JpaSystemException).InitMC, hex.GetMessage(), java.Throwable(hex)))
}

func (m *jpaResourceManager) catchHibernate(f func()) {
	thrown := catch(f)
	if thrown == nil {
		return
	}
	if hex, ok := java.Caught(thrown).(*HibernateTransactionException); ok {
		m.translate(hex)
	}
	panic(thrown)
}

func (m *jpaResourceManager) DoCommit(th *java.Thread, status *tx.Status) {
	s := status.Transaction().(*jpaTransactionObject).em.session
	m.catchHibernate(s.commit)
}

func (m *jpaResourceManager) DoRollback(th *java.Thread, status *tx.Status) {
	s := status.Transaction().(*jpaTransactionObject).em.session
	if !s.active() {
		return
	}
	m.catchHibernate(s.rollback)
}

func (m *jpaResourceManager) DoSetRollbackOnly(th *java.Thread, status *tx.Status) {
	o := status.Transaction().(*jpaTransactionObject)
	s := o.em.session
	if s.active() && s.status != statusRolledBack {
		s.rollbackOnly = true
	}
	if o.holder != nil {
		o.holder.rollbackOnly = true
	}
}

func (m *jpaResourceManager) DoCleanupAfterCompletion(th *java.Thread, transaction any) {
	o := transaction.(*jpaTransactionObject)
	if o.newEM {
		tx.UnbindResourceIfPossible(th, m.emf)
	}
	o.em.transactionActive = false
	o.em.synchronized = false
	if o.holder != nil {
		tx.UnbindResource(th, m.ds)
	}
	s := o.em.session
	// HibernateJpaDialect.cleanupTransaction: reset what begin
	// prepared, failures ignored (DataSourceUtils.resetConnectionAfterTransaction).
	if s.prepared && s.con != nil {
		con := s.con
		catch(func() {
			if s.previousIsolation != nil {
				con.SetTransactionIsolation(*s.previousIsolation)
			}
			if s.readOnly {
				con.SetReadOnly(false)
			}
		})
	}
	if o.newEM {
		s.close()
	}
}

// jpaKeys is what the pack knows below spring.jpa: the properties of
// Spring Boot's JpaProperties and HibernateProperties. Only the values
// under which JDBC-only operations behave as recorded are accepted.
var jpaKeys = &keyTable{
	prefix: "spring.jpa",
	implemented: []string{"open-in-view", "hibernate.ddl-auto", "generate-ddl", "defer-datasource-initialization",
		// Boot 4.2.
		"bootstrap"},
	// Logging of the SQL Hibernate itself generates.
	noEffect: []string{"show-sql"},
	refused: []string{"database", "database-platform", "mapping-resources", "properties",
		"hibernate.naming.implicit-strategy", "hibernate.naming.physical-strategy"},
}

// JpaTransactionManagerArgs configures NewJpaTransactionManagerArgs.
type JpaTransactionManagerArgs struct {
	DataSource *DataSource
	// Env supplies spring.transaction.* and spring.jpa.*; may be nil.
	Env Properties
}

// NewJpaTransactionManager builds the transaction manager Spring Boot
// registers when JPA is on the class path
// (HibernateJpaConfiguration#transactionManager, a JpaTransactionManager
// over the EntityManagerFactory and the DataSource), for operations that
// use only JDBC.
//
// spring.jpa.open-in-view must be false: Boot's default for a web
// application registers OpenEntityManagerInViewInterceptor, which binds
// an EntityManager, and with it a connection, for the whole request;
// that is not implemented.
func NewJpaTransactionManager(ds *DataSource, env Properties) (*tx.Manager, error) {
	return NewJpaTransactionManagerArgs(&JpaTransactionManagerArgs{DataSource: ds, Env: env})
}

// NewJpaTransactionManagerArgs is NewJpaTransactionManager with options.
func NewJpaTransactionManagerArgs(args *JpaTransactionManagerArgs) (*tx.Manager, error) {
	rm := &jpaResourceManager{ds: args.DataSource, emf: &entityManagerFactory{},
		// JpaTransactionManager's constructor allows nested
		// transactions on Spring 6; Spring 7 leaves the default false.
		nestedAllowed: springMajor < 7, openInView: true}
	margs := &tx.ManagerArgs{Resources: rm, NestedTransactionAllowed: rm.nestedAllowed, CommitOnGlobalRollbackOnly: true}
	env := args.Env
	jpa, err := jpaKeys.bind(env)
	if err != nil {
		return nil, err
	}
	if v, ok := jpa.get("open-in-view"); ok && strings.TrimSpace(v) != "" {
		on, ok := springBool(v)
		if !ok {
			return nil, fmtError("spring.jpa.open-in-view=%s is not a boolean", v)
		}
		rm.openInView = on
	}
	if rm.openInView {
		return nil, fmtError("rt/jdbc: spring.jpa.open-in-view is not false: Spring Boot's OpenEntityManagerInViewInterceptor, " +
			"which binds an EntityManager and its connection to each web request, is not implemented; set spring.jpa.open-in-view=false")
	}
	if v, ok := jpa.get("hibernate.ddl-auto"); ok && strings.TrimSpace(v) != "" && strings.TrimSpace(strings.ToLower(v)) != "none" {
		return nil, fmtError("rt/jdbc: spring.jpa.hibernate.ddl-auto=%s is not implemented (only none)", v)
	}
	if v, ok := jpa.get("bootstrap"); ok && uniform(strings.TrimSpace(v)) != "default" {
		return nil, fmtError("rt/jdbc: spring.jpa.bootstrap=%s is not implemented (only default)", v)
	}
	for _, key := range []string{"generate-ddl", "defer-datasource-initialization"} {
		on, err := jpa.boolean(key, false)
		if err != nil {
			return nil, err
		}
		if on {
			return nil, fmtError("rt/jdbc: spring.jpa.%s=true is not implemented", key)
		}
	}
	if env != nil {
		conf, err := transactionKeys.bind(env)
		if err != nil {
			return nil, err
		}
		if v, ok := conf.get("default-timeout"); ok && strings.TrimSpace(v) != "" {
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
	// The provider's start runs as the bean is created. A nil data
	// source is the configuration audit, which never connects.
	if args.DataSource != nil {
		primeJpaProvider(args.DataSource)
	}
	return tx.NewManager(margs), nil
}

// JpaFact is one recorded fact about the JPA transaction manager bean.
type JpaFact struct {
	Name  string
	Value any
}

// JpaBeans are the bean names Spring Boot registers, by type, beside a
// JpaTransactionManager in a service with spring-boot-starter-data-jpa
// (fixture txjpa/jpa-wiring). EntityManagerFactory and JpaVendorAdapter
// are present in Java and have no Go counterpart: their injection is
// refused by the generator, which has no model for them.
var JpaBeans = []struct {
	Type  string
	Names []string
}{
	{"org.springframework.transaction.PlatformTransactionManager", []string{"transactionManager"}},
	{"org.springframework.transaction.TransactionManager", []string{"transactionManager"}},
	{"jakarta.persistence.EntityManagerFactory", []string{"entityManagerFactory"}},
	{"javax.sql.DataSource", []string{"dataSource"}},
	{"org.springframework.jdbc.core.JdbcTemplate", []string{"jdbcTemplate"}},
	{"org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate", []string{"namedParameterJdbcTemplate"}},
	{"org.springframework.jdbc.core.simple.JdbcClient", []string{"jdbcClient"}},
	{"org.springframework.transaction.support.TransactionTemplate", []string{"transactionTemplate"}},
	{"org.springframework.orm.jpa.JpaVendorAdapter", []string{"jpaVendorAdapter"}},
}

// JpaTransactionManagerFacts returns, for a manager built by
// NewJpaTransactionManager, the settings txjpa/jpa-wiring records from
// the JpaTransactionManager bean, and nil for any other manager.
func JpaTransactionManagerFacts(m *tx.Manager) []JpaFact {
	rm, ok := m.Resources().(*jpaResourceManager)
	if !ok {
		return nil
	}
	facts := []JpaFact{{"transaction-manager-class", "org.springframework.orm.jpa.JpaTransactionManager"}}
	for _, b := range JpaBeans {
		names := make([]any, len(b.Names))
		for i, n := range b.Names {
			names[i] = n
		}
		facts = append(facts, JpaFact{"beans " + b.Type, java.ArraysAsList(names)})
	}
	return append(facts,
		JpaFact{"transactionManager factory method", "transactionManager"},
		// BeanDefinition.getResolvableType of the factory-method bean
		// before its type is resolved.
		JpaFact{"transactionManager factory bean class", "?"},
		JpaFact{"data source is the DataSource bean", true},
		JpaFact{"nested transactions allowed", m.IsNestedTransactionAllowed()},
		JpaFact{"jpa dialect", "org.springframework.orm.jpa.vendor.HibernateJpaDialect"},
		JpaFact{"validate existing transaction", false},
		JpaFact{"global rollback on participation failure", true},
		JpaFact{"fail early on global rollback only", false},
		JpaFact{"rollback on commit failure", m.IsRollbackOnCommitFailure()},
		JpaFact{"default timeout", m.GetDefaultTimeout()},
		// SYNCHRONIZATION_ALWAYS.
		JpaFact{"transaction synchronization", int32(0)},
		JpaFact{"open-in-view", strconv.FormatBool(rm.openInView)},
	)
}
