// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// SimpleJdbcInsert is Spring's SimpleJdbcInsert (with AbstractJdbcInsert
// and TableMetaDataContext): an INSERT built from the table's columns,
// which it reads from the database the first time it is used.
//
// What it sends, in order, on first use: getTables for the table name,
// "select current_catalog" if the connection has not asked before,
// getColumns for the table found, then the insert. Later uses send
// only the insert. With generated key columns the insert is prepared
// with those column names, which pgjdbc turns into a RETURNING clause.
// Fixtures: jdbc/pilot-owner-save, jdbc/pilot-visit-rollback,
// jdbc/insert-surface, jdbc/insert-metadata, jdbc/bean-parameter-source.
type SimpleJdbcInsert struct {
	java.Object
	tpl *Template

	table, schema, catalog string // java.NullString when not set
	declared               []string
	keys                   []string
	accessMetaData         bool
	quote                  bool

	compiled     bool
	insertString string
	insertTypes  []int32

	// What the metadata gave.
	columns     []string
	parameters  []tableColumn
	keysWereSet bool
}

var simpleJdbcInsertClass = java.JDKClass("org.springframework.jdbc.core.simple.SimpleJdbcInsert")

func (s *SimpleJdbcInsert) Class_() *java.Class { return simpleJdbcInsertClass }

// NewSimpleJdbcInsert is new SimpleJdbcInsert(dataSource).
func NewSimpleJdbcInsert(ds *DataSource) *SimpleJdbcInsert {
	return NewSimpleJdbcInsertTemplate(NewTemplate(ds))
}

// NewSimpleJdbcInsertTemplate is new SimpleJdbcInsert(jdbcTemplate).
func NewSimpleJdbcInsertTemplate(t *Template) *SimpleJdbcInsert {
	if t == nil {
		illegalArgument("JdbcTemplate must not be null")
	}
	s := &SimpleJdbcInsert{tpl: t, table: java.NullString, schema: java.NullString, catalog: java.NullString,
		accessMetaData: true, insertTypes: []int32{}, keys: []string{}}
	s.SetSelf(s)
	return s
}

// GetJdbcTemplate is getJdbcTemplate.
func (s *SimpleJdbcInsert) GetJdbcTemplate() *Template { return s.tpl }

func (s *SimpleJdbcInsert) checkModifiable() {
	if s.compiled {
		invalidAPIUsage("Configuration cannot be altered once the class has been compiled or used")
	}
}

// SetTableName, SetSchemaName, SetCatalogName, SetColumnNames,
// SetGeneratedKeyName and SetGeneratedKeyNames are AbstractJdbcInsert's
// setters: refused once the insert has been compiled or used.
func (s *SimpleJdbcInsert) SetTableName(name string) {
	s.checkModifiable()
	s.table = name
}

func (s *SimpleJdbcInsert) SetSchemaName(name string) {
	s.checkModifiable()
	s.schema = name
}

func (s *SimpleJdbcInsert) SetCatalogName(name string) {
	s.checkModifiable()
	s.catalog = name
}

func (s *SimpleJdbcInsert) SetColumnNames(names java.List) {
	s.checkModifiable()
	s.declared = s.declared[:0]
	for _, n := range names.ToArray() {
		s.declared = append(s.declared, n.(string))
	}
}

func (s *SimpleJdbcInsert) SetGeneratedKeyName(name string) {
	s.checkModifiable()
	s.keys = []string{name}
}

func (s *SimpleJdbcInsert) SetGeneratedKeyNames(names []string) {
	s.checkModifiable()
	s.keys = names
}

// SetAccessTableColumnMetaData, SetQuoteIdentifiers and
// SetOverrideIncludeSynonymsDefault may be called at any time.
func (s *SimpleJdbcInsert) SetAccessTableColumnMetaData(on bool) { s.accessMetaData = on }
func (s *SimpleJdbcInsert) SetQuoteIdentifiers(on bool)          { s.quote = on }

// SetOverrideIncludeSynonymsDefault only concerns Oracle.
func (s *SimpleJdbcInsert) SetOverrideIncludeSynonymsDefault(bool) {}

// GetTableName, GetSchemaName and GetCatalogName return
// java.NullString when not set.
func (s *SimpleJdbcInsert) GetTableName() string   { return s.table }
func (s *SimpleJdbcInsert) GetSchemaName() string  { return s.schema }
func (s *SimpleJdbcInsert) GetCatalogName() string { return s.catalog }

