// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
)

// ResultSet is a java.sql.ResultSet, read as pgjdbc reads values the
// server sent in text form. Its rows are all there unless the
// statement had a fetch size, in which case more are fetched through
// the cursor as Next reaches the end of those it holds.
type ResultSet struct {
	java.Object
	con     *Connection
	res     *pgwire.Result
	row     int // -1 before the first row, len(rows) after the last
	wasNull bool
	labels  map[string]int

	cursor    *pgwire.Cursor
	fetchSize int32
	maxRows   int32
	// rowOffset counts the rows of earlier fetches.
	rowOffset int
}

var resultSetClass = java.JDKClass("com.zaxxer.hikari.pool.HikariProxyResultSet")

func (rs *ResultSet) Class_() *java.Class { return resultSetClass }

func newResultSet(con *Connection, res *pgwire.Result) *ResultSet {
	rs := &ResultSet{con: con, res: res, row: -1}
	rs.SetSelf(rs)
	return rs
}

// Next is next (PgResultSet.next, with its cursor fetch).
func (rs *ResultSet) Next() bool {
	if rs.row+1 < len(rs.res.Rows) {
		rs.row++
		return true
	}
	held := len(rs.res.Rows)
	if rs.cursor == nil || (rs.maxRows > 0 && rs.rowOffset+held >= int(rs.maxRows)) {
		rs.row = held
		return false
	}
	rs.rowOffset += held
	fetch := rs.fetchSize
	if rs.maxRows != 0 && (fetch == 0 || rs.rowOffset+int(fetch) > int(rs.maxRows)) {
		fetch = rs.maxRows - int32(rs.rowOffset)
	}
	more, done, err := rs.cursor.Fetch(rs.con.ctx, fetch)
	check(err)
	rs.res.Rows = more.Rows
	if done {
		rs.cursor = nil
	}
	if len(rs.res.Rows) == 0 {
		rs.row = 0
		return false
	}
	rs.row = 0
	return true
}

// Close is close: an open cursor is closed with the connection's next
// statement.
func (rs *ResultSet) Close() {
	if rs.cursor != nil {
		rs.cursor.Close()
		rs.cursor = nil
	}
}

// GetRow is getRow: the current row number, 0 when not on a row.
func (rs *ResultSet) GetRow() int32 {
	if rs.row < 0 || rs.row >= len(rs.res.Rows) {
		return 0
	}
	return int32(rs.rowOffset + rs.row + 1)
}

// WasNull is wasNull.
func (rs *ResultSet) WasNull() bool { return rs.wasNull }

// FindColumn is findColumn (PgResultSet.findColumnIndex): the driver
// keeps the labels in lower case, the first of several columns that
// share one winning, and looks a name up as given, then in lower
// case, then in upper case. So two labels that differ only in case
// are one name, and the earlier column answers for both. Fixtures:
// jdbc/review-query-list-map-labels, jdbc/label-lookups,
// jdbc/string-edges.
func (rs *ResultSet) FindColumn(label string) int32 {
	if rs.labels == nil {
		rs.labels = map[string]int{}
		for i := len(rs.res.Fields) - 1; i >= 0; i-- {
			rs.labels[java.StringToLowerCase(rs.res.Fields[i].Name)] = i + 1
		}
	}
	if i, ok := rs.labels[label]; ok {
		return int32(i)
	}
	for _, form := range []string{java.StringToLowerCase(label), java.StringToUpperCase(label)} {
		if i, ok := rs.labels[form]; ok {
			rs.labels[label] = i
			return int32(i)
		}
	}
	psql("The column name "+label+" was not found in this ResultSet.", "42703")
	return 0
}

// raw returns the text of a column of the current row, nil for NULL,
// and records wasNull.
func (rs *ResultSet) raw(index int32) []byte {
	if rs.row < 0 || rs.row >= len(rs.res.Rows) {
		psql("ResultSet not positioned properly, perhaps you need to call next.", "24000")
	}
	if index < 1 || int(index) > len(rs.res.Fields) {
		psql("The column index is out of range: "+pgwire.FormatInt(int64(index))+", number of columns: "+pgwire.FormatInt(int64(len(rs.res.Fields)))+".", "22023")
	}
	v := rs.res.Rows[rs.row][index-1]
	rs.wasNull = v == nil
	if v != nil {
		refuseGeometric(rs.oid(index))
	}
	return v
}

func (rs *ResultSet) oid(index int32) uint32 { return rs.res.Fields[index-1].TypeOID }

// GetString is getString(index); java.NullString for NULL.
func (rs *ResultSet) GetString(index int32) string {
	v := rs.raw(index)
	if v == nil {
		return java.NullString
	}
	if rs.isBinary(index) {
		return java.FromGo(rs.binaryString(index, v))
	}
	return java.FromGo(string(v))
}

// binaryString is getString of a binary column: the temporal types
// printed by TimestampUtils, every other type as the toString of
// getObject (PgResultSet.getString).
func (rs *ResultSet) binaryString(index int32, v []byte) string {
	switch rs.oid(index) {
	case oidTime:
		return binaryTimeText(v)
	case oidTimetz:
		return binaryTimetzText(v, rs.con.sessionZone())
	case oidDate:
		return binaryDateText(v)
	case oidTimestamp:
		return binaryTimestampText(v)
	case oidTimestamptz:
		return binaryTimestamptzText(v, rs.con.sessionZone())
	}
	obj := rs.GetObject(index)
	switch o := obj.(type) {
	case *float64:
		return java.DoubleToString(*o)
	case *float32:
		return java.FloatToString(*o)
	}
	return objectString(obj)
}

