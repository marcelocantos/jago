// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// catalogue is what the driver has looked up in the system catalogue
// for a data source: types it does not know by OID and which columns
// have a sequence default.
type catalogue struct {
	mu     sync.Mutex
	types  map[uint32]typeInfo
	serial map[[2]uint32]bool
}

var catalogues sync.Map // *DataSource -> *catalogue

func (ds *DataSource) catalogue() *catalogue {
	c, _ := catalogues.LoadOrStore(ds, &catalogue{types: map[uint32]typeInfo{}, serial: map[[2]uint32]bool{}})
	return c.(*catalogue)
}

// lookupType describes a type the driver does not know by OID. Like
// pgjdbc, it asks the catalogue once per type: an enum is read as a
// string, an array as an array, anything else as an object of the
// type's name.
func (ds *DataSource) lookupType(con *Connection, oid uint32) typeInfo {
	cat := ds.catalogue()
	cat.mu.Lock()
	info, ok := cat.types[oid]
	cat.mu.Unlock()
	if ok {
		return info
	}
	st := pgwire.Prepare(con.pc, "SELECT n.nspname = ANY(current_schemas(true)), n.nspname, t.typname, t.typtype, "+
		"t.typinput = 'pg_catalog.array_in'::regproc "+
		"FROM pg_catalog.pg_type t JOIN pg_catalog.pg_namespace n ON t.typnamespace = n.oid WHERE t.oid = ?", nil)
	check(st.SetParam(1, pgwire.Param{OID: oidOID, Text: strconv.FormatUint(uint64(oid), 10)}))
	res, err := st.ExecuteQuery(con.ctx, "")
	check(err)
	info = typeInfo{"unknown", TypesOther, "java.lang.Object"}
	if len(res.Rows) > 0 {
		row := res.Rows[0]
		info.name = string(row[2])
		if string(row[0]) != "t" {
			info.name = `"` + string(row[1]) + `"."` + info.name + `"`
		}
		switch {
		case string(row[4]) == "t":
			info.sqlType, info.class = TypesArray, "java.sql.Array"
		case string(row[3]) == "e":
			info.sqlType, info.class = TypesVarchar, "java.lang.String"
		case string(row[3]) == "c":
			info.sqlType = TypesStruct
		case string(row[3]) == "d":
			info.sqlType = TypesDistinct
		}
		if info.name == "hstore" {
			// TypeInfoCache's pgNameToJavaClass.
			info.class = "java.util.Map"
		}
	}
	cat.mu.Lock()
	cat.types[oid] = info
	cat.mu.Unlock()
	return info
}

// autoIncrement says whether a table column has a sequence default or
// is an identity column, which pgjdbc reports as a serial type.
func (ds *DataSource) autoIncrement(con *Connection, f *pgwire.Field) bool {
	cat := ds.catalogue()
	key := [2]uint32{f.TableOID, uint32(f.ColumnNumber)}
	cat.mu.Lock()
	v, ok := cat.serial[key]
	cat.mu.Unlock()
	if ok {
		return v
	}
	sql := fmt.Sprintf("SELECT c.oid, a.attnum, a.attname, c.relname, n.nspname, "+
		"a.attnotnull OR (t.typtype = 'd' AND t.typnotnull), "+
		"a.attidentity != '' OR pg_catalog.pg_get_expr(d.adbin, d.adrelid) LIKE '%%nextval(%%' "+
		"FROM pg_catalog.pg_class c "+
		"JOIN pg_catalog.pg_namespace n ON (c.relnamespace = n.oid) "+
		"JOIN pg_catalog.pg_attribute a ON (c.oid = a.attrelid) "+
		"JOIN pg_catalog.pg_type t ON (a.atttypid = t.oid) "+
		"LEFT JOIN pg_catalog.pg_attrdef d ON (d.adrelid = a.attrelid AND d.adnum = a.attnum) "+
		"JOIN (SELECT %d AS oid , %d AS attnum) vals ON (c.oid = vals.oid AND a.attnum = vals.attnum) ", f.TableOID, f.ColumnNumber)
	res, err := pgwire.NewStatement(con.pc).ExecuteQuery(con.ctx, sql)
	check(err)
	v = len(res.Rows) > 0 && string(res.Rows[0][6]) == "t"
	cat.mu.Lock()
	cat.serial[key] = v
	cat.mu.Unlock()
	return v
}

