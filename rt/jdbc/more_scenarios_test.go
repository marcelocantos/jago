// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"math"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// The Go twins of the recorder's MoreScenarios.java.

const probeSQL = "SELECT pg_typeof(v)::text || '|' || coalesce(v::text, '<null>') FROM (SELECT ? AS v) t"

var (
	sqlExceptionClass   = java.JDKClass("java.sql.SQLException")
	illegalStateClass   = java.JDKClass("java.lang.IllegalStateException")
	localDateClass      = java.JDKClass("java.time.LocalDate")
	localTimeClass      = java.JDKClass("java.time.LocalTime")
	localDateTimeClass  = java.JDKClass("java.time.LocalDateTime")
	offsetDateTimeClass = java.JDKClass("java.time.OffsetDateTime")
	instantClass        = java.JDKClass("java.time.Instant")
	characterClass      = java.JDKClass("java.lang.Character")
	charClass           = java.JDKClass("char")
)

func throwableString(t java.Throwable) any {
	if t == nil {
		return nil
	}
	return t.ToString()
}

// accessors is PilotScenarios.accessors: what the accessors of an
// exception return.
func accessors(t java.Throwable) java.List {
	out := list(java.GetClass(t).GetName(), java.SAny(t.GetMessage()), java.SAny(t.GetLocalizedMessage()), t.ToString(),
		throwableString(t.GetCause()))
	if n, ok := t.(tx.NestedThrowable); ok {
		out.Add(throwableString(n.GetRootCause()))
		out.Add(n.GetMostSpecificCause().ToString())
		out.Add(B(n.Contains(sqlExceptionClass)))
		out.Add(B(n.Contains(illegalStateClass)))
	}
	return out
}

// sqlAccessors is MoreScenarios.sqlAccessors.
func sqlAccessors(e jdbc.SQLThrowable) any {
	if e == nil {
		return nil
	}
	var next any
	if n := e.GetNextException(); n != nil {
		next = java.SAny(n.GetMessage())
	}
	return list(java.GetClass(e).GetName(), java.SAny(e.GetMessage()), java.SAny(e.GetSQLState()), I(e.GetErrorCode()), next, e.ToString())
}

func sqlCause(t java.Throwable) jdbc.SQLThrowable {
	sq, _ := t.GetCause().(jdbc.SQLThrowable)
	return sq
}

func isA[T any](t java.Throwable) bool {
	_, ok := t.(T)
	return ok
}

// each is MoreScenarios.each: what each getter returns, or the
// exception it throws, as text. A date or time value is recorded as
// its text.
func each(rs *jdbc.ResultSet, getters ...func() any) java.List {
	out := java.NewArrayList()
	for _, g := range getters {
		var v any
		if thrown := try(func() { v = g() }); thrown != nil {
			out.Add(java.GetClass(thrown).GetName() + ": " + text(thrown.GetMessage()))
			continue
		}
		switch v.(type) {
		case *jdbc.Timestamp, *jdbc.Date, *jdbc.Time, *java.LocalDate, *java.LocalTime, *java.LocalDateTime, *java.OffsetDateTime, *java.Date:
			out.Add(java.ToString(v))
		default:
			out.Add(v)
		}
	}
	return out
}

func nilable[T any](p *T) any {
	if p == nil {
		return nil
	}
	return p
}