func badValue(typ, s string) {
	psql("Bad value for type "+typ+" : "+s, "22003")
}

// GetBoolean is getBoolean(index).
func (rs *ResultSet) GetBoolean(index int32) bool {
	v := rs.raw(index)
	if v == nil {
		return false
	}
	if rs.isBinary(index) {
		// BooleanTypeUtil.castToBoolean(double).
		f := readDoubleValue(v, rs.oid(index), "boolean")
		switch {
		case f == 1:
			return true
		case f == 0:
			return false
		}
		psql("Cannot cast to boolean: \""+java.DoubleToString(f)+"\"", "42846")
	}
	return castToBoolean(string(v))
}

// integer reads an integral value the way pgjdbc's toInt and friends
// do: a plain parse, then a decimal truncated toward zero, with a
// range check.
func integer(s string, typ string, min, max int64) int64 {
	original := strings.TrimSpace(s)
	// getByte of an empty string is 0. getShort, getInt and getLong
	// reject it (fixture jdbc/number-edges).
	if original == "" {
		if typ == "byte" {
			return 0
		}
		badValue(typ, original)
	}
	s = foldDecimalDigits(original)
	if n, err := strconv.ParseInt(strings.TrimPrefix(s, "+"), 10, 64); err == nil && !strings.HasPrefix(s, "+-") {
		if n < min || n > max {
			badValue(typ, original)
		}
		return n
	}
	i, ok := decimalToInteger(s)
	if !ok || i.Cmp(big.NewInt(min)) < 0 || i.Cmp(big.NewInt(max)) > 0 {
		badValue(typ, original)
	}
	return i.Int64()
}

var decimalPattern = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// decimalToInteger is new BigDecimal(s).toBigInteger().
func decimalToInteger(s string) (*big.Int, bool) {
	if !decimalPattern.MatchString(s) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, false
	}
	return new(big.Int).Quo(r.Num(), r.Denom()), true
}

// GetByte, GetShort, GetInt and GetLong are the integral getters.
func (rs *ResultSet) GetByte(index int32) int8 {
	v := rs.raw(index)
	if v == nil {
		return 0
	}
	if rs.isBinary(index) {
		return int8(readLongValue(v, rs.oid(index), math.MinInt8, math.MaxInt8, "byte"))
	}
	// PgResultSet.getByte parses getString as it is: unlike the other
	// integral getters it does not take a money value's currency off.
	return int8(integer(string(v), "byte", math.MinInt8, math.MaxInt8))
}

func (rs *ResultSet) GetShort(index int32) int16 {
	v := rs.raw(index)
	if v == nil {
		return 0
	}
	if rs.isBinary(index) {
		if rs.oid(index) == oidInt2 {
			return beInt2(v)
		}
		return int16(readLongValue(v, rs.oid(index), math.MinInt16, math.MaxInt16, "short"))
	}
	return int16(integer(trimMoney(string(v)), "short", math.MinInt16, math.MaxInt16))
}

func (rs *ResultSet) GetInt(index int32) int32 {
	v := rs.raw(index)
	if v == nil {
		return 0
	}
	if rs.isBinary(index) {
		if rs.oid(index) == oidInt4 {
			return beInt4(v)
		}
		return int32(readLongValue(v, rs.oid(index), math.MinInt32, math.MaxInt32, "int"))
	}
	return int32(integer(trimMoney(string(v)), "int", math.MinInt32, math.MaxInt32))
}

func (rs *ResultSet) GetLong(index int32) int64 {
	v := rs.raw(index)
	if v == nil {
		return 0
	}
	if rs.isBinary(index) {
		if rs.oid(index) == oidInt8 {
			return beInt8(v)
		}
		return readLongValue(v, rs.oid(index), math.MinInt64, math.MaxInt64, "long")
	}
	return integer(trimMoney(string(v)), "long", math.MinInt64, math.MaxInt64)
}

// trimMoney is PgResultSet.trimMoney, which every numeric getter
// applies: the text of a money value without its currency sign, a
// value in parentheses being negative.
func trimMoney(s string) string {
	if len(s) < 2 || s[0] > '-' {
		return s
	}
	switch {
	case s[0] == '(':
		// PGtokenizer.removePara, then the currency sign.
		inner := strings.TrimSuffix(strings.TrimPrefix(s, "("), ")")
		if inner == "" {
			return "-"
		}
		return "-" + inner[1:]
	case s[0] == '$':
		return s[1:]
	case s[0] == '-' && s[1] == '$':
		return "-" + s[2:]
	}
	return s
}

var floatPattern = regexp.MustCompile(`^[+-]?(NaN|Infinity|(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?[fFdD]?)$`)

func parseFloat(s, typ string, bits int) float64 {
	s = strings.TrimSpace(s)
	if !floatPattern.MatchString(s) {
		badValue(typ, s)
	}
	f, err := strconv.ParseFloat(strings.TrimRight(s, "fFdD"), bits)
	if err != nil && !math.IsInf(f, 0) {
		badValue(typ, s)
	}
	return f
}

// GetFloat is getFloat(index).
func (rs *ResultSet) GetFloat(index int32) float32 {
	v := rs.raw(index)
	if v == nil {
		return 0
	}
	if rs.isBinary(index) {
		if rs.oid(index) == oidFloat4 {
			return beFloat4(v)
		}
		return float32(readDoubleValue(v, rs.oid(index), "float"))
	}
	return float32(parseFloat(trimMoney(string(v)), "float", 32))
}