// GetObjectClass is getObject(index, Class): pgjdbc supports a fixed
// table of class and column type pairs and refuses the rest.
func (rs *ResultSet) GetObjectClass(index int32, class *java.Class) any {
	if class == nil {
		psql("type is null", "22023")
	}
	rs.raw(index) // position and range checks
	info := rs.typeInfo(index)
	sqlType, oid := info.sqlType, rs.oid(index)
	name := class.GetName()
	unsupported := func() {
		psql("conversion to "+class.ToString()+" from "+info.name+" not supported", "22023")
	}
	need := func(ok bool) {
		if !ok {
			unsupported()
		}
	}
	null := func() bool { return rs.raw(index) == nil }
	switch name {
	case "java.math.BigDecimal":
		need(sqlType == TypesNumeric || sqlType == TypesDecimal)
		if d := rs.GetBigDecimal(index); d != nil {
			return d
		}
		return nil
	case "java.lang.String":
		need(sqlType == TypesChar || sqlType == TypesVarchar)
		if null() {
			return nil
		}
		return rs.GetString(index)
	case "java.lang.Boolean":
		need(sqlType == TypesBoolean || sqlType == TypesBit)
		if null() {
			return nil
		}
		return java.BoxBool(rs.GetBoolean(index))
	case "java.lang.Short":
		need(sqlType == TypesSmallint)
		if null() {
			return nil
		}
		return java.BoxShort(rs.GetShort(index))
	case "java.lang.Integer":
		need(sqlType == TypesInteger || sqlType == TypesSmallint)
		if null() {
			return nil
		}
		return java.BoxInt(rs.GetInt(index))
	case "java.lang.Long":
		need(sqlType == TypesBigint)
		if null() {
			return nil
		}
		return java.BoxLong(rs.GetLong(index))
	case "java.math.BigInteger":
		need(sqlType == TypesBigint)
		if null() {
			return nil
		}
		return java.BigIntegerValueOf(rs.GetLong(index))
	case "java.lang.Float":
		need(sqlType == TypesReal)
		if null() {
			return nil
		}
		return java.BoxFloat(rs.GetFloat(index))
	case "java.lang.Double":
		need(sqlType == TypesFloat || sqlType == TypesDouble)
		if null() {
			return nil
		}
		return java.BoxDouble(rs.GetDouble(index))
	case "java.sql.Date":
		need(sqlType == TypesDate)
		if d := rs.GetDate(index); d != nil {
			return d
		}
		return nil
	case "java.sql.Time":
		need(sqlType == TypesTime)
		if t := rs.GetTime(index); t != nil {
			return t
		}
		return nil
	case "java.sql.Timestamp":
		need(sqlType == TypesTimestamp)
		if t := rs.GetTimestamp(index); t != nil {
			return t
		}
		return nil
	case "[B":
		need(sqlType == TypesBinary || sqlType == TypesVarbinary || sqlType == TypesLongvarbinary)
		if b := rs.GetBytes(index); b != nil {
			return b
		}
		return nil
	case "java.sql.Array":
		need(sqlType == TypesArray)
		if null() {
			return nil
		}
		return rs.GetObject(index)
	case "java.util.UUID":
		// pgjdbc casts whatever getObject returns.
		obj := rs.GetObject(index)
		if obj != nil && className(obj) != "java.util.UUID" {
			throwJava(java.New1((*java.ClassCastException).InitM, "Cannot cast "+className(obj)+" to java.util.UUID"))
		}
		return obj
	case "java.time.LocalDate", "java.time.LocalTime", "java.time.LocalDateTime", "java.time.OffsetDateTime", "java.time.OffsetTime":
		// For the java.time classes pgjdbc looks at the value first.
		v := rs.raw(index)
		if v == nil {
			return nil
		}
		ok := false
		switch name {
		case "java.time.LocalDate":
			ok = sqlType == TypesDate || oid == oidTimestamp
		case "java.time.LocalTime":
			ok = oid == oidTime
		case "java.time.LocalDateTime":
			ok = oid == oidTimestamp
		case "java.time.OffsetDateTime":
			ok = oid == oidTimestamp || oid == oidTimestamptz || oid == oidTimetz
		case "java.time.OffsetTime":
			ok = oid == oidTimetz
		}
		if !ok {
			psql("Cannot convert the column of type "+pgOidName(oid)+" to requested type "+name+".", "42821")
		}
		if rs.isBinary(index) {
			return rs.binaryJavaTime(index, name, v)
		}
		text := string(v)
		if text == "infinity" || text == "-infinity" {
			return infinityJavaTime(name, text == "infinity")
		}
		p := parseBackendTimestamp(text)
		switch name {
		case "java.time.LocalDate":
			return newValue(name, isoLocalDate(time.Date(p.calendarYear(), time.Month(p.month), p.day, 0, 0, 0, 0, time.UTC)))
		case "java.time.LocalTime":
			// "24:00:00" is LocalTime.MAX on both the text and the
			// binary reader (TimestampUtils.toLocalTime).
			if p.hour >= 24 {
				return java.LocalTimeOf(23, 59, 59, 999999999)
			}
			return newValue(name, isoLocalTime(p.hour, p.minute, p.second, p.nanos))
		case "java.time.LocalDateTime":
			return newValue(name, isoLocalDateTime(time.Date(p.calendarYear(), time.Month(p.month), p.day, p.hour, p.minute, p.second, p.nanos, time.UTC)))
		case "java.time.OffsetTime":
			return rs.readOffsetTime(text, p)
		}
		if oid == oidTimetz {
			// OffsetDateTime.of on 1970-01-01, at the value's own offset
			// (TimestampUtils.toOffsetDateTime).
			return newValue(name, "1970-01-01T"+localTimeOf(p).ToString()+zoneOffsetOfTotalSeconds(int64(p.offset)).ToString())
		}
		// pgjdbc returns the instant at offset zero; a timestamp
		// without zone is read as if it were UTC.
		at := time.Date(p.calendarYear(), time.Month(p.month), p.day, p.hour, p.minute, p.second, p.nanos, time.FixedZone("", p.offset)).UTC()
		return newValue(name, isoLocalDateTime(at)+"Z")
	}
	unsupported()
	return nil
}