// GetColumnNames is getColumnNames: the declared columns, unmodifiable.
func (s *SimpleJdbcInsert) GetColumnNames() java.List {
	items := make([]any, len(s.declared))
	for i, n := range s.declared {
		items[i] = n
	}
	return java.CollectionsUnmodifiableList(java.ArraysAsList(items))
}

// GetGeneratedKeyNames is getGeneratedKeyNames.
func (s *SimpleJdbcInsert) GetGeneratedKeyNames() []string { return s.keys }

// GetInsertString is getInsertString: empty before compilation.
func (s *SimpleJdbcInsert) GetInsertString() string { return s.insertString }

// GetInsertTypes is getInsertTypes.
func (s *SimpleJdbcInsert) GetInsertTypes() []int32 { return s.insertTypes }

// IsQuoteIdentifiers is isQuoteIdentifiers.
func (s *SimpleJdbcInsert) IsQuoteIdentifiers() bool { return s.quote }

// IsCompiled is isCompiled.
func (s *SimpleJdbcInsert) IsCompiled() bool { return s.compiled }

// The fluent configuration of SimpleJdbcInsert.
func (s *SimpleJdbcInsert) WithTableName(name string) *SimpleJdbcInsert {
	s.SetTableName(name)
	return s
}

func (s *SimpleJdbcInsert) WithSchemaName(name string) *SimpleJdbcInsert {
	s.SetSchemaName(name)
	return s
}

func (s *SimpleJdbcInsert) WithCatalogName(name string) *SimpleJdbcInsert {
	s.SetCatalogName(name)
	return s
}

func (s *SimpleJdbcInsert) UsingColumns(names []string) *SimpleJdbcInsert {
	s.checkModifiable()
	s.declared = append([]string{}, names...)
	return s
}

func (s *SimpleJdbcInsert) UsingGeneratedKeyColumns(names []string) *SimpleJdbcInsert {
	s.SetGeneratedKeyNames(names)
	return s
}

func (s *SimpleJdbcInsert) UsingQuotedIdentifiers() *SimpleJdbcInsert {
	s.quote = true
	return s
}

func (s *SimpleJdbcInsert) WithoutTableColumnMetaDataAccess() *SimpleJdbcInsert {
	s.accessMetaData = false
	return s
}

func (s *SimpleJdbcInsert) IncludeSynonymsForTableColumnMetaData() *SimpleJdbcInsert { return s }

// Compile is compile: reads the table's metadata and builds the
// statement, once.
func (s *SimpleJdbcInsert) Compile(th *java.Thread) {
	if s.compiled {
		return
	}
	if s.table == java.NullString {
		invalidAPIUsage("Table name is required")
	}
	if s.quote && len(s.declared) == 0 {
		invalidAPIUsage("Explicit column names must be provided when using quoted identifiers")
	}
	s.processMetaData(th)
	s.insertString = s.createInsertString()
	s.insertTypes = s.createInsertTypes()
	s.compiled = true
}

// processMetaData is TableMetaDataContext.processMetaData with
// TableMetaDataProviderFactory and PostgresTableMetaDataProvider.
func (s *SimpleJdbcInsert) processMetaData(th *java.Thread) {
	ds := s.tpl.ds
	// JdbcUtils.extractDatabaseMetaData: the connection of the current
	// transaction, or one of its own.
	var con *Connection
	if thrown := catch(func() { con = getConnection(th, ds) }); thrown != nil {
		cause := java.Caught(thrown)
		if cause == nil {
			panic(thrown)
		}
		meta := java.New2((*MetaDataAccessException).InitMC, "Could not get Connection for extracting meta-data", cause)
		throwJava(dao.NewCause[dao.DataAccessResourceFailureException]("Error retrieving database meta-data", meta))
	}
	thrown := catch(func() {
		s.parameters = nil
		if s.accessMetaData {
			s.locateTable(con)
		}
	})
	releaseConnection(th, con, ds)
	if thrown != nil {
		if sq := asSQLException(thrown); sq != nil {
			meta := java.New2((*MetaDataAccessException).InitMC, "Error while extracting DatabaseMetaData", java.Throwable(sq))
			throwJava(dao.NewCause[dao.DataAccessResourceFailureException]("Error retrieving database meta-data", meta))
		}
		panic(thrown)
	}
	s.columns = s.reconcileColumns()
}

