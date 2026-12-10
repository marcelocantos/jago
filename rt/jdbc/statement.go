// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
)

// Statement is a java.sql.Statement.
type Statement struct {
	java.Object
	con *Connection
	st  *pgwire.Statement
	// results of the last execution; current is the first as a result
	// set, updateCount the first as an update count (-1 for none).
	results     []*pgwire.Result
	current     *ResultSet
	updateCount int32
	closed      bool
	// open are result sets reading through a cursor.
	open []*ResultSet
}

var statementClass = java.JDKClass("com.zaxxer.hikari.pool.HikariProxyStatement")

func (s *Statement) Class_() *java.Class { return statementClass }

// Close is close: any cursor of the statement's result sets is closed.
func (s *Statement) Close() {
	if s.closed {
		return
	}
	s.closed = true
	for _, rs := range s.open {
		rs.Close()
	}
	s.open = nil
	s.st.Close()
	s.con.open.untrack(s)
}

// SetQueryTimeout is setQueryTimeout: a statement that runs longer is
// cancelled by the driver and fails with SQL state 57014, which Spring
// translates to QueryTimeoutException. Fixtures:
// jdbc/statement-timeouts, tx/timeout-cancels-statement.
func (s *Statement) SetQueryTimeout(seconds int32) {
	if seconds < 0 {
		psql("Query timeout must be a value greater than or equals to 0.", "22023")
	}
	s.st.QueryTimeout = time.Duration(seconds) * time.Second
}

// GetQueryTimeout is getQueryTimeout, in seconds.
func (s *Statement) GetQueryTimeout() int32 { return int32(s.st.QueryTimeout / time.Second) }

// SetFetchSize is setFetchSize: outside auto-commit, a query's rows
// are then read through a cursor, that many at a time. Fixture:
// jdbc/review-statement-settings.
func (s *Statement) SetFetchSize(rows int32) {
	if rows < 0 {
		psql("Fetch size must be a value greater than or equal to 0.", "22023")
	}
	s.st.FetchSize = rows
}

// GetFetchSize is getFetchSize.
func (s *Statement) GetFetchSize() int32 { return s.st.FetchSize }

// SetMaxRows is setMaxRows: a query returns at most that many rows.
func (s *Statement) SetMaxRows(rows int32) {
	if rows < 0 {
		psql("Maximum number of rows must be a value greater than or equal to 0.", "22023")
	}
	s.st.MaxRows = rows
}

// GetMaxRows is getMaxRows.
func (s *Statement) GetMaxRows() int32 { return s.st.MaxRows }

func (s *Statement) resultSet(r *pgwire.Result) *ResultSet {
	rs := newResultSet(s.con, r)
	rs.fetchSize, rs.maxRows = s.st.FetchSize, s.st.MaxRows
	if rs.cursor = s.st.CursorOf(r); rs.cursor != nil {
		s.open = append(s.open, rs)
	}
	return rs
}

// ExecuteUpdate is executeUpdate(sql).
func (s *Statement) ExecuteUpdate(sql string) int32 {
	requireNoEscapes(sql)
	s.closeForNextExecution()
	n, err := s.st.ExecuteUpdate(s.con.ctx, sql)
	check(err)
	s.updateCount = int32(n)
	return int32(n)
}

// closeForNextExecution is PgStatement.closeForNextExecution: what
// getResultSet and getUpdateCount report belongs to one execution, and
// is gone when the next starts, whether or not it succeeds.
func (s *Statement) closeForNextExecution() {
	s.results, s.current, s.updateCount = nil, nil, -1
}

// ExecuteQuery is executeQuery(sql).
func (s *Statement) ExecuteQuery(sql string) *ResultSet {
	requireNoEscapes(sql)
	s.closeForNextExecution()
	r, err := s.st.ExecuteQuery(s.con.ctx, sql)
	check(err)
	s.current = s.resultSet(r)
	return s.current
}

// Execute is execute(sql): whether the first result is a row set.
func (s *Statement) Execute(sql string) bool {
	requireNoEscapes(sql)
	s.closeForNextExecution()
	results, err := s.st.Execute(s.con.ctx, sql)
	check(err)
	s.setResults(results)
	return s.current != nil
}

// setResults keeps an execution's results for getResultSet and
// getUpdateCount: the first, as a result set or an update count.
func (s *Statement) setResults(results []*pgwire.Result) {
	s.results = results
	if len(results) == 0 {
		return
	}
	if results[0].HasRows() {
		s.current = s.resultSet(results[0])
	} else {
		s.updateCount = int32(results[0].Count)
	}
}

// GetResultSet is getResultSet: the current result as a result set,
// the same object each time, or null.
func (s *Statement) GetResultSet() *ResultSet { return s.current }