// infinityJavaTime is the java.time value pgjdbc returns for the
// words infinity and -infinity: the class's own maximum or minimum.
// Fixture: jdbc/time-edges.
func infinityJavaTime(class string, positive bool) any {
	switch class {
	case "java.time.LocalDate":
		if positive {
			return java.LocalDateOf(999999999, 12, 31)
		}
		return java.LocalDateOf(-999999999, 1, 1)
	case "java.time.LocalDateTime":
		if positive {
			return java.LocalDateTimeOf(999999999, 12, 31, 23, 59, 59, 999999999)
		}
		return java.LocalDateTimeOf(-999999999, 1, 1, 0, 0, 0, 0)
	case "java.time.OffsetDateTime":
		if positive {
			return java.OffsetDateTimeOfFields(999999999, 12, 31, 23, 59, 59, 999999999, java.ZoneOffsetOfTotalSeconds(-18*3600))
		}
		return java.OffsetDateTimeOfFields(-999999999, 1, 1, 0, 0, 0, 0, java.ZoneOffsetOfTotalSeconds(18*3600))
	}
	psql("conversion to class "+class+" from infinity not supported", "22023")
	return nil
}

// offsetTime is java.time.OffsetTime. rt/java has no such type; the
// observable parts are the class name and toString, which is the
// local time's text followed by the offset's.
type offsetTime struct {
	java.Object
	clock  *java.LocalTime
	offset *java.ZoneOffset
}

var offsetTimeClass = java.JDKClass("java.time.OffsetTime")

func (o *offsetTime) Class_() *java.Class { return offsetTimeClass }
func (o *offsetTime) ToString() string    { return o.clock.ToString() + o.offset.ToString() }

func newOffsetTime(clock *java.LocalTime, offset *java.ZoneOffset) *offsetTime {
	o := &offsetTime{clock: clock, offset: offset}
	o.SetSelf(o)
	return o
}

// readOffsetTime is getObject(OffsetTime.class) of a timetz in text
// form (TimestampUtils.toOffsetTime): a text that begins 24:00:00 is
// OffsetTime.MAX, 23:59:59.999999999-18:00; anything else is
// OffsetTime.of the parsed fields.
func (rs *ResultSet) readOffsetTime(text string, p parsed) any {
	if strings.HasPrefix(text, "24:00:00") {
		return newOffsetTime(java.LocalTimeOf(23, 59, 59, 999999999), java.ZoneOffsetOfTotalSeconds(-18*3600))
	}
	return newOffsetTime(localTimeOf(p), zoneOffsetOfTotalSeconds(int64(p.offset)))
}