// GetDouble is getDouble(index).
func (rs *ResultSet) GetDouble(index int32) float64 {
	v := rs.raw(index)
	if v == nil {
		return 0
	}
	if rs.isBinary(index) {
		if rs.oid(index) == oidFloat8 {
			return beFloat8(v)
		}
		return readDoubleValue(v, rs.oid(index), "double")
	}
	return parseFloat(trimMoney(string(v)), "double", 64)
}

// GetBigDecimal is getBigDecimal(index); nil for NULL.
func (rs *ResultSet) GetBigDecimal(index int32) *java.BigDecimal {
	v := rs.raw(index)
	if v == nil {
		return nil
	}
	if rs.isBinary(index) {
		d, _ := rs.binaryDecimal(index, v, false, nil)
		return d
	}
	original := strings.TrimSpace(trimMoney(string(v)))
	s := foldDecimalDigits(original)
	if !decimalPattern.MatchString(s) {
		badValue("BigDecimal", original)
	}
	return java.NewBigDecimalString(s)
}

// GetBytes is getBytes(index): the bytes of a bytea, or the text of
// any other type; nil for NULL.
func (rs *ResultSet) GetBytes(index int32) []int8 {
	v := rs.raw(index)
	if v == nil {
		return nil
	}
	raw := v
	if rs.isBinary(index) {
		// The bytes as received, whatever the type.
	} else if rs.oid(index) == oidBytea && len(v) >= 2 && v[0] == '\\' && v[1] == 'x' {
		decoded, err := hex.DecodeString(string(v[2:]))
		if err != nil {
			psql("Invalid bytea value.", "22023")
		}
		raw = decoded
	}
	out := make([]int8, len(raw))
	for i, b := range raw {
		out[i] = int8(b)
	}
	return out
}

// parsed is pgjdbc's ParsedTimestamp.
type parsed struct {
	hasDate, hasTime, hasOffset bool
	bc                          bool
	year, month, day            int
	hour, minute, second, nanos int
	offset                      int
}

func numberFormat(message string) *pgwire.SQLError {
	return &pgwire.SQLError{Class: pgwire.ClassNumberFormatException, Message: message, Runtime: true}
}

// parseBackendTimestamp is TimestampUtils.parseBackendTimestamp: a
// date, a time or both, with an optional offset and era, as the server
// prints them.
func parseBackendTimestamp(text string) parsed {
	s := []byte(text)
	slen := len(s)
	p := parsed{year: 1970, month: 1, day: 1}
	fail := func(message string) {
		e := pgwire.PSQL("Bad value for type timestamp/date/time: "+text, "22007")
		e.Cause = numberFormat(message)
		throwSQL(e)
	}
	isSpace := func(b byte) bool { return unicode.IsSpace(rune(b)) && b != 0xa0 && b != 0x85 }
	skipWhitespace := func(start int) int {
		for i := start; i < slen; i++ {
			if !isSpace(s[i]) {
				return i
			}
		}
		return slen
	}
	firstNonDigit := func(start int) int {
		for i := start; i < slen; i++ {
			if s[i] < '0' || s[i] > '9' {
				return i
			}
		}
		return slen
	}
	number := func(start, end int) int {
		if start >= end {
			fail(java.NullString)
		}
		n := 0
		for i := start; i < end; i++ {
			n = 10*n + int(s[i]-'0')
		}
		return n
	}
	at := func(i int) byte {
		if i < slen {
			return s[i]
		}
		return 0
	}
	start := skipWhitespace(0)
	end := firstNonDigit(start)
	if end < slen && s[end] == '-' {
		p.hasDate = true
		p.year = number(start, end)
		start = end + 1
		end = firstNonDigit(start)
		p.month = number(start, end)
		if end < slen && s[end] != '-' {
			fail("Expected date to be dash-separated, got '" + strconv.Itoa(int(s[end])) + "'")
		}
		start = end + 1
		end = firstNonDigit(start)
		p.day = number(start, end)
		start = skipWhitespace(end)
	}
	if start < slen && s[start] >= '0' && s[start] <= '9' {
		p.hasTime = true
		end = firstNonDigit(start)
		p.hour = number(start, end)
		if end < slen && s[end] != ':' {
			fail("Expected time to be colon-separated, got '" + strconv.Itoa(int(s[end])) + "'")
		}
		start = end + 1
		end = firstNonDigit(start)
		p.minute = number(start, end)
		if end < slen && s[end] != ':' {
			fail("Expected time to be colon-separated, got '" + strconv.Itoa(int(s[end])) + "'")
		}
		start = end + 1
		end = firstNonDigit(start)
		p.second = number(start, end)
		start = end
		if at(start) == '.' {
			end = firstNonDigit(start + 1)
			num := number(start+1, end)
			for n := end - (start + 1); n < 9; n++ {
				num *= 10
			}
			p.nanos = num
			start = end
		}
		start = skipWhitespace(start)
	}
	if sep := at(start); sep == '-' || sep == '+' {
		p.hasOffset = true
		sign := 1
		if sep == '-' {
			sign = -1
		}
		end = firstNonDigit(start + 1)
		hr := number(start+1, end)
		start = end
		mins, secs := 0, 0
		if at(start) == ':' {
			end = firstNonDigit(start + 1)
			mins = number(start+1, end)
			start = end
		}
		if at(start) == ':' {
			end = firstNonDigit(start + 1)
			secs = number(start+1, end)
			start = end
		}
		p.offset = sign * (hr*3600 + mins*60 + secs)
		start = skipWhitespace(start)
	}
	if p.hasDate && start < slen && slen-start >= 2 {
		if s[start] == 'A' && s[start+1] == 'D' {
			start += 2
		} else if s[start] == 'B' && s[start+1] == 'C' {
			p.bc = true
			start += 2
		}
	}
	if start < slen {
		fail("Trailing junk on timestamp: '" + string(s[start:]) + "'")
	}
	if !p.hasTime && !p.hasDate {
		fail("Timestamp has neither date nor time")
	}
	return p
}

