// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// RowMapper is org.springframework.jdbc.core.RowMapper. It is a Go
// interface, not a func type, because Spring and applications have
// classes that are row mappers and are extended (BeanPropertyRowMapper):
// an application class that implements or inherits MapRow is one. A
// func is one through RowMapperFunc. The method takes the logical
// thread first, so that a callback can use thread-bound state.
type RowMapper interface {
	MapRow(th *java.Thread, rs *ResultSet, rowNum int32) any
}

// RowMapperFunc adapts a func (a Java lambda) to RowMapper.
type RowMapperFunc func(th *java.Thread, rs *ResultSet, rowNum int32) any

// MapRow is mapRow.
func (f RowMapperFunc) MapRow(th *java.Thread, rs *ResultSet, rowNum int32) any {
	return f(th, rs, rowNum)
}

// ResultSetExtractor is
// org.springframework.jdbc.core.ResultSetExtractor: an interface for
// the reason RowMapper is one (OneToManyResultSetExtractor is extended
// by application classes).
type ResultSetExtractor interface {
	ExtractData(th *java.Thread, rs *ResultSet) any
}

// ResultSetExtractorFunc adapts a func (a Java lambda) to
// ResultSetExtractor.
type ResultSetExtractorFunc func(th *java.Thread, rs *ResultSet) any

// ExtractData is extractData.
func (f ResultSetExtractorFunc) ExtractData(th *java.Thread, rs *ResultSet) any { return f(th, rs) }

// The other callback interfaces of Spring JDBC, as Go functions. Each
// takes the logical thread first (a JdbcTemplate call inside a
// callback joins the same transaction).
type (
	// RowCallbackHandler is RowCallbackHandler.processRow.
	RowCallbackHandler = func(th *java.Thread, rs *ResultSet)
	// PreparedStatementSetter is PreparedStatementSetter.setValues.
	PreparedStatementSetter = func(th *java.Thread, ps *PreparedStatement)
	// PreparedStatementCreator is
	// PreparedStatementCreator.createPreparedStatement.
	PreparedStatementCreator = func(th *java.Thread, con *Connection) *PreparedStatement
	// PreparedStatementCallback is
	// PreparedStatementCallback.doInPreparedStatement.
	PreparedStatementCallback = func(th *java.Thread, ps *PreparedStatement) any
	// StatementCallback is StatementCallback.doInStatement.
	StatementCallback = func(th *java.Thread, st *Statement) any
	// ConnectionCallback is ConnectionCallback.doInConnection.
	ConnectionCallback = func(th *java.Thread, con *Connection) any
	// ParameterizedPreparedStatementSetter is
	// ParameterizedPreparedStatementSetter.setValues.
	ParameterizedPreparedStatementSetter = func(th *java.Thread, ps *PreparedStatement, argument any)
)

// BatchPreparedStatementSetter is Spring's interface of that name,
// which an application class implements.
type BatchPreparedStatementSetter interface {
	SetValues(th *java.Thread, ps *PreparedStatement, i int32)
	GetBatchSize() int32
}

// Template is Spring's JdbcTemplate.
type Template struct {
	java.Object
	ds *DataSource
	// Statement settings, -1 when not set (JdbcTemplate's defaults).
	fetchSize    int32
	maxRows      int32
	queryTimeout int32
}

var templateClass = java.JDKClass("org.springframework.jdbc.core.JdbcTemplate")

func (t *Template) Class_() *java.Class { return templateClass }

// NewTemplate is new JdbcTemplate(dataSource).
func NewTemplate(ds *DataSource) *Template {
	t := &Template{ds: ds, fetchSize: -1, maxRows: -1, queryTimeout: -1}
	t.SetSelf(t)
	return t
}

// SetFetchSize, SetMaxRows and SetQueryTimeout are the setters of
// those names: applied to every statement the template creates.
func (t *Template) SetFetchSize(rows int32)       { t.fetchSize = rows }
func (t *Template) GetFetchSize() int32           { return t.fetchSize }
func (t *Template) SetMaxRows(rows int32)         { t.maxRows = rows }
func (t *Template) GetMaxRows() int32             { return t.maxRows }
func (t *Template) SetQueryTimeout(seconds int32) { t.queryTimeout = seconds }
func (t *Template) GetQueryTimeout() int32        { return t.queryTimeout }