// localTimeOf is LocalTime.of with its range check on the hour.
func localTimeOf(p parsed) *java.LocalTime {
	if p.hour > 23 {
		throwJava(java.NewDateTimeException(fmt.Sprintf("Invalid value for HourOfDay (valid values 0 - 23): %d", p.hour)))
	}
	return java.LocalTimeOf(int32(p.hour), int32(p.minute), int32(p.second), int32(p.nanos))
}

// binaryJavaTime is getObject(index, class) of a binary column for the
// java.time classes (PgResultSet.getLocalDate, getLocalTime,
// getLocalDateTime, getOffsetDateTime, getOffsetTime).
func (rs *ResultSet) binaryJavaTime(index int32, class string, v []byte) any {
	oid := rs.oid(index)
	switch class {
	case "java.time.LocalDate":
		switch oid {
		case oidDate:
			return toLocalDateBin(v)
		case oidTimestamp:
			if ldt, ok := toLocalDateTimeBin(v).(*java.LocalDateTime); ok {
				return ldt.ToLocalDate()
			}
		}
	case "java.time.LocalTime":
		if oid == oidTime {
			return toLocalTimeBin(v)
		}
	case "java.time.LocalDateTime":
		if oid == oidTimestamp {
			return toLocalDateTimeBin(v)
		}
	case "java.time.OffsetDateTime":
		switch oid {
		case oidTimestamp, oidTimestamptz:
			return toOffsetDateTimeBin(v)
		case oidTimetz:
			t := toOffsetTimeBin(v)
			return newValue("java.time.OffsetDateTime", "1970-01-01T"+t.clock.ToString()+t.offset.ToString())
		}
	case "java.time.OffsetTime":
		if oid == oidTimetz {
			return toOffsetTimeBin(v)
		}
	}
	psql("Cannot convert the column of type "+pgOidName(oid)+" to requested type "+class+".", "42821")
	return nil
}

// oidConstantName is pgjdbc's Oid.toString: the constant name of a type, with
// _ARRAY for an array type.
func oidConstantName(typeName string) string {
	if elem, ok := strings.CutPrefix(typeName, "_"); ok {
		return strings.ToUpper(elem) + "_ARRAY"
	}
	return strings.ToUpper(typeName)
}

// isInstance is Class.isInstance for the classes a column value can
// have.
func isInstance(class *java.Class, v any) bool {
	name := class.GetName()
	if name == "java.lang.Object" {
		return true
	}
	actual := className(v)
	if actual == name {
		return true
	}
	switch name {
	case "java.lang.Number":
		switch v.(type) {
		case *int32, *int64, *int16, *int8, *float32, *float64, *java.BigDecimal, *java.BigInteger:
			return true
		}
	case "java.util.Date":
		switch v.(type) {
		case *Timestamp, *Date, *Time:
			return true
		}
	case "java.lang.CharSequence", "java.lang.Comparable", "java.io.Serializable":
		_, ok := v.(string)
		return ok || name != "java.lang.CharSequence"
	case "int":
		return actual == "java.lang.Integer"
	case "long":
		return actual == "java.lang.Long"
	case "short":
		return actual == "java.lang.Short"
	case "byte":
		return actual == "java.lang.Byte"
	case "double":
		return actual == "java.lang.Double"
	case "float":
		return actual == "java.lang.Float"
	case "boolean":
		return actual == "java.lang.Boolean"
	}
	return false
}

// getResultSetValue is Spring's JdbcUtils.getResultSetValue(rs, index):
// the column as the driver's default class.
func getResultSetValue(rs *ResultSet, index int32) any {
	return rs.GetObject(index)
}