func (p parsed) calendarYear() int {
	if p.bc {
		return 1 - p.year
	}
	return p.year
}

func (c *Connection) zoneFor(p parsed) *time.Location {
	if p.hasOffset {
		return time.FixedZone("", p.offset)
	}
	return c.ds.zone
}

// parseTimestamp is TimestampUtils.toTimestamp, which looks at the
// first byte before anything else; 42.7.14 checks for an empty text
// first (fixture jdbc/r3-binary-matrix-text on Boot 4.2).
func (c *Connection) parseTimestamp(text string) *Timestamp {
	if text == "" {
		if pgwire.CurrentDriver == pgwire.PgJDBC42_7_14 {
			throwSQL(pgwire.PSQL("Bad value for type timestamp/date/time: ", "22007"))
		}
		arrayIndex(0, 0)
	}
	switch text {
	case "infinity":
		return NewTimestamp(9223372036825200000)
	case "-infinity":
		return NewTimestamp(-9223372036832400000)
	}
	p := parseBackendTimestamp(text)
	at := wallTime(p.calendarYear(), time.Month(p.month), p.day, p.hour, p.minute, p.second, 0, c.zoneFor(p))
	ts := newTimestampAt(at)
	ts.nanos = int32(p.nanos)
	return ts
}

// parseTime is TimestampUtils.toTime.
func (c *Connection) parseTime(text string) *Time {
	p := parseBackendTimestamp(text)
	zone := c.zoneFor(p)
	var at time.Time
	if p.hasOffset {
		at = wallTime(1970, 1, 1, p.hour, p.minute, p.second, 0, zone)
	} else {
		at = wallTime(p.calendarYear(), time.Month(p.month), p.day, p.hour, p.minute, p.second, 0, zone)
	}
	millis := at.UnixMilli() + int64(p.nanos/1000000)
	if p.hasOffset || (p.year == 1970 && !p.bc) {
		return NewTime(millis)
	}
	// convertToTime: the same wall-clock time on 1970-01-01.
	in := inZone(time.UnixMilli(millis), zone)
	return NewTime(wallTime(1970, 1, 1, in.Hour(), in.Minute(), in.Second(), in.Nanosecond(), zone).UnixMilli())
}

func arrayIndex(index, length int) {
	throwJava(java.New1((*java.ArrayIndexOutOfBoundsException).InitM,
		fmt.Sprintf("Index %d out of bounds for length %d", index, length)))
}

// parseDate is TimestampUtils.toDate, including the unchecked array
// accesses of its short-text path: a text that is not a date fails
// with ArrayIndexOutOfBoundsException, as it does in pgjdbc.
func (c *Connection) parseDate(text string) *Date {
	if text == "" {
		// toDate looks at the first byte before anything else.
		arrayIndex(0, 0)
	}
	switch text {
	case "infinity":
		return NewDate(9223372036825200000)
	case "-infinity":
		return NewDate(-9223372036832400000)
	}
	b := []byte(text)
	if len(b) > 13 {
		p := parseBackendTimestamp(text)
		at := wallTime(p.calendarYear(), time.Month(p.month), p.day, p.hour, p.minute, p.second, 0, c.zoneFor(p))
		// convertToDate: midnight of that day in the default zone.
		in := inZone(at, c.ds.zone)
		return NewDate(wallTime(in.Year(), in.Month(), in.Day(), 0, 0, 0, 0, c.ds.zone).UnixMilli())
	}
	length := len(b)
	get := func(i int) byte {
		if i < 0 || i >= len(b) {
			arrayIndex(i, len(b))
		}
		return b[i]
	}
	bc := false
	if get(length-2) == 'B' && get(length-1) == 'C' {
		length -= 3
		bc = true
	}
	i := 0
	year, month, day := 0, 0, 0
	for ; get(i) != '-'; i++ {
		year = year*10 + int(b[i]-'0')
	}
	i++
	for ; get(i) != '-'; i++ {
		month = month*10 + int(b[i]-'0')
	}
	i++
	for ; i < length; i++ {
		day = day*10 + int(get(i)-'0')
	}
	if bc {
		year = 1 - year
	}
	return NewDate(wallTime(year, time.Month(month), day, 0, 0, 0, 0, c.ds.zone).UnixMilli())
}

// GetDate is getDate(index); nil for NULL.
func (rs *ResultSet) GetDate(index int32) *Date {
	v := rs.raw(index)
	if v == nil {
		return nil
	}
	if rs.isBinary(index) {
		tz := rs.con.ds.zone
		switch oid := rs.oid(index); oid {
		case oidDate:
			return toDateBin(v, tz)
		case oidTimestamp, oidTimestamptz:
			return convertToDate(rs.GetTimestamp(index).GetTime(), tz)
		default:
			cannotConvertBinary(oid, "date")
		}
	}
	return rs.con.parseDate(string(v))
}

