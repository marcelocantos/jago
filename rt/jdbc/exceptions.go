// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// SQLException is java.sql.SQLException, a checked exception.
type SQLException struct {
	java.Exception
	sqlState   string
	vendorCode int32
	next       SQLThrowable
}

// SQLThrowable is the Go type of an expression whose static type is
// java.sql.SQLException or a subclass without accessors of its own:
// the throwable with SQLException's accessors.
type SQLThrowable interface {
	java.Throwable
	As_SQLException() *SQLException
	GetSQLState() string
	GetErrorCode() int32
	GetNextException() SQLThrowable
	SetNextException(next SQLThrowable)
}

// BatchUpdateThrowable is the Go type of an expression whose static
// type is java.sql.BatchUpdateException.
type BatchUpdateThrowable interface {
	SQLThrowable
	As_BatchUpdateException() *BatchUpdateException
	GetUpdateCounts() []int32
}

// AggregatedBatchUpdateThrowable is the Go type of an expression whose
// static type is AggregatedBatchUpdateException.
type AggregatedBatchUpdateThrowable interface {
	BatchUpdateThrowable
	As_AggregatedBatchUpdateException() *AggregatedBatchUpdateException
	GetSuccessfulUpdateCounts() [][]int32
	GetOriginalException() BatchUpdateThrowable
}

var sqlExceptionClass = java.JDKClass("java.sql.SQLException")

func (e *SQLException) As_SQLException() *SQLException { return e }
func (e *SQLException) Class_() *java.Class            { return sqlExceptionClass }

// GetSQLState is getSQLState; java.NullString when there is none.
func (e *SQLException) GetSQLState() string {
	if e.sqlState == "" {
		return java.NullString
	}
	return e.sqlState
}

// InitState is SQLException(String reason, String SQLState).
func (e *SQLException) InitState(reason, sqlState string) {
	e.InitM(reason)
	if sqlState != java.NullString {
		e.sqlState = sqlState
	}
}

// InitStateCause is SQLException(String reason, String SQLState,
// Throwable cause).
func (e *SQLException) InitStateCause(reason, sqlState string, cause java.Throwable) {
	e.InitMC(reason, cause)
	if sqlState != java.NullString {
		e.sqlState = sqlState
	}
}

// InitStateCode is SQLException(String reason, String SQLState, int
// vendorCode).
func (e *SQLException) InitStateCode(reason, sqlState string, vendorCode int32) {
	e.InitState(reason, sqlState)
	e.vendorCode = vendorCode
}

// GetErrorCode is getErrorCode: the vendor code, which pgjdbc never
// sets, so it is zero unless the application made the exception with
// one.
func (e *SQLException) GetErrorCode() int32 { return e.vendorCode }

// GetNextException is getNextException.
func (e *SQLException) GetNextException() SQLThrowable { return e.next }

// SetNextException is setNextException.
func (e *SQLException) SetNextException(next SQLThrowable) { e.next = next }

// NewSQLException is new SQLException(reason).
func NewSQLException(reason string) *SQLException {
	return java.New1((*SQLException).InitM, reason)
}

// NewSQLExceptionState is new SQLException(reason, sqlState).
func NewSQLExceptionState(reason, sqlState string) *SQLException {
	return java.New2((*SQLException).InitState, reason, sqlState)
}

// NewSQLExceptionStateCode is new SQLException(reason, sqlState,
// vendorCode).
func NewSQLExceptionStateCode(reason, sqlState string, vendorCode int32) *SQLException {
	e := &SQLException{}
	e.SetSelf(e)
	e.InitStateCode(reason, sqlState, vendorCode)
	return e
}

// PSQLException is org.postgresql.util.PSQLException: what pgjdbc
// throws for a server error or a driver-detected problem.
type PSQLException struct{ SQLException }

var psqlExceptionClass = java.JDKClass("org.postgresql.util.PSQLException")

