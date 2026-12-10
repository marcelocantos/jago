// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

var columns = []string{"c_bool", "c_int2", "c_int4", "c_int8", "c_float4", "c_float8", "c_numeric",
	"c_text", "c_varchar", "c_char", "c_date", "c_time", "c_ts", "c_tstz", "c_uuid", "c_bytea", "c_jsonb", "c_ints"}

// named is an ordered table entry.
type named[T any] struct {
	name  string
	value T
}

func nilIfNil[T any](p *T) any {
	if p == nil {
		return nil
	}
	return p
}

// getters is TypeScenarios.GETTERS: each ResultSet getter by label,
// its result boxed as Java would box it.
var getters = []named[func(rs *jdbc.ResultSet, column string) any]{
	{"getString", func(rs *jdbc.ResultSet, c string) any { return java.SAny(rs.GetStringL(c)) }},
	{"getBoolean", func(rs *jdbc.ResultSet, c string) any { return java.BoxBool(rs.GetBooleanL(c)) }},
	{"getByte", func(rs *jdbc.ResultSet, c string) any { return java.BoxByte(rs.GetByteL(c)) }},
	{"getShort", func(rs *jdbc.ResultSet, c string) any { return java.BoxShort(rs.GetShortL(c)) }},
	{"getInt", func(rs *jdbc.ResultSet, c string) any { return java.BoxInt(rs.GetIntL(c)) }},
	{"getLong", func(rs *jdbc.ResultSet, c string) any { return java.BoxLong(rs.GetLongL(c)) }},
	{"getFloat", func(rs *jdbc.ResultSet, c string) any { return java.BoxFloat(rs.GetFloatL(c)) }},
	{"getDouble", func(rs *jdbc.ResultSet, c string) any { return java.BoxDouble(rs.GetDoubleL(c)) }},
	{"getBigDecimal", func(rs *jdbc.ResultSet, c string) any { return nilIfNil(rs.GetBigDecimalL(c)) }},
	{"getBytes", func(rs *jdbc.ResultSet, c string) any {
		if b := rs.GetBytesL(c); b != nil {
			return b
		}
		return nil
	}},
	{"getDate", func(rs *jdbc.ResultSet, c string) any { return nilIfNil(rs.GetDateL(c)) }},
	{"getTime", func(rs *jdbc.ResultSet, c string) any { return nilIfNil(rs.GetTimeL(c)) }},
	{"getTimestamp", func(rs *jdbc.ResultSet, c string) any { return nilIfNil(rs.GetTimestampL(c)) }},
	{"getObject", func(rs *jdbc.ResultSet, c string) any { return rs.GetObjectL(c) }},
}

// classes is TypeScenarios.CLASSES.
var classes = []named[*java.Class]{
	{"String", java.JDKClass("java.lang.String")},
	{"Integer", java.JDKClass("java.lang.Integer")},
	{"Long", java.JDKClass("java.lang.Long")},
	{"Short", java.JDKClass("java.lang.Short")},
	{"Double", java.JDKClass("java.lang.Double")},
	{"Float", java.JDKClass("java.lang.Float")},
	{"BigDecimal", java.JDKClass("java.math.BigDecimal")},
	{"BigInteger", java.JDKClass("java.math.BigInteger")},
	{"Boolean", java.JDKClass("java.lang.Boolean")},
	{"LocalDate", java.JDKClass("java.time.LocalDate")},
	{"LocalTime", java.JDKClass("java.time.LocalTime")},
	{"LocalDateTime", java.JDKClass("java.time.LocalDateTime")},
	{"OffsetDateTime", java.JDKClass("java.time.OffsetDateTime")},
	{"Instant", java.JDKClass("java.time.Instant")},
	{"UUID", java.JDKClass("java.util.UUID")},
	{"byte[]", java.JDKClass("[B")},
	{"Timestamp", java.JDKClass("java.sql.Timestamp")},
	{"SqlDate", java.JDKClass("java.sql.Date")},
	{"Object", java.JDKClass("java.lang.Object")},
}

const probe = "SELECT pg_typeof(v)::text || '|' || coalesce(v::text, '<null>') FROM (SELECT ? AS v) t"

func pv(sqlType int32, value any) any { return jdbc.NewSqlParameterValue(sqlType, value) }

