// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/marcelocantos/jago/rt/java"
)

// SqlParameterSource is Spring's interface of that name: the named
// values of one statement execution.
type SqlParameterSource interface {
	// HasValue is hasValue.
	HasValue(name string) bool
	// GetValue is getValue; it throws IllegalArgumentException for a
	// name that has no value.
	GetValue(name string) any
	// GetSqlType is getSqlType: a java.sql.Types code, or TypeUnknown.
	GetSqlType(name string) int32
	// GetParameterNames is getParameterNames; nil when the source
	// cannot enumerate them.
	GetParameterNames() []string
}

// MapSqlParameterSource is Spring's MapSqlParameterSource.
type MapSqlParameterSource struct {
	java.Object
	names  []string
	values map[string]any
	types  map[string]int32
}

var mapSqlParameterSourceClass = java.JDKClass("org.springframework.jdbc.core.namedparam.MapSqlParameterSource")

func (m *MapSqlParameterSource) Class_() *java.Class { return mapSqlParameterSourceClass }

// NewMapSqlParameterSource is new MapSqlParameterSource().
func NewMapSqlParameterSource() *MapSqlParameterSource {
	m := &MapSqlParameterSource{values: map[string]any{}, types: map[string]int32{}}
	m.SetSelf(m)
	return m
}

// NewMapSqlParameterSourceValue is new MapSqlParameterSource(name,
// value).
func NewMapSqlParameterSourceValue(name string, value any) *MapSqlParameterSource {
	return NewMapSqlParameterSource().AddValue(name, value)
}

// NewMapSqlParameterSourceMap is new MapSqlParameterSource(Map).
func NewMapSqlParameterSourceMap(values java.Map) *MapSqlParameterSource {
	return NewMapSqlParameterSource().AddValues(values)
}

// AddValue is addValue(name, value).
func (m *MapSqlParameterSource) AddValue(name string, value any) *MapSqlParameterSource {
	if name == java.NullString {
		illegalArgument("Parameter name must not be null")
	}
	if _, ok := m.values[name]; !ok {
		m.names = append(m.names, name)
	}
	m.values[name] = value
	if pv, ok := value.(*SqlParameterValue); ok {
		m.types[name] = pv.sqlType
	}
	return m
}

// AddValueType is addValue(name, value, sqlType).
func (m *MapSqlParameterSource) AddValueType(name string, value any, sqlType int32) *MapSqlParameterSource {
	m.AddValue(name, value)
	m.types[name] = sqlType
	return m
}

// AddValues is addValues(Map).
func (m *MapSqlParameterSource) AddValues(values java.Map) *MapSqlParameterSource {
	if values != nil {
		values.ForEach(func(k, v any) { m.AddValue(k.(string), v) })
	}
	return m
}

// GetValues is getValues: an unmodifiable view in Java; a copy here.
func (m *MapSqlParameterSource) GetValues() java.Map {
	out := java.NewLinkedHashMap()
	for _, name := range m.names {
		out.Put(name, m.values[name])
	}
	return out
}

func (m *MapSqlParameterSource) HasValue(name string) bool {
	_, ok := m.values[name]
	return ok
}

func (m *MapSqlParameterSource) GetValue(name string) any {
	if !m.HasValue(name) {
		illegalArgument("No value registered for key '" + name + "'")
	}
	return m.values[name]
}

func (m *MapSqlParameterSource) GetSqlType(name string) int32 {
	if t, ok := m.types[name]; ok {
		return t
	}
	return TypeUnknown
}

func (m *MapSqlParameterSource) GetParameterNames() []string {
	return append([]string(nil), m.names...)
}

// emptySource is EmptySqlParameterSource.
type emptySource struct{}

func (emptySource) HasValue(string) bool        { return false }
func (emptySource) GetSqlType(string) int32     { return TypeUnknown }
func (emptySource) GetParameterNames() []string { return nil }
func (emptySource) GetValue(string) any {
	illegalArgument("This SqlParameterSource is empty")
	return nil
}

