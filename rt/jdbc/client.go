// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// Client is Spring's JdbcClient (Spring Framework 6.1 and later).
type Client struct {
	java.Object
	jdbc  *Template
	named *NamedTemplate
}

var clientClass = java.JDKClass("org.springframework.jdbc.core.simple.DefaultJdbcClient")

func (c *Client) Class_() *java.Class { return clientClass }

// NewClient is JdbcClient.create(jdbcOperations).
func NewClient(t *Template) *Client {
	c := &Client{jdbc: t, named: NewNamedTemplate(t)}
	c.SetSelf(c)
	return c
}

// NewClientDataSource is JdbcClient.create(dataSource).
func NewClientDataSource(ds *DataSource) *Client { return NewClient(NewTemplate(ds)) }

// NewClientNamed is JdbcClient.create(namedParameterJdbcOperations).
func NewClientNamed(n *NamedTemplate) *Client {
	c := &Client{jdbc: n.jdbc, named: n}
	c.SetSelf(c)
	return c
}

// StatementSpec is JdbcClient.StatementSpec: a statement being given
// its parameters.
type StatementSpec struct {
	java.Object
	client  *Client
	sql     string
	indexed []any
	named   *MapSqlParameterSource
	source  SqlParameterSource
}

// Sql is JdbcClient.sql. Spring checks nothing here: empty or blank
// text reaches the driver, which runs it as an empty query (Fixture:
// jdbc/r2-jdbc-client-edges). A null text, which fails deep inside
// the driver, is refused.
func (c *Client) Sql(sql string) *StatementSpec {
	if sql == java.NullString {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: JdbcClient.sql(null) is not implemented"))
	}
	s := &StatementSpec{client: c, sql: sql, named: NewMapSqlParameterSource()}
	s.SetSelf(s)
	return s
}

func validateIndexed(value any) {
	if _, ok := iterable(value); ok {
		illegalArgument("Invalid positional parameter value of type Iterable (" + java.GetClass(value).GetSimpleName() +
			"): Parameter expansion is only supported with named parameters.")
	}
}

// Param is param(Object): the next positional parameter.
func (s *StatementSpec) Param(value any) *StatementSpec {
	validateIndexed(value)
	s.indexed = append(s.indexed, value)
	return s
}

// ParamIndex is param(int jdbcIndex, Object).
func (s *StatementSpec) ParamIndex(jdbcIndex int32, value any) *StatementSpec {
	if jdbcIndex < 1 {
		illegalArgument("Invalid JDBC index: needs to start at 1")
	}
	validateIndexed(value)
	index := int(jdbcIndex) - 1
	for len(s.indexed) < index {
		s.indexed = append(s.indexed, nil)
	}
	if index < len(s.indexed) {
		s.indexed[index] = value
	} else {
		s.indexed = append(s.indexed, value)
	}
	return s
}

// ParamIndexType is param(int jdbcIndex, Object, int sqlType).
func (s *StatementSpec) ParamIndexType(jdbcIndex int32, value any, sqlType int32) *StatementSpec {
	return s.ParamIndex(jdbcIndex, NewSqlParameterValue(sqlType, value))
}

// ParamName is param(String name, Object).
func (s *StatementSpec) ParamName(name string, value any) *StatementSpec {
	s.named.AddValue(name, value)
	return s
}

// ParamNameType is param(String name, Object, int sqlType).
func (s *StatementSpec) ParamNameType(name string, value any, sqlType int32) *StatementSpec {
	s.named.AddValueType(name, value, sqlType)
	return s
}

// Params is params(Object...).
func (s *StatementSpec) Params(values []any) *StatementSpec {
	s.indexed = append(s.indexed, values...)
	return s
}

// ParamsList is params(List).
func (s *StatementSpec) ParamsList(values java.List) *StatementSpec {
	s.indexed = append(s.indexed, values.ToArray()...)
	return s
}

// ParamsMap is params(Map).
func (s *StatementSpec) ParamsMap(values java.Map) *StatementSpec {
	s.named.AddValues(values)
	return s
}