// GetUpdateCount is getUpdateCount: the current result's update count,
// or -1 when it is a result set or there is none.
func (s *Statement) GetUpdateCount() int32 {
	if s.current != nil {
		return -1
	}
	return s.updateCount
}

// AddBatch is addBatch(sql).
func (s *Statement) AddBatch(sql string) {
	requireNoEscapes(sql)
	check(s.con.pc.Check(s.st.AddBatchSQL(sql)))
}

// ExecuteBatch is executeBatch.
func (s *Statement) ExecuteBatch() []int32 {
	s.closeForNextExecution()
	counts, err := s.st.ExecuteBatch(s.con.ctx)
	check(err)
	return counts
}

// GetConnection is getConnection.
func (s *Statement) GetConnection() *Connection { return s.con }

// PreparedStatement is a java.sql.PreparedStatement.
type PreparedStatement struct {
	Statement
	sql string
}

var preparedStatementClass = java.JDKClass("com.zaxxer.hikari.pool.HikariProxyPreparedStatement")

func (p *PreparedStatement) Class_() *java.Class { return preparedStatementClass }

func (p *PreparedStatement) bind(index int32, param pgwire.Param) {
	check(p.st.SetParam(int(index), param))
}

func literal(text, typ string) string {
	s := "('" + pgwire.EscapeLiteral(text) + "'"
	if typ != "" {
		s += "::" + typ
	}
	return s + ")"
}

func nullParam(oid uint32) pgwire.Param { return pgwire.Param{OID: oid, Null: true, Literal: "(NULL)"} }

func (p *PreparedStatement) stringOID() uint32 {
	if p.con.ds.opts.StringTypeUnspecified {
		return 0
	}
	return oidVarchar
}

// SetNull is setNull(index, sqlType).
func (p *PreparedStatement) SetNull(index, sqlType int32) {
	if index < 1 || int(index) > p.st.NumParams() {
		psql("The column index is out of range: "+pgwire.FormatInt(int64(index))+", number of columns: "+pgwire.FormatInt(int64(p.st.NumParams()))+".", "22023")
	}
	var oid uint32
	switch sqlType {
	case TypesSqlxml:
		oid = oidXML
	case TypesInteger:
		oid = oidInt4
	case TypesTinyint, TypesSmallint:
		oid = oidInt2
	case TypesBigint:
		oid = oidInt8
	case TypesReal:
		oid = oidFloat4
	case TypesDouble, TypesFloat:
		oid = oidFloat8
	case TypesDecimal, TypesNumeric:
		oid = oidNumeric
	case TypesChar:
		oid = oidBpchar
	case TypesVarchar, TypesLongvarchar:
		oid = p.stringOID()
	case TypesDate:
		oid = oidDate
	case TypesTime, TypesTimeWithTimezone, TypesTimestampWithTimezone, TypesTimestamp:
		oid = 0
	case TypesBoolean, TypesBit:
		oid = oidBool
	case TypesBinary, TypesVarbinary, TypesLongvarbinary:
		oid = oidBytea
	case TypesBlob, TypesClob:
		oid = oidOID
	case TypesArray, TypesDistinct, TypesStruct, TypesNull, TypesOther:
		oid = 0
	default:
		psql("Unknown Types value.", "07006")
	}
	p.bind(index, nullParam(oid))
}

// SetInt is setInt.
func (p *PreparedStatement) SetInt(index int32, v int32) {
	text := strconv.Itoa(int(v))
	p.bind(index, pgwire.Param{OID: oidInt4, Text: text, Literal: literal(text, "int4")})
}

// SetLong is setLong.
func (p *PreparedStatement) SetLong(index int32, v int64) {
	text := strconv.FormatInt(v, 10)
	p.bind(index, pgwire.Param{OID: oidInt8, Text: text, Literal: literal(text, "int8")})
}

// SetShort is setShort.
func (p *PreparedStatement) SetShort(index int32, v int16) {
	text := strconv.Itoa(int(v))
	p.bind(index, pgwire.Param{OID: oidInt2, Text: text, Literal: literal(text, "int2")})
}

// SetByte is setByte, which pgjdbc sends as a smallint.
func (p *PreparedStatement) SetByte(index int32, v int8) { p.SetShort(index, int16(v)) }

func floatText(f float64, bits int) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return strconv.FormatFloat(f, 'g', -1, bits)
}

// SetFloat is setFloat.
func (p *PreparedStatement) SetFloat(index int32, v float32) {
	lit := literal(java.FloatToString(v), "real")
	if v != v {
		lit = "('NaN'::real)"
	}
	p.bind(index, pgwire.Param{OID: oidFloat4, Text: floatText(float64(v), 32), Literal: lit})
}