func (e *PSQLException) As_PSQLException() *PSQLException { return e }
func (e *PSQLException) Class_() *java.Class              { return psqlExceptionClass }

// BatchUpdateException is java.sql.BatchUpdateException.
type BatchUpdateException struct {
	SQLException
	counts []int32
}

var batchUpdateExceptionClass = java.JDKClass("java.sql.BatchUpdateException")

func (e *BatchUpdateException) As_BatchUpdateException() *BatchUpdateException { return e }
func (e *BatchUpdateException) Class_() *java.Class                            { return batchUpdateExceptionClass }

// GetUpdateCounts is getUpdateCounts.
func (e *BatchUpdateException) GetUpdateCounts() []int32 { return e.counts }

// AggregatedBatchUpdateException is Spring's exception of that name
// (org.springframework.jdbc.core): the BatchUpdateException of a batch
// that failed after earlier batches of the same call succeeded,
// carrying their update counts. Fixture:
// jdbc/review-batch-failure-tx-and-autocommit.
type AggregatedBatchUpdateException struct {
	BatchUpdateException
	successful [][]int32
	original   BatchUpdateThrowable
}

var aggregatedBatchUpdateExceptionClass = java.JDKClass("org.springframework.jdbc.core.AggregatedBatchUpdateException")

func (e *AggregatedBatchUpdateException) As_AggregatedBatchUpdateException() *AggregatedBatchUpdateException {
	return e
}
func (e *AggregatedBatchUpdateException) Class_() *java.Class {
	return aggregatedBatchUpdateExceptionClass
}

// GetSuccessfulUpdateCounts is getSuccessfulUpdateCounts.
func (e *AggregatedBatchUpdateException) GetSuccessfulUpdateCounts() [][]int32 { return e.successful }

// GetOriginalException is getOriginalException.
func (e *AggregatedBatchUpdateException) GetOriginalException() BatchUpdateThrowable {
	return e.original
}

// newAggregatedBatchUpdateException is new
// AggregatedBatchUpdateException(successfulUpdateCounts, original).
func newAggregatedBatchUpdateException(successful [][]int32, original BatchUpdateThrowable) *AggregatedBatchUpdateException {
	base := original.As_BatchUpdateException()
	e := &AggregatedBatchUpdateException{successful: successful, original: original}
	e.counts = base.counts
	e.sqlState = base.sqlState
	e.next = base.next
	e.SetSelf(e)
	if cause := original.GetCause(); cause != nil {
		e.InitMC(original.GetMessage(), cause)
	} else {
		e.InitM(original.GetMessage())
	}
	return e
}

// SQLTransientException and SQLTransientConnectionException are what
// the pool throws when no connection becomes available.
type SQLTransientException struct{ SQLException }

var sqlTransientExceptionClass = java.JDKClass("java.sql.SQLTransientException")

func (e *SQLTransientException) As_SQLTransientException() *SQLTransientException { return e }
func (e *SQLTransientException) Class_() *java.Class                              { return sqlTransientExceptionClass }

type SQLTransientConnectionException struct{ SQLTransientException }

var sqlTransientConnectionExceptionClass = java.JDKClass("java.sql.SQLTransientConnectionException")

func (e *SQLTransientConnectionException) As_SQLTransientConnectionException() *SQLTransientConnectionException {
	return e
}
func (e *SQLTransientConnectionException) Class_() *java.Class {
	return sqlTransientConnectionExceptionClass
}

// SQLFeatureNotSupportedException is thrown by a JDBC method this
// pack does not implement, as a driver would for one it lacks.
type SQLNonTransientException struct{ SQLException }

var sqlNonTransientExceptionClass = java.JDKClass("java.sql.SQLNonTransientException")

func (e *SQLNonTransientException) As_SQLNonTransientException() *SQLNonTransientException { return e }
func (e *SQLNonTransientException) Class_() *java.Class                                    { return sqlNonTransientExceptionClass }