// templateKeys is what the pack knows below spring.jdbc.
var templateKeys = &keyTable{
	prefix: "spring.jdbc",
	implemented: []string{"template.fetch-size", "template.max-rows", "template.query-timeout",
		// Accepted only with the value that is the pack's behaviour.
		"template.ignore-warnings", "template.skip-results-processing", "template.skip-undeclared-results",
		"template.results-map-case-insensitive"},
}

// NewTemplateFromEnv builds the JdbcTemplate bean Spring Boot
// configures (JdbcTemplateConfiguration): spring.jdbc.template.fetch-size,
// max-rows and query-timeout become the template's statement
// settings. The settings about SQL warnings and stored procedure
// results are accepted only at their defaults; any other key under
// spring.jdbc is an error naming it.
func NewTemplateFromEnv(ds *DataSource, env Properties) (*Template, error) {
	conf, err := templateKeys.bind(env)
	if err != nil {
		return nil, err
	}
	t := NewTemplate(ds)
	if n, ok, err := conf.integer("template.fetch-size"); err != nil {
		return nil, err
	} else if ok {
		t.fetchSize = int32(n)
	}
	if n, ok, err := conf.integer("template.max-rows"); err != nil {
		return nil, err
	} else if ok {
		t.maxRows = int32(n)
	}
	if v, ok := conf.get("template.query-timeout"); ok && strings.TrimSpace(v) != "" {
		secs, err := springSeconds(v)
		if err != nil {
			return nil, err
		}
		t.queryTimeout = secs
	}
	for key, def := range map[string]bool{"template.ignore-warnings": true, "template.skip-results-processing": false,
		"template.skip-undeclared-results": false, "template.results-map-case-insensitive": false} {
		if on, err := conf.boolean(key, def); err != nil {
			return nil, err
		} else if on != def {
			return nil, fmtError("spring.jdbc.%s=%t is not supported", key, on)
		}
	}
	return t, nil
}

// GetDataSource is getDataSource.
func (t *Template) GetDataSource() *DataSource { return t.ds }

// applyStatementSettings is JdbcTemplate.applyStatementSettings: the
// template's fetch size and row limit, and as query timeout the time
// left of the transaction's timeout (DataSourceUtils.applyTimeout;
// past the deadline that raises TransactionTimedOutException) or else
// the template's own.
func (t *Template) applyStatementSettings(th *java.Thread, st *Statement) {
	if t.fetchSize != -1 {
		st.SetFetchSize(t.fetchSize)
	}
	if t.maxRows != -1 {
		st.SetMaxRows(t.maxRows)
	}
	if holder := holderOf(th, t.ds); holder != nil && holder.deadline != nil {
		st.SetQueryTimeout(holder.timeToLiveSeconds(t.ds.zone))
	} else if t.queryTimeout >= 0 {
		st.SetQueryTimeout(t.queryTimeout)
	}
}

// withConnection is the frame of JdbcTemplate.execute: a connection
// from DataSourceUtils, released afterwards, with any SQLException
// translated under the given task name. sql reports the statement text
// for the message; it is asked after the action ran.
func (t *Template) withConnection(th *java.Thread, task string, sql func() string, action func(con *Connection) any) any {
	con := getConnection(th, t.ds)
	var result any
	thrown := catch(func() { result = action(con) })
	releaseConnection(th, con, t.ds)
	if thrown != nil {
		if sq := asSQLException(thrown); sq != nil {
			throwJava(translate(task, sql(), sq))
		}
		panic(thrown)
	}
	return result
}

func constant(s string) func() string { return func() string { return s } }

// statement runs a StatementCallback-style action.
func (t *Template) statement(th *java.Thread, sql func() string, action func(st *Statement) any) any {
	return t.withConnection(th, "StatementCallback", sql, func(con *Connection) any {
		st := con.CreateStatement()
		defer st.Close()
		t.applyStatementSettings(th, st)
		return action(st)
	})
}

// prepared runs a PreparedStatementCallback-style action on the
// statement a creator makes. sql is java.NullString when the creator
// does not expose its text.
func (t *Template) prepared(th *java.Thread, sql string, psc func(con *Connection) *PreparedStatement, action func(ps *PreparedStatement) any) any {
	return t.withConnection(th, "PreparedStatementCallback", constant(sql), func(con *Connection) any {
		ps := psc(con)
		defer ps.Close()
		t.applyStatementSettings(th, &ps.Statement)
		return action(ps)
	})
}