// ParamSourceObject is paramSource(Object): a Map, or a bean or record
// whose properties are the parameters.
func (s *StatementSpec) ParamSourceObject(object any) *StatementSpec {
	if m, ok := object.(java.Map); ok {
		s.source = NewMapSqlParameterSourceMap(m)
	} else {
		s.source = newSimplePropertySource(object)
	}
	return s
}

// ParamSource is paramSource(SqlParameterSource).
func (s *StatementSpec) ParamSource(source SqlParameterSource) *StatementSpec {
	s.source = source
	return s
}

func (s *StatementSpec) useNamed() bool {
	hasNamed := len(s.named.names) > 0 || s.source != nil
	if hasNamed && len(s.indexed) > 0 {
		illegalState("Configure either named or indexed parameters, not both")
	}
	if len(s.named.names) > 0 && s.source != nil {
		illegalState("Configure either individual named parameters or a SqlParameterSource, not both")
	}
	return hasNamed
}

func (s *StatementSpec) namedSource() SqlParameterSource {
	if s.source != nil {
		return s.source
	}
	return s.named
}

// indexedCreator is statementCreatorForIndexedParams.
func (s *StatementSpec) indexedCreator(keys []string) func(con *Connection) *PreparedStatement {
	params := append([]any(nil), s.indexed...)
	return func(con *Connection) *PreparedStatement {
		ps := con.prepare(s.sql, keys)
		for i, in := range params {
			setParameterValue(ps, int32(i+1), TypeUnknown, in)
		}
		return ps
	}
}

// Update is update().
func (s *StatementSpec) Update(th *java.Thread) int32 {
	if s.useNamed() {
		return s.client.named.Update(th, s.sql, s.namedSource())
	}
	return s.client.jdbc.update(th, s.sql, s.indexedCreator(nil), noSet)
}

// UpdateKeys is update(KeyHolder).
func (s *StatementSpec) UpdateKeys(th *java.Thread, keys *KeyHolder) int32 {
	return s.UpdateKeysColumns(th, keys, nil)
}

// UpdateKeysColumns is update(KeyHolder, String... keyColumnNames).
func (s *StatementSpec) UpdateKeysColumns(th *java.Thread, keys *KeyHolder, columns []string) int32 {
	if s.useNamed() {
		return s.client.named.UpdateKeysColumns(th, s.sql, s.namedSource(), keys, columns)
	}
	returning := columns
	if len(returning) == 0 {
		returning = []string{"*"}
	}
	return s.client.jdbc.prepared(th, s.sql, s.indexedCreator(returning), func(ps *PreparedStatement) any {
		return executeForKeys(ps, keys)
	}).(int32)
}

func (s *StatementSpec) run(th *java.Thread, extract func(rs *ResultSet) any) any {
	if s.useNamed() {
		return s.client.named.query(th, s.sql, s.namedSource(), extract)
	}
	return s.client.jdbc.queryPrepared(th, s.sql, s.indexedCreator(nil), noSet, extract)
}

// QueryHandle is query(RowCallbackHandler).
func (s *StatementSpec) QueryHandle(th *java.Thread, rch RowCallbackHandler) {
	s.run(th, handler(th, rch))
}

// QueryExtract is query(ResultSetExtractor).
func (s *StatementSpec) QueryExtract(th *java.Thread, rse ResultSetExtractor) any {
	result := s.run(th, extractor(th, rse))
	if result == nil {
		illegalState("No result from ResultSetExtractor")
	}
	return result
}

// ResultQuerySpec is JdbcClient.ResultQuerySpec: rows as maps.
type ResultQuerySpec struct {
	java.Object
	spec *StatementSpec
}

// Query is query().
func (s *StatementSpec) Query() *ResultQuerySpec {
	q := &ResultQuerySpec{spec: s}
	q.SetSelf(q)
	return q
}

// ListOfRows is listOfRows.
func (q *ResultQuerySpec) ListOfRows(th *java.Thread) java.List {
	return asList(q.spec.run(th, rows(th, ColumnMapRowMapper())))
}