// SetDouble is setDouble.
func (p *PreparedStatement) SetDouble(index int32, v float64) {
	lit := literal(java.DoubleToString(v), "double precision")
	if v != v {
		lit = "('NaN'::double precision)"
	}
	p.bind(index, pgwire.Param{OID: oidFloat8, Text: floatText(v, 64), Literal: lit})
}

// SetBoolean is setBoolean.
func (p *PreparedStatement) SetBoolean(index int32, v bool) {
	text := "FALSE"
	if v {
		text = "TRUE"
	}
	p.bind(index, pgwire.Param{OID: oidBool, Text: text, Literal: literal(text, "boolean")})
}

// SetString is setString; java.NullString binds NULL.
func (p *PreparedStatement) SetString(index int32, v string) {
	p.setString(index, v, p.stringOID())
}

func (p *PreparedStatement) setString(index int32, v string, oid uint32) {
	if v == java.NullString {
		p.bind(index, nullParam(oid))
		return
	}
	// A NUL in the text is sent as it is: pgjdbc 42.7 leaves the
	// server to reject it (fixture jdbc/review-bytea-and-strings).
	p.bind(index, pgwire.Param{OID: oid, Text: v, Literal: literal(v, "")})
}

func (p *PreparedStatement) bindString(index int32, text string, oid uint32, typ string) {
	p.bind(index, pgwire.Param{OID: oid, Text: text, Literal: literal(text, typ)})
}

// SetBigDecimal is setBigDecimal; nil binds NULL.
func (p *PreparedStatement) SetBigDecimal(index int32, v *java.BigDecimal) {
	if v == nil {
		p.SetNull(index, TypesDecimal)
		return
	}
	p.bindString(index, v.ToString(), oidNumeric, "numeric")
}

// SetBytes is setBytes; nil binds NULL.
func (p *PreparedStatement) SetBytes(index int32, v []int8) {
	if v == nil {
		p.SetNull(index, TypesVarbinary)
		return
	}
	raw := make([]byte, len(v))
	for i, b := range v {
		raw[i] = byte(b)
	}
	h := hex.EncodeToString(raw)
	p.bind(index, pgwire.Param{OID: oidBytea, Text: `\x` + h, Literal: `'\x` + h + `'::bytea`})
}

// pgjdbc's TimestampUtils text forms.

func pgDate(year, month, day int) (text string, bc bool) {
	if year <= 0 {
		year, bc = 1-year, true
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day), bc
}

// pgTime prints a time of day with microseconds, trailing zeros
// dropped; nanos is already rounded to microseconds.
func pgTime(hour, minute, second, nanos int) string {
	s := fmt.Sprintf("%02d:%02d:%02d", hour, minute, second)
	if nanos >= 1000 {
		s += "." + strings.TrimRight(fmt.Sprintf("%06d", nanos/1000), "0")
	}
	return s
}

func pgOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	s := fmt.Sprintf("%s%02d", sign, seconds/3600)
	mins, secs := seconds/60%60, seconds%60
	if mins == 0 && secs == 0 {
		return s
	}
	s += fmt.Sprintf(":%02d", mins)
	if secs != 0 {
		s += fmt.Sprintf(":%02d", secs)
	}
	return s
}

// roundMicros is pgjdbc's rounding of a date-time to microseconds:
// a nanosecond remainder above 499 rounds up.
func roundMicros(at time.Time) time.Time {
	if at.Nanosecond()%1000 > 499 {
		at = at.Add(time.Microsecond)
	}
	return at
}

func pgLocalDateTime(p isoParts) string {
	at := roundMicros(time.Date(p.year, time.Month(p.month), p.day, p.hour, p.minute, p.second, p.nanos, time.UTC))
	date, bc := pgDate(at.Year(), int(at.Month()), at.Day())
	s := date + " " + pgTime(at.Hour(), at.Minute(), at.Second(), at.Nanosecond())
	if bc {
		s += " BC"
	}
	return s
}