func simpleCreator(sql string) func(con *Connection) *PreparedStatement {
	if sql == java.NullString {
		illegalArgument("SQL must not be null")
	}
	return func(con *Connection) *PreparedStatement { return con.PrepareStatement(sql) }
}

// argSetter is ArgumentPreparedStatementSetter.
func argSetter(args []any) func(ps *PreparedStatement) {
	return func(ps *PreparedStatement) {
		for i, arg := range args {
			setParameterValue(ps, int32(i+1), TypeUnknown, arg)
		}
	}
}

// argTypeSetter is ArgumentTypePreparedStatementSetter.
func argTypeSetter(args []any, types []int32) func(ps *PreparedStatement) {
	if (args != nil && types == nil) || (args == nil && types != nil) || len(args) != len(types) {
		invalidAPIUsage("args and argTypes parameters must match")
	}
	return func(ps *PreparedStatement) {
		for i, arg := range args {
			if c, ok := arg.(java.Collection); ok && types[i] != TypesArray {
				_ = c
				throwJava(java.NewUnsupportedOperationException("rt/jdbc: a collection argument with an explicit SQL type is not implemented"))
			}
			setParameterValue(ps, int32(i+1), types[i], arg)
		}
	}
}

func userSetter(th *java.Thread, pss PreparedStatementSetter) func(ps *PreparedStatement) {
	if pss == nil {
		return func(*PreparedStatement) {}
	}
	return func(ps *PreparedStatement) { pss(th, ps) }
}

func userCreator(th *java.Thread, psc PreparedStatementCreator) func(con *Connection) *PreparedStatement {
	if psc == nil {
		illegalArgument("PreparedStatementCreator must not be null")
	}
	return func(con *Connection) *PreparedStatement { return psc(th, con) }
}

// Execute is execute(sql).
func (t *Template) Execute(th *java.Thread, sql string) {
	if sql == java.NullString {
		illegalArgument("SQL must not be null")
	}
	t.statement(th, constant(sql), func(st *Statement) any {
		st.Execute(sql)
		return nil
	})
}

// ExecuteCallback is execute(sql, PreparedStatementCallback).
func (t *Template) ExecuteCallback(th *java.Thread, sql string, action PreparedStatementCallback) any {
	return t.prepared(th, sql, simpleCreator(sql), func(ps *PreparedStatement) any { return action(th, ps) })
}

// ExecuteCreatorCallback is execute(PreparedStatementCreator,
// PreparedStatementCallback).
func (t *Template) ExecuteCreatorCallback(th *java.Thread, psc PreparedStatementCreator, action PreparedStatementCallback) any {
	return t.prepared(th, java.NullString, userCreator(th, psc), func(ps *PreparedStatement) any { return action(th, ps) })
}

// ExecuteStatementCallback is execute(StatementCallback).
func (t *Template) ExecuteStatementCallback(th *java.Thread, action StatementCallback) any {
	return t.statement(th, constant(java.NullString), func(st *Statement) any { return action(th, st) })
}

// ExecuteConnectionCallback is execute(ConnectionCallback).
func (t *Template) ExecuteConnectionCallback(th *java.Thread, action ConnectionCallback) any {
	return t.withConnection(th, "ConnectionCallback", constant(java.NullString), func(con *Connection) any {
		// JdbcTemplate.createConnectionProxy: the callback's connection
		// ignores close and applies the template's statement settings
		// to every statement it creates.
		proxy := *con
		proxy.suppressClose = true
		proxy.onStatement = func(st *Statement) { t.applyStatementSettings(th, st) }
		proxy.SetSelf(&proxy)
		return action(th, &proxy)
	})
}

// Update is update(sql): a static statement.
func (t *Template) Update(th *java.Thread, sql string) int32 {
	if sql == java.NullString {
		illegalArgument("SQL must not be null")
	}
	return t.statement(th, constant(sql), func(st *Statement) any { return st.ExecuteUpdate(sql) }).(int32)
}