// SingleRow is singleRow.
func (q *ResultQuerySpec) SingleRow(th *java.Thread) java.Map {
	result := nullableSingleResult(q.ListOfRows(th))
	if result == nil {
		illegalState("No result map")
	}
	return result.(java.Map)
}

// SingleColumn is singleColumn.
func (q *ResultQuerySpec) SingleColumn(th *java.Thread) java.List {
	return asList(q.spec.run(th, rows(th, SingleColumnRowMapper(java.JDKClass("java.lang.Object")))))
}

// SingleValue is singleValue.
func (q *ResultQuerySpec) SingleValue(th *java.Thread) any {
	return requiredSingleResult(q.SingleColumn(th))
}

// OptionalValue is optionalValue.
func (q *ResultQuerySpec) OptionalValue(th *java.Thread) *java.Optional {
	return java.OptionalOfNullable(singleResult(q.SingleColumn(th)))
}

// MappedQuerySpec is JdbcClient.MappedQuerySpec: rows through a mapper.
type MappedQuerySpec struct {
	java.Object
	spec   *StatementSpec
	mapper RowMapper
}

// QueryMapper is query(RowMapper).
func (s *StatementSpec) QueryMapper(rm RowMapper) *MappedQuerySpec {
	q := &MappedQuerySpec{spec: s, mapper: rm}
	q.SetSelf(q)
	return q
}

// QueryClass is query(Class mappedClass): a single column for a simple
// value class, otherwise a bean or record populated from the columns.
func (s *StatementSpec) QueryClass(mapped *java.Class) *MappedQuerySpec {
	if isSimpleProperty(mapped) {
		return s.QueryMapper(SingleColumnRowMapper(mapped))
	}
	return s.QueryMapper(SimplePropertyRowMapper(mapped))
}

// List is list.
func (q *MappedQuerySpec) List(th *java.Thread) java.List {
	return asList(q.spec.run(th, rows(th, q.mapper)))
}

// Set is set: a LinkedHashSet of the rows.
func (q *MappedQuerySpec) Set(th *java.Thread) java.Set {
	return java.NewLinkedHashSetOf(q.List(th))
}

// Single is single.
func (q *MappedQuerySpec) Single(th *java.Thread) any { return requiredSingleResult(q.List(th)) }

// Optional is optional.
func (q *MappedQuerySpec) Optional(th *java.Thread) *java.Optional {
	return java.OptionalOfNullable(singleResult(q.List(th)))
}

// Stream is stream: JdbcTemplate.queryForStream, or
// NamedParameterJdbcTemplate's, which hold the connection until the
// stream is closed.
func (q *MappedQuerySpec) Stream(th *java.Thread) *java.Stream {
	s := q.spec
	if s.useNamed() {
		actual, psc := s.client.named.creator(s.sql, s.namedSource(), nil)
		return s.client.jdbc.queryForStream(th, actual, psc, noSet, q.mapper)
	}
	return s.client.jdbc.queryForStream(th, s.sql, s.indexedCreator(nil), noSet, q.mapper)
}

// singleResult is DataAccessUtils.singleResult.
func singleResult(results java.List) any {
	if results == nil || results.IsEmpty() {
		return nil
	}
	if n := results.Size(); n > 1 {
		throwJava(dao.NewIncorrectResultSize(1, n))
	}
	return results.Get(0)
}

// requiredSingleResult is DataAccessUtils.requiredSingleResult.
func requiredSingleResult(results java.List) any {
	result := nullableSingleResult(results)
	if result == nil {
		throwJava(dao.New[dao.TypeMismatchDataAccessException]("Result value is null but no null value expected"))
	}
	return result
}