// lower is GenericTableMetaDataProvider.identifierNameToUse for a
// database that stores identifiers in lower case, as PostgreSQL does.
func lowerIdentifier(name string) string {
	if name == java.NullString {
		return name
	}
	return java.StringToLowerCase(name)
}

// locateTable is GenericTableMetaDataProvider
// .locateTableAndProcessMetaData and processTableColumns. A failed
// metadata query is logged by Spring and leaves the insert without
// column metadata.
func (s *SimpleJdbcInsert) locateTable(con *Connection) {
	var tables []tableRef
	if thrown := catch(func() {
		tables = con.metaTables(lowerIdentifier(s.catalog), lowerIdentifier(s.schema), lowerIdentifier(s.table))
	}); thrown != nil {
		if asSQLException(thrown) == nil {
			panic(thrown)
		}
		tables = nil
	}
	if len(tables) == 0 {
		return
	}
	user := con.ds.opts.User
	// Keyed by schema in upper case; a later table of the same schema
	// replaces an earlier one, as in Spring's map.
	bySchema := java.NewHashMap()
	for _, t := range tables {
		key := java.StringToUpperCase(user)
		if t.schema != java.NullString {
			key = java.StringToUpperCase(t.schema)
		}
		bySchema.Put(key, t)
	}
	var found tableRef
	switch {
	case s.schema != java.NullString:
		t := bySchema.Get(java.StringToUpperCase(s.schema))
		if t == nil {
			throwJava(dao.New[dao.DataAccessResourceFailureException]("Unable to locate table meta-data for '" +
				s.table + "' in the '" + s.schema + "' schema"))
		}
		found = t.(tableRef)
	case bySchema.Size() == 1:
		found = bySchema.Values().ToArray()[0].(tableRef)
	default:
		// The default schema: the user's name (as it is, then in upper
		// case), then PUBLIC, then DBO.
		var t any
		for _, key := range []string{user, java.StringToUpperCase(user), "PUBLIC", "DBO"} {
			if t = bySchema.Get(key); t != nil {
				break
			}
		}
		if t == nil {
			throwJava(dao.New[dao.DataAccessResourceFailureException]("Unable to locate table meta-data for '" +
				s.table + "' in the default schema"))
		}
		found = t.(tableRef)
	}
	schema := found.schema
	if schema == java.NullString {
		schema = user
	}
	if thrown := catch(func() {
		s.parameters = con.metaColumns(found.catalog, schema, lowerIdentifier(found.table))
	}); thrown != nil {
		if asSQLException(thrown) == nil {
			panic(thrown)
		}
		s.parameters = nil
	}
}

func upperSet(names []string) map[string]bool {
	set := map[string]bool{}
	for _, n := range names {
		set[java.StringToUpperCase(n)] = true
	}
	return set
}

// reconcileColumns is TableMetaDataContext.reconcileColumnsToUse.
func (s *SimpleJdbcInsert) reconcileColumns() []string {
	s.keysWereSet = len(s.keys) > 0
	keys := upperSet(s.keys)
	if len(s.declared) > 0 {
		if springMajor >= 7 {
			// Spring Framework 7 refuses declared columns that are
			// generated key columns; 6.2 builds the statement with
			// them. Fixture: jdbc/insert-metadata on both lines.
			var overlapping []string
			for _, column := range s.declared {
				if keys[java.StringToUpperCase(column)] {
					overlapping = append(overlapping, column)
				}
			}
			if len(overlapping) > 0 {
				invalidAPIUsage("Declared columns [" + strings.Join(overlapping, ", ") +
					"] must not overlap with generated key columns")
			}
		}
		return append([]string{}, s.declared...)
	}
	var columns []string
	for _, p := range s.parameters {
		if !keys[java.StringToUpperCase(p.name)] {
			columns = append(columns, p.name)
		}
	}
	return columns
}