func (t *Template) update(th *java.Thread, sql string, psc func(*Connection) *PreparedStatement, set func(*PreparedStatement)) int32 {
	return t.prepared(th, sql, psc, func(ps *PreparedStatement) any {
		set(ps)
		return ps.ExecuteUpdate()
	}).(int32)
}

// UpdateArgs is update(sql, Object... args).
func (t *Template) UpdateArgs(th *java.Thread, sql string, args []any) int32 {
	return t.update(th, sql, simpleCreator(sql), argSetter(args))
}

// UpdateArgTypes is update(sql, Object[] args, int[] argTypes).
func (t *Template) UpdateArgTypes(th *java.Thread, sql string, args []any, argTypes []int32) int32 {
	return t.update(th, sql, simpleCreator(sql), argTypeSetter(args, argTypes))
}

// UpdateSetter is update(sql, PreparedStatementSetter).
func (t *Template) UpdateSetter(th *java.Thread, sql string, pss PreparedStatementSetter) int32 {
	return t.update(th, sql, simpleCreator(sql), userSetter(th, pss))
}

// UpdateCreator is update(PreparedStatementCreator).
func (t *Template) UpdateCreator(th *java.Thread, psc PreparedStatementCreator) int32 {
	return t.update(th, java.NullString, userCreator(th, psc), func(*PreparedStatement) {})
}

// UpdateCreatorKeys is update(PreparedStatementCreator, KeyHolder).
func (t *Template) UpdateCreatorKeys(th *java.Thread, psc PreparedStatementCreator, keys *KeyHolder) int32 {
	if keys == nil {
		illegalArgument("KeyHolder must not be null")
	}
	return t.prepared(th, java.NullString, userCreator(th, psc), func(ps *PreparedStatement) any {
		return executeForKeys(ps, keys)
	}).(int32)
}

// executeForKeys runs an update and stores the generated keys.
func executeForKeys(ps *PreparedStatement, keys *KeyHolder) int32 {
	rows := ps.ExecuteUpdate()
	keys.list.Clear()
	rs := ps.GetGeneratedKeys()
	for rs.Next() {
		keys.list.Add(columnMap(rs))
	}
	return rows
}

// The query core: a static statement or a prepared one, handed to an
// extractor.

func (t *Template) queryStatic(th *java.Thread, sql string, extract func(rs *ResultSet) any) any {
	if sql == java.NullString {
		illegalArgument("SQL must not be null")
	}
	return t.statement(th, constant(sql), func(st *Statement) any { return extract(st.ExecuteQuery(sql)) })
}

func (t *Template) queryPrepared(th *java.Thread, sql string, psc func(*Connection) *PreparedStatement, set func(*PreparedStatement), extract func(rs *ResultSet) any) any {
	return t.prepared(th, sql, psc, func(ps *PreparedStatement) any {
		set(ps)
		return extract(ps.ExecuteQuery())
	})
}

// queryForStream is JdbcTemplate.queryForStream(PreparedStatementCreator,
// PreparedStatementSetter, RowMapper): the statement runs at once, and
// the connection, statement and result set stay open until the stream
// is closed (execute with closeResources false). Rows are mapped as
// the stream is consumed (ResultSetSpliterator), and an SQLException
// then is an InvalidResultSetAccessException, not a translated one. A
// stream that is never closed keeps its connection out of the pool.
// Fixture: jdbc/r2-jdbc-client-edges, jdbc/r3-client-stream.
func (t *Template) queryForStream(th *java.Thread, sql string, psc func(*Connection) *PreparedStatement, set func(*PreparedStatement), rm RowMapper) *java.Stream {
	if rm == nil {
		illegalArgument("RowMapper must not be null")
	}
	con := getConnection(th, t.ds)
	var ps *PreparedStatement
	var rs *ResultSet
	thrown := catch(func() {
		ps = psc(con)
		t.applyStatementSettings(th, &ps.Statement)
		set(ps)
		rs = ps.ExecuteQuery()
	})
	if thrown != nil {
		if ps != nil {
			catch(ps.Close)
		}
		releaseConnection(th, con, t.ds)
		if sq := asSQLException(thrown); sq != nil {
			throwJava(translate("PreparedStatementCallback", sql, sq))
		}
		panic(thrown)
	}
	end := &struct{}{}
	done, closed := false, false
	rowNum := int32(0)
	next := func() any {
		if done {
			return end
		}
		var row any
		more := false
		failed := catch(func() {
			if more = rs.Next(); more {
				row = rm.MapRow(th, rs, rowNum)
				rowNum++
			}
		})
		if failed != nil {
			if sq := asSQLException(failed); sq != nil {
				throwJava(dao.NewCause[InvalidResultSetAccessException](sq.GetMessage(), java.Throwable(sq)))
			}
			panic(failed)
		}
		if !more {
			done = true
			return end
		}
		return row
	}
	stream := java.StreamGenerate(next).TakeWhile(func(x any) bool { return x != end })
	return stream.OnClose(func() {
		// The JDK runs a stream's close action once.
		if closed {
			return
		}
		closed = true
		catch(rs.Close)
		catch(ps.Close)
		releaseConnection(th, con, t.ds)
	})
}