// getResultSetValueTyped is JdbcUtils.getResultSetValue(rs, index,
// requiredType).
func getResultSetValueTyped(rs *ResultSet, index int32, required *java.Class) any {
	if required == nil {
		return getResultSetValue(rs, index)
	}
	var value any
	name := required.GetName()
	switch name {
	case "java.lang.String":
		if s := rs.GetString(index); s != java.NullString {
			return s
		}
		return nil
	case "boolean", "java.lang.Boolean":
		value = java.BoxBool(rs.GetBoolean(index))
	case "byte", "java.lang.Byte":
		value = java.BoxByte(rs.GetByte(index))
	case "short", "java.lang.Short":
		value = java.BoxShort(rs.GetShort(index))
	case "int", "java.lang.Integer":
		value = java.BoxInt(rs.GetInt(index))
	case "long", "java.lang.Long":
		value = java.BoxLong(rs.GetLong(index))
	case "float", "java.lang.Float":
		value = java.BoxFloat(rs.GetFloat(index))
	case "double", "java.lang.Double", "java.lang.Number":
		value = java.BoxDouble(rs.GetDouble(index))
	case "java.math.BigDecimal":
		if d := rs.GetBigDecimal(index); d != nil {
			return d
		}
		return nil
	case "java.sql.Date":
		if d := rs.GetDate(index); d != nil {
			return d
		}
		return nil
	case "java.sql.Time":
		if t := rs.GetTime(index); t != nil {
			return t
		}
		return nil
	case "java.sql.Timestamp", "java.util.Date":
		if t := rs.GetTimestamp(index); t != nil {
			return t
		}
		return nil
	case "[B":
		if b := rs.GetBytes(index); b != nil {
			return b
		}
		return nil
	default:
		if required.IsEnum() {
			obj := rs.GetObject(index)
			switch n := obj.(type) {
			case string:
				return obj
			case *int32, *int64, *int16, *int8, *float32, *float64, *java.BigDecimal, *java.BigInteger:
				return convertNumber(n, "java.lang.Integer")
			}
			if s := rs.GetString(index); s != java.NullString {
				return s
			}
			return nil
		}
		// Some other type: rely on getObject(index, Class), and when
		// the driver refuses, on the plain getters.
		var out any
		thrown := catch(func() { out = rs.GetObjectClass(index, required) })
		if thrown == nil {
			return out
		}
		if asSQLException(thrown) == nil {
			panic(thrown)
		}
		switch required.GetSimpleName() {
		case "LocalDate":
			if d := rs.GetDate(index); d != nil {
				return d
			}
			return nil
		case "LocalTime":
			if t := rs.GetTime(index); t != nil {
				return t
			}
			return nil
		case "LocalDateTime":
			if t := rs.GetTimestamp(index); t != nil {
				return t
			}
			return nil
		}
		return getResultSetValue(rs, index)
	}
	if rs.WasNull() {
		return nil
	}
	return value
}

// numberValue reads a boxed number as an integer, a float and its Java
// text.
func numberValue(n any) (i *big.Int, f float64, text string) {
	switch v := n.(type) {
	case *int32:
		return big.NewInt(int64(*v)), float64(*v), strconv.Itoa(int(*v))
	case *int64:
		return big.NewInt(*v), float64(*v), strconv.FormatInt(*v, 10)
	case *int16:
		return big.NewInt(int64(*v)), float64(*v), strconv.Itoa(int(*v))
	case *int8:
		return big.NewInt(int64(*v)), float64(*v), strconv.Itoa(int(*v))
	case *float32:
		bi, _ := new(big.Float).SetFloat64(float64(*v)).Int(nil)
		return bi, float64(*v), java.FloatToString(*v)
	case *float64:
		bi, _ := new(big.Float).SetFloat64(*v).Int(nil)
		return bi, *v, java.DoubleToString(*v)
	case *java.BigDecimal:
		bi, _ := new(big.Int).SetString(v.ToBigInteger().ToString(), 10)
		return bi, v.DoubleValue(), v.ToString()
	case *java.BigInteger:
		bi, _ := new(big.Int).SetString(v.ToString(), 10)
		f, _ := strconv.ParseFloat(v.ToString(), 64)
		return bi, f, v.ToString()
	}
	return nil, 0, ""
}

func javaClassOfNumber(n any) string { return className(n) }

// convertNumber is NumberUtils.convertNumberToTargetClass.
func convertNumber(n any, target string) any {
	if className(n) == target {
		return n
	}
	i, f, text := numberValue(n)
	overflow := func() {
		illegalArgument("Could not convert number [" + text + "] of type [" + className(n) + "] to target class [" + target + "]: overflow")
	}
	inRange := func(min, max int64) int64 {
		if i == nil || i.Cmp(big.NewInt(min)) < 0 || i.Cmp(big.NewInt(max)) > 0 {
			overflow()
		}
		return i.Int64()
	}
	switch target {
	case "java.lang.Byte":
		return java.BoxByte(int8(inRange(math.MinInt8, math.MaxInt8)))
	case "java.lang.Short":
		return java.BoxShort(int16(inRange(math.MinInt16, math.MaxInt16)))
	case "java.lang.Integer":
		return java.BoxInt(int32(inRange(math.MinInt32, math.MaxInt32)))
	case "java.lang.Long":
		return java.BoxLong(inRange(math.MinInt64, math.MaxInt64))
	case "java.math.BigInteger":
		return java.NewBigIntegerString(i.String())
	case "java.lang.Float":
		return java.BoxFloat(float32(f))
	case "java.lang.Double":
		return java.BoxDouble(f)
	case "java.math.BigDecimal":
		return java.NewBigDecimalString(text)
	}
	illegalArgument("Could not convert number [" + text + "] of type [" + className(n) + "] to unsupported target class [" + target + "]")
	return nil
}