// bindJavaTime is setObject of a java.time value. pgjdbc sends
// infinity for a LocalDate at LocalDate.MAX or before 4713-01-01 BCE,
// for a LocalDateTime or OffsetDateTime past
// 999999999-12-31T23:59:59.499999999 or before that BCE date, and
// 24:00:00 for a LocalTime past 23:59:59.999999499. Those values are
// decided before time.Date, which cannot hold year 999999999.
// Fixture: jdbc/time-edges.
func (p *PreparedStatement) bindJavaTime(index int32, class, text string) {
	d := parseISO(text)
	switch class {
	case "java.time.LocalTime", "java.time.OffsetTime":
		body := timeText(d)
		if class == "java.time.OffsetTime" {
			p.bindString(index, body+pgOffset(d.offsetSeconds), oidTimetz, "time with time zone")
		} else {
			p.bindString(index, body, oidTime, "time")
		}
	case "java.time.LocalDate":
		if inf, ok := dateInfinity(d, false); ok {
			p.bindString(index, inf, oidDate, "date")
			return
		}
		date, bc := pgDate(d.year, d.month, d.day)
		if bc {
			date += " BC"
		}
		p.bindString(index, date, oidDate, "date")
	case "java.time.LocalDateTime":
		if inf, ok := dateInfinity(d, true); ok {
			p.bindString(index, inf, oidTimestamp, "timestamp")
			return
		}
		p.bindString(index, pgLocalDateTime(d), oidTimestamp, "timestamp")
	case "java.time.OffsetDateTime":
		if inf, ok := dateInfinity(d, true); ok {
			p.bindString(index, inf, oidTimestamptz, "timestamp with time zone")
			return
		}
		s := pgLocalDateTime(d)
		bc := strings.HasSuffix(s, " BC")
		s = strings.TrimSuffix(s, " BC") + pgOffset(d.offsetSeconds)
		if bc {
			s += " BC"
		}
		p.bindString(index, s, oidTimestamptz, "timestamp with time zone")
	default:
		illegalArgument("rt/jdbc: cannot bind a " + class)
	}
}

// timeText is the time of day pgjdbc binds. A LocalTime after
// LocalTime.MAX.minus(500ns) is "24:00:00"; rounding that to
// microseconds would roll it to the next midnight.
func timeText(d isoParts) string {
	if d.hour == 23 && d.minute == 59 && d.second == 59 && d.nanos > 999999499 {
		return "24:00:00"
	}
	at := roundMicros(time.Date(2000, 1, 1, d.hour, d.minute, d.second, d.nanos, time.UTC))
	return pgTime(at.Hour(), at.Minute(), at.Second(), at.Nanosecond())
}

// dateInfinity is the infinity word pgjdbc binds, if this value is
// outside the range it sends as a date. withTime selects the
// LocalDateTime threshold (half a millisecond before the maximum);
// a LocalDate uses the date alone, so LocalDate.MAX is infinity.
func dateInfinity(d isoParts, withTime bool) (string, bool) {
	if afterPositiveInfinity(d, withTime) {
		return "infinity", true
	}
	if d.year < -4712 {
		// Before 4713-01-01 BCE, which is astronomical year -4712.
		return "-infinity", true
	}
	return "", false
}

func afterPositiveInfinity(d isoParts, withTime bool) bool {
	if d.year != 999999999 || d.month != 12 || d.day != 31 {
		return false
	}
	if !withTime {
		return true
	}
	if d.hour != 23 || d.minute != 59 || d.second != 59 {
		return d.hour > 23 || (d.hour == 23 && (d.minute > 59 || (d.minute == 59 && d.second > 59)))
	}
	return d.nanos > 499999999
}

// SetTimestamp is setTimestamp(java.sql.Timestamp): sent without a
// declared type, with the default zone's offset at that instant.
func (p *PreparedStatement) SetTimestamp(index int32, v *Timestamp) {
	if v == nil {
		p.SetNull(index, TypesTimestamp)
		return
	}
	// Round to microseconds, carrying into the seconds.
	instant := time.Unix(v.sec, int64(v.nanos))
	instant = instant.Add(-time.Duration(instant.Nanosecond()%1000) + time.Duration((instant.Nanosecond()%1000+500)/1000)*time.Microsecond)
	at := inZone(instant, p.con.ds.zone)
	date, bc := pgDate(at.Year(), int(at.Month()), at.Day())
	_, off := at.Zone()
	text := date + " " + pgTime(at.Hour(), at.Minute(), at.Second(), at.Nanosecond()) + pgOffset(off)
	if bc {
		text += " BC"
	}
	p.bindString(index, text, 0, "")
}

// SetDate is setDate(java.sql.Date).
func (p *PreparedStatement) SetDate(index int32, v *Date) {
	if v == nil {
		p.SetNull(index, TypesDate)
		return
	}
	at := inZone(time.UnixMilli(v.millis), p.con.ds.zone)
	date, bc := pgDate(at.Year(), int(at.Month()), at.Day())
	if bc {
		date += " BC"
	}
	_, off := at.Zone()
	p.bindString(index, date+" "+pgOffset(off), 0, "")
}