// rows is RowMapperResultSetExtractor.
func rows(th *java.Thread, rm RowMapper) func(rs *ResultSet) any {
	if rm == nil {
		illegalArgument("RowMapper must not be null")
	}
	return func(rs *ResultSet) any {
		out := java.NewArrayList()
		rowNum := int32(0)
		for rs.Next() {
			out.Add(rm.MapRow(th, rs, rowNum))
			rowNum++
		}
		return out
	}
}

func extractor(th *java.Thread, rse ResultSetExtractor) func(rs *ResultSet) any {
	if rse == nil {
		illegalArgument("ResultSetExtractor must not be null")
	}
	return func(rs *ResultSet) any { return rse.ExtractData(th, rs) }
}

func handler(th *java.Thread, rch RowCallbackHandler) func(rs *ResultSet) any {
	return func(rs *ResultSet) any {
		for rs.Next() {
			rch(th, rs)
		}
		return nil
	}
}

func asList(v any) java.List {
	l, _ := v.(java.List)
	return l
}

// Query is query(sql, RowMapper).
func (t *Template) Query(th *java.Thread, sql string, rm RowMapper) java.List {
	return asList(t.queryStatic(th, sql, rows(th, rm)))
}

// QueryArgs is query(sql, RowMapper, Object... args).
func (t *Template) QueryArgs(th *java.Thread, sql string, rm RowMapper, args []any) java.List {
	return asList(t.queryPrepared(th, sql, simpleCreator(sql), argSetter(args), rows(th, rm)))
}

// QueryArgTypes is query(sql, Object[] args, int[] argTypes, RowMapper).
func (t *Template) QueryArgTypes(th *java.Thread, sql string, args []any, argTypes []int32, rm RowMapper) java.List {
	return asList(t.queryPrepared(th, sql, simpleCreator(sql), argTypeSetter(args, argTypes), rows(th, rm)))
}

// QuerySetter is query(sql, PreparedStatementSetter, RowMapper).
func (t *Template) QuerySetter(th *java.Thread, sql string, pss PreparedStatementSetter, rm RowMapper) java.List {
	return asList(t.queryPrepared(th, sql, simpleCreator(sql), userSetter(th, pss), rows(th, rm)))
}

// QueryCreator is query(PreparedStatementCreator, RowMapper).
func (t *Template) QueryCreator(th *java.Thread, psc PreparedStatementCreator, rm RowMapper) java.List {
	return asList(t.queryPrepared(th, java.NullString, userCreator(th, psc), func(*PreparedStatement) {}, rows(th, rm)))
}

// QueryExtract is query(sql, ResultSetExtractor).
func (t *Template) QueryExtract(th *java.Thread, sql string, rse ResultSetExtractor) any {
	return t.queryStatic(th, sql, extractor(th, rse))
}

// QueryExtractArgs is query(sql, ResultSetExtractor, Object... args).
func (t *Template) QueryExtractArgs(th *java.Thread, sql string, rse ResultSetExtractor, args []any) any {
	return t.queryPrepared(th, sql, simpleCreator(sql), argSetter(args), extractor(th, rse))
}

// QueryExtractSetter is query(sql, PreparedStatementSetter,
// ResultSetExtractor).
func (t *Template) QueryExtractSetter(th *java.Thread, sql string, pss PreparedStatementSetter, rse ResultSetExtractor) any {
	return t.queryPrepared(th, sql, simpleCreator(sql), userSetter(th, pss), extractor(th, rse))
}