// BeanProperty describes one JavaBeans property (or record component)
// of an application class, for the mappers and parameter sources that
// work on beans. The generator supplies them: translated classes have
// no reflection.
type BeanProperty struct {
	// Name is the property name ("ownerName").
	Name string
	// Type is the declared Java type of the property.
	Type *java.Class
	// Get reads the property; nil when it is not readable.
	Get func(bean any) any
	// Set writes it; nil when it is not writable.
	Set func(bean any, value any)
	// Element is, for a property of type java.util.Optional, the
	// class of its type argument (Optional<String>: String). Spring
	// converts a column value to it before wrapping; without it an
	// Optional property is refused.
	Element *java.Class
}

// BeanInfo describes an application class used as a bean.
type BeanInfo struct {
	Class *java.Class
	// New makes an instance through the no-argument constructor; nil
	// when there is none.
	New func() any
	// Construct makes an instance through the primary (or single)
	// constructor, with Parameters naming its arguments in order; nil
	// when the class is only populated through setters.
	Construct  func(args []any) any
	Parameters []BeanProperty
	// Properties are the readable and writable properties.
	Properties []BeanProperty
}

var beans = map[string]*BeanInfo{}

// RegisterBean makes an application class usable with
// BeanPropertySqlParameterSource, BeanPropertyRowMapper,
// DataClassRowMapper and JdbcClient's class-based query and parameter
// methods. Generated wiring calls it once per such class.
func RegisterBean(info *BeanInfo) { beans[info.Class.GetName()] = info }

func beanInfo(class *java.Class) *BeanInfo {
	info := beans[class.GetName()]
	if info == nil {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: the class " + class.GetName() +
			" is used as a bean but has no registered property descriptors (jdbc.RegisterBean)"))
	}
	return info
}

func (info *BeanInfo) property(name string) *BeanProperty {
	for i := range info.Properties {
		if info.Properties[i].Name == name {
			return &info.Properties[i]
		}
	}
	return nil
}

// javaTypeToSqlParameterType is StatementCreatorUtils of that name: the
// SQL type Spring binds a bean property of a given declared type as.
func javaTypeToSqlParameterType(class *java.Class) int32 {
	if class == nil {
		return TypeUnknown
	}
	switch class.GetName() {
	case "boolean", "java.lang.Boolean":
		return TypesBoolean
	case "byte", "java.lang.Byte":
		return TypesTinyint
	case "short", "java.lang.Short":
		return TypesSmallint
	case "int", "java.lang.Integer":
		return TypesInteger
	case "long", "java.lang.Long", "java.math.BigInteger":
		return TypesBigint
	case "float", "java.lang.Float":
		return TypesFloat
	case "double", "java.lang.Double":
		return TypesDouble
	case "java.math.BigDecimal":
		return TypesDecimal
	case "java.time.LocalDate", "java.sql.Date":
		return TypesDate
	case "java.time.LocalTime", "java.sql.Time":
		return TypesTime
	case "java.time.LocalDateTime", "java.sql.Timestamp":
		return TypesTimestamp
	case "java.time.OffsetTime":
		return TypesTimeWithTimezone
	case "java.time.OffsetDateTime":
		return TypesTimestampWithTimezone
	case "java.lang.String", "java.lang.CharSequence", "java.lang.StringBuilder", "java.lang.StringBuffer", "java.io.StringWriter":
		return TypesVarchar
	case "java.util.Date", "java.util.Calendar", "java.util.GregorianCalendar":
		return TypesTimestamp
	}
	return TypeUnknown
}

// BeanPropertySqlParameterSource is Spring's class of that name: the
// readable properties of a bean, each bound as the SQL type of its
// declared Java type.
type BeanPropertySqlParameterSource struct {
	java.Object
	bean  any
	info  *BeanInfo
	types map[string]int32
}