// parseNumber is NumberUtils.parseNumber for decimal text.
func parseNumber(text, target string) any {
	trimmed := strings.Map(func(r rune) rune {
		if java.IsWhitespaceCodePoint(r) {
			return -1
		}
		return r
	}, text)
	hex := strings.HasPrefix(strings.TrimLeft(trimmed, "-+"), "0x") || strings.HasPrefix(strings.TrimLeft(trimmed, "-+"), "0X") || strings.HasPrefix(strings.TrimLeft(trimmed, "-+"), "#")
	if hex {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: converting hexadecimal text to a number is not implemented"))
	}
	nfe := func() { throwJava(java.NewNumberFormatException("For input string: \"" + trimmed + "\"")) }
	switch target {
	case "java.lang.Byte":
		n := java.ParseInt(trimmed)
		if n < math.MinInt8 || n > math.MaxInt8 {
			throwJava(java.NewNumberFormatException("Value out of range. Value:\"" + trimmed + "\" Radix:10"))
		}
		return java.BoxByte(int8(n))
	case "java.lang.Short":
		n := java.ParseInt(trimmed)
		if n < math.MinInt16 || n > math.MaxInt16 {
			throwJava(java.NewNumberFormatException("Value out of range. Value:\"" + trimmed + "\" Radix:10"))
		}
		return java.BoxShort(int16(n))
	case "java.lang.Integer":
		return java.IntegerValueOf(trimmed)
	case "java.lang.Long":
		return java.LongValueOf(trimmed)
	case "java.math.BigInteger":
		return parseBigInteger(trimmed)
	case "java.lang.Float":
		if !floatPattern.MatchString(trimmed) {
			nfe()
		}
		f, _ := strconv.ParseFloat(strings.TrimRight(trimmed, "fFdD"), 32)
		return java.BoxFloat(float32(f))
	case "java.lang.Double":
		return java.DoubleValueOf(trimmed)
	case "java.math.BigDecimal", "java.lang.Number":
		return java.NewBigDecimalString(trimmed)
	}
	illegalArgument("Cannot convert String [" + text + "] to target class [" + target + "]")
	return nil
}

// parseBigInteger is new BigInteger(String) with the messages of the
// JDK's digit-group parser.
func parseBigInteger(val string) *java.BigInteger {
	fail := func(message string) { throwJava(java.NewNumberFormatException(message)) }
	units := []rune(val)
	if len(units) == 0 {
		fail("Zero length BigInteger")
	}
	cursor := 0
	minus, plus := strings.LastIndex(val, "-"), strings.LastIndex(val, "+")
	if minus >= 0 {
		if minus != 0 || plus >= 0 {
			fail("Illegal embedded sign character")
		}
		cursor = 1
	} else if plus >= 0 {
		if plus != 0 {
			fail("Illegal embedded sign character")
		}
		cursor = 1
	}
	if cursor == len(units) {
		fail("Zero length BigInteger")
	}
	for cursor < len(units) && units[cursor] == '0' {
		cursor++
	}
	if cursor == len(units) {
		return java.BigIntegerValueOf(0)
	}
	digits := len(units) - cursor
	first := digits % 9
	if first == 0 {
		first = 9
	}
	group := string(units[cursor : cursor+first])
	if _, err := strconv.ParseUint(group, 10, 32); err != nil {
		fail("For input string: \"" + group + "\"")
	}
	for at := cursor + first; at < len(units); at += 9 {
		chunk := units[at : at+9]
		for i, r := range chunk {
			if r < '0' || r > '9' {
				fail("Error at index " + strconv.Itoa(i) + " in: \"" + string(chunk) + "\"")
			}
		}
	}
	return java.NewBigIntegerString(val)
}

var numberClasses = map[string]bool{
	"java.lang.Byte": true, "java.lang.Short": true, "java.lang.Integer": true, "java.lang.Long": true,
	"java.lang.Float": true, "java.lang.Double": true, "java.math.BigDecimal": true, "java.math.BigInteger": true,
	"java.lang.Number": true,
}

func cannotConvert(value any, required *java.Class) {
	illegalArgument("Value [" + java.Str(value) + "] is of type [" + className(value) + "] and cannot be converted to required type [" +
		required.GetName() + "]")
}