// SetTime is setTime(java.sql.Time).
func (p *PreparedStatement) SetTime(index int32, v *Time) {
	if v == nil {
		p.SetNull(index, TypesTime)
		return
	}
	at := inZone(time.UnixMilli(v.millis), p.con.ds.zone)
	_, off := at.Zone()
	p.bindString(index, pgTime(at.Hour(), at.Minute(), at.Second(), at.Nanosecond())+pgOffset(off), 0, "")
}

func cannotInfer(x any) {
	psql("Can't infer the SQL type to use for an instance of "+className(x)+
		". Use setObject() with an explicit Types value to specify the type to use.", "07006")
}

// utilDate is a java.util.Date that is not one of the java.sql
// classes.
type utilDate interface{ GetTime() int64 }

func isUtilDate(x any) (utilDate, bool) {
	d, ok := x.(utilDate)
	if !ok {
		return nil, false
	}
	switch x.(type) {
	case *Timestamp, *Date, *Time:
		return nil, false
	}
	return d, className(x) == "java.util.Date"
}

// SetObject is setObject(index, x): the type is inferred from the
// value's class, as pgjdbc does.
func (p *PreparedStatement) SetObject(index int32, x any) {
	switch v := x.(type) {
	case nil:
		p.SetNull(index, TypesNull)
	case string:
		p.SetString(index, v)
	case *int32:
		p.SetInt(index, *v)
	case *int64:
		p.SetLong(index, *v)
	case *int16:
		p.SetShort(index, *v)
	case *int8:
		p.SetByte(index, *v)
	case *float32:
		p.SetFloat(index, *v)
	case *float64:
		p.SetDouble(index, *v)
	case *bool:
		p.SetBoolean(index, *v)
	case *uint16:
		p.SetString(index, java.CharToString(*v))
	case []int8:
		p.SetBytes(index, v)
	case *java.BigDecimal:
		p.SetBigDecimal(index, v)
	case *java.BigInteger:
		p.bindString(index, v.ToString(), oidNumeric, "numeric")
	case *Timestamp:
		p.SetTimestamp(index, v)
	case *Date:
		p.SetDate(index, v)
	case *Time:
		p.SetTime(index, v)
	case *PGobject:
		p.setPGobject(index, v)
	default:
		text := java.ToString(x)
		switch className(x) {
		case "java.util.UUID":
			p.bindString(index, text, oidUUID, "uuid")
		case "java.time.LocalDate", "java.time.LocalTime", "java.time.LocalDateTime", "java.time.OffsetDateTime", "java.time.OffsetTime":
			p.bindJavaTime(index, className(x), text)
		default:
			cannotInfer(x)
		}
	}
}

func (p *PreparedStatement) setPGobject(index int32, o *PGobject) {
	if o.typ == java.NullString {
		psql("Unknown type null.", "07006")
	}
	oid, ok := map[string]uint32{"json": oidJSON, "jsonb": oidJSONB, "uuid": oidUUID, "text": oidText, "varchar": oidVarchar,
		"xml": oidXML, "interval": oidInterval, "money": oidMoney, "bit": oidBit, "varbit": oidVarbit}[o.typ]
	if !ok {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: binding a PGobject of type " + o.typ + " is not implemented"))
	}
	if o.value == java.NullString {
		p.bind(index, nullParam(oid))
		return
	}
	p.bind(index, pgwire.Param{OID: oid, Text: o.value, Literal: literal(o.value, "")})
}

func cannotCast(x any, target string) {
	psql("Cannot convert an instance of "+className(x)+" to type "+target, "07006")
}

func castToLong(x any, target string) int64 {
	switch v := x.(type) {
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			throwJava(java.NewNumberFormatException("For input string: \"" + v + "\""))
		}
		return n
	case *int32:
		return int64(*v)
	case *int64:
		return *v
	case *int16:
		return int64(*v)
	case *int8:
		return int64(*v)
	case *float32:
		return java.D2L(float64(*v))
	case *float64:
		return java.D2L(*v)
	case *bool:
		if *v {
			return 1
		}
		return 0
	case *uint16:
		return castToLong(java.CharToString(*v), target)
	case *java.BigDecimal, *java.BigInteger:
		f, err := strconv.ParseFloat(java.ToString(x), 64)
		if err != nil {
			cannotCast(x, target)
		}
		return java.D2L(f)
	}
	cannotCast(x, target)
	return 0
}

func castToDouble(x any, target string) float64 {
	switch v := x.(type) {
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			throwJava(java.NewNumberFormatException("For input string: \"" + v + "\""))
		}
		return f
	case *float32:
		return float64(*v)
	case *float64:
		return *v
	case *java.BigDecimal, *java.BigInteger:
		f, _ := strconv.ParseFloat(java.ToString(x), 64)
		return f
	}
	return float64(castToLong(x, target))
}