// QueryExtractCreator is query(PreparedStatementCreator,
// ResultSetExtractor).
func (t *Template) QueryExtractCreator(th *java.Thread, psc PreparedStatementCreator, rse ResultSetExtractor) any {
	return t.queryPrepared(th, java.NullString, userCreator(th, psc), func(*PreparedStatement) {}, extractor(th, rse))
}

// QueryHandle is query(sql, RowCallbackHandler).
func (t *Template) QueryHandle(th *java.Thread, sql string, rch RowCallbackHandler) {
	t.queryStatic(th, sql, handler(th, rch))
}

// QueryHandleArgs is query(sql, RowCallbackHandler, Object... args).
func (t *Template) QueryHandleArgs(th *java.Thread, sql string, rch RowCallbackHandler, args []any) {
	t.queryPrepared(th, sql, simpleCreator(sql), argSetter(args), handler(th, rch))
}

// QueryHandleSetter is query(sql, PreparedStatementSetter,
// RowCallbackHandler).
func (t *Template) QueryHandleSetter(th *java.Thread, sql string, pss PreparedStatementSetter, rch RowCallbackHandler) {
	t.queryPrepared(th, sql, simpleCreator(sql), userSetter(th, pss), handler(th, rch))
}

// nullableSingleResult is DataAccessUtils.nullableSingleResult.
func nullableSingleResult(results java.List) any {
	if results == nil || results.IsEmpty() {
		throwJava(dao.NewEmptyResult(1))
	}
	if n := results.Size(); n > 1 {
		throwJava(dao.NewIncorrectResultSize(1, n))
	}
	return results.Get(0)
}

// QueryForObject is queryForObject(sql, RowMapper).
func (t *Template) QueryForObject(th *java.Thread, sql string, rm RowMapper) any {
	return nullableSingleResult(t.Query(th, sql, rm))
}

// QueryForObjectArgs is queryForObject(sql, RowMapper, Object... args).
func (t *Template) QueryForObjectArgs(th *java.Thread, sql string, rm RowMapper, args []any) any {
	return nullableSingleResult(t.QueryArgs(th, sql, rm, args))
}

// QueryForObjectArgTypes is queryForObject(sql, Object[] args, int[]
// argTypes, RowMapper).
func (t *Template) QueryForObjectArgTypes(th *java.Thread, sql string, args []any, argTypes []int32, rm RowMapper) any {
	return nullableSingleResult(t.QueryArgTypes(th, sql, args, argTypes, rm))
}

// QueryForObjectType is queryForObject(sql, Class requiredType).
func (t *Template) QueryForObjectType(th *java.Thread, sql string, required *java.Class) any {
	return t.QueryForObject(th, sql, SingleColumnRowMapper(required))
}

// QueryForObjectTypeArgs is queryForObject(sql, Class requiredType,
// Object... args).
func (t *Template) QueryForObjectTypeArgs(th *java.Thread, sql string, required *java.Class, args []any) any {
	return t.QueryForObjectArgs(th, sql, SingleColumnRowMapper(required), args)
}

// QueryForObjectTypeArgTypes is queryForObject(sql, Object[] args,
// int[] argTypes, Class requiredType).
func (t *Template) QueryForObjectTypeArgTypes(th *java.Thread, sql string, args []any, argTypes []int32, required *java.Class) any {
	return t.QueryForObjectArgTypes(th, sql, args, argTypes, SingleColumnRowMapper(required))
}

func asMap(v any) java.Map {
	if v == nil {
		illegalState("No result")
	}
	return v.(java.Map)
}

// QueryForMap is queryForMap(sql).
func (t *Template) QueryForMap(th *java.Thread, sql string) java.Map {
	return asMap(t.QueryForObject(th, sql, ColumnMapRowMapper()))
}

// QueryForMapArgs is queryForMap(sql, Object... args).
func (t *Template) QueryForMapArgs(th *java.Thread, sql string, args []any) java.Map {
	return asMap(t.QueryForObjectArgs(th, sql, ColumnMapRowMapper(), args))
}

// QueryForMapArgTypes is queryForMap(sql, Object[] args, int[] argTypes).
func (t *Template) QueryForMapArgTypes(th *java.Thread, sql string, args []any, argTypes []int32) java.Map {
	return asMap(t.QueryForObjectArgTypes(th, sql, args, argTypes, ColumnMapRowMapper()))
}