// conversionFailed is Spring's ConversionFailedException for a
// java.sql.Date or Time asked for as an Instant: the conversion
// service finds toInstant(), which those classes do not support.
func conversionFailed(value any, required *java.Class) {
	cause := java.New0((*java.UnsupportedOperationException).Init0)
	throwJava(java.New2((*ConversionFailedException).InitMC,
		"Failed to convert from type ["+className(value)+"] to type ["+required.GetName()+"] for value ["+objectString(value)+"]",
		java.Throwable(cause)))
}

// convertValueToRequiredType is SingleColumnRowMapper's conversion of
// a column value that is not already of the required type. Beyond
// strings and numbers it covers the conversions Spring's default
// ConversionService makes from the classes a column can have; any
// other pair is refused as Spring refuses one it cannot convert.
func convertValueToRequiredType(value any, required *java.Class) any {
	name := required.GetName()
	if name == "java.lang.String" {
		return objectString(value)
	}
	if numberClasses[name] {
		switch value.(type) {
		case *int32, *int64, *int16, *int8, *float32, *float64, *java.BigDecimal, *java.BigInteger:
			return convertNumber(value, name)
		}
		return parseNumber(objectString(value), name)
	}
	switch v := value.(type) {
	case *Timestamp:
		switch name {
		case "java.time.LocalDateTime":
			return v.ToLocalDateTime()
		case "java.time.Instant":
			return v.ToInstant()
		}
	case *Date:
		switch name {
		case "java.time.LocalDate":
			return v.ToLocalDate()
		case "java.time.Instant":
			conversionFailed(value, required)
		}
	case *Time:
		switch name {
		case "java.time.LocalTime":
			return v.ToLocalTime()
		case "java.time.Instant":
			conversionFailed(value, required)
		}
	case string:
		switch {
		case name == "java.lang.Boolean":
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "":
				return nil
			case "true", "on", "yes", "1":
				return java.BoxBool(true)
			case "false", "off", "no", "0":
				return java.BoxBool(false)
			}
			throwJava(java.NewUnsupportedOperationException("rt/jdbc: Spring's ConversionFailedException for the boolean text '" + v + "' is not implemented"))
		case name == "java.util.UUID":
			return newValue(name, strings.TrimSpace(v))
		case required.IsEnum():
			if strings.TrimSpace(v) == "" {
				return nil
			}
			var constant any
			if thrown := catch(func() { constant = java.EnumValueOf(required, strings.TrimSpace(v)) }); thrown != nil {
				cause := java.Caught(thrown)
				if cause == nil {
					panic(thrown)
				}
				throwJava(java.New2((*ConversionFailedException).InitMC,
					"Failed to convert from type [java.lang.String] to type ["+name+"] for value ["+v+"]", cause))
			}
			return constant
		case name == "java.lang.Character" || name == "char":
			name = "java.lang.Character"
			// StringToCharacterConverter: an empty string is null, and
			// the length is counted in UTF-16 units, so a character
			// outside the basic plane is two.
			units := java.StringLength(v)
			switch {
			case units == 0:
				return nil
			case units > 1:
				gap := "  "
				if springMajor >= 7 {
					gap = " "
				}
				throwJava(java.New2((*ConversionFailedException).InitMC,
					"Failed to convert from type [java.lang.String] to type ["+name+"] for value ["+v+"]",
					java.Throwable(java.NewIllegalArgumentException("Can only convert a [String] with length of 1 to a [Character]; string value '"+
						v+"'"+gap+"has length of "+strconv.Itoa(int(units))))))
			}
			return java.BoxChar(java.StringCharAt(v, 0))
		}
	}
	cannotConvert(value, required)
	return nil
}

// singleColumn is SingleColumnRowMapper.mapRow.
func singleColumn(rs *ResultSet, rowNum int32, required *java.Class) any {
	md := rs.GetMetaData()
	if n := md.GetColumnCount(); n != 1 {
		e := dao.New[IncorrectResultSetColumnCountException]("Incorrect column count: expected 1, actual " + java.IntToString(n))
		e.expected, e.actual = 1, n
		throwJava(e)
	}
	result := getResultSetValueTyped(rs, 1, required)
	if result != nil && required != nil && !isInstance(required, result) {
		var converted any
		if thrown := catch(func() { converted = convertValueToRequiredType(result, required) }); thrown != nil {
			t := java.Caught(thrown)
			if _, ok := t.(interface {
				As_IllegalArgumentException() *java.IllegalArgumentException
			}); ok {
				throwJava(dao.New[dao.TypeMismatchDataAccessException]("Type mismatch affecting row number " + java.IntToString(rowNum) +
					" and column type '" + md.GetColumnTypeName(1) + "': " + nullText(t.GetMessage())))
			}
			panic(thrown)
		}
		return converted
	}
	return result
}