func castToDecimalText(x any) string {
	switch v := x.(type) {
	case string:
		// new BigDecimal(String) validates.
		return java.NewBigDecimalString(v).ToString()
	case *java.BigDecimal:
		return v.ToString()
	case *java.BigInteger:
		return v.ToString()
	case *int32, *int64, *int16, *int8:
		return strconv.FormatInt(castToLong(x, "BigDecimal"), 10)
	case *float64:
		return bigDecimalText(x, java.DoubleToString(*v))
	case *float32:
		return bigDecimalText(x, java.DoubleToString(float64(*v)))
	case *bool:
		if *v {
			return "1"
		}
		return "0"
	}
	cannotCast(x, "BigDecimal")
	return ""
}

// bigDecimalText is new BigDecimal(Double.toString(f)). A NaN's text
// is not a BigDecimal: pgjdbc catches that NumberFormatException and
// raises PSQLException SQLState 07006 with the NumberFormatException
// as its cause. Fixture: jdbc/number-edges, "nan as NUMERIC".
func bigDecimalText(x any, s string) string {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		t := java.Caught(r)
		if t == nil || t.Class_().GetName() != "java.lang.NumberFormatException" {
			panic(r)
		}
		e := pgwire.PSQL("Cannot convert an instance of "+className(x)+" to type BigDecimal", "07006")
		e.Cause = numberFormat(t.GetMessage())
		throwSQL(e)
	}()
	return java.NewBigDecimalString(s).ToString()
}

func castToBoolean(x any) bool {
	fromString := func(s string) bool {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "1", "true", "t", "yes", "y", "on":
			return true
		case "0", "false", "f", "no", "n", "off":
			return false
		}
		psql("Cannot cast to boolean: \""+s+"\"", "42846")
		return false
	}
	switch v := x.(type) {
	case *bool:
		return *v
	case string:
		return fromString(v)
	case *uint16:
		return fromString(java.CharToString(*v))
	case *int32, *int64, *int16, *int8, *float32, *float64, *java.BigDecimal, *java.BigInteger:
		f := castToDouble(x, "boolean")
		if f == 1 {
			return true
		}
		if f == 0 {
			return false
		}
		psql("Cannot cast to boolean: \""+java.ToString(x)+"\"", "42846")
	}
	psql("Cannot cast to boolean", "42846")
	return false
}

// SetObjectType is setObject(index, x, targetSqlType).
func (p *PreparedStatement) SetObjectType(index int32, x any, sqlType int32) {
	if x == nil {
		p.SetNull(index, sqlType)
		return
	}
	if sqlType == TypesOther && className(x) == "java.util.UUID" {
		p.SetObject(index, x)
		return
	}
	switch sqlType {
	case TypesInteger:
		p.SetInt(index, int32(castToLong(x, "int")))
	case TypesTinyint, TypesSmallint:
		p.SetShort(index, int16(castToLong(x, "short")))
	case TypesBigint:
		p.SetLong(index, castToLong(x, "long"))
	case TypesReal:
		p.SetFloat(index, float32(castToDouble(x, "float")))
	case TypesDouble, TypesFloat:
		p.SetDouble(index, castToDouble(x, "double"))
	case TypesDecimal, TypesNumeric:
		p.bindString(index, castToDecimalText(x), oidNumeric, "numeric")
	case TypesChar:
		p.setString(index, java.ToString(x), oidBpchar)
	case TypesVarchar, TypesLongvarchar:
		p.setString(index, java.ToString(x), p.stringOID())
	case TypesDate:
		switch v := x.(type) {
		case *Date:
			p.SetDate(index, v)
		default:
			if d, ok := isUtilDate(x); ok {
				p.SetDate(index, NewDate(d.GetTime()))
			} else if _, isTs := x.(*Timestamp); isTs {
				p.SetDate(index, NewDate(x.(*Timestamp).GetTime()))
			} else if className(x) == "java.time.LocalDate" {
				p.SetObject(index, x)
			} else {
				p.SetDate(index, p.con.parseDate(java.ToString(x)))
			}
		}
	case TypesTime:
		switch v := x.(type) {
		case *Time:
			p.SetTime(index, v)
		default:
			if d, ok := isUtilDate(x); ok {
				p.SetTime(index, NewTime(d.GetTime()))
			} else if c := className(x); c == "java.time.LocalTime" || c == "java.time.OffsetTime" {
				p.SetObject(index, x)
			} else {
				p.SetTime(index, p.con.parseTime(java.ToString(x)))
			}
		}
	case TypesTimestamp:
		switch v := x.(type) {
		case *Timestamp:
			p.SetTimestamp(index, v)
		default:
			if d, ok := isUtilDate(x); ok {
				p.SetTimestamp(index, NewTimestamp(d.GetTime()))
			} else if className(x) == "java.time.LocalDateTime" {
				p.SetObject(index, x)
			} else {
				p.SetTimestamp(index, p.con.parseTimestamp(java.ToString(x)))
			}
		}
	case TypesTimestampWithTimezone:
		if className(x) == "java.time.OffsetDateTime" {
			p.SetObject(index, x)
		} else {
			psql("Cannot cast an instance of "+className(x)+" to type Types.TIMESTAMP_WITH_TIMEZONE", "07006")
		}
	case TypesBoolean, TypesBit:
		p.SetBoolean(index, castToBoolean(x))
	case TypesBinary, TypesVarbinary, TypesLongvarbinary:
		p.SetObject(index, x)
	case TypesOther:
		if o, ok := x.(*PGobject); ok {
			p.setPGobject(index, o)
		} else {
			p.bindString(index, java.ToString(x), 0, "")
		}
	default:
		psql("Unsupported Types value: "+pgwire.FormatInt(int64(sqlType)), "07006")
	}
}