// GetTime is getTime(index); nil for NULL.
func (rs *ResultSet) GetTime(index int32) *Time {
	v := rs.raw(index)
	if v == nil {
		return nil
	}
	if rs.isBinary(index) {
		tz := rs.con.ds.zone
		switch oid := rs.oid(index); oid {
		case oidTime, oidTimetz:
			return toTimeBin(v, tz)
		case oidTimestamp, oidTimestamptz:
			millis := rs.GetTimestamp(index).GetTime()
			if oid == oidTimestamptz {
				return NewTime(millis % millisPerDay)
			}
			return convertToTime(millis, tz)
		default:
			cannotConvertBinary(oid, "time")
		}
	}
	return rs.con.parseTime(string(v))
}

// GetTimestamp is getTimestamp(index); nil for NULL.
func (rs *ResultSet) GetTimestamp(index int32) *Timestamp {
	v := rs.raw(index)
	if v == nil {
		return nil
	}
	if rs.isBinary(index) {
		tz := rs.con.ds.zone
		switch oid := rs.oid(index); oid {
		case oidTimestamp, oidTimestamptz:
			return toTimestampBin(v, tz, oid == oidTimestamptz)
		case oidTime, oidTimetz:
			withMicros := toTimestampBin(v[:8], tz, false)
			ts := NewTimestamp(rs.GetTime(index).GetTime())
			ts.nanos = withMicros.nanos
			return ts
		case oidDate:
			return NewTimestamp(rs.GetDate(index).GetTime())
		default:
			cannotConvertBinary(oid, "timestamp")
		}
	}
	if oid := rs.oid(index); oid == oidTime || oid == oidTimetz {
		// A TIME is given the date 1970-01-01.
		withMicros := rs.con.parseTimestamp(string(v))
		ts := NewTimestamp(rs.con.parseTime(string(v)).GetTime())
		ts.nanos = withMicros.nanos
		return ts
	}
	return rs.con.parseTimestamp(string(v))
}

// typeInfo is what pgjdbc knows about a type: its name, its
// java.sql.Types code and the class getObject returns.
type typeInfo struct {
	name    string
	sqlType int32
	class   string
}

var typeInfos = map[uint32]typeInfo{
	oidBool:        {"bool", TypesBit, "java.lang.Boolean"},
	oidBytea:       {"bytea", TypesBinary, "[B"},
	oidChar:        {"char", TypesChar, "java.lang.String"},
	oidName:        {"name", TypesVarchar, "java.lang.String"},
	oidInt8:        {"int8", TypesBigint, "java.lang.Long"},
	oidInt2:        {"int2", TypesSmallint, "java.lang.Integer"},
	oidInt4:        {"int4", TypesInteger, "java.lang.Integer"},
	oidText:        {"text", TypesVarchar, "java.lang.String"},
	oidOID:         {"oid", TypesBigint, "java.lang.Long"},
	oidJSON:        {"json", TypesOther, "org.postgresql.util.PGobject"},
	oidFloat4:      {"float4", TypesReal, "java.lang.Float"},
	oidFloat8:      {"float8", TypesDouble, "java.lang.Double"},
	oidMoney:       {"money", TypesDouble, "java.lang.Double"},
	oidBpchar:      {"bpchar", TypesChar, "java.lang.String"},
	oidVarchar:     {"varchar", TypesVarchar, "java.lang.String"},
	oidDate:        {"date", TypesDate, "java.sql.Date"},
	oidTime:        {"time", TypesTime, "java.sql.Time"},
	oidTimestamp:   {"timestamp", TypesTimestamp, "java.sql.Timestamp"},
	oidTimestamptz: {"timestamptz", TypesTimestamp, "java.sql.Timestamp"},
	oidTimetz:      {"timetz", TypesTime, "java.sql.Time"},
	oidNumeric:     {"numeric", TypesNumeric, "java.math.BigDecimal"},
	oidUUID:        {"uuid", TypesOther, "java.util.UUID"},
	oidJSONB:       {"jsonb", TypesOther, "org.postgresql.util.PGobject"},
	oidInterval:    {"interval", TypesOther, "org.postgresql.util.PGInterval"},
	// The rest of pgjdbc's core types (TypeInfoCache.types, and xml,
	// which PgConnection adds), so that their java.sql.Types code and
	// getObject follow pgjdbc's rather than a catalogue lookup's.
	1560: {"bit", TypesBit, "java.lang.Boolean"},
	1562: {"varbit", TypesOther, "java.lang.String"},
	142:  {"xml", TypesSQLXML, "java.sql.SQLXML"},
	1790: {"refcursor", TypesRefCursor, "java.sql.ResultSet"},
	600:  {"point", TypesOther, "org.postgresql.geometric.PGpoint"},
	603:  {"box", TypesOther, "org.postgresql.geometric.PGBox"},
	1001: {"_bytea", TypesArray, "java.sql.Array"}, 1002: {"_char", TypesArray, "java.sql.Array"},
	1003: {"_name", TypesArray, "java.sql.Array"}, 1028: {"_oid", TypesArray, "java.sql.Array"},
	1183: {"_time", TypesArray, "java.sql.Array"}, 1270: {"_timetz", TypesArray, "java.sql.Array"},
	791: {"_money", TypesArray, "java.sql.Array"}, 1561: {"_bit", TypesArray, "java.sql.Array"},
	1563: {"_varbit", TypesArray, "java.sql.Array"}, 143: {"_xml", TypesArray, "java.sql.Array"},
	2201: {"_refcursor", TypesArray, "java.sql.Array"}, 1017: {"_point", TypesArray, "java.sql.Array"},
	1020: {"_box", TypesArray, "java.sql.Array"},
	// One-dimensional arrays of the common element types.
	1000: {"_bool", TypesArray, "java.sql.Array"}, 1005: {"_int2", TypesArray, "java.sql.Array"},
	1007: {"_int4", TypesArray, "java.sql.Array"}, 1016: {"_int8", TypesArray, "java.sql.Array"},
	1009: {"_text", TypesArray, "java.sql.Array"}, 1015: {"_varchar", TypesArray, "java.sql.Array"},
	1021: {"_float4", TypesArray, "java.sql.Array"}, 1022: {"_float8", TypesArray, "java.sql.Array"},
	1231: {"_numeric", TypesArray, "java.sql.Array"}, 2951: {"_uuid", TypesArray, "java.sql.Array"},
	1115: {"_timestamp", TypesArray, "java.sql.Array"}, 1182: {"_date", TypesArray, "java.sql.Array"},
	1185: {"_timestamptz", TypesArray, "java.sql.Array"}, 1014: {"_bpchar", TypesArray, "java.sql.Array"},
	3807: {"_jsonb", TypesArray, "java.sql.Array"}, 199: {"_json", TypesArray, "java.sql.Array"},
}