type SQLFeatureNotSupportedException struct{ SQLNonTransientException }

var sqlFeatureNotSupportedExceptionClass = java.JDKClass("java.sql.SQLFeatureNotSupportedException")

func (e *SQLFeatureNotSupportedException) As_SQLFeatureNotSupportedException() *SQLFeatureNotSupportedException {
	return e
}
func (e *SQLFeatureNotSupportedException) Class_() *java.Class {
	return sqlFeatureNotSupportedExceptionClass
}

// foreignException stands for an exception of a class this pack has no
// Go type for (a cause inside the driver or the pool). Only its class
// name, message and cause are observable.
type foreignException struct {
	java.RuntimeException
	class *java.Class
}

func (e *foreignException) Class_() *java.Class {
	if e == nil || e.class == nil {
		return java.JDKClass("java.lang.RuntimeException")
	}
	return e.class
}

// javaError converts a wire-level SQL error to the Java throwable.
func javaError(e *pgwire.SQLError) java.Throwable {
	if e == nil {
		return nil
	}
	var cause java.Throwable
	if e.Cause != nil {
		cause = javaError(e.Cause)
	}
	init := func(t interface {
		InitM(string)
		InitMC(string, java.Throwable)
	}) {
		if cause != nil {
			t.InitMC(e.Message, cause)
		} else {
			t.InitM(e.Message)
		}
	}
	state := e.SQLState
	var out SQLThrowable
	switch e.Class {
	case pgwire.ClassPSQLException:
		x := &PSQLException{}
		x.SetSelf(x)
		init(x)
		out = x
	case pgwire.ClassBatchUpdateException:
		x := &BatchUpdateException{counts: e.UpdateCounts}
		x.SetSelf(x)
		init(x)
		out = x
	case pgwire.ClassTransientConnection:
		x := &SQLTransientConnectionException{}
		x.SetSelf(x)
		init(x)
		out = x
	case pgwire.ClassSQLFeatureNotSupported:
		x := &SQLFeatureNotSupportedException{}
		x.SetSelf(x)
		init(x)
		out = x
	case pgwire.ClassSQLException:
		x := &SQLException{}
		x.SetSelf(x)
		init(x)
		out = x
	case pgwire.ClassNumberFormatException:
		return java.NewNumberFormatException(e.Message)
	case "java.io.IOException":
		if cause != nil {
			return java.New2((*java.IOException).InitMC, e.Message, cause)
		}
		return java.New1((*java.IOException).InitM, e.Message)
	default:
		x := &foreignException{class: java.JDKClass(e.Class)}
		x.SetSelf(x)
		init(x)
		return x
	}
	sq := out.As_SQLException()
	sq.sqlState = state
	if e.Next != nil {
		if e.Next == e.Cause {
			sq.next, _ = cause.(SQLThrowable)
		} else if next, ok := javaError(e.Next).(SQLThrowable); ok {
			sq.next = next
		}
	}
	return out
}

// throwSQL panics with the Java form of a wire-level error.
func throwSQL(e *pgwire.SQLError) {
	panic(java.Throw(javaError(e), ""))
}

// psql panics with a driver-raised PSQLException.
func psql(message, state string) {
	throwSQL(pgwire.PSQL(message, state))
}

// Spring's JDBC exceptions (org.springframework.jdbc).

// BadSqlGrammarException: SQL the database rejected as invalid.
type BadSqlGrammarException struct {
	dao.InvalidDataAccessResourceUsageException
	sql string
}

var badSqlGrammarExceptionClass = java.JDKClass("org.springframework.jdbc.BadSqlGrammarException")

func (e *BadSqlGrammarException) As_BadSqlGrammarException() *BadSqlGrammarException { return e }
func (e *BadSqlGrammarException) Class_() *java.Class                                { return badSqlGrammarExceptionClass }