// isSimpleProperty is BeanUtils.isSimpleProperty for the classes a
// column can be read as.
func isSimpleProperty(class *java.Class) bool {
	if class.IsPrimitive() || class.IsEnum() {
		return true
	}
	name := class.GetName()
	switch {
	case strings.HasPrefix(name, "java.lang."), strings.HasPrefix(name, "java.math."), strings.HasPrefix(name, "java.time."),
		strings.HasPrefix(name, "java.sql."), name == "java.util.UUID", name == "java.util.Date", name == "java.util.Locale",
		name == "java.net.URI", name == "java.net.URL", name == "[B":
		return true
	}
	return false
}

// ConversionFailedException is Spring's
// org.springframework.core.convert.ConversionFailedException.
type ConversionFailedException struct{ tx.NestedRuntimeException }

var conversionFailedExceptionClass = java.JDKClass("org.springframework.core.convert.ConversionFailedException")

func (e *ConversionFailedException) As_ConversionFailedException() *ConversionFailedException {
	return e
}
func (e *ConversionFailedException) Class_() *java.Class { return conversionFailedExceptionClass }

// convertForProperty is the ConversionService step of
// SimplePropertyRowMapper for a value read with
// getResultSetValueTyped.
func convertForProperty(value any, target *java.Class) any {
	if value == nil {
		if target.IsPrimitive() {
			throwJava(java.New2((*ConversionFailedException).InitMC,
				"Failed to convert from type [null] to type ["+target.GetName()+"] for value [null]",
				java.Throwable(java.NewIllegalArgumentException("A null value cannot be assigned to a primitive type"))))
		}
		return nil
	}
	wrapper := map[string]string{"int": "java.lang.Integer", "long": "java.lang.Long", "short": "java.lang.Short",
		"byte": "java.lang.Byte", "double": "java.lang.Double", "float": "java.lang.Float", "boolean": "java.lang.Boolean",
		"char": "java.lang.Character"}
	want := target
	if w, ok := wrapper[target.GetName()]; ok {
		want = java.JDKClass(w)
	}
	if isInstance(want, value) {
		return value
	}
	var out any
	if thrown := catch(func() { out = convertValueToRequiredType(value, want) }); thrown != nil {
		caught := java.Caught(thrown)
		if nfe, ok := caught.(interface {
			As_NumberFormatException() *java.NumberFormatException
		}); ok {
			// A converter that exists and fails: GenericConversionService
			// wraps what it threw (ConversionUtils.invokeConverter).
			throwJava(java.New2((*ConversionFailedException).InitMC, "Failed to convert from type ["+className(value)+
				"] to type ["+target.GetName()+"] for value ["+objectString(value)+"]", java.Throwable(caught)))
			_ = nfe
		}
		if _, ok := caught.(interface {
			As_IllegalArgumentException() *java.IllegalArgumentException
		}); ok {
			throwJava(java.NewUnsupportedOperationException("rt/jdbc: converting a column value of " + className(value) +
				" to a property of type " + target.GetName() + " is not implemented"))
		}
		panic(thrown)
	}
	return out
}

// convertForBeanProperty is convertForProperty for a described
// property. An Optional property is the column value converted to the
// type argument and wrapped (the conversion service's
// ObjectToOptionalConverter), and Optional.empty for NULL (a null
// source converted to Optional, GenericConversionService.convertNullSource,
// and BeanWrapper's TypeConverterDelegate alike). Fixture:
// jdbc/r2-bean-property-row-mapper-edges, jdbc/r3-optional-properties.
func convertForBeanProperty(value any, p *BeanProperty) any {
	if p.Type.GetName() != "java.util.Optional" {
		return convertForProperty(value, p.Type)
	}
	if p.Element == nil {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: mapping a column to the java.util.Optional property " + p.Name +
			" needs the class of its type argument (BeanProperty.Element)"))
	}
	if value == nil {
		return java.OptionalEmpty()
	}
	if o, ok := value.(*java.Optional); ok {
		return o
	}
	return java.OptionalOfNullable(convertForProperty(value, p.Element))
}