func (rs *ResultSet) typeInfo(index int32) typeInfo {
	oid := rs.oid(index)
	if info, ok := typeInfos[oid]; ok {
		return info
	}
	if oid == 705 { // unknown
		return typeInfo{"unknown", TypesOther, "java.lang.String"}
	}
	// A type the driver looks up in pg_type: an enum, a domain, a
	// composite, an array of one of those.
	return rs.con.ds.lookupType(rs.con, oid)
}

// GetObject is getObject(index): the Java class pgjdbc maps the
// column's type to.
func (rs *ResultSet) GetObject(index int32) any {
	v := rs.raw(index)
	if v == nil {
		return nil
	}
	if rs.isBinary(index) {
	}
	info := rs.typeInfo(index)
	switch info.sqlType {
	case TypesBit, TypesBoolean:
		// A bit string is a Boolean only when it is one bit long; any
		// other length falls through to a PGobject
		// (PgResultSet.internalGetObject).
		if info.name != "bit" || len(v) == 1 {
			return java.BoxBool(rs.GetBoolean(index))
		}
	case TypesSQLXML:
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: getObject of an xml column (java.sql.SQLXML) is not implemented"))
	case TypesRefCursor:
		// PgResultSet.internalGetObject: FETCH ALL IN the named cursor,
		// on a statement of the connection's own that sends no BEGIN
		// (PgConnection.execSQLQuery). A cursor that does not exist
		// fails as in pgjdbc; the result set of one that does is not
		// implemented, and is refused after the same FETCH.
		st := pgwire.NewStatement(rs.con.pc)
		st.SetSuppressBegin(true)
		_, err := st.Execute(rs.con.ctx, "FETCH ALL IN \""+strings.ReplaceAll(string(v), "\"", "\"\"")+"\"")
		check(rs.con.pc.Check(err))
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: getObject of a refcursor column returns the cursor's rows as a ResultSet, which is not implemented"))
	case TypesSmallint, TypesInteger, TypesTinyint:
		return java.BoxInt(rs.GetInt(index))
	case TypesBigint:
		return java.BoxLong(rs.GetLong(index))
	case TypesNumeric, TypesDecimal:
		// getNumeric(index, the column's scale, allowSpecial).
		scale := rs.numericScale(index)
		if rs.isBinary(index) {
			if pgwire.CurrentDriver != pgwire.PgJDBC42_7_14 {
				// 42.7.11's binary getNumeric applies no scale.
				scale = nil
			}
			d, f := rs.binaryDecimal(index, v, true, scale)
			if d == nil {
				return java.BoxDouble(f)
			}
			return d
		}
		switch strings.ToLower(strings.TrimSpace(string(v))) {
		case "nan":
			return java.BoxDouble(math.NaN())
		case "infinity":
			return java.BoxDouble(math.Inf(1))
		case "-infinity":
			return java.BoxDouble(math.Inf(-1))
		}
		return scaleBigDecimal(rs.GetBigDecimal(index), scale)
	case TypesReal:
		return java.BoxFloat(rs.GetFloat(index))
	case TypesDouble, TypesFloat:
		// A money column is read as a double too (fixture
		// jdbc/review-resultset-extra).
		return java.BoxDouble(rs.GetDouble(index))
	case TypesChar, TypesVarchar, TypesLongvarchar:
		return rs.GetString(index)
	case TypesDate:
		return rs.GetDate(index)
	case TypesTime:
		return rs.GetTime(index)
	case TypesTimestamp:
		return rs.GetTimestamp(index)
	case TypesBinary, TypesVarbinary, TypesLongvarbinary:
		return rs.GetBytes(index)
	case TypesArray:
		a := &Array{text: string(v), typeName: info.name}
		if rs.isBinary(index) {
			a.text = binaryArrayText(v)
		}
		a.SetSelf(a)
		return a
	}
	switch info.sqlType {
	case TypesStruct, TypesDistinct:
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: reading a column of the composite or domain type " + info.name +
			" with getObject is not implemented"))
	}
	switch info.name {
	case "unknown":
		return rs.GetString(index)
	case "uuid":
		if rs.isBinary(index) {
			return binaryUUID(v)
		}
		return newValue("java.util.UUID", string(v))
	case "hstore":
		// HStoreConverter.fromString: a java.util.HashMap, an SQL NULL
		// value as null. hstore has no fixed OID, so pgjdbc never asks
		// for it in binary form.
		return hstoreMap(string(v))
	case "interval":
		o := NewPGobject()
		iv := parseInterval(string(v))
		o.typ, o.value = "interval", java.FromGo(iv.value())
		o.class = pgIntervalClass
		o.interval = &iv
		return o
	}
	o := NewPGobject()
	o.typ, o.value = info.name, java.FromGo(string(v))
	return o
}