// NewBeanPropertySqlParameterSource is new
// BeanPropertySqlParameterSource(bean).
func NewBeanPropertySqlParameterSource(bean any) *BeanPropertySqlParameterSource {
	if bean == nil {
		illegalArgument("Target object must not be null")
	}
	s := &BeanPropertySqlParameterSource{bean: bean, info: beanInfo(java.GetClass(bean)), types: map[string]int32{}}
	s.SetSelf(s)
	return s
}

// HasValue is hasValue: whether the name is a readable property, or a
// path of them ("pet.id").
func (s *BeanPropertySqlParameterSource) HasValue(name string) bool {
	_, _, ok := propertyPath(s.bean, name)
	return ok
}

// GetValue is getValue: BeanWrapper.getPropertyValue, whose
// NullValueInNestedPathException for a path through a null property
// propagates (only NotReadablePropertyException becomes the
// IllegalArgumentException). Fixture:
// jdbc/r2-named-params-parsing-and-expansion.
func (s *BeanPropertySqlParameterSource) GetValue(name string) any {
	value, _, failure, at := resolvePath(s.bean, name)
	if failure == pathNullNested {
		throwNullValueInNestedPath(s.info.Class, at)
	}
	if failure != pathOK {
		illegalArgument("Invalid property '" + name + "' of bean class [" + s.info.Class.GetName() + "]: Bean property '" + name +
			"' is not readable or has an invalid getter method: Does the return type of the getter match the parameter type of the setter?")
	}
	return value
}

// GetSqlType is getSqlType: the registered type, else the SQL type of
// the property's declared Java type.
func (s *BeanPropertySqlParameterSource) GetSqlType(name string) int32 {
	if t, ok := s.types[name]; ok {
		return t
	}
	if _, typ, ok := propertyPath(s.bean, name); ok {
		return javaTypeToSqlParameterType(typ)
	}
	return TypeUnknown
}

// RegisterSqlType is registerSqlType.
func (s *BeanPropertySqlParameterSource) RegisterSqlType(name string, sqlType int32) {
	s.types[name] = sqlType
}

func (s *BeanPropertySqlParameterSource) GetParameterNames() []string {
	return s.GetReadablePropertyNames()
}

// GetReadablePropertyNames is getReadablePropertyNames: every readable
// property, including "class", in the order the bean introspector
// gives (alphabetical).
func (s *BeanPropertySqlParameterSource) GetReadablePropertyNames() []string {
	names := []string{"class"}
	for _, p := range s.info.Properties {
		if p.Get != nil {
			names = append(names, p.Name)
		}
	}
	sort.Strings(names)
	return names
}

// parsedSQL is NamedParameterUtils.ParsedSql.
type parsedSQL struct {
	original []uint16
	text     string
	names    []string
	indexes  [][2]int
	named    int
	unnamed  int
	total    int
}

var parameterSeparators = func() (sep [128]bool) {
	for _, c := range "\"':&,;()|=+-*%/\\<>^" {
		sep[c] = true
	}
	return
}()

func isParameterSeparator(c uint16) bool {
	return (c < 128 && parameterSeparators[c]) || java.IsWhitespaceCodePoint(rune(c))
}

var (
	startSkip = []string{"'", "\"", "--", "/*", "`"}
	stopSkip  = []string{"'", "\"", "\n", "*/", "`"}
)