// QueryForList is queryForList(sql): one map per row.
func (t *Template) QueryForList(th *java.Thread, sql string) java.List {
	return t.Query(th, sql, ColumnMapRowMapper())
}

// QueryForListArgs is queryForList(sql, Object... args).
func (t *Template) QueryForListArgs(th *java.Thread, sql string, args []any) java.List {
	return t.QueryArgs(th, sql, ColumnMapRowMapper(), args)
}

// QueryForListArgTypes is queryForList(sql, Object[] args, int[]
// argTypes).
func (t *Template) QueryForListArgTypes(th *java.Thread, sql string, args []any, argTypes []int32) java.List {
	return t.QueryArgTypes(th, sql, args, argTypes, ColumnMapRowMapper())
}

// QueryForListType is queryForList(sql, Class elementType).
func (t *Template) QueryForListType(th *java.Thread, sql string, element *java.Class) java.List {
	return t.Query(th, sql, SingleColumnRowMapper(element))
}

// QueryForListTypeArgs is queryForList(sql, Class elementType,
// Object... args).
func (t *Template) QueryForListTypeArgs(th *java.Thread, sql string, element *java.Class, args []any) java.List {
	return t.QueryArgs(th, sql, SingleColumnRowMapper(element), args)
}

// QueryForListTypeArgTypes is queryForList(sql, Object[] args, int[]
// argTypes, Class elementType).
func (t *Template) QueryForListTypeArgTypes(th *java.Thread, sql string, args []any, argTypes []int32, element *java.Class) java.List {
	return t.QueryArgTypes(th, sql, args, argTypes, SingleColumnRowMapper(element))
}

// BatchUpdate is batchUpdate(String... sql).
func (t *Template) BatchUpdate(th *java.Thread, sqls []string) []int32 {
	if len(sqls) == 0 {
		illegalArgument("SQL array must not be empty")
	}
	appendSQL := func(sql, statement string) string {
		if sql != "" {
			return sql + "; " + statement
		}
		return statement
	}
	current := ""
	return t.statement(th, func() string {
		if current == "" {
			return java.NullString
		}
		return current
	}, func(st *Statement) any {
		for _, sql := range sqls {
			current = appendSQL(current, sql)
			st.AddBatch(sql)
		}
		var counts []int32
		if thrown := catch(func() { counts = st.ExecuteBatch() }); thrown != nil {
			if batch, ok := java.Caught(thrown).(interface {
				As_BatchUpdateException() *BatchUpdateException
			}); ok {
				failed := ""
				for i, c := range batch.As_BatchUpdateException().counts {
					if c == -3 && i < len(sqls) {
						failed = appendSQL(failed, sqls[i])
					}
				}
				if failed != "" {
					current = failed
				}
			}
			panic(thrown)
		}
		return counts
	}).([]int32)
}

// BatchUpdateSetter is batchUpdate(sql, BatchPreparedStatementSetter).
func (t *Template) BatchUpdateSetter(th *java.Thread, sql string, pss BatchPreparedStatementSetter) []int32 {
	return t.batch(th, sql, func() int32 {
		if pss == nil {
			// Spring calls the setter inside the statement callback.
			throwJava(java.NewNullPointerException(`Cannot invoke "org.springframework.jdbc.core.BatchPreparedStatementSetter.getBatchSize()" because "pss" is null`))
		}
		return pss.GetBatchSize()
	}, func(ps *PreparedStatement, i int32) {
		pss.SetValues(th, ps, i)
	})
}

func (t *Template) batch(th *java.Thread, sql string, size func() int32, set func(ps *PreparedStatement, i int32)) []int32 {
	return t.prepared(th, sql, simpleCreator(sql), func(ps *PreparedStatement) any {
		n := size()
		for i := int32(0); i < n; i++ {
			set(ps, i)
			ps.AddBatch()
		}
		return ps.ExecuteBatch()
	}).([]int32)
}

// BatchUpdateArgs is batchUpdate(sql, List<Object[]> batchArgs).
func (t *Template) BatchUpdateArgs(th *java.Thread, sql string, batchArgs java.List) []int32 {
	return t.BatchUpdateArgTypes(th, sql, batchArgs, nil)
}