// createInsertString is TableMetaDataContext.createInsertString.
func (s *SimpleJdbcInsert) createInsertString() string {
	keys := upperSet(s.keys)
	quote := ""
	if s.quote {
		quote = metaIdentifierQuote
	}
	var b strings.Builder
	b.WriteString("INSERT INTO ")
	if s.catalog != java.NullString {
		b.WriteString(quote + s.catalog + quote + ".")
	}
	if s.schema != java.NullString {
		b.WriteString(quote + s.schema + quote + ".")
	}
	b.WriteString(quote + s.table + quote + " (")
	count := 0
	for _, column := range s.columns {
		if keys[java.StringToUpperCase(column)] {
			continue
		}
		count++
		if count > 1 {
			b.WriteString(", ")
		}
		b.WriteString(quote + column + quote)
	}
	b.WriteString(") VALUES(")
	if count < 1 && !s.keysWereSet {
		message := "Unable to locate columns for table '" + s.table + "' so an insert statement can't be generated."
		if s.accessMetaData {
			message += " Consider specifying explicit column names -- for example, via SimpleJdbcInsert#usingColumns()."
		}
		invalidAPIUsage(message)
	}
	for i := 0; i < count; i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("?")
	}
	b.WriteString(")")
	return b.String()
}

// createInsertTypes is TableMetaDataContext.createInsertTypes: the SQL
// type the metadata gives each column, unknown without metadata.
func (s *SimpleJdbcInsert) createInsertTypes() []int32 {
	byName := map[string]int32{}
	for _, p := range s.parameters {
		byName[java.StringToUpperCase(p.name)] = p.sqlType
	}
	types := make([]int32, len(s.columns))
	for i, column := range s.columns {
		if t, ok := byName[java.StringToUpperCase(column)]; ok {
			types[i] = t
		} else {
			types[i] = TypeUnknown
		}
	}
	return types
}

// typedValue is SqlParameterSourceUtils.getTypedValue.
func typedValue(source SqlParameterSource, name string) any {
	sqlType := source.GetSqlType(name)
	if sqlType == TypeUnknown {
		return source.GetValue(name)
	}
	value := NewSqlParameterValue(sqlType, source.GetValue(name))
	if named, ok := source.(interface{ GetTypeName(name string) string }); ok {
		value.typeName = named.GetTypeName(name)
	}
	return value
}

// valuesFromSource is TableMetaDataContext
// .matchInParameterValuesWithInsertColumns(SqlParameterSource): a
// column takes the value of the parameter of its own name, of its name
// in lower case, of the property name its underscores make, or of any
// parameter that differs only in case; otherwise null.
func (s *SimpleJdbcInsert) valuesFromSource(source SqlParameterSource) []any {
	insensitive := map[string]string{}
	for _, name := range source.GetParameterNames() {
		insensitive[java.StringToLowerCase(name)] = name
	}
	values := make([]any, 0, len(s.columns))
	for _, column := range s.columns {
		lower := java.StringToLowerCase(column)
		property := underscoreToProperty(column)
		switch {
		case source.HasValue(column):
			values = append(values, typedValue(source, column))
		case source.HasValue(lower):
			values = append(values, typedValue(source, lower))
		case source.HasValue(property):
			values = append(values, typedValue(source, property))
		default:
			if name, ok := insensitive[lower]; ok {
				values = append(values, typedValue(source, name))
			} else {
				values = append(values, nil)
			}
		}
	}
	return values
}

// valuesFromMap is matchInParameterValuesWithInsertColumns(Map).
func (s *SimpleJdbcInsert) valuesFromMap(args java.Map) []any {
	values := make([]any, 0, len(s.columns))
	for _, column := range s.columns {
		value := args.Get(column)
		if value == nil {
			value = args.Get(java.StringToLowerCase(column))
		}
		if value == nil {
			for _, e := range args.EntrySet().ToArray() {
				entry := e.(java.MapEntry)
				if key, ok := entry.GetKey().(string); ok && java.StringEqualsIgnoreCase(column, key) {
					value = entry.GetValue()
					break
				}
			}
		}
		values = append(values, value)
	}
	return values
}

func (s *SimpleJdbcInsert) setValues(ps *PreparedStatement, values []any) {
	for i, value := range values {
		sqlType := TypeUnknown
		if i < len(s.insertTypes) {
			sqlType = s.insertTypes[i]
		}
		setParameterValue(ps, int32(i+1), sqlType, value)
	}
}

func (s *SimpleJdbcInsert) insert(th *java.Thread, values []any) int32 {
	return s.tpl.UpdateArgTypes(th, s.insertString, values, s.insertTypes)
}