// InitTask is BadSqlGrammarException(String task, String sql,
// SQLException ex).
func (e *BadSqlGrammarException) InitTask(task, sql string, ex SQLThrowable) {
	e.InitMC(task+"; bad SQL grammar ["+sql+"]", ex)
	e.sql = sql
}

// GetSql is getSql.
func (e *BadSqlGrammarException) GetSql() string { return e.sql }

// GetSQLException is getSQLException: the cause.
func (e *BadSqlGrammarException) GetSQLException() SQLThrowable {
	sq, _ := e.GetCause().(SQLThrowable)
	return sq
}

// BadSqlGrammarThrowable is the Go type of an expression whose static
// type is BadSqlGrammarException.
type BadSqlGrammarThrowable interface {
	tx.NestedThrowable
	As_BadSqlGrammarException() *BadSqlGrammarException
	GetSql() string
	GetSQLException() SQLThrowable
}

// NewBadSqlGrammarException is new BadSqlGrammarException(task, sql,
// ex).
func NewBadSqlGrammarException(task, sql string, ex SQLThrowable) *BadSqlGrammarException {
	e := &BadSqlGrammarException{}
	e.SetSelf(e)
	e.InitTask(task, sql, ex)
	return e
}

// UncategorizedSQLException: an SQLException Spring could not classify.
type UncategorizedSQLException struct {
	dao.UncategorizedDataAccessException
	sql string
}

var uncategorizedSQLExceptionClass = java.JDKClass("org.springframework.jdbc.UncategorizedSQLException")

func (e *UncategorizedSQLException) As_UncategorizedSQLException() *UncategorizedSQLException {
	return e
}
func (e *UncategorizedSQLException) Class_() *java.Class { return uncategorizedSQLExceptionClass }

// GetSql is getSql; java.NullString when there was no statement.
func (e *UncategorizedSQLException) GetSql() string { return e.sql }

// GetSQLException is getSQLException: the cause.
func (e *UncategorizedSQLException) GetSQLException() SQLThrowable {
	sq, _ := e.GetCause().(SQLThrowable)
	return sq
}

// UncategorizedSQLThrowable is the Go type of an expression whose
// static type is UncategorizedSQLException.
type UncategorizedSQLThrowable interface {
	tx.NestedThrowable
	As_UncategorizedSQLException() *UncategorizedSQLException
	GetSql() string
	GetSQLException() SQLThrowable
}

// InitTask is UncategorizedSQLException(String task, String sql,
// SQLException ex); sql may be java.NullString.
func (e *UncategorizedSQLException) InitTask(task, sql string, ex SQLThrowable) {
	e.InitMC(uncategorizedMessage(task, sql, ex), ex)
	e.sql = sql
}

// NewUncategorizedSQLException is new UncategorizedSQLException(task,
// sql, ex).
func NewUncategorizedSQLException(task, sql string, ex SQLThrowable) *UncategorizedSQLException {
	e := &UncategorizedSQLException{}
	e.SetSelf(e)
	e.InitTask(task, sql, ex)
	return e
}

// uncategorizedMessage is the message UncategorizedSQLException builds.
func uncategorizedMessage(task, sql string, ex java.Throwable) string {
	message := task + "; uncategorized SQLException"
	if sql != java.NullString {
		message += " for SQL [" + sql + "]"
	}
	state, code := "null", int32(0)
	if sq, ok := ex.(SQLThrowable); ok {
		if sq.As_SQLException().sqlState != "" {
			state = sq.As_SQLException().sqlState
		}
		code = sq.GetErrorCode()
	}
	return message + "; SQL state [" + state + "]; error code [" + java.IntToString(code) + "]; " + nullText(ex.GetMessage())
}

// CannotGetJdbcConnectionException: no connection could be obtained.
type CannotGetJdbcConnectionException struct {
	dao.DataAccessResourceFailureException
}

var cannotGetJdbcConnectionExceptionClass = java.JDKClass("org.springframework.jdbc.CannotGetJdbcConnectionException")