// BatchUpdateArgTypes is batchUpdate(sql, List<Object[]> batchArgs,
// int[] argTypes).
func (t *Template) BatchUpdateArgTypes(th *java.Thread, sql string, batchArgs java.List, argTypes []int32) []int32 {
	if batchArgs.IsEmpty() {
		return []int32{}
	}
	return t.batch(th, sql, batchArgs.Size, func(ps *PreparedStatement, i int32) {
		values, ok := batchArgs.Get(i).([]any)
		if !ok {
			illegalArgument("rt/jdbc: a batch argument is not an Object[]")
		}
		for col, value := range values {
			colType := TypeUnknown
			if col < len(argTypes) {
				colType = argTypes[col]
			}
			setParameterValue(ps, int32(col+1), colType, value)
		}
	})
}

// BatchUpdateParameterized is batchUpdate(sql, Collection<T>
// batchArgs, int batchSize, ParameterizedPreparedStatementSetter<T>):
// one int[] per batch of batchSize.
func (t *Template) BatchUpdateParameterized(th *java.Thread, sql string, batchArgs java.Collection, batchSize int32, pss ParameterizedPreparedStatementSetter) [][]int32 {
	items := batchArgs.ToArray()
	out := t.prepared(th, sql, simpleCreator(sql), func(ps *PreparedStatement) any {
		var counts [][]int32
		n := 0
		for i, item := range items {
			pss(th, ps, item)
			ps.AddBatch()
			n++
			if n%int(batchSize) == 0 || i == len(items)-1 {
				var group []int32
				if thrown := catch(func() { group = ps.ExecuteBatch() }); thrown != nil {
					// A failed batch is reported with the counts of the
					// batches before it.
					if original, ok := java.Caught(thrown).(BatchUpdateThrowable); ok {
						throwJava(newAggregatedBatchUpdateException(counts, original))
					}
					panic(thrown)
				}
				counts = append(counts, group)
			}
		}
		if counts == nil {
			counts = [][]int32{}
		}
		return counts
	})
	return out.([][]int32)
}

// KeyHolder is Spring's GeneratedKeyHolder.
type KeyHolder struct {
	java.Object
	list java.List
}

var keyHolderClass = java.JDKClass("org.springframework.jdbc.support.GeneratedKeyHolder")

func (k *KeyHolder) Class_() *java.Class { return keyHolderClass }

// NewKeyHolder is new GeneratedKeyHolder().
func NewKeyHolder() *KeyHolder {
	k := &KeyHolder{list: java.NewArrayList()}
	k.SetSelf(k)
	return k
}

// GetKeyList is getKeyList.
func (k *KeyHolder) GetKeyList() java.List { return k.list }

// GetKey is getKey: the single numeric key.
func (k *KeyHolder) GetKey() any { return k.GetKeyAs(java.JDKClass("java.lang.Number")) }

// GetKeyAs is getKeyAs(Class).
func (k *KeyHolder) GetKeyAs(keyType *java.Class) any {
	if k.list.IsEmpty() {
		return nil
	}
	first := k.list.Get(0).(java.Map)
	if k.list.Size() > 1 || first.Size() > 1 {
		invalidAPIUsage("The getKey method should only be used when a single key is returned. " +
			"The current key entry contains multiple keys: " + java.ToString(k.list))
	}
	values := first.Values().ToArray()
	if len(values) == 0 {
		throwJava(dao.New[dao.DataRetrievalFailureException]("Unable to retrieve the generated key. " +
			"Check that the table has an identity column enabled."))
	}
	key := values[0]
	if key == nil || !isInstance(keyType, key) {
		actual := "null"
		if key != nil {
			actual = className(key)
		}
		throwJava(dao.New[dao.DataRetrievalFailureException]("The generated key type is not supported. " +
			"Unable to cast [" + actual + "] to [" + keyType.GetName() + "]."))
	}
	return key
}

// GetKeys is getKeys: the keys of the single row, nil when there are
// none.
func (k *KeyHolder) GetKeys() java.Map {
	if k.list.IsEmpty() {
		return nil
	}
	if k.list.Size() > 1 {
		invalidAPIUsage("The getKeys method should only be used when keys for a single row are returned. " +
			"The current key list contains keys for multiple rows: " + java.ToString(k.list))
	}
	return k.list.Get(0).(java.Map)
}