// insertReturningKeys is executeInsertAndReturnKeyHolderInternal on a
// database whose driver returns generated keys, as pgjdbc does.
func (s *SimpleJdbcInsert) insertReturningKeys(th *java.Thread, values []any) *KeyHolder {
	holder := NewKeyHolder()
	s.tpl.UpdateCreatorKeys(th, func(th *java.Thread, con *Connection) *PreparedStatement {
		if len(s.keys) < 1 {
			invalidAPIUsage("Generated Key Name(s) not specified. " +
				"Using the generated keys features requires specifying the name(s) of the generated column(s).")
		}
		ps := con.PrepareStatementColumns(s.insertString, s.keys)
		s.setValues(ps, values)
		return ps
	}, holder)
	return holder
}

func (s *SimpleJdbcInsert) insertReturningKey(th *java.Thread, values []any) any {
	holder := s.insertReturningKeys(th, values)
	key := holder.GetKey()
	if key == nil {
		throwJava(dao.New[dao.DataIntegrityViolationException](
			"Unable to retrieve the generated key for the insert: " + s.insertString))
	}
	return key
}

// Execute is execute(Map<String, ?> args).
func (s *SimpleJdbcInsert) Execute(th *java.Thread, args java.Map) int32 {
	s.Compile(th)
	return s.insert(th, s.valuesFromMap(args))
}

// ExecuteSource is execute(SqlParameterSource).
func (s *SimpleJdbcInsert) ExecuteSource(th *java.Thread, source SqlParameterSource) int32 {
	s.Compile(th)
	return s.insert(th, s.valuesFromSource(source))
}

// ExecuteAndReturnKey is executeAndReturnKey(Map<String, ?> args): the
// generated key, a Number.
func (s *SimpleJdbcInsert) ExecuteAndReturnKey(th *java.Thread, args java.Map) any {
	s.Compile(th)
	return s.insertReturningKey(th, s.valuesFromMap(args))
}

// ExecuteAndReturnKeySource is executeAndReturnKey(SqlParameterSource).
func (s *SimpleJdbcInsert) ExecuteAndReturnKeySource(th *java.Thread, source SqlParameterSource) any {
	s.Compile(th)
	return s.insertReturningKey(th, s.valuesFromSource(source))
}

// ExecuteAndReturnKeyHolder is executeAndReturnKeyHolder(Map).
func (s *SimpleJdbcInsert) ExecuteAndReturnKeyHolder(th *java.Thread, args java.Map) *KeyHolder {
	s.Compile(th)
	return s.insertReturningKeys(th, s.valuesFromMap(args))
}

// ExecuteAndReturnKeyHolderSource is
// executeAndReturnKeyHolder(SqlParameterSource).
func (s *SimpleJdbcInsert) ExecuteAndReturnKeyHolderSource(th *java.Thread, source SqlParameterSource) *KeyHolder {
	s.Compile(th)
	return s.insertReturningKeys(th, s.valuesFromSource(source))
}

func (s *SimpleJdbcInsert) batch(th *java.Thread, rows [][]any) []int32 {
	return s.tpl.batch(th, s.insertString, func() int32 { return int32(len(rows)) }, func(ps *PreparedStatement, i int32) {
		s.setValues(ps, rows[i])
	})
}

// ExecuteBatch is executeBatch(Map<String, ?>... batch).
func (s *SimpleJdbcInsert) ExecuteBatch(th *java.Thread, batch []java.Map) []int32 {
	s.Compile(th)
	rows := make([][]any, len(batch))
	for i, args := range batch {
		rows[i] = s.valuesFromMap(args)
	}
	return s.batch(th, rows)
}

// ExecuteBatchSources is executeBatch(SqlParameterSource... batch).
func (s *SimpleJdbcInsert) ExecuteBatchSources(th *java.Thread, batch []SqlParameterSource) []int32 {
	s.Compile(th)
	rows := make([][]any, len(batch))
	for i, source := range batch {
		rows[i] = s.valuesFromSource(source)
	}
	return s.batch(th, rows)
}

// MetaDataAccessException is Spring's checked exception of that name
// (org.springframework.jdbc.support): database metadata could not be
// read. It reaches an application only as the cause of a
// DataAccessResourceFailureException.
type MetaDataAccessException struct{ java.Exception }

var metaDataAccessExceptionClass = java.JDKClass("org.springframework.jdbc.support.MetaDataAccessException")

func (e *MetaDataAccessException) As_MetaDataAccessException() *MetaDataAccessException { return e }
func (e *MetaDataAccessException) Class_() *java.Class                                  { return metaDataAccessExceptionClass }