var moreScenarios = map[string]jdbctest.Scenario{
	"jdbc/exception-accessors": func(c *Ctx) {
		th := c.Th
		const ins = "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)"
		dup := try(func() { c.JDBC.UpdateArgs(th, ins, args(I(1), "x", BD("1"))) })
		c.Note("duplicate", accessors(dup))
		c.Note("duplicate-is", list(B(isA[interface {
			As_DuplicateKeyException() *dao.DuplicateKeyException
		}](dup)), B(isA[interface {
			As_DataIntegrityViolationException() *dao.DataIntegrityViolationException
		}](dup)), B(isA[interface {
			As_DataAccessException() *dao.DataAccessException
		}](dup))))
		c.Note("duplicate-cause-sql", sqlAccessors(sqlCause(dup)))
		fk := try(func() {
			c.JDBC.UpdateArgs(th, "INSERT INTO entry (account_id, amount) VALUES (?, ?)", args(I(999), BD("1")))
		})
		c.Note("foreign-key", accessors(fk))
		c.Note("foreign-key-class", B(java.GetClass(fk).GetName() == "org.springframework.dao.DataIntegrityViolationException"))

		bad := try(func() { c.JDBC.QueryForList(th, "SELECT nope FROM account") }).(jdbc.BadSqlGrammarThrowable)
		c.Note("bad-grammar", accessors(bad))
		c.Note("bad-grammar-sql", java.SAny(bad.GetSql()))
		c.Note("bad-grammar-sql-exception", sqlAccessors(bad.GetSQLException()))

		unc := try(func() {
			c.JDBC.Execute(th, "DO $$ BEGIN RAISE EXCEPTION 'custom failure' USING ERRCODE = 'P0001'; END $$")
		}).(jdbc.UncategorizedSQLThrowable)
		c.Note("uncategorized", accessors(unc))
		c.Note("uncategorized-sql", java.SAny(unc.GetSql()))
		c.Note("uncategorized-sql-exception", sqlAccessors(unc.GetSQLException()))

		empty := try(func() { c.JDBC.QueryForObjectType(th, "SELECT id FROM account WHERE id = 99", integerClass) }).(dao.IncorrectResultSizeThrowable)
		c.Note("empty", accessors(empty))
		c.Note("empty-sizes", list(I(empty.GetExpectedSize()), I(empty.GetActualSize())))
		many := try(func() { c.JDBC.QueryForObjectType(th, "SELECT id FROM account", integerClass) }).(dao.IncorrectResultSizeThrowable)
		c.Note("many", accessors(many))
		c.Note("many-sizes", list(I(many.GetExpectedSize()), I(many.GetActualSize())))
		cols := try(func() {
			c.JDBC.QueryForObjectType(th, "SELECT id, owner FROM account WHERE id = 1", integerClass)
		}).(jdbc.IncorrectResultSetColumnCountThrowable)
		c.Note("column-count", accessors(cols))
		c.Note("column-counts", list(I(cols.GetExpectedCount()), I(cols.GetActualCount())))

		batch := try(func() {
			c.JDBC.BatchUpdateArgs(th, ins, list(args(I(60), "b60", BD("1")), args(I(1), "dup", BD("1"))))
		})
		c.Note("batch", accessors(batch))
		bue := batch.GetCause().(jdbc.BatchUpdateThrowable)
		c.Note("batch-cause", sqlAccessors(bue))
		c.Note("batch-counts", bue.GetUpdateCounts())
		c.Note("batch-next", sqlAccessors(bue.GetNextException()))

		api := try(func() { c.JDBC.UpdateArgs(th, "UPDATE account SET note = ? WHERE id = ?", args("x")) })
		c.Note("too-few", accessors(api))
		typ := try(func() { c.JDBC.QueryForObjectType(th, "SELECT owner FROM account WHERE id = 1", integerClass) })
		c.Note("type-mismatch", accessors(typ))

		down, err := jdbc.NewDataSource(jdbctest.Env{
			"spring.datasource.url":                                "jdbc:postgresql://127.0.0.1:1/none",
			"spring.datasource.username":                           c.Suite.Postgres().User,
			"spring.datasource.password":                           c.Suite.Postgres().Password,
			"spring.datasource.hikari.connection-timeout":          "250",
			"spring.datasource.hikari.initialization-fail-timeout": "-1",
			"spring.datasource.hikari.pool-name":                   "down-pool",
		})
		if err != nil {
			panic(err)
		}
		noCon := try(func() { jdbc.NewTemplate(down).QueryForList(th, "SELECT 1") })
		down.Close()
		c.Note("no-connection-class", java.GetClass(noCon).GetName())
		c.Note("no-connection-message-start", B(strings.HasPrefix(noCon.GetMessage(), "Failed to obtain JDBC Connection")))
		c.Note("no-connection-cause-class", java.GetClass(noCon.GetCause()).GetName())

		unexpected := try(func() {
			c.Tx(jdbctest.Required, func() any {
				try(func() {
					c.Tx(jdbctest.Required, func() any {
						jdbctest.Throw(jdbctest.New[jdbctest.AppRuntimeProblem]("inner"))
						return nil
					})
				})
				return nil
			})
		})
		c.Note("unexpected-rollback", accessors(unexpected))
		c.Note("unexpected-rollback-is", B(isA[interface {
			As_UnexpectedRollbackException() *tx.UnexpectedRollbackException
		}](unexpected)))
		tse := try(func() {
			c.Tx(jdbctest.Required, func() any {
				st := tx.CurrentTransactionStatus(th)
				sp := st.CreateSavepoint(th)
				try(func() { c.JDBC.Update(th, "INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)") })
				st.ReleaseSavepoint(th, sp)
				return nil
			})
		}).(tx.TransactionSystemThrowable)
		c.Note("system", accessors(tse))
		c.Note("system-original", throwableString(tse.GetOriginalException()))
		c.Note("system-application", throwableString(tse.GetApplicationException()))

		why := java.Throwable(java.NewIllegalStateException("why"))
		c.Note("new-data-integrity", accessors(dao.New[dao.DataIntegrityViolationException]("made")))
		c.Note("new-data-integrity-cause", accessors(dao.NewCause[dao.DataIntegrityViolationException]("made", why)))
		c.Note("new-duplicate-key", accessors(dao.NewCause[dao.DuplicateKeyException]("dk", why)))
		c.Note("new-empty-result", accessors(dao.NewEmptyResult(2)))
		c.Note("new-empty-result-message", accessors(java.New2((*dao.EmptyResultDataAccessException).InitMessageExpected, "none", int32(3))))
		c.Note("new-incorrect-size", accessors(dao.NewIncorrectResultSize(1, 4)))
		c.Note("new-incorrect-size-message", accessors(java.New2((*dao.IncorrectResultSizeDataAccessException).InitMessageSize, "m", int32(1))))
		sql := jdbc.NewSQLExceptionStateCode("reason", "42P01", 7)
		sql.SetNextException(jdbc.NewSQLException("next reason"))
		c.Note("new-sql-exception", sqlAccessors(sql))
		c.Note("new-sql-exception-plain", sqlAccessors(jdbc.NewSQLException("only reason")))
		c.Note("new-sql-exception-state", sqlAccessors(jdbc.NewSQLExceptionState("r", "08006")))
		c.Note("new-bad-grammar", accessors(jdbc.NewBadSqlGrammarException("task", "SELECT x", sql)))
		c.Note("new-uncategorized", accessors(jdbc.NewUncategorizedSQLException("task", "SELECT y", sql)))
		c.Note("new-uncategorized-null-sql", accessors(jdbc.NewUncategorizedSQLException("task", java.NullString, sql)))
		c.Note("new-cannot-get", accessors(jdbc.NewCannotGetJdbcConnectionException("no", sql)))
		c.Note("new-cannot-get-plain", accessors(dao.New[jdbc.CannotGetJdbcConnectionException]("no")))
		c.Note("new-system", accessors(tx.NewTransactionSystemException("sys", why)))
		nested := dao.NewCause[dao.DataIntegrityViolationException]("outer",
			java.Throwable(java.New2((*java.IllegalArgumentException).InitMC, "middle", why)))
		c.Note("nested-root", throwableString(nested.GetRootCause()))
		c.Note("nested-most-specific", throwableString(nested.GetMostSpecificCause()))
		alone := dao.New[dao.DataIntegrityViolationException]("alone")
		c.Note("no-cause-root", B(alone.GetRootCause() == nil))
		c.Note("no-cause-most-specific", throwableString(alone.GetMostSpecificCause()))
	},

	"jdbc/time-edges": func(c *Ctx) {
		th := c.Th
		query := func(sql string, value string, m jdbc.RowMapper) any {
			return c.JDBC.QueryForObjectArgs(th, sql, m, args(value))
		}
		asClass := func(class *java.Class) jdbc.RowMapper {
			return jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any { return rs.GetObjectClass(1, class) })
		}
		for _, stamp := range strs("2024-03-10 02:30:00", "2024-03-10 02:00:00", "2024-03-10 02:59:59.999999",
			"2024-03-10 03:00:00", "2024-11-03 01:30:00", "2024-11-03 01:00:00", "2024-11-03 02:00:00",
			"1883-11-18 12:00:00", "1883-11-18 12:03:58", "1900-01-01 00:00:00", "1582-10-10 12:00:00",
			"1500-02-28 23:59:59", "0001-01-01 00:00:00", "0044-03-15 12:00:00 BC", "12345-06-07 08:09:10",
			"infinity", "-infinity") {
			c.Step("ts "+stamp, func() any {
				return query("SELECT ?::timestamp", stamp, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return each(rs, func() any { return java.SAny(rs.GetString(1)) },
						func() any { return nilable(rs.GetTimestamp(1)) }, func() any { return L(rs.GetTimestamp(1).GetTime()) },
						func() any { return nilable(rs.GetDate(1)) }, func() any { return L(rs.GetDate(1).GetTime()) },
						func() any { return nilable(rs.GetTime(1)) }, func() any { return L(rs.GetTime(1).GetTime()) },
						func() any { return rs.GetObject(1) })
				}))
			})
			c.Step("ts-ldt "+stamp, func() any { return query("SELECT ?::timestamp", stamp, asClass(localDateTimeClass)) })
			c.Step("ts-ld "+stamp, func() any { return query("SELECT ?::timestamp", stamp, asClass(localDateClass)) })
		}
		for _, stamp := range strs("2024-03-10 06:30:00+00", "2024-03-10 07:00:00+00", "2024-11-03 05:30:00+00",
			"2024-11-03 06:30:00+00", "1883-11-18 17:00:00+00", "0001-01-01 00:00:00+00", "infinity", "-infinity") {
			c.Step("tstz "+stamp, func() any {
				return query("SELECT ?::timestamptz", stamp, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return each(rs, func() any { return java.SAny(rs.GetString(1)) },
						func() any { return nilable(rs.GetTimestamp(1)) }, func() any { return L(rs.GetTimestamp(1).GetTime()) },
						func() any { return nilable(rs.GetDate(1)) }, func() any { return L(rs.GetDate(1).GetTime()) },
						func() any { return nilable(rs.GetTime(1)) }, func() any { return L(rs.GetTime(1).GetTime()) },
						func() any { return rs.GetObject(1) })
				}))
			})
			c.Step("tstz-odt "+stamp, func() any { return query("SELECT ?::timestamptz", stamp, asClass(offsetDateTimeClass)) })
			c.Step("tstz-instant "+stamp, func() any {
				return c.JDBC.QueryForObjectTypeArgs(th, "SELECT ?::timestamptz", instantClass, args(stamp))
			})
		}
		for _, date := range strs("2024-03-10", "2024-11-03", "1883-11-18", "1582-10-10", "0001-01-01", "0044-03-15 BC",
			"12345-06-07", "infinity", "-infinity") {
			c.Step("date "+date, func() any {
				return query("SELECT ?::date", date, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return each(rs, func() any { return java.SAny(rs.GetString(1)) },
						func() any { return nilable(rs.GetDate(1)) }, func() any { return L(rs.GetDate(1).GetTime()) },
						func() any { return nilable(rs.GetTimestamp(1)) }, func() any { return L(rs.GetTimestamp(1).GetTime()) },
						func() any { return rs.GetObject(1) })
				}))
			})
			c.Step("date-ld "+date, func() any { return query("SELECT ?::date", date, asClass(localDateClass)) })
		}
		for _, t := range strs("00:00:00", "23:59:59.999999", "24:00:00", "02:30:00", "12:00:00.5") {
			c.Step("time "+t, func() any {
				return query("SELECT ?::time", t, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return each(rs, func() any { return java.SAny(rs.GetString(1)) },
						func() any { return nilable(rs.GetTime(1)) }, func() any { return L(rs.GetTime(1).GetTime()) },
						func() any { return nilable(rs.GetTimestamp(1)) }, func() any { return rs.GetObject(1) })
				}))
			})
			c.Step("time-lt "+t, func() any { return query("SELECT ?::time", t, asClass(localTimeClass)) })
		}
		for _, t := range strs("13:45:10+02", "00:00:00-05", "24:00:00+00") {
			c.Step("timetz "+t, func() any {
				return query("SELECT ?::timetz", t, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return each(rs, func() any { return java.SAny(rs.GetString(1)) },
						func() any { return nilable(rs.GetTime(1)) }, func() any { return L(rs.GetTime(1).GetTime()) },
						func() any { return rs.GetObject(1) })
				}))
			})
			c.Step("timetz-ot "+t, func() any { return query("SELECT ?::timetz", t, asClass(offsetTimeClass)) })
		}
		const probe = "SELECT pg_typeof(v)::text || '|' || v::text FROM (SELECT ? AS v) t"
		instantMillis := func(text string) int64 { return jdbc.TimestampFrom(jdbctest.Instant(text)).GetTime() }
		binds := []struct {
			name  string
			value func() any
		}{
			{"timestamp-gap", func() any { return jdbc.TimestampValueOf("2024-03-10 02:30:00") }},
			{"timestamp-overlap", func() any { return jdbc.TimestampValueOf("2024-11-03 01:30:00") }},
			{"timestamp-overlap-late", func() any { return jdbc.NewTimestamp(instantMillis("2024-11-03T06:30:00Z")) }},
			{"timestamp-nanos", func() any { return jdbc.TimestampValueOf("2024-02-29 13:45:10.123456789") }},
			{"timestamp-old", func() any { return jdbc.TimestampValueOf("1500-02-28 23:59:59") }},
			{"timestamp-lmt", func() any { return jdbc.TimestampValueOf("1883-11-18 12:00:00") }},
			{"timestamp-year-1", func() any { return jdbc.TimestampValueOf("0001-01-01 00:00:00") }},
			{"timestamp-negative-millis", func() any { return jdbc.NewTimestamp(-62198755200000) }},
			{"sql-date-gap-day", func() any { return jdbc.DateValueOf("2024-03-10") }},
			{"sql-date-old", func() any { return jdbc.DateValueOf("1500-02-28") }},
			{"sql-date-year-1", func() any { return jdbc.DateValueOf("0001-01-01") }},
			{"sql-date-millis", func() any { return jdbc.NewDate(1709214310500) }},
			{"sql-time", func() any { return jdbc.TimeValueOf("23:59:59") }},
			{"sql-time-millis", func() any { return jdbc.NewTime(1709214310500) }},
			{"util-date-gap", func() any { return jdbctest.UtilDate(instantMillis("2024-03-10T07:00:00Z")) }},
			{"util-date-old", func() any { return jdbctest.UtilDate(-14830974000000) }},
			{"local-date-time-gap", func() any { return jdbctest.LocalDateTime("2024-03-10T02:30") }},
			{"local-date-time-nanos-round", func() any { return jdbctest.LocalDateTime("2024-02-29T23:59:59.999999500") }},
			{"local-date-time-old", func() any { return jdbctest.LocalDateTime("1500-02-28T23:59:59") }},
			{"local-date-time-bc", func() any { return jdbctest.LocalDateTime("-0043-03-15T12:00") }},
			{"local-date-time-year-12345", func() any { return jdbctest.LocalDateTime("+12345-06-07T08:09:10") }},
			{"local-date-time-max", func() any { return jdbctest.LocalDateTime("+999999999-12-31T23:59:59.999999999") }},
			{"local-date-time-min", func() any { return jdbctest.LocalDateTime("-999999999-01-01T00:00") }},
			{"local-date-max", func() any { return jdbctest.LocalDate("+999999999-12-31") }},
			{"local-date-min", func() any { return jdbctest.LocalDate("-999999999-01-01") }},
			{"local-date-bc", func() any { return jdbctest.LocalDate("-0043-03-15") }},
			{"local-date-year-12345", func() any { return jdbctest.LocalDate("+12345-06-07") }},
			{"local-time-max", func() any { return jdbctest.LocalTime("23:59:59.999999999") }},
			{"local-time-nanos-round", func() any { return jdbctest.LocalTime("23:59:59.999999500") }},
			{"local-time-midnight", func() any { return jdbctest.LocalTime("00:00") }},
			{"offset-date-time-max", func() any { return jdbctest.OffsetDateTime("+999999999-12-31T23:59:59.999999999-18:00") }},
			{"offset-date-time-min", func() any { return jdbctest.OffsetDateTime("-999999999-01-01T00:00+18:00") }},
			{"offset-date-time-seconds-offset", func() any { return jdbctest.OffsetDateTime("2024-01-01T00:00+05:30:15") }},
			{"offset-date-time-nanos-round", func() any { return jdbctest.OffsetDateTime("2024-12-31T23:59:59.999999500Z") }},
			{"instant-nanos", func() any { return jdbctest.Instant("2024-02-29T13:45:10.123456789Z") }},
			{"instant-old", func() any { return jdbctest.Instant("1500-02-28T23:59:59Z") }},
		}
		for _, b := range binds {
			c.Step("bind "+b.name, func() any { return c.JDBC.QueryForObjectTypeArgs(th, probe, stringClass, args(b.value())) })
		}
		typed := func(name string, sqlType int32, value func() any) {
			c.Step(name, func() any { return c.JDBC.QueryForObjectTypeArgs(th, probe, stringClass, args(pv(sqlType, value()))) })
		}
		typed("bind typed timestamp from string", jdbc.TypesTimestamp, func() any { return "2024-03-10 02:30:00" })
		typed("bind typed date from timestamp", jdbc.TypesDate, func() any { return jdbc.TimestampValueOf("2024-03-10 23:30:00") })
		typed("bind typed timestamp from util date", jdbc.TypesTimestamp, func() any { return jdbctest.UtilDate(1709214310500) })
		typed("bind typed time from local time", jdbc.TypesTime, func() any { return jdbctest.LocalTime("01:02:03.000004") })
		c.Note("timestamp-to-string", list(jdbc.NewTimestamp(0).ToString(), jdbc.NewTimestamp(1).ToString(),
			jdbc.NewTimestamp(-1).ToString(), jdbc.TimestampValueOf("2024-01-01 00:00:00.1").ToString(),
			jdbc.NewTimestamp(253402300800000).ToString(), jdbc.NewDate(0).ToString(),
			jdbc.NewTime(0).ToString(), jdbc.NewDate(-62135751600000).ToString()))
	},

	"jdbc/number-edges": func(c *Ctx) {
		th := c.Th
		numeric := func(rs *jdbc.ResultSet, withString bool) java.List {
			getters := []func() any{
				func() any { return java.BoxByte(rs.GetByte(1)) }, func() any { return java.BoxShort(rs.GetShort(1)) },
				func() any { return I(rs.GetInt(1)) }, func() any { return L(rs.GetLong(1)) },
				func() any { return java.BoxFloat(rs.GetFloat(1)) }, func() any { return java.BoxDouble(rs.GetDouble(1)) },
				func() any { return nilable(rs.GetBigDecimal(1)) }, func() any { return B(rs.GetBoolean(1)) },
				func() any { return rs.GetObject(1) }}
			if withString {
				getters = append([]func() any{func() any { return java.SAny(rs.GetString(1)) }}, getters...)
			}
			return each(rs, getters...)
		}
		for _, n := range strs("1.9", "-1.9", "0.5", "2147483647", "2147483648", "-2147483649", "32768", "128", "-129",
			"9223372036854775807", "9223372036854775808", "1e30", "0.000001", "NaN", "1e-400", "-0.0") {
			c.Step("numeric "+n, func() any {
				return c.JDBC.QueryForObjectArgs(th, "SELECT ?::numeric", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return numeric(rs, true)
				}), args(n))
			})
		}
		for _, f := range strs("1e20", "-1e20", "NaN", "Infinity", "-Infinity", "1.5", "-2.5", "2147483647.5", "1e-320",
			"0.1", "100", "1e7", "1.0E-5", "123456789.125", "3.4028235e38", "9007199254740993") {
			c.Step("float8 "+f, func() any {
				return c.JDBC.QueryForObjectArgs(th, "SELECT ?::float8", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return numeric(rs, true)
				}), args(f))
			})
			c.Step("float8-string "+f, func() any {
				return c.JDBC.QueryForObjectArgs(th, "SELECT ?::float8", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return java.DoubleToString(rs.GetDouble(1)) + "|" + java.FloatToString(rs.GetFloat(1))
				}), args(f))
			})
			c.Step("float4 "+f, func() any {
				return c.JDBC.QueryForObjectArgs(th, "SELECT ?::float4", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return text(rs.GetString(1)) + "|" + java.ToString(rs.GetObject(1)) + "|" + java.DoubleToString(rs.GetDouble(1))
				}), args(f))
			})
		}
		for _, t := range strs("12", " 12 ", "+12", "12.0", "1e2", "0x10", "", "true", "TRUE", "t", "yes", "on", "1", "0",
			"false", "f", "no", "off", "2", "y", "１２", "9223372036854775808", "1_000", "١٢") {
			c.Step("text ["+t+"]", func() any {
				return c.JDBC.QueryForObjectArgs(th, "SELECT ?::text", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return each(rs, func() any { return I(rs.GetInt(1)) }, func() any { return L(rs.GetLong(1)) },
						func() any { return java.BoxDouble(rs.GetDouble(1)) }, func() any { return nilable(rs.GetBigDecimal(1)) },
						func() any { return B(rs.GetBoolean(1)) })
				}), args(t))
			})
		}
		class := func(name string) *java.Class { return java.JDKClass("java." + name) }
		for _, conv := range []struct {
			sql   string
			class *java.Class
		}{
			{"SELECT 2147483648::bigint", class("lang.Integer")}, {"SELECT 40000", class("lang.Short")}, {"SELECT 200", class("lang.Byte")},
			{"SELECT 1.9::numeric", class("lang.Integer")}, {"SELECT 1.9::float8", class("lang.Long")},
			{"SELECT 'NaN'::float8", class("lang.Integer")}, {"SELECT 1e20::float8", class("lang.Long")},
			{"SELECT 1e400::numeric", class("lang.Double")}, {"SELECT 16777217", class("lang.Float")},
			{"SELECT 9223372036854775807", class("lang.Double")}, {"SELECT 1.10::numeric", class("lang.String")},
			{"SELECT 1e10::float8", class("lang.String")}, {"SELECT 0.1::float4", class("lang.Double")},
			{"SELECT 0.1::float4", class("math.BigDecimal")}, {"SELECT 1e10::float8", class("math.BigDecimal")},
			{"SELECT 255", class("math.BigInteger")}, {"SELECT 1.5::numeric", class("math.BigInteger")},
			{"SELECT 3", class("lang.Number")}, {"SELECT 3::int8", class("lang.Number")}, {"SELECT 1.5::float4", class("lang.Number")},
			{"SELECT '12'", class("lang.Integer")}, {"SELECT ' 12 '", class("lang.Integer")}, {"SELECT '0x1F'", class("lang.Integer")},
			{"SELECT '1e2'", class("lang.Double")}, {"SELECT '1_0'", class("lang.Long")}, {"SELECT ''", class("lang.Integer")},
			{"SELECT '#FF'", class("lang.Integer")}, {"SELECT '-0x10'", class("lang.Long")}, {"SELECT '010'", class("lang.Integer")},
		} {
			c.Step(conv.sql+" as "+conv.class.GetSimpleName(), func() any { return c.JDBC.QueryForObjectType(th, conv.sql, conv.class) })
		}
		probe := func(name string, value any) {
			c.Step(name, func() any { return c.JDBC.QueryForObjectTypeArgs(th, probeSQL, stringClass, args(value)) })
		}
		probe("long as INTEGER", pv(jdbc.TypesInteger, L(9000000000)))
		probe("int as SMALLINT", pv(jdbc.TypesSmallint, I(70000)))
		probe("double as INTEGER", pv(jdbc.TypesInteger, java.BoxDouble(1.9)))
		probe("decimal as BIGINT", pv(jdbc.TypesBigint, BD("12.7")))
		probe("string as DOUBLE", pv(jdbc.TypesDouble, "1e3"))
		probe("nan as NUMERIC", pv(jdbc.TypesNumeric, java.BoxDouble(math.NaN())))
		probe("float bind", java.BoxFloat(0.1))
		c.Step("double bind", func() any {
			return c.JDBC.QueryForListTypeArgs(th, "SELECT pg_typeof(v)::text || '|' || v::text FROM unnest(ARRAY[?, ?, ?, ?, ?, ?]) v", stringClass,
				args(java.BoxDouble(1.0e10), java.BoxDouble(1.0e-5), java.BoxDouble(100.0), java.BoxDouble(math.SmallestNonzeroFloat64),
					java.BoxDouble(math.MaxFloat64), java.BoxDouble(math.Copysign(0, -1))))
		})
		c.Step("float specials bind", func() any {
			return c.JDBC.QueryForListTypeArgs(th, "SELECT v::text FROM unnest(ARRAY[?, ?, ?]) v", stringClass,
				args(java.BoxDouble(math.NaN()), java.BoxDouble(math.Inf(1)), java.BoxDouble(math.Inf(-1))))
		})
		c.Step("int4 overflow in column", func() any {
			return box(c.JDBC.UpdateArgs(th, "UPDATE typed SET c_int4 = ? WHERE id = 1", args(L(9000000000))))
		})
		c.Step("int2 overflow in column", func() any {
			return box(c.JDBC.UpdateArgs(th, "UPDATE typed SET c_int2 = ? WHERE id = 1", args(I(70000))))
		})
	},

	"jdbc/string-edges": func(c *Ctx) {
		th := c.Th
		for _, v := range strs("é", "é", "😀", "ß", "İ", "ǅ", "a", "", "ab", "\t") {
			c.Step("char of ["+v+"]", func() any { return c.JDBC.QueryForObjectTypeArgs(th, "SELECT ?::text", characterClass, args(v)) })
			c.Step("char type of ["+v+"]", func() any { return c.JDBC.QueryForObjectTypeArgs(th, "SELECT ?::text", charClass, args(v)) })
		}
		c.Step("character-param", func() any { return c.JDBC.QueryForObjectTypeArgs(th, probeSQL, stringClass, args(java.BoxChar('é'))) })
		c.Step("character-as-char", func() any {
			return c.JDBC.QueryForObjectTypeArgs(th, probeSQL, stringClass, args(pv(jdbc.TypesChar, java.BoxChar('x'))))
		})
		c.Step("varchar-length", func() any {
			return box(c.JDBC.UpdateArgs(th, "UPDATE entry SET memo = ? WHERE id = 1", args(strings.Repeat("😀", 11))))
		})
		c.Step("varchar-length-21", func() any {
			return box(c.JDBC.UpdateArgs(th, "UPDATE entry SET memo = ? WHERE id = 1", args(strings.Repeat("é", 21))))
		})
		m := c.JDBC.QueryForMap(th, `SELECT 1 AS "İD", 2 AS "straße", 3 AS "ΣΊΣΥΦΟΣ", 4 AS "ǅ", 5 AS "i"`)
		c.Note("map-keys", java.NewArrayListOf(m.KeySet()))
		for _, k := range strs("İD", "i̇d", "id", "ID", "STRASSE", "STRAßE", "σίσυφος", "σίσυφοσ", "ǆ", "Ǆ", "I", "ı") {
			c.Note("map-get "+k, m.Get(k))
		}
		c.Step("find-column-unicode", func() any {
			return c.JDBC.QueryExtract(th, `SELECT 1 AS "İD", 2 AS "straße", 3 AS "ΣΊΣΥΦΟΣ", 4 AS "K"`,
				jdbc.ResultSetExtractorFunc(func(_ *java.Thread, rs *jdbc.ResultSet) any {
					rs.Next()
					out := java.NewArrayList()
					for _, k := range strs("İD", "i̇d", "id", "STRASSE", "STRAßE", "σίσυφος", "K", "k") {
						if thrown := try(func() { out.Add(I(rs.FindColumn(k))) }); thrown != nil {
							out.Add(java.SAny(thrown.GetMessage()))
						}
					}
					return out
				}))
		})
		p := java.NewLinkedHashMap()
		p.Put("größe", I(1))
		p.Put("x1", I(2))
		p.Put("_u", I(3))
		p.Put("a.b", I(4))
		p.Put("名前", I(5))
		named := func(name, sql string, class *java.Class) {
			c.Step(name, func() any { return c.Named.QueryForObjectTypeMap(th, sql, p, class) })
		}
		named("named-unicode", "SELECT :größe + :x1 + :_u + :名前", integerClass)
		named("named-dotted", "SELECT :a.b + 0", integerClass)
		named("named-braced", "SELECT :{a.b} + :{x1}", integerClass)
		named("named-adjacent", "SELECT :x1:x1", integerClass)
		named("named-emoji-literal", "SELECT '😀:x1' || :x1", stringClass)
		c.Step("batch-literals", func() any {
			return ints(c.JDBC.BatchUpdateArgs(th, "INSERT INTO account (id, owner, balance, note) VALUES (?, ?, ?, ?)",
				list(args(I(1), "o'q\\b😀", BD("1.50"), "line\nbreak\ttab"))))
		})
		c.Step("upper-lower", func() any {
			return c.JDBC.QueryForObjectTypeArgs(th, "SELECT upper(?) || lower(?)", stringClass, args("straße", "İ"))
		})
		c.Step("bytea-escape", func() any {
			return c.JDBC.QueryForObjectTypeArgs(th, probeSQL, stringClass, args([]int8{0, 39, 92, -1}))
		})
	},

	"jdbc/batch-boundaries": func(c *Ctx) {
		th := c.Th
		const ins = "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)"
		for _, failAt := range []int{254, 255, 256, 257, 510, 511, 512} {
			rows := java.NewArrayList()
			for i := 0; i < 520; i++ {
				id := 2000 + i
				if i == failAt {
					id = 1
				}
				rows.Add(args(I(int32(id)), "r"+strconv.Itoa(failAt)+"-"+strconv.Itoa(i), BD("1")))
			}
			suffix := strconv.Itoa(failAt)
			c.Step("fail-at-"+suffix, func() any {
				thrown := try(func() { c.JDBC.BatchUpdateArgs(th, ins, rows) })
				if thrown == nil {
					return "no failure"
				}
				counts := thrown.GetCause().(jdbc.BatchUpdateThrowable).GetUpdateCounts()
				ok, firstFailed := 0, -1
				for i, n := range counts {
					if n == 1 {
						ok++
					} else if firstFailed < 0 {
						firstFailed = i
					}
				}
				return java.GetClass(thrown).GetSimpleName() + " counts=" + strconv.Itoa(len(counts)) + " ok=" + strconv.Itoa(ok) +
					" firstFailed=" + strconv.Itoa(firstFailed)
			})
			c.Step("survivors-"+suffix, func() any {
				return c.JDBC.QueryForObjectType(th, "SELECT count(*) || '/' || coalesce(max(id), 0) FROM account WHERE id >= 2000", stringClass)
			})
			c.JDBC.Update(th, "DELETE FROM account WHERE id >= 2000")
		}
		simpleName := func(thrown java.Throwable) any {
			if thrown == nil {
				return "no failure"
			}
			return java.GetClass(thrown).GetSimpleName()
		}
		c.Step("static-batch-300", func() any {
			sql := make([]string, 300)
			for i := range sql {
				sql[i] = "INSERT INTO audit (what) VALUES ('s" + strconv.Itoa(i) + "')"
				if i == 280 {
					sql[i] = "INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)"
				}
			}
			return simpleName(try(func() { c.JDBC.BatchUpdate(th, sql) }))
		})
		c.Step("static-survivors", func() any { return c.JDBC.QueryForObjectType(th, "SELECT count(*) FROM audit", integerClass) })
		c.Step("named-batch-300", func() any {
			maps := make([]java.Map, 300)
			for i := range maps {
				id := 3000 + i
				if i == 290 {
					id = 1
				}
				maps[i] = mapOf("id", I(int32(id)), "o", "n"+strconv.Itoa(i), "b", BD("1"))
			}
			return simpleName(try(func() {
				c.Named.BatchUpdateMaps(th, "INSERT INTO account (id, owner, balance) VALUES (:id, :o, :b)", maps)
			}))
		})
		c.Step("named-survivors", func() any {
			return c.JDBC.QueryForObjectType(th, "SELECT count(*) FROM account WHERE id >= 3000", integerClass)
		})
		c.JDBC.Update(th, "DELETE FROM account WHERE id >= 3000")
		setter := func(prefix string) jdbc.ParameterizedPreparedStatementSetter {
			return func(_ *java.Thread, ps *jdbc.PreparedStatement, item any) {
				id := *item.(*int32)
				ps.SetInt(1, id)
				ps.SetString(2, prefix+java.IntToString(id))
				ps.SetBigDecimal(3, java.NewBigDecimalString("1"))
			}
		}
		idList := func(ids ...int32) java.List {
			l := java.NewArrayList()
			for _, id := range ids {
				l.Add(I(id))
			}
			return l
		}
		c.Step("batch-size-3", func() any {
			return c.JDBC.BatchUpdateParameterized(th, ins, idList(4000, 4001, 4002, 4003, 4004, 4005, 4006), 3, setter("s"))
		})
		c.Step("batch-size-3-second-fails", func() any {
			return c.JDBC.BatchUpdateParameterized(th, ins, idList(4100, 4101, 4102, 4103, 1, 4105, 4106), 3, setter("t"))
		})
		c.Step("batch-size-first-fails", func() any {
			return c.JDBC.BatchUpdateParameterized(th, ins, idList(1, 4201, 4202, 4203), 2, setter("u"))
		})
		c.Step("after-batches", func() any {
			return c.JDBC.QueryForListType(th, "SELECT id FROM account WHERE id >= 4000 ORDER BY id", integerClass)
		})
		c.Step("entry-number-in-message", func() any {
			return c.Tx(jdbctest.Required, func() any {
				rows := java.NewArrayList()
				for i := 0; i < 1300; i++ {
					id := 5000 + i
					if i == 1234 {
						id = 1
					}
					rows.Add(args(I(int32(id)), "m"+strconv.Itoa(i), BD("1")))
				}
				thrown := try(func() { c.JDBC.BatchUpdateArgs(th, ins, rows) })
				if thrown == nil {
					return "no failure"
				}
				if !isA[interface {
					As_DataAccessException() *dao.DataAccessException
				}](thrown) {
					rethrow(thrown)
				}
				message := thrown.GetCause().GetMessage()
				return message[:strings.Index(message, " was aborted")]
			})
		})
		c.Step("parameter-number-in-message", func() any {
			sql := "SELECT 0" + strings.Repeat(" + ?", 1100)
			values := make([]any, 1050)
			for i := range values {
				values[i] = I(1)
			}
			return c.JDBC.QueryForObjectTypeArgs(th, sql, integerClass, values)
		})
	},

	"jdbc/statement-timeouts": func(c *Ctx) {
		th := c.Th
		first := func(rs *jdbc.ResultSet) any {
			rs.Next()
			return I(rs.GetInt(1))
		}
		c.Step("statement-timeout", func() any {
			return c.JDBC.ExecuteStatementCallback(th, func(_ *java.Thread, st *jdbc.Statement) any {
				st.SetQueryTimeout(1)
				return first(st.ExecuteQuery("SELECT 1 FROM pg_sleep(3)"))
			})
		})
		c.Step("statement-within-timeout", func() any {
			return c.JDBC.ExecuteStatementCallback(th, func(_ *java.Thread, st *jdbc.Statement) any {
				st.SetQueryTimeout(5)
				return first(st.ExecuteQuery("SELECT 7 FROM pg_sleep(0.1)"))
			})
		})
		c.Step("statement-timeout-zero", func() any {
			return c.JDBC.ExecuteStatementCallback(th, func(_ *java.Thread, st *jdbc.Statement) any {
				st.SetQueryTimeout(0)
				return I(st.GetQueryTimeout())
			})
		})
		c.Step("statement-timeout-negative", func() any {
			return c.JDBC.ExecuteStatementCallback(th, func(_ *java.Thread, st *jdbc.Statement) any {
				st.SetQueryTimeout(-1)
				return I(st.GetQueryTimeout())
			})
		})
		c.Step("prepared-timeout", func() any {
			return c.JDBC.ExecuteCallback(th, "SELECT ? FROM pg_sleep(3)", func(_ *java.Thread, ps *jdbc.PreparedStatement) any {
				ps.SetQueryTimeout(1)
				ps.SetInt(1, 5)
				return first(ps.ExecuteQuery())
			})
		})
		c.Step("update-timeout", func() any {
			return c.JDBC.ExecuteStatementCallback(th, func(_ *java.Thread, st *jdbc.Statement) any {
				st.SetQueryTimeout(1)
				return I(st.ExecuteUpdate("UPDATE account SET note = 'slow' FROM pg_sleep(3) WHERE id = 1"))
			})
		})
		c.Step("connection-usable-after", func() any {
			return c.JDBC.QueryForObjectType(th, "SELECT note FROM account WHERE id = 1", stringClass)
		})
		timed := jdbc.NewTemplate(c.DS)
		timed.SetQueryTimeout(1)
		c.Note("template-timeout", I(timed.GetQueryTimeout()))
		c.Step("template-timeout-query", func() any { return timed.QueryForObjectType(th, "SELECT 1 FROM pg_sleep(3)", integerClass) })
		c.Step("template-timeout-update", func() any {
			return box(timed.UpdateArgs(th, "UPDATE account SET note = ? FROM pg_sleep(3) WHERE id = 2", args("x")))
		})
		c.Step("template-within", func() any { return timed.QueryForObjectType(th, "SELECT 2", integerClass) })
		c.Step("timeout-in-transaction", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.JDBC.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", args("before-timeout"))
				if thrown := try(func() { timed.QueryForObjectType(th, "SELECT 1 FROM pg_sleep(3)", integerClass) }); thrown != nil {
					if !isA[interface {
						As_DataAccessException() *dao.DataAccessException
					}](thrown) {
						rethrow(thrown)
					}
					c.Note("inner", java.GetClass(thrown).GetName())
				}
				return box(c.JDBC.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", args("after-timeout")))
			})
		})
		c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
	},

	"jdbc/label-lookups": func(c *Ctx) {
		th := c.Th
		const sql = `SELECT 1 AS x, 2 AS "X", 3 AS dup, 4 AS dup, 5 AS "Dup", 'v' AS "with space", 7 AS "UPPER"`
		c.Step("getters-by-label", func() any {
			return c.JDBC.QueryExtract(th, sql, jdbc.ResultSetExtractorFunc(func(_ *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				out := java.NewArrayList()
				for _, label := range strs("x", "X", "dup", "DUP", "Dup", "with space", "WITH SPACE", "upper", "Upper", "missing", "") {
					if thrown := try(func() {
						out.Add(label + "=" + java.ToString(rs.GetObjectL(label)) + "@" + java.IntToString(rs.FindColumn(label)))
					}); thrown != nil {
						sq, ok := thrown.(jdbc.SQLThrowable)
						if !ok {
							rethrow(thrown)
						}
						out.Add(label + ": " + text(sq.GetSQLState()) + " " + text(sq.GetMessage()))
					}
				}
				return out
			}))
		})
		c.Step("int-by-label", func() any {
			return c.JDBC.QueryExtract(th, sql, jdbc.ResultSetExtractorFunc(func(_ *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				return list(I(rs.GetIntL("X")), java.SAny(rs.GetStringL("DUP")), L(rs.GetLongL("upper")), java.SAny(rs.GetStringL("With Space")))
			}))
		})
		c.Step("metadata", func() any {
			return c.JDBC.QueryExtract(th, sql, jdbc.ResultSetExtractorFunc(func(_ *java.Thread, rs *jdbc.ResultSet) any {
				md := rs.GetMetaData()
				out := java.NewArrayList()
				for i := int32(1); i <= md.GetColumnCount(); i++ {
					out.Add(md.GetColumnLabel(i) + "/" + md.GetColumnName(i) + "/" + md.GetColumnTypeName(i))
				}
				return out
			}))
		})
		c.Step("list-of-maps", func() any { return c.JDBC.QueryForList(th, sql) })
		c.Step("missing-label-translated", func() any {
			return c.JDBC.Query(th, "SELECT 1 AS a", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any { return I(rs.GetIntL("b")) }))
		})
		c.Step("index-out-of-range", func() any {
			return c.JDBC.Query(th, "SELECT 1 AS a", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any { return I(rs.GetInt(2)) }))
		})
		c.Step("index-zero", func() any {
			return c.JDBC.Query(th, "SELECT 1 AS a", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any { return I(rs.GetInt(0)) }))
		})
	},

	"jdbc/datasource-relaxed-keys": func(c *Ctx) {
		th := c.Th
		pg := c.Suite.Postgres()
		pool := func(extra map[string]string) *jdbc.DataSource {
			env := jdbctest.Env{"spring.datasource.url": pg.JDBCURL(), "spring.datasource.username": pg.User,
				"spring.datasource.password": pg.Password}
			for k, v := range extra {
				env[k] = v
			}
			ds, err := jdbc.NewDataSource(env)
			if err != nil {
				panic(err)
			}
			return ds
		}
		for _, keys := range [][3]string{
			{"maximum-pool-size", "connection-timeout", "pool-name"},
			{"maximumPoolSize", "connectionTimeout", "poolName"},
			{"maximum_pool_size", "connection_timeout", "pool_name"},
			{"MAXIMUM-POOL-SIZE", "CONNECTION-TIMEOUT", "POOL-NAME"},
			{"maximumpoolsize", "connectiontimeout", "poolname"},
			{"MaximumPoolSize", "ConnectionTimeout", "PoolName"},
			{"maximum-poolSize", "connection_Timeout", "pool-Name"},
		} {
			c.Step("spelling "+keys[0], func() any {
				ds := pool(map[string]string{"spring.datasource.hikari." + keys[0]: "1", "spring.datasource.hikari." + keys[1]: "250",
					"spring.datasource.hikari." + keys[2]: "relaxed"})
				defer ds.Close()
				held := ds.GetConnection(th)
				defer held.Close()
				thrown := try(func() { jdbc.NewTemplate(ds).QueryForObjectType(th, "SELECT 1", integerClass) })
				if thrown == nil {
					return "second connection given"
				}
				return java.GetClass(thrown).GetSimpleName() + ": " + text(thrown.GetCause().GetMessage())
			})
		}
		c.Step("other-keys", func() any {
			ds := pool(map[string]string{"spring.datasource.hikari.autoCommit": "false", "spring.datasource.hikari.read_only": "TRUE",
				"spring.datasource.hikari.transactionIsolation": "TRANSACTION_SERIALIZABLE",
				"spring.datasource.hikari.connectionInitSql":    "SET work_mem = '9MB'",
				"spring.datasource.hikari.maximumPoolSize":      "2", "spring.datasource.hikari.SCHEMA": "side"})
			defer ds.Close()
			jt := jdbc.NewTemplate(ds)
			tm, err := jdbc.NewTransactionManager(ds, nil)
			if err != nil {
				panic(err)
			}
			show := func(sql string) any { return jt.QueryForObjectType(th, sql, stringClass) }
			return tx.NewTemplate(tm).Execute(th, func(_ *java.Thread, _ *tx.Status) any {
				return list(show("SHOW transaction_isolation"), show("SHOW transaction_read_only"), show("SHOW work_mem"),
					show("SHOW search_path"), show("SELECT count(*)::text FROM only_here"))
			})
		})
	},
}