// ExecuteUpdate is executeUpdate().
func (p *PreparedStatement) ExecuteUpdate() int32 {
	p.closeForNextExecution()
	n, err := p.st.ExecuteUpdate(p.con.ctx, "")
	check(err)
	p.updateCount = int32(n)
	return int32(n)
}

// ExecuteQuery is executeQuery().
func (p *PreparedStatement) ExecuteQuery() *ResultSet {
	p.closeForNextExecution()
	r, err := p.st.ExecuteQuery(p.con.ctx, "")
	check(err)
	p.current = p.resultSet(r)
	return p.current
}

// Execute is execute().
func (p *PreparedStatement) Execute() bool {
	p.closeForNextExecution()
	results, err := p.st.Execute(p.con.ctx, "")
	check(err)
	p.setResults(results)
	return p.current != nil
}

// AddBatch is addBatch().
func (p *PreparedStatement) AddBatch() { check(p.st.AddBatch()) }

// ExecuteBatch is executeBatch. pgjdbc 42.7.14 fails a batch of a
// text holding several statements with a ClassCastException from deep
// in its protocol code (QueryExecutorImpl casts each batch entry to a
// SimpleQuery), after queueing what it would send; that is refused.
func (p *PreparedStatement) ExecuteBatch() []int32 {
	if pgwire.CurrentDriver == pgwire.PgJDBC42_7_14 && p.st.Natives() > 1 {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: a PreparedStatement batch whose text holds several statements is not implemented on pgjdbc 42.7.14"))
	}
	return p.Statement.ExecuteBatch()
}

// GetGeneratedKeys is getGeneratedKeys.
func (p *PreparedStatement) GetGeneratedKeys() *ResultSet { return p.resultSet(p.st.GeneratedKeys()) }

// SqlParameterValue is Spring's SqlParameterValue: a value with the
// SQL type to bind it as.
type SqlParameterValue struct {
	java.Object
	sqlType  int32
	typeName string
	scale    *int32
	value    any
}

var sqlParameterValueClass = java.JDKClass("org.springframework.jdbc.core.SqlParameterValue")

func (v *SqlParameterValue) Class_() *java.Class { return sqlParameterValueClass }

// NewSqlParameterValue is new SqlParameterValue(sqlType, value).
func NewSqlParameterValue(sqlType int32, value any) *SqlParameterValue {
	v := &SqlParameterValue{sqlType: sqlType, typeName: java.NullString, value: value}
	v.SetSelf(v)
	return v
}

// NewSqlParameterValueScale is new SqlParameterValue(sqlType, scale,
// value).
func NewSqlParameterValueScale(sqlType, scale int32, value any) *SqlParameterValue {
	v := NewSqlParameterValue(sqlType, value)
	v.scale = &scale
	return v
}

// GetValue is getValue; GetSqlType is getSqlType.
func (v *SqlParameterValue) GetValue() any     { return v.value }
func (v *SqlParameterValue) GetSqlType() int32 { return v.sqlType }

func isStringValue(x any) (string, bool) {
	if s, ok := x.(string); ok {
		return s, true
	}
	switch className(x) {
	case "java.lang.StringBuilder", "java.lang.StringBuffer", "java.io.StringWriter":
		return java.ToString(x), true
	}
	return "", false
}