func (e *CannotGetJdbcConnectionException) As_CannotGetJdbcConnectionException() *CannotGetJdbcConnectionException {
	return e
}
func (e *CannotGetJdbcConnectionException) Class_() *java.Class {
	return cannotGetJdbcConnectionExceptionClass
}

// InitSQLException is CannotGetJdbcConnectionException(String msg,
// SQLException ex); ex may be nil.
func (e *CannotGetJdbcConnectionException) InitSQLException(message string, ex SQLThrowable) {
	if ex == nil {
		e.InitM(message)
		return
	}
	e.InitMC(message, ex)
}

// NewCannotGetJdbcConnectionException is new
// CannotGetJdbcConnectionException(msg, ex).
func NewCannotGetJdbcConnectionException(message string, ex SQLThrowable) *CannotGetJdbcConnectionException {
	e := &CannotGetJdbcConnectionException{}
	e.SetSelf(e)
	e.InitSQLException(message, ex)
	return e
}

// IncorrectResultSetColumnCountException: a single-column query that
// returned another number of columns.
type IncorrectResultSetColumnCountException struct {
	dao.DataRetrievalFailureException
	expected, actual int32
}

var incorrectResultSetColumnCountExceptionClass = java.JDKClass("org.springframework.jdbc.IncorrectResultSetColumnCountException")

func (e *IncorrectResultSetColumnCountException) As_IncorrectResultSetColumnCountException() *IncorrectResultSetColumnCountException {
	return e
}
func (e *IncorrectResultSetColumnCountException) Class_() *java.Class {
	return incorrectResultSetColumnCountExceptionClass
}

// InitCounts is IncorrectResultSetColumnCountException(int
// expectedCount, int actualCount).
func (e *IncorrectResultSetColumnCountException) InitCounts(expected, actual int32) {
	e.InitM("Incorrect column count: expected " + java.IntToString(expected) + ", actual " + java.IntToString(actual))
	e.expected, e.actual = expected, actual
}

// GetExpectedCount is getExpectedCount.
func (e *IncorrectResultSetColumnCountException) GetExpectedCount() int32 { return e.expected }

// GetActualCount is getActualCount.
func (e *IncorrectResultSetColumnCountException) GetActualCount() int32 { return e.actual }

// IncorrectResultSetColumnCountThrowable is the Go type of an
// expression whose static type is
// IncorrectResultSetColumnCountException.
type IncorrectResultSetColumnCountThrowable interface {
	tx.NestedThrowable
	As_IncorrectResultSetColumnCountException() *IncorrectResultSetColumnCountException
	GetExpectedCount() int32
	GetActualCount() int32
}

// InvalidResultSetAccessException: a ResultSet used in an invalid way.
type InvalidResultSetAccessException struct {
	dao.InvalidDataAccessResourceUsageException
}

var invalidResultSetAccessExceptionClass = java.JDKClass("org.springframework.jdbc.InvalidResultSetAccessException")

func (e *InvalidResultSetAccessException) As_InvalidResultSetAccessException() *InvalidResultSetAccessException {
	return e
}
func (e *InvalidResultSetAccessException) Class_() *java.Class {
	return invalidResultSetAccessExceptionClass
}

// translate is the SQLExceptionTranslator a JdbcTemplate uses when no
// sql-error-codes.xml is supplied: SQLExceptionSubclassTranslator,
// falling back to SQLStateSQLExceptionTranslator, and
// UncategorizedSQLException when neither classifies the error. sql is
// java.NullString when there is no statement text.
func translate(task, sql string, ex java.Throwable) java.Throwable {
	if t := translateOrNil(task, sql, ex); t != nil {
		return t
	}
	message := uncategorizedMessage(task, sql, ex)
	e := dao.NewCause[UncategorizedSQLException](message, ex)
	e.sql = sql
	return e
}

func nullText(s string) string {
	if s == java.NullString {
		return "null"
	}
	return s
}