var typeScenarios = map[string]jdbctest.Scenario{
	"jdbc/session": func(c *Ctx) {
		for _, name := range []string{"application_name", "TimeZone", "DateStyle", "extra_float_digits", "client_encoding",
			"standard_conforming_strings", "IntervalStyle", "transaction_isolation", "default_transaction_read_only", "search_path"} {
			c.Step(name, func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT current_setting(?)", stringClass, args(name))
			})
		}
	},

	"jdbc/bind-types": func(c *Ctx) {
		values := []named[any]{
			{"Integer", I(42)},
			{"Integer-negative", I(-7)},
			{"Long", L(9000000000)},
			{"Short", java.BoxShort(7)},
			{"Byte", java.BoxByte(5)},
			{"Double", java.BoxDouble(2.25)},
			{"Double-large", java.BoxDouble(1.0e20)},
			{"Float", java.BoxFloat(1.5)},
			{"Boolean-true", B(true)},
			{"Boolean-false", B(false)},
			{"String", "text"},
			{"String-empty", ""},
			{"String-unicode", "naïve — ☃"},
			{"Character", java.BoxChar('c')},
			{"BigDecimal", BD("1234.5600")},
			{"BigDecimal-negative-scale", BD("1E+3")},
			{"BigDecimal-zero", BD("0.00")},
			{"BigInteger", java.NewBigIntegerString("123456789012345678901234567890")},
			{"LocalDate", jdbctest.LocalDate("2024-02-29")},
			{"LocalTime", jdbctest.LocalTime("13:45:10.123456")},
			{"LocalDateTime", jdbctest.LocalDateTime("2024-02-29T13:45:10.5")},
			{"LocalDateTime-nanos", jdbctest.LocalDateTime("2024-02-29T13:45:10.123456789")},
			{"OffsetDateTime", jdbctest.OffsetDateTime("2024-02-29T13:45:10+02:00")},
			{"ZonedDateTime", jdbctest.ZonedDateTime("2024-07-01T13:45:10+02:00[Europe/Paris]")},
			{"Instant", jdbctest.Instant("2024-02-29T13:45:10.5Z")},
			{"java.util.Date", jdbctest.UtilDate(1709214310500)},
			{"java.sql.Date", jdbc.DateValueOf("2024-02-29")},
			{"java.sql.Time", jdbc.TimeValueOf("13:45:10")},
			{"java.sql.Timestamp", jdbc.TimestampValueOf("2024-02-29 13:45:10.5")},
			{"java.sql.Timestamp-summer", jdbc.TimestampValueOf("2024-07-01 08:00:00")},
			{"UUID", jdbctest.UUID("123e4567-e89b-12d3-a456-426614174000")},
			{"byte[]", []int8{0, 1, 127, -128, -1}},
			{"enum", jdbctest.ColourGreen},
			{"null", nil},
		}
		for _, v := range values {
			c.Step(v.name, func() any { return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass, args(v.value)) })
		}
	},

	"jdbc/bind-sql-types": func(c *Ctx) {
		uuid := jdbctest.UUID("123e4567-e89b-12d3-a456-426614174000")
		values := []named[any]{
			{"null-VARCHAR", pv(jdbc.TypesVarchar, nil)},
			{"null-INTEGER", pv(jdbc.TypesInteger, nil)},
			{"null-BIGINT", pv(jdbc.TypesBigint, nil)},
			{"null-NUMERIC", pv(jdbc.TypesNumeric, nil)},
			{"null-BOOLEAN", pv(jdbc.TypesBoolean, nil)},
			{"null-DATE", pv(jdbc.TypesDate, nil)},
			{"null-TIMESTAMP", pv(jdbc.TypesTimestamp, nil)},
			{"null-OTHER", pv(jdbc.TypesOther, nil)},
			{"null-NULL", pv(jdbc.TypesNull, nil)},
			{"VARCHAR-string", pv(jdbc.TypesVarchar, "abc")},
			{"VARCHAR-integer", pv(jdbc.TypesVarchar, I(12))},
			{"INTEGER-string", pv(jdbc.TypesInteger, "12")},
			{"INTEGER-long", pv(jdbc.TypesInteger, L(12))},
			{"BIGINT-integer", pv(jdbc.TypesBigint, I(12))},
			{"NUMERIC-string", pv(jdbc.TypesNumeric, "12.50")},
			{"NUMERIC-integer", pv(jdbc.TypesNumeric, I(12))},
			{"DECIMAL-bigdecimal", pv(jdbc.TypesDecimal, BD("3.10"))},
			{"DOUBLE-integer", pv(jdbc.TypesDouble, I(3))},
			{"BOOLEAN-string", pv(jdbc.TypesBoolean, "true")},
			{"BIT-boolean", pv(jdbc.TypesBit, B(true))},
			{"DATE-localdate", pv(jdbc.TypesDate, jdbctest.LocalDate("2024-02-29"))},
			{"DATE-string", pv(jdbc.TypesDate, "2024-02-29")},
			{"DATE-utildate", pv(jdbc.TypesDate, jdbctest.UtilDate(1709214310500))},
			{"TIMESTAMP-localdatetime", pv(jdbc.TypesTimestamp, jdbctest.LocalDateTime("2024-02-29T13:45:10"))},
			{"TIMESTAMP-utildate", pv(jdbc.TypesTimestamp, jdbctest.UtilDate(1709214310500))},
			{"TIMESTAMP-instant", pv(jdbc.TypesTimestamp, jdbctest.Instant("2024-02-29T13:45:10Z"))},
			{"TIMESTAMP_WITH_TIMEZONE-instant", pv(jdbc.TypesTimestampWithTimezone, jdbctest.Instant("2024-02-29T13:45:10Z"))},
			{"TIMESTAMP_WITH_TIMEZONE-offsetdatetime", pv(jdbc.TypesTimestampWithTimezone, jdbctest.OffsetDateTime("2024-02-29T13:45:10+02:00"))},
			{"OTHER-string", pv(jdbc.TypesOther, "abc")},
			{"OTHER-uuid", pv(jdbc.TypesOther, uuid)},
			{"OTHER-enum", pv(jdbc.TypesOther, jdbctest.ColourRed)},
			{"VARCHAR-enum", pv(jdbc.TypesVarchar, jdbctest.ColourRed)},
			{"VARBINARY-bytes", pv(jdbc.TypesVarbinary, []int8{1, 2})},
			{"CHAR-string", pv(jdbc.TypesChar, "x")},
			{"SMALLINT-integer", pv(jdbc.TypesSmallint, I(3))},
			{"REAL-double", pv(jdbc.TypesReal, java.BoxDouble(1.5))},
		}
		for _, v := range values {
			c.Step(v.name, func() any { return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass, args(v.value)) })
		}
		c.Step("arg-types-array", func() any {
			return box(c.JDBC.UpdateArgTypes(c.Th, "UPDATE account SET note = ?, balance = ? WHERE id = ?",
				args(nil, "7.5", I(1)), []int32{jdbc.TypesVarchar, jdbc.TypesNumeric, jdbc.TypesInteger}))
		})
	},

	"jdbc/typed-insert-read": func(c *Ctx) {
		const insert = "INSERT INTO typed (id, c_bool, c_int2, c_int4, c_int8, c_float4, c_float8, c_numeric, c_text," +
			" c_varchar, c_char, c_date, c_time, c_ts, c_tstz, c_uuid, c_bytea)" +
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
		upd := func(name, sql string, a ...any) {
			c.Step(name, func() any { return box(c.JDBC.UpdateArgs(c.Th, sql, a)) })
		}
		upd("insert", insert, I(3), B(false), java.BoxShort(-3), I(123456), L(-9000000000), java.BoxFloat(0.1), java.BoxDouble(0.1),
			BD("0.000001"), "t", "v", "c", jdbctest.LocalDate("1999-12-31"), jdbctest.LocalTime("23:59:59"),
			jdbctest.LocalDateTime("1999-12-31T23:59:59"), jdbctest.OffsetDateTime("1999-12-31T23:59:59Z"),
			jdbctest.UUID("00000000-0000-0000-0000-000000000001"), []int8{9, 8, 7})
		upd("all-nulls", insert, I(4), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		upd("sql-timestamp", "UPDATE typed SET c_ts = ?, c_tstz = ?, c_date = ? WHERE id = 3",
			jdbc.TimestampValueOf("2024-07-01 08:00:00.123456789"), jdbc.TimestampValueOf("2024-07-01 08:00:00.123456789"),
			jdbc.DateValueOf("2024-07-01"))
		upd("string-into-jsonb", "UPDATE typed SET c_jsonb = ? WHERE id = 3", `{"a": 1}`)
		upd("string-into-jsonb-cast", "UPDATE typed SET c_jsonb = ?::jsonb WHERE id = 3", `{"a": 1}`)
		upd("string-into-uuid", "UPDATE typed SET c_uuid = ? WHERE id = 3", "00000000-0000-0000-0000-000000000002")
		upd("string-into-int", "UPDATE typed SET c_int4 = ? WHERE id = 3", "5")
		upd("int-into-text", "UPDATE typed SET c_text = ? WHERE id = 3", I(5))
		upd("long-into-int4", "UPDATE typed SET c_int4 = ? WHERE id = 3", L(6))
		upd("int-into-numeric", "UPDATE typed SET c_numeric = ? WHERE id = 3", I(6))
		upd("double-into-numeric", "UPDATE typed SET c_numeric = ? WHERE id = 3", java.BoxDouble(6.5))
		for _, id := range []string{"3", "1", "4"} {
			c.Step("row-"+id, func() any { return c.JDBC.QueryForMap(c.Th, "SELECT * FROM typed WHERE id = "+id) })
		}
	},

	"jdbc/resultset-getters": func(c *Ctx) {
		for id := int32(1); id <= 2; id++ {
			c.JDBC.QueryExtractArgs(c.Th, "SELECT * FROM typed WHERE id = ?", jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				for _, column := range columns {
					for _, g := range getters {
						c.Step("r"+java.IntToString(id)+"."+column+"."+g.name, func() any {
							v := g.value(rs, column)
							return list(v, java.BoxBool(rs.WasNull()))
						})
					}
				}
				return nil
			}), args(I(id)))
		}
	},

	"jdbc/resultset-get-object-class": func(c *Ctx) {
		for id := int32(1); id <= 2; id++ {
			c.JDBC.QueryExtractArgs(c.Th, "SELECT * FROM typed WHERE id = ?", jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				for _, column := range columns {
					for _, k := range classes {
						c.Step("r"+java.IntToString(id)+"."+column+"."+k.name, func() any {
							v := rs.GetObjectClassL(column, k.value)
							return list(v, java.BoxBool(rs.WasNull()))
						})
					}
				}
				return nil
			}), args(I(id)))
		}
	},

	"jdbc/single-column-types": func(c *Ctx) {
		for _, column := range columns {
			for _, k := range classes {
				c.Step(column+"."+k.name, func() any {
					return c.JDBC.QueryForObjectType(c.Th, "SELECT "+column+" FROM typed WHERE id = 1", k.value)
				})
			}
		}
		for _, k := range classes {
			c.Step("null."+k.name, func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT c_int4 FROM typed WHERE id = 2", k.value)
			})
		}
	},

	"jdbc/custom-types": func(c *Ctx) {
		c.Step("rows", func() any { return c.JDBC.QueryForList(c.Th, "SELECT * FROM person ORDER BY id") })
		c.Step("enum-as-string", func() any {
			return c.JDBC.QueryForObjectType(c.Th, "SELECT mood FROM person WHERE id = 1", stringClass)
		})
		c.Step("enum-as-object", func() any {
			return c.JDBC.QueryForObjectType(c.Th, "SELECT mood FROM person WHERE id = 1", objectClass)
		})
		c.Step("metadata", func() any {
			return c.JDBC.QueryExtract(c.Th, "SELECT mood, tags FROM person WHERE id = 1", jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				md := rs.GetMetaData()
				return text(rs.GetString(1)) + "/" + java.GetClass(rs.GetObject(1)).GetName() + "/" + md.GetColumnTypeName(1) + "/" +
					java.IntToString(md.GetColumnType(1)) + "/" + md.GetColumnClassName(1) + "/" + text(rs.GetString(2)) + "/" +
					md.GetColumnTypeName(2) + "/" + java.IntToString(md.GetColumnType(2))
			}))
		})
		upd := func(name, sql string, a ...any) {
			c.Step(name, func() any { return box(c.JDBC.UpdateArgs(c.Th, sql, a)) })
		}
		upd("bind-string-fails", "UPDATE person SET mood = ? WHERE id = 2", "sad")
		upd("bind-cast", "UPDATE person SET mood = ?::mood WHERE id = 2", "sad")
		upd("bind-other", "UPDATE person SET mood = ? WHERE id = 2", pv(jdbc.TypesOther, "calm"))
		upd("bind-java-enum-other", "UPDATE person SET name = ? WHERE id = 2", pv(jdbc.TypesOther, jdbctest.ColourRed))
		c.Step("java-enum-from-text", func() any {
			return c.JDBC.QueryForObjectType(c.Th, "SELECT 'GREEN'::text", jdbctest.ColourClass)
		})
		c.Step("java-enum-bad", func() any {
			return c.JDBC.QueryForObjectType(c.Th, "SELECT 'PURPLE'::text", jdbctest.ColourClass)
		})
		c.Step("java-enum-from-pg-enum", func() any {
			return c.JDBC.QueryForObjectType(c.Th, "SELECT upper(mood::text)::text FROM person WHERE id = 1", stringClass)
		})
		c.Step("where-enum", func() any {
			return c.JDBC.QueryForListTypeArgs(c.Th, "SELECT name FROM person WHERE mood = ?::mood", stringClass, args("happy"))
		})
	},

	"jdbc/resultset-navigation": func(c *Ctx) {
		c.JDBC.QueryExtract(c.Th, `SELECT id, owner AS "Owner", balance, note, id AS dup, owner AS dup FROM account ORDER BY id`,
			jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
				boxInt := func(f func() int32) func() any { return func() any { return box(f()) } }
				boxBool := func(f func() bool) func() any { return func() any { return java.BoxBool(f()) } }
				str := func(f func() string) func() any { return func() any { return java.SAny(f()) } }
				c.Step("row-before-next", boxInt(rs.GetRow))
				c.Step("get-before-next", boxInt(func() int32 { return rs.GetInt(1) }))
				c.Step("next", boxBool(rs.Next))
				c.Step("row", boxInt(rs.GetRow))
				c.Step("by-index", func() any {
					return java.IntToString(rs.GetInt(1)) + "/" + text(rs.GetString(2)) + "/" + decimalText(rs.GetBigDecimal(3))
				})
				c.Step("label-exact", str(func() string { return rs.GetStringL("Owner") }))
				c.Step("label-lower", str(func() string { return rs.GetStringL("owner") }))
				c.Step("label-upper", str(func() string { return rs.GetStringL("OWNER") }))
				c.Step("duplicate-label", str(func() string { return rs.GetStringL("dup") }))
				c.Step("find-column", boxInt(func() int32 { return rs.FindColumn("balance") }))
				c.Step("find-column-missing", boxInt(func() int32 { return rs.FindColumn("missing") }))
				c.Step("index-zero", str(func() string { return rs.GetString(0) }))
				c.Step("index-too-large", str(func() string { return rs.GetString(7) }))
				c.Step("was-null-false", boxBool(func() bool { rs.GetString(2); return rs.WasNull() }))
				c.Step("was-null-true", boxBool(func() bool { rs.GetString(4); return rs.WasNull() }))
				c.Step("int-of-null", func() any {
					v := rs.GetIntL("note")
					return list(box(v), java.BoxBool(rs.WasNull()))
				})
				md := rs.GetMetaData()
				c.Step("column-count", boxInt(md.GetColumnCount))
				cols := java.NewArrayList()
				for i := int32(1); i <= md.GetColumnCount(); i++ {
					cols.Add(md.GetColumnLabel(i) + "/" + md.GetColumnName(i) + "/" + md.GetColumnTypeName(i) + "/" + java.IntToString(md.GetColumnType(i)))
				}
				c.Note("columns", cols)
				c.Step("next-2", boxBool(rs.Next))
				c.Step("next-3", boxBool(rs.Next))
				c.Step("row-3", boxInt(rs.GetRow))
				c.Step("next-4", boxBool(rs.Next))
				c.Step("row-after-end", boxInt(rs.GetRow))
				c.Step("get-after-end", boxInt(func() int32 { return rs.GetInt(1) }))
				c.Step("next-5", boxBool(rs.Next))
				return nil
			}))
		c.JDBC.QueryExtract(c.Th, "SELECT * FROM typed WHERE id = 1", jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
			rs.Next()
			md := rs.GetMetaData()
			cols := java.NewArrayList()
			for i := int32(1); i <= md.GetColumnCount(); i++ {
				cols.Add(md.GetColumnLabel(i) + "/" + md.GetColumnTypeName(i) + "/" + java.IntToString(md.GetColumnType(i)) + "/" + md.GetColumnClassName(i))
			}
			c.Note("typed-columns", cols)
			return nil
		}))
	},
}