// propertyToUnderscore is JdbcUtils.convertPropertyNameToUnderscoreName.
func propertyToUnderscore(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// underscoreToProperty is JdbcUtils.convertUnderscoreNameToPropertyName.
func underscoreToProperty(name string) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return ""
	}
	var b strings.Builder
	if len(runes) > 1 && runes[1] == '_' {
		b.WriteRune(unicode.ToUpper(runes[0]))
	} else {
		b.WriteRune(unicode.ToLower(runes[0]))
	}
	upper := false
	for _, r := range runes[1:] {
		switch {
		case r == '_':
			upper = true
		case upper:
			b.WriteRune(unicode.ToUpper(r))
			upper = false
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// SimplePropertyRowMapper is new SimplePropertyRowMapper<>(mappedClass):
// constructor arguments by name, then any remaining column through a
// setter of the matching property.
func SimplePropertyRowMapper(mapped *java.Class) RowMapper {
	info := beanInfo(mapped)
	return RowMapperFunc(func(th *java.Thread, rs *ResultSet, rowNum int32) any {
		var bean any
		used := map[int32]bool{}
		if info.Construct != nil {
			ctorArgs := make([]any, len(info.Parameters))
			for i, p := range info.Parameters {
				var index int32
				if thrown := catch(func() { index = rs.FindColumn(p.Name) }); thrown != nil {
					if asSQLException(thrown) == nil {
						panic(thrown)
					}
					index = rs.FindColumn(propertyToUnderscore(p.Name))
				}
				value := getResultSetValueTyped(rs, index, p.Type)
				used[index] = true
				ctorArgs[i] = convertForBeanProperty(value, &p)
			}
			bean = info.Construct(ctorArgs)
		} else if info.New != nil {
			bean = info.New()
		} else {
			throwJava(java.NewUnsupportedOperationException("rt/jdbc: the bean descriptors of " + mapped.GetName() + " have no constructor"))
		}
		md := rs.GetMetaData()
		for index := int32(1); index <= md.GetColumnCount(); index++ {
			if used[index] {
				continue
			}
			column := md.GetColumnLabel(index)
			p := writable(info, column)
			if p == nil {
				continue
			}
			value := getResultSetValueTyped(rs, index, p.Type)
			p.Set(bean, convertForBeanProperty(value, p))
		}
		return bean
	})
}

// writable is SimplePropertyRowMapper.getDescriptor: the writable
// property a column sets, by exact name, by the camel-cased form of an
// underscored name, then without regard to case.
func writable(info *BeanInfo, column string) *BeanProperty {
	find := func(match func(name string) bool) *BeanProperty {
		for i := range info.Properties {
			if p := &info.Properties[i]; p.Set != nil && match(p.Name) {
				return p
			}
		}
		return nil
	}
	if p := find(func(n string) bool { return n == column }); p != nil {
		return p
	}
	if adapted := underscoreToProperty(column); adapted != column {
		if p := find(func(n string) bool { return n == adapted }); p != nil {
			return p
		}
	}
	return find(func(n string) bool { return strings.EqualFold(n, column) })
}

// simplePropertySource is SimplePropertySqlParameterSource.
type simplePropertySource struct {
	object any
	info   *BeanInfo
}

func newSimplePropertySource(object any) SqlParameterSource {
	if object == nil {
		illegalArgument("Parameter object must not be null")
	}
	return &simplePropertySource{object: object, info: beanInfo(java.GetClass(object))}
}

func (s *simplePropertySource) readable(name string) *BeanProperty {
	if p := s.info.property(name); p != nil && p.Get != nil {
		return p
	}
	return nil
}

func (s *simplePropertySource) HasValue(name string) bool { return s.readable(name) != nil }

func (s *simplePropertySource) GetValue(name string) any {
	p := s.readable(name)
	if p == nil {
		illegalArgument("Cannot retrieve value for parameter '" + name + "' from " + java.ToString(s.object))
	}
	return p.Get(s.object)
}

func (s *simplePropertySource) GetSqlType(name string) int32 {
	if p := s.readable(name); p != nil {
		return javaTypeToSqlParameterType(p.Type)
	}
	return TypeUnknown
}

func (s *simplePropertySource) GetParameterNames() []string { return nil }