// Getters by column label.

func (rs *ResultSet) GetStringL(label string) string  { return rs.GetString(rs.FindColumn(label)) }
func (rs *ResultSet) GetBooleanL(label string) bool   { return rs.GetBoolean(rs.FindColumn(label)) }
func (rs *ResultSet) GetByteL(label string) int8      { return rs.GetByte(rs.FindColumn(label)) }
func (rs *ResultSet) GetShortL(label string) int16    { return rs.GetShort(rs.FindColumn(label)) }
func (rs *ResultSet) GetIntL(label string) int32      { return rs.GetInt(rs.FindColumn(label)) }
func (rs *ResultSet) GetLongL(label string) int64     { return rs.GetLong(rs.FindColumn(label)) }
func (rs *ResultSet) GetFloatL(label string) float32  { return rs.GetFloat(rs.FindColumn(label)) }
func (rs *ResultSet) GetDoubleL(label string) float64 { return rs.GetDouble(rs.FindColumn(label)) }
func (rs *ResultSet) GetBytesL(label string) []int8   { return rs.GetBytes(rs.FindColumn(label)) }
func (rs *ResultSet) GetDateL(label string) *Date     { return rs.GetDate(rs.FindColumn(label)) }
func (rs *ResultSet) GetTimeL(label string) *Time     { return rs.GetTime(rs.FindColumn(label)) }
func (rs *ResultSet) GetObjectL(label string) any     { return rs.GetObject(rs.FindColumn(label)) }
func (rs *ResultSet) GetBigDecimalL(label string) *java.BigDecimal {
	return rs.GetBigDecimal(rs.FindColumn(label))
}
func (rs *ResultSet) GetTimestampL(label string) *Timestamp {
	return rs.GetTimestamp(rs.FindColumn(label))
}
func (rs *ResultSet) GetObjectClassL(label string, class *java.Class) any {
	return rs.GetObjectClass(rs.FindColumn(label), class)
}

// ResultSetMetaData is java.sql.ResultSetMetaData.
type ResultSetMetaData struct {
	java.Object
	rs *ResultSet
}

// GetMetaData is getMetaData.
func (rs *ResultSet) GetMetaData() *ResultSetMetaData {
	md := &ResultSetMetaData{rs: rs}
	md.SetSelf(md)
	return md
}

func (md *ResultSetMetaData) field(column int32) *pgwire.Field {
	if column < 1 || int(column) > len(md.rs.res.Fields) {
		psql("The column index is out of range: "+pgwire.FormatInt(int64(column))+", number of columns: "+pgwire.FormatInt(int64(len(md.rs.res.Fields)))+".", "22023")
	}
	return &md.rs.res.Fields[column-1]
}

// GetColumnCount is getColumnCount.
func (md *ResultSetMetaData) GetColumnCount() int32 { return int32(len(md.rs.res.Fields)) }

// GetColumnLabel is getColumnLabel.
func (md *ResultSetMetaData) GetColumnLabel(column int32) string { return md.field(column).Name }

// GetColumnName is getColumnName, which pgjdbc answers with the label.
func (md *ResultSetMetaData) GetColumnName(column int32) string { return md.field(column).Name }

// GetColumnType is getColumnType: a java.sql.Types code.
func (md *ResultSetMetaData) GetColumnType(column int32) int32 {
	md.field(column)
	return md.rs.typeInfo(column).sqlType
}

// GetColumnTypeName is getColumnTypeName: the PostgreSQL type name,
// or serial/bigserial for a column with a sequence default, which
// pgjdbc finds by asking the catalogue.
func (md *ResultSetMetaData) GetColumnTypeName(column int32) string {
	f := md.field(column)
	name := md.rs.typeInfo(column).name
	if (name == "int4" || name == "int8" || name == "int2") && f.TableOID != 0 && md.rs.con.ds.autoIncrement(md.rs.con, f) {
		return map[string]string{"int4": "serial", "int8": "bigserial", "int2": "smallserial"}[name]
	}
	return name
}

// GetColumnClassName is getColumnClassName.
func (md *ResultSetMetaData) GetColumnClassName(column int32) string {
	md.field(column)
	return md.rs.typeInfo(column).class
}

var pgIntervalClass = java.JDKClass("org.postgresql.util.PGInterval")