// SingleColumnRowMapper is new SingleColumnRowMapper<>(requiredType).
func SingleColumnRowMapper(required *java.Class) RowMapper {
	return RowMapperFunc(func(th *java.Thread, rs *ResultSet, rowNum int32) any { return singleColumn(rs, rowNum, required) })
}

// columnMap is ColumnMapRowMapper.mapRow: a case-insensitive map from
// column label to value, keeping the first of duplicate labels.
func columnMap(rs *ResultSet) java.Map {
	md := rs.GetMetaData()
	n := md.GetColumnCount()
	m := NewLinkedCaseInsensitiveMap()
	for i := int32(1); i <= n; i++ {
		// JdbcUtils.lookupColumnName: the label, else the name.
		m.PutIfAbsent(md.GetColumnLabel(i), getResultSetValue(rs, i))
	}
	return m
}

// ColumnMapRowMapper is new ColumnMapRowMapper().
func ColumnMapRowMapper() RowMapper {
	return RowMapperFunc(func(th *java.Thread, rs *ResultSet, rowNum int32) any { return columnMap(rs) })
}

// LinkedCaseInsensitiveMap is Spring's LinkedCaseInsensitiveMap: a
// LinkedHashMap that finds its String keys without regard to case and
// keeps the casing of the key first put.
type LinkedCaseInsensitiveMap struct {
	java.Map
	keys map[string]string // lower-cased key -> key as stored
}

var linkedCaseInsensitiveMapClass = java.JDKClass("org.springframework.util.LinkedCaseInsensitiveMap")

func (m *LinkedCaseInsensitiveMap) Class_() *java.Class { return linkedCaseInsensitiveMapClass }

// NewLinkedCaseInsensitiveMap is new LinkedCaseInsensitiveMap<>().
func NewLinkedCaseInsensitiveMap() *LinkedCaseInsensitiveMap {
	return &LinkedCaseInsensitiveMap{Map: java.NewLinkedHashMap(), keys: map[string]string{}}
}

func (m *LinkedCaseInsensitiveMap) stored(k any) (string, bool) {
	s, ok := k.(string)
	if !ok {
		return "", false
	}
	real, ok := m.keys[java.StringToLowerCase(s)]
	return real, ok
}

func (m *LinkedCaseInsensitiveMap) Get(k any) any {
	if real, ok := m.stored(k); ok {
		return m.Map.Get(real)
	}
	return nil
}

func (m *LinkedCaseInsensitiveMap) GetOrDefault(k, def any) any {
	if real, ok := m.stored(k); ok {
		return m.Map.Get(real)
	}
	return def
}

func (m *LinkedCaseInsensitiveMap) ContainsKey(k any) bool {
	_, ok := m.stored(k)
	return ok
}

func (m *LinkedCaseInsensitiveMap) Put(k, v any) any {
	s, ok := k.(string)
	if !ok {
		throwJava(java.NewNullPointerException(java.NullString))
	}
	lower := java.StringToLowerCase(s)
	var old any
	if real, ok := m.keys[lower]; ok && real != s {
		old = m.Map.Remove(real)
	}
	m.keys[lower] = s
	if prev := m.Map.Put(s, v); prev != nil {
		old = prev
	}
	return old
}

func (m *LinkedCaseInsensitiveMap) PutIfAbsent(k, v any) any {
	if real, ok := m.stored(k); ok {
		if cur := m.Map.Get(real); cur != nil {
			return cur
		}
		return m.Map.Put(real, v)
	}
	return m.Put(k, v)
}

func (m *LinkedCaseInsensitiveMap) PutAll(src java.Map) {
	src.ForEach(func(k, v any) { m.Put(k, v) })
}

func (m *LinkedCaseInsensitiveMap) Remove(k any) any {
	if real, ok := m.stored(k); ok {
		delete(m.keys, java.StringToLowerCase(real))
		return m.Map.Remove(real)
	}
	return nil
}

func (m *LinkedCaseInsensitiveMap) Clear() {
	m.keys = map[string]string{}
	m.Map.Clear()
}