func skipCommentsAndQuotes(st []uint16, position int) int {
	for i, start := range startSkip {
		if st[position] != uint16(start[0]) {
			continue
		}
		match := true
		for j := 1; j < len(start); j++ {
			if position+j >= len(st) {
				arrayIndex(position+j, len(st))
			}
			if st[position+j] != uint16(start[j]) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		stop := stopSkip[i]
		for m := position + len(start); m < len(st); m++ {
			if st[m] != uint16(stop[0]) {
				continue
			}
			endMatch, endPos := true, m
			for n := 1; n < len(stop); n++ {
				if m+n >= len(st) {
					return len(st)
				}
				if st[m+n] != uint16(stop[n]) {
					endMatch = false
					break
				}
				endPos = m + n
			}
			if endMatch {
				return endPos + 1
			}
		}
		return len(st)
	}
	return position
}

// parseSQL is NamedParameterUtils.parseSqlStatement.
func parseSQL(sql string) *parsedSQL {
	if sql == java.NullString {
		illegalArgument("SQL must not be null")
	}
	st := utf16.Encode([]rune(sql))
	toUse := append([]uint16(nil), st...)
	p := &parsedSQL{}
	seen := map[string]bool{}
	sub := func(from, to int) string { return string(utf16.Decode(st[from:to])) }
	add := func(name string, start, end, escapes int) {
		if !seen[name] {
			seen[name] = true
			p.named++
		}
		p.names = append(p.names, name)
		p.indexes = append(p.indexes, [2]int{start - escapes, end - escapes})
		p.total++
	}
	escapes := 0
	i := 0
	for i < len(st) {
		for i < len(st) {
			skip := skipCommentsAndQuotes(st, i)
			if i == skip {
				break
			}
			i = skip
		}
		if i >= len(st) {
			break
		}
		c := st[i]
		if c == ':' || c == '&' {
			j := i + 1
			if c == ':' && j < len(st) && st[j] == ':' {
				// PostgreSQL-style "::" casting operator.
				i += 2
				continue
			}
			if c == ':' && j < len(st) && st[j] == '{' {
				// :{x} style parameter.
				for st[j] != '}' {
					j++
					if j >= len(st) {
						invalidAPIUsage("Non-terminated named parameter declaration at position " + strconv.Itoa(i) + " in statement: " + sql)
					}
					if st[j] == ':' || st[j] == '{' {
						invalidAPIUsage("Parameter name contains invalid character '" + string(rune(st[j])) + "' at position " +
							strconv.Itoa(i) + " in statement: " + sql)
					}
				}
				if j-i > 2 {
					add(sub(i+2, j), i, j+1, escapes)
				}
				j++
			} else {
				brackets := false
				for j < len(st) {
					c = st[j]
					if isParameterSeparator(c) {
						break
					}
					if c == '[' {
						brackets = true
					} else if c == ']' {
						if !brackets {
							break
						}
						brackets = false
					}
					j++
				}
				if j-i > 1 {
					add(sub(i+1, j), i, j, escapes)
				}
			}
			i = j - 1
		} else {
			if c == '\\' {
				j := i + 1
				if j < len(st) && st[j] == ':' {
					// An escaped colon: drop the backslash.
					at := i - escapes
					toUse = append(toUse[:at], toUse[at+1:]...)
					escapes++
					i += 2
					continue
				}
			}
			if c == '?' {
				j := i + 1
				if j < len(st) && (st[j] == '?' || st[j] == '|' || st[j] == '&') {
					// PostgreSQL-style "??", "?|", "?&" operators.
					i += 2
					continue
				}
				p.unnamed++
				p.total++
			}
		}
		i++
	}
	p.original = toUse
	p.text = string(utf16.Decode(toUse))
	return p
}

// substitute is NamedParameterUtils.substituteNamedParameters: each
// named parameter becomes "?", a collection value one "?" per element.
func (p *parsedSQL) substitute(source SqlParameterSource) string {
	if len(p.names) == 0 {
		return p.text
	}
	var b strings.Builder
	last := 0
	seg := func(from, to int) string { return string(utf16.Decode(p.original[from:to])) }
	for i, name := range p.names {
		start, end := p.indexes[i][0], p.indexes[i][1]
		b.WriteString(seg(last, start))
		expanded := false
		if source != nil && source.HasValue(name) {
			value := source.GetValue(name)
			if pv, ok := value.(*SqlParameterValue); ok {
				value = pv.value
			}
			if items, ok := iterable(value); ok {
				expanded = true
				for k, item := range items {
					if k > 0 {
						b.WriteString(", ")
					}
					if row, ok := item.([]any); ok {
						b.WriteString("(")
						for m := range row {
							if m > 0 {
								b.WriteString(", ")
							}
							b.WriteString("?")
						}
						b.WriteString(")")
					} else {
						b.WriteString("?")
					}
				}
			}
		}
		if !expanded {
			b.WriteString("?")
		}
		last = end
	}
	b.WriteString(seg(last, len(p.original)))
	return b.String()
}

// iterable returns the elements of a java.lang.Iterable value.
func iterable(v any) ([]any, bool) {
	if c, ok := v.(java.Collection); ok && c != nil {
		return c.ToArray(), true
	}
	return nil, false
}

// namedParam is one bound value with the SQL type declared for its
// parameter.
type namedParam struct {
	value   any
	sqlType int32
}

// values is NamedParameterUtils.buildValueArray together with the
// declared parameter list of the statement creator factory.
func (p *parsedSQL) values(source SqlParameterSource) []namedParam {
	if p.named > 0 && p.unnamed > 0 {
		invalidAPIUsage("Not allowed to mix named and traditional ? placeholders. You have " + strconv.Itoa(p.named) +
			" named parameter(s) and " + strconv.Itoa(p.unnamed) + " traditional placeholder(s) in statement: " + p.text)
	}
	out := make([]namedParam, p.total)
	for i, name := range p.names {
		if thrown := catch(func() {
			out[i] = namedParam{value: source.GetValue(name), sqlType: source.GetSqlType(name)}
		}); thrown != nil {
			t := java.Caught(thrown)
			if _, ok := t.(interface {
				As_IllegalArgumentException() *java.IllegalArgumentException
			}); ok {
				invalidAPIUsage("No value supplied for the SQL parameter '" + name + "': " + nullText(t.GetMessage()))
			}
			panic(thrown)
		}
	}
	return out
}

// setNamedValues is PreparedStatementCreatorImpl.setValues.
func setNamedValues(ps *PreparedStatement, params []namedParam) {
	col := int32(1)
	for _, param := range params {
		in, sqlType := param.value, param.sqlType
		if pv, ok := in.(*SqlParameterValue); ok {
			in, sqlType = pv.value, pv.sqlType
		}
		if items, ok := iterable(in); ok && sqlType != TypesArray {
			for _, item := range items {
				if row, ok := item.([]any); ok {
					for _, v := range row {
						setParameterValue(ps, col, sqlType, v)
						col++
					}
				} else {
					setParameterValue(ps, col, sqlType, item)
					col++
				}
			}
			continue
		}
		setParameterValue(ps, col, sqlType, in)
		col++
	}
}

// NamedTemplate is Spring's NamedParameterJdbcTemplate.
type NamedTemplate struct {
	java.Object
	jdbc *Template
}

var namedTemplateClass = java.JDKClass("org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate")

func (n *NamedTemplate) Class_() *java.Class { return namedTemplateClass }

// NewNamedTemplate is new NamedParameterJdbcTemplate(jdbcTemplate).
func NewNamedTemplate(t *Template) *NamedTemplate {
	n := &NamedTemplate{jdbc: t}
	n.SetSelf(n)
	return n
}

// NewNamedTemplateDataSource is new
// NamedParameterJdbcTemplate(dataSource).
func NewNamedTemplateDataSource(ds *DataSource) *NamedTemplate {
	return NewNamedTemplate(NewTemplate(ds))
}

// GetJdbcOperations and GetJdbcTemplate return the wrapped template.
func (n *NamedTemplate) GetJdbcOperations() *Template { return n.jdbc }
func (n *NamedTemplate) GetJdbcTemplate() *Template   { return n.jdbc }

// MapSource is the source Spring makes of a Map argument.
func MapSource(values java.Map) SqlParameterSource {
	if values == nil {
		return emptySource{}
	}
	return NewMapSqlParameterSourceMap(values)
}

// creator is getPreparedStatementCreator: the statement text with "?"
// placeholders and the values to set. keys asks for generated keys:
// nil for none, {"*"} for all, or the column names.
func (n *NamedTemplate) creator(sql string, source SqlParameterSource, keys []string) (string, func(con *Connection) *PreparedStatement) {
	if source == nil {
		source = emptySource{}
	}
	parsed := parseSQL(sql)
	actual := parsed.substitute(source)
	params := parsed.values(source)
	return actual, func(con *Connection) *PreparedStatement {
		ps := con.prepare(actual, keys)
		setNamedValues(ps, params)
		return ps
	}
}

func noSet(*PreparedStatement) {}

// Update is update(sql, SqlParameterSource).
func (n *NamedTemplate) Update(th *java.Thread, sql string, source SqlParameterSource) int32 {
	actual, psc := n.creator(sql, source, nil)
	return n.jdbc.update(th, actual, psc, noSet)
}

// UpdateMap is update(sql, Map).
func (n *NamedTemplate) UpdateMap(th *java.Thread, sql string, values java.Map) int32 {
	return n.Update(th, sql, MapSource(values))
}

// UpdateKeys is update(sql, SqlParameterSource, KeyHolder).
func (n *NamedTemplate) UpdateKeys(th *java.Thread, sql string, source SqlParameterSource, keys *KeyHolder) int32 {
	return n.UpdateKeysColumns(th, sql, source, keys, nil)
}

// UpdateKeysColumns is update(sql, SqlParameterSource, KeyHolder,
// String[] keyColumnNames).
func (n *NamedTemplate) UpdateKeysColumns(th *java.Thread, sql string, source SqlParameterSource, keys *KeyHolder, columns []string) int32 {
	if keys == nil {
		illegalArgument("KeyHolder must not be null")
	}
	returning := columns
	if len(returning) == 0 {
		returning = []string{"*"}
	}
	actual, psc := n.creator(sql, source, returning)
	return n.jdbc.prepared(th, actual, psc, func(ps *PreparedStatement) any { return executeForKeys(ps, keys) }).(int32)
}

func (n *NamedTemplate) query(th *java.Thread, sql string, source SqlParameterSource, extract func(rs *ResultSet) any) any {
	actual, psc := n.creator(sql, source, nil)
	return n.jdbc.queryPrepared(th, actual, psc, noSet, extract)
}

// Query is query(sql, SqlParameterSource, RowMapper).
func (n *NamedTemplate) Query(th *java.Thread, sql string, source SqlParameterSource, rm RowMapper) java.List {
	return asList(n.query(th, sql, source, rows(th, rm)))
}

// QueryMap is query(sql, Map, RowMapper).
func (n *NamedTemplate) QueryMap(th *java.Thread, sql string, values java.Map, rm RowMapper) java.List {
	return n.Query(th, sql, MapSource(values), rm)
}

// QueryNoParams is query(sql, RowMapper).
func (n *NamedTemplate) QueryNoParams(th *java.Thread, sql string, rm RowMapper) java.List {
	return n.Query(th, sql, emptySource{}, rm)
}

// QueryExtract is query(sql, SqlParameterSource, ResultSetExtractor).
func (n *NamedTemplate) QueryExtract(th *java.Thread, sql string, source SqlParameterSource, rse ResultSetExtractor) any {
	return n.query(th, sql, source, extractor(th, rse))
}

// QueryExtractMap is query(sql, Map, ResultSetExtractor).
func (n *NamedTemplate) QueryExtractMap(th *java.Thread, sql string, values java.Map, rse ResultSetExtractor) any {
	return n.QueryExtract(th, sql, MapSource(values), rse)
}

// QueryHandle is query(sql, SqlParameterSource, RowCallbackHandler).
func (n *NamedTemplate) QueryHandle(th *java.Thread, sql string, source SqlParameterSource, rch RowCallbackHandler) {
	n.query(th, sql, source, handler(th, rch))
}

// QueryHandleMap is query(sql, Map, RowCallbackHandler).
func (n *NamedTemplate) QueryHandleMap(th *java.Thread, sql string, values java.Map, rch RowCallbackHandler) {
	n.QueryHandle(th, sql, MapSource(values), rch)
}

// QueryForObject is queryForObject(sql, SqlParameterSource, RowMapper).
func (n *NamedTemplate) QueryForObject(th *java.Thread, sql string, source SqlParameterSource, rm RowMapper) any {
	return nullableSingleResult(n.Query(th, sql, source, rm))
}

// QueryForObjectMap is queryForObject(sql, Map, RowMapper).
func (n *NamedTemplate) QueryForObjectMap(th *java.Thread, sql string, values java.Map, rm RowMapper) any {
	return n.QueryForObject(th, sql, MapSource(values), rm)
}

// QueryForObjectType is queryForObject(sql, SqlParameterSource, Class).
func (n *NamedTemplate) QueryForObjectType(th *java.Thread, sql string, source SqlParameterSource, required *java.Class) any {
	return n.QueryForObject(th, sql, source, SingleColumnRowMapper(required))
}

// QueryForObjectTypeMap is queryForObject(sql, Map, Class).
func (n *NamedTemplate) QueryForObjectTypeMap(th *java.Thread, sql string, values java.Map, required *java.Class) any {
	return n.QueryForObjectType(th, sql, MapSource(values), required)
}

// QueryForMap is queryForMap(sql, SqlParameterSource).
func (n *NamedTemplate) QueryForMap(th *java.Thread, sql string, source SqlParameterSource) java.Map {
	result := n.QueryForObject(th, sql, source, ColumnMapRowMapper())
	if result == nil {
		illegalState("No result map")
	}
	return result.(java.Map)
}

// QueryForMapMap is queryForMap(sql, Map).
func (n *NamedTemplate) QueryForMapMap(th *java.Thread, sql string, values java.Map) java.Map {
	return n.QueryForMap(th, sql, MapSource(values))
}

// QueryForList is queryForList(sql, SqlParameterSource).
func (n *NamedTemplate) QueryForList(th *java.Thread, sql string, source SqlParameterSource) java.List {
	return n.Query(th, sql, source, ColumnMapRowMapper())
}

// QueryForListMap is queryForList(sql, Map).
func (n *NamedTemplate) QueryForListMap(th *java.Thread, sql string, values java.Map) java.List {
	return n.QueryForList(th, sql, MapSource(values))
}

// QueryForListType is queryForList(sql, SqlParameterSource, Class).
func (n *NamedTemplate) QueryForListType(th *java.Thread, sql string, source SqlParameterSource, element *java.Class) java.List {
	return n.Query(th, sql, source, SingleColumnRowMapper(element))
}

// QueryForListTypeMap is queryForList(sql, Map, Class).
func (n *NamedTemplate) QueryForListTypeMap(th *java.Thread, sql string, values java.Map, element *java.Class) java.List {
	return n.QueryForListType(th, sql, MapSource(values), element)
}

// BatchUpdate is batchUpdate(sql, SqlParameterSource[]).
func (n *NamedTemplate) BatchUpdate(th *java.Thread, sql string, batch []SqlParameterSource) []int32 {
	if len(batch) == 0 {
		return []int32{}
	}
	parsed := parseSQL(sql)
	actual := parsed.substitute(batch[0])
	return n.jdbc.batch(th, actual, func() int32 { return int32(len(batch)) }, func(ps *PreparedStatement, i int32) {
		setNamedValues(ps, parsed.values(batch[i]))
	})
}

// BatchUpdateMaps is batchUpdate(sql, Map[]).
func (n *NamedTemplate) BatchUpdateMaps(th *java.Thread, sql string, batch []java.Map) []int32 {
	sources := make([]SqlParameterSource, len(batch))
	for i, m := range batch {
		sources[i] = MapSource(m)
	}
	return n.BatchUpdate(th, sql, sources)
}