// setParameterValue is Spring's StatementCreatorUtils.setParameterValue
// on PostgreSQL.
func setParameterValue(ps *PreparedStatement, index, sqlType int32, in any) {
	typeName := java.NullString
	if pv, ok := in.(*SqlParameterValue); ok {
		if pv.sqlType != TypeUnknown {
			sqlType = pv.sqlType
		}
		typeName = pv.typeName
		in = pv.value
	}
	if in == nil {
		if sqlType == TypeUnknown || (sqlType == TypesOther && typeName == java.NullString) {
			ps.SetNull(index, TypesNull)
		} else {
			ps.SetNull(index, sqlType)
		}
		return
	}
	switch sqlType {
	case TypesVarchar, TypesLongvarchar:
		ps.SetString(index, java.ToString(in))
	case TypesNvarchar, TypesLongnvarchar:
		// Spring calls setNString, which pgjdbc does not implement.
		ps.SetNString(index, java.ToString(in))
	case TypesClob, TypesNclob:
		if s, ok := isStringValue(in); ok {
			// Longer than 4000 UTF-16 units goes through setClob or
			// setNClob with a Reader, shorter through setString or
			// setNString; of the four pgjdbc implements setString.
			switch {
			case java.StringLength(s) > 4000 && sqlType == TypesNclob:
				ps.notImplemented("setNClob(int, Reader, long)")
			case java.StringLength(s) > 4000:
				ps.notImplemented("setClob(int, Reader, long)")
			case sqlType == TypesNclob:
				ps.SetNString(index, s)
			default:
				ps.SetString(index, s)
			}
		} else {
			ps.SetObjectType(index, in, sqlType)
		}
	case TypesDecimal, TypesNumeric:
		if d, ok := in.(*java.BigDecimal); ok {
			ps.SetBigDecimal(index, d)
		} else {
			ps.SetObjectType(index, in, sqlType)
		}
	case TypesBoolean:
		if b, ok := in.(*bool); ok {
			ps.SetBoolean(index, *b)
		} else {
			ps.SetObjectType(index, in, TypesBoolean)
		}
	case TypesDate:
		switch v := in.(type) {
		case *Date:
			ps.SetDate(index, v)
		case *Timestamp:
			ps.SetDate(index, NewDate(v.GetTime()))
		case *Time:
			ps.SetDate(index, NewDate(v.GetTime()))
		default:
			if d, ok := isUtilDate(in); ok {
				ps.SetDate(index, NewDate(d.GetTime()))
			} else {
				ps.SetObjectType(index, in, TypesDate)
			}
		}
	case TypesTime:
		switch v := in.(type) {
		case *Time:
			ps.SetTime(index, v)
		case *Timestamp:
			ps.SetTime(index, NewTime(v.GetTime()))
		case *Date:
			ps.SetTime(index, NewTime(v.GetTime()))
		default:
			if d, ok := isUtilDate(in); ok {
				ps.SetTime(index, NewTime(d.GetTime()))
			} else {
				ps.SetObjectType(index, in, TypesTime)
			}
		}
	case TypesTimestamp:
		switch v := in.(type) {
		case *Timestamp:
			ps.SetTimestamp(index, v)
		case *Date:
			ps.SetTimestamp(index, NewTimestamp(v.GetTime()))
		case *Time:
			ps.SetTimestamp(index, NewTimestamp(v.GetTime()))
		default:
			if d, ok := isUtilDate(in); ok {
				ps.SetTimestamp(index, NewTimestamp(d.GetTime()))
			} else {
				ps.SetObjectType(index, in, TypesTimestamp)
			}
		}
	case TypeUnknown:
		if b, ok := in.([]int8); ok {
			ps.SetBytes(index, b)
		} else if s, ok := isStringValue(in); ok {
			ps.SetString(index, s)
		} else if d, ok := isUtilDate(in); ok {
			ps.SetTimestamp(index, NewTimestamp(d.GetTime()))
		} else {
			ps.SetObject(index, in)
		}
	default:
		ps.SetObjectType(index, in, sqlType)
	}
}

// notImplemented raises what pgjdbc raises for a JDBC method it does
// not implement (Driver.notImplemented): SQLFeatureNotSupportedException
// with SQL state 0A000, which Spring translates to
// InvalidDataAccessApiUsageException and after which HikariCP closes
// the connection.
func (p *PreparedStatement) notImplemented(method string) {
	throwSQL(p.con.pc.Check(&pgwire.SQLError{Class: pgwire.ClassSQLFeatureNotSupported, SQLState: "0A000",
		Message: "Method org.postgresql.jdbc.PgPreparedStatement." + method + " is not yet implemented."}))
}

// SetNString is setNString, which pgjdbc does not implement. Fixture:
// jdbc/review-sql-parameter-value-scale.
func (p *PreparedStatement) SetNString(index int32, v string) {
	p.notImplemented("setNString(int, String)")
}