// parseInterval is new PGInterval(text): the interval the
// server printed, in PostgreSQL's own style, as pgjdbc prints it back
// (only the parts that are not zero). The other interval styles a
// session can be switched to are refused by name.
func parseInterval(text string) pgInterval {
	if strings.HasPrefix(text, "P") || strings.HasPrefix(text, "@") {
		throwJava(java.NewUnsupportedOperationException(
			"rt/jdbc: reading an interval printed in the iso_8601 or postgres_verbose IntervalStyle is not implemented: " + text))
	}
	bad := func() {
		throwSQL(&pgwire.SQLError{Class: pgwire.ClassPSQLException, SQLState: "22003", Message: "Conversion of interval failed"})
	}
	atoi := func(s string) int {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			bad()
		}
		return int(n)
	}
	var years, months, days, hours, minutes int
	var seconds float64
	value := ""
	hasValue := false
	for i, token := range strings.Fields(strings.ToLower(strings.ReplaceAll(text, "+", " "))) {
		if i%2 == 0 {
			endHours := strings.IndexByte(token, ':')
			if endHours < 0 {
				value, hasValue = token, true
				continue
			}
			offset := 0
			if token[0] == '-' {
				offset = 1
			}
			if endHours+3 > len(token) {
				bad()
			}
			hours = atoi(token[offset:endHours])
			minutes = atoi(token[endHours+1 : endHours+3])
			if endMinutes := strings.IndexByte(token[endHours+1:], ':'); endMinutes >= 0 {
				f, err := strconv.ParseFloat(token[endHours+1+endMinutes+1:], 64)
				if err != nil {
					bad()
				}
				seconds = f
			}
			if offset == 1 {
				hours, minutes, seconds = -hours, -minutes, -seconds
			}
			hasValue = false
			continue
		}
		n := 0
		if hasValue {
			if strings.HasPrefix(token, "sec") {
				f, err := strconv.ParseFloat(value, 64)
				if err != nil {
					bad()
				}
				seconds = f
				continue
			}
			n = atoi(value)
		}
		switch {
		case strings.HasPrefix(token, "year"):
			years = n
		case strings.HasPrefix(token, "mon"):
			months = n
		case strings.HasPrefix(token, "day"):
			days = n
		case strings.HasPrefix(token, "hour"):
			hours = n
		case strings.HasPrefix(token, "min"):
			minutes = n
		}
	}
	iv := pgInterval{years: int32(years), months: int32(months), days: int32(days), hours: int32(hours), minutes: int32(minutes)}
	iv.setSeconds(seconds)
	return iv
}

// pgInterval is the state of a PGInterval.
type pgInterval struct {
	years, months, days, hours, minutes int32
	wholeSeconds, microSeconds          int32
}

// setSeconds is PGInterval.setSeconds: the seconds rounded to
// microseconds (Math.round), then split. 42.7.11 refuses a value past
// the long range of microseconds; 42.7.14 refuses NaN and whole
// seconds past the int range.
func (iv *pgInterval) setSeconds(seconds float64) {
	micros := seconds * 1000000
	if pgwire.CurrentDriver == pgwire.PgJDBC42_7_14 {
		if math.IsNaN(seconds) {
			illegalArgument("Number of seconds must not be NaN")
		}
	} else if micros > math.MaxInt64 || micros < math.MinInt64 {
		illegalArgument("Number of seconds should be within Long.MIN_VALUE/1000000...Long.MAX_VALUE/1000000")
	}
	total := javaRound(micros)
	whole := total / 1000000
	if pgwire.CurrentDriver == pgwire.PgJDBC42_7_14 && (whole < math.MinInt32 || whole > math.MaxInt32) {
		illegalArgument("Number of whole seconds should be within Integer.MIN_VALUE...Integer.MAX_VALUE")
	}
	iv.wholeSeconds = int32(whole)
	iv.microSeconds = int32(total - whole*1000000)
}

// javaRound is Math.round(double): the closest long, ties toward
// positive infinity, saturating; NaN is 0.
func javaRound(x float64) int64 {
	switch {
	case math.IsNaN(x):
		return 0
	case x >= math.MaxInt64:
		return math.MaxInt64
	case x <= math.MinInt64:
		return math.MinInt64
	}
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return int64(r)
}

// value is PGInterval.getValue.
func (iv pgInterval) value() string {
	var b strings.Builder
	unit := func(n int32, name string) {
		if n == 0 {
			return
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Itoa(int(n)) + name)
	}
	unit(iv.years, " years")
	unit(iv.months, " mons")
	unit(iv.days, " days")
	unit(iv.hours, " hours")
	unit(iv.minutes, " mins")
	whole, micros := iv.wholeSeconds, iv.microSeconds
	if b.Len() == 0 || whole != 0 || micros != 0 {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		if whole < 0 || micros < 0 {
			b.WriteByte('-')
		}
		abs := func(n int32) int64 {
			if n < 0 {
				return -int64(n)
			}
			return int64(n)
		}
		b.WriteString(strconv.FormatInt(abs(whole), 10))
		if micros != 0 {
			b.WriteString("." + strings.TrimRight(fmt.Sprintf("%06d", abs(micros)), "0"))
		}
		b.WriteString(" secs")
	}
	return b.String()
}

// hashCode is PGInterval.hashCode.
func (iv pgInterval) hashCode() int32 {
	h := int32(8)
	for _, f := range []int32{iv.microSeconds, iv.wholeSeconds, iv.minutes, iv.hours, iv.days, iv.months, iv.years} {
		h = h*31 + f
	}
	return h * 31
}

// hstoreMap is pgjdbc's HStoreConverter.fromString, on the server's
// text form of an hstore: "key"=>"value" pairs, a value NULL unquoted.
// The quote and backslash it looks for are single bytes in UTF-8, so
// working on bytes finds what pgjdbc finds on chars.
func hstoreMap(s string) java.Map {
	m := java.NewHashMap()
	untilQuote := func(sb *strings.Builder, pos int) int {
		for pos++; pos < len(s); pos++ {
			ch := s[pos]
			if ch == '"' {
				break
			}
			if ch == '\\' {
				pos++
				ch = s[pos]
			}
			sb.WriteByte(ch)
		}
		return pos
	}
	pos := 0
	for pos < len(s) {
		var sb strings.Builder
		start := strings.IndexByte(s[pos:], '"')
		if start < 0 {
			break
		}
		end := untilQuote(&sb, pos+start)
		key := java.FromGo(sb.String())
		pos = end + 3
		var val any
		if pos < len(s) && s[pos] == 'N' {
			pos += 4
		} else {
			sb.Reset()
			end = untilQuote(&sb, pos)
			val = java.FromGo(sb.String())
			pos = end
		}
		pos++
		m.Put(key, val)
	}
	return m
}