func buildMessage(task, sql string, ex java.Throwable) string {
	m := task + "; "
	if sql != java.NullString {
		m += "SQL [" + sql + "]; "
	}
	return m + nullText(ex.GetMessage())
}

func badGrammar(task, sql string, ex java.Throwable) java.Throwable {
	if sql == java.NullString {
		sql = ""
	}
	e := dao.NewCause[BadSqlGrammarException](task+"; bad SQL grammar ["+sql+"]", ex)
	e.sql = sql
	return e
}

func translateOrNil(task, sql string, ex java.Throwable) java.Throwable {
	sqlEx, ok := ex.(SQLThrowable)
	if !ok {
		return nil
	}
	// SQLExceptionSubclassTranslator.
	sub := sqlEx
	if _, batch := sub.(interface {
		As_BatchUpdateException() *BatchUpdateException
	}); batch && sub.As_SQLException().next != nil {
		sub = sub.As_SQLException().next
	}
	switch sub.(type) {
	case interface {
		As_SQLTransientConnectionException() *SQLTransientConnectionException
	}:
		return dao.NewCause[dao.TransientDataAccessResourceException](buildMessage(task, sql, sub), ex)
	case interface {
		As_SQLFeatureNotSupportedException() *SQLFeatureNotSupportedException
	}:
		return dao.NewCause[dao.InvalidDataAccessApiUsageException](buildMessage(task, sql, sub), ex)
	}

	// SQLStateSQLExceptionTranslator.
	stateEx := sqlEx
	var state string
	if _, batch := stateEx.(interface {
		As_BatchUpdateException() *BatchUpdateException
	}); batch {
		if next := stateEx.As_SQLException().next; next != nil && next.As_SQLException().sqlState != "" {
			stateEx = next
		}
		state = stateEx.As_SQLException().sqlState
	} else {
		state = stateEx.As_SQLException().sqlState
		if state == "" {
			if next := stateEx.As_SQLException().next; next != nil {
				state = next.As_SQLException().sqlState
			}
		}
	}
	if len(state) >= 2 {
		switch state[:2] {
		case "07", "21", "2A", "37", "42", "65":
			return badGrammar(task, sql, ex)
		case "01", "02", "22", "23", "27", "44":
			if state == "23505" {
				return dao.NewCause[dao.DuplicateKeyException](buildMessage(task, sql, stateEx), ex)
			}
			return dao.NewCause[dao.DataIntegrityViolationException](buildMessage(task, sql, stateEx), ex)
		case "40", "61":
			if state == "40001" {
				return dao.NewCause[dao.CannotAcquireLockException](buildMessage(task, sql, stateEx), ex)
			}
			return dao.NewCause[dao.PessimisticLockingFailureException](buildMessage(task, sql, stateEx), ex)
		case "08", "53", "54", "57", "58":
			if state == "57014" {
				return dao.NewCause[dao.QueryTimeoutException](buildMessage(task, sql, stateEx), ex)
			}
			return dao.NewCause[dao.DataAccessResourceFailureException](buildMessage(task, sql, stateEx), ex)
		case "JW", "JZ", "S1":
			return dao.NewCause[dao.TransientDataAccessResourceException](buildMessage(task, sql, stateEx), ex)
		}
	}
	return nil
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

// asSQLException returns the thrown value as an SQLException, or nil
// when it is something else.
func asSQLException(thrown any) SQLThrowable {
	sq, _ := java.Caught(thrown).(SQLThrowable)
	return sq
}

func throwJava(t java.Throwable) { panic(java.Throw(t, "")) }

func illegalArgument(message string) { throwJava(java.NewIllegalArgumentException(message)) }

func illegalState(message string) { throwJava(java.NewIllegalStateException(message)) }

func invalidAPIUsage(message string) {
	throwJava(dao.New[dao.InvalidDataAccessApiUsageException](message))
}

var _ = tx.TimeoutDefault
