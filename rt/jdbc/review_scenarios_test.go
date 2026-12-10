// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// The Go side of the scenarios the independent reviewer of round 1
// wrote (docs/reviews/rt-jdbc), brought in with the Java side
// (ReviewScenarios.java in the recorder).

package jdbc_test

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
)

type OwnerSummary struct {
	java.Object
	accountId    int32
	ownerName    string
	totalBalance *java.BigDecimal
}

var ownerSummaryClass = java.NewClass("jago.recorder.ReviewScenarios$OwnerSummary", "OwnerSummary", java.KindClass)

func (o *OwnerSummary) Class_() *java.Class { return ownerSummaryClass }
func (o *OwnerSummary) ToString() string {
	return "OwnerSummary(" + java.IntToString(o.accountId) + "," + text(o.ownerName) + "," + decimalText(o.totalBalance) + ")"
}

func newOwnerSummary() any {
	o := &OwnerSummary{ownerName: java.NullString}
	o.SetSelf(o)
	return o
}

func init() {
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: ownerSummaryClass,
		New:   newOwnerSummary,
		Properties: []jdbc.BeanProperty{
			{
				Name: "accountId",
				Type: java.JDKClass("int"),
				Get:  func(b any) any { return java.BoxInt(b.(*OwnerSummary).accountId) },
				Set:  func(b any, v any) { b.(*OwnerSummary).accountId = *v.(*int32) },
			},
			{
				Name: "ownerName",
				Type: java.JDKClass("java.lang.String"),
				Get:  func(b any) any { return java.SAny(b.(*OwnerSummary).ownerName) },
				Set: func(b any, v any) {
					if v == nil {
						b.(*OwnerSummary).ownerName = java.NullString
					} else {
						b.(*OwnerSummary).ownerName = v.(string)
					}
				},
			},
			{
				Name: "totalBalance",
				Type: java.JDKClass("java.math.BigDecimal"),
				Get:  func(b any) any { return b.(*OwnerSummary).totalBalance },
				Set: func(b any, v any) {
					if v == nil {
						b.(*OwnerSummary).totalBalance = nil
					} else {
						b.(*OwnerSummary).totalBalance = v.(*java.BigDecimal)
					}
				},
			},
		},
	})
}

type offsetTimeVal struct {
	text string
}

var offsetTimeClass = java.JDKClass("java.time.OffsetTime")

func (o *offsetTimeVal) Class_() *java.Class { return offsetTimeClass }
func (o *offsetTimeVal) ToString() string    { return o.text }

func newJdbcReviewPool(pg *jdbctest.Postgres, extra map[string]string, urlSuffix string) *jdbc.DataSource {
	u := pg.JDBCURL()
	if urlSuffix != "" {
		if strings.Contains(u, "?") {
			u += "&" + urlSuffix
		} else {
			u += "?" + urlSuffix
		}
	}
	env := jdbctest.Env{
		"spring.datasource.url":      u,
		"spring.datasource.username": pg.User,
		"spring.datasource.password": pg.Password,
	}
	for k, v := range extra {
		env[k] = v
	}
	zone, _ := time.LoadLocation(jdbctest.Zone)
	ds, err := jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Env: env, Zone: zone})
	if err != nil {
		panic(err)
	}
	return ds
}

func reviewJdbcScenarios(pg *jdbctest.Postgres) map[string]jdbctest.Scenario {
	return map[string]jdbctest.Scenario{
		"jdbc/review-null-args-every-type": func(c *Ctx) {
			types := []named[int32]{
				{"BIT", jdbc.TypesBit},
				{"TINYINT", jdbc.TypesTinyint},
				{"SMALLINT", jdbc.TypesSmallint},
				{"INTEGER", jdbc.TypesInteger},
				{"BIGINT", jdbc.TypesBigint},
				{"FLOAT", jdbc.TypesFloat},
				{"REAL", jdbc.TypesReal},
				{"DOUBLE", jdbc.TypesDouble},
				{"NUMERIC", jdbc.TypesNumeric},
				{"DECIMAL", jdbc.TypesDecimal},
				{"CHAR", jdbc.TypesChar},
				{"VARCHAR", jdbc.TypesVarchar},
				{"LONGVARCHAR", jdbc.TypesLongvarchar},
				{"NVARCHAR", jdbc.TypesNvarchar},
				{"NCHAR", jdbc.TypesNchar},
				{"LONGNVARCHAR", jdbc.TypesLongnvarchar},
				{"DATE", jdbc.TypesDate},
				{"TIME", jdbc.TypesTime},
				{"TIMESTAMP", jdbc.TypesTimestamp},
				{"TIME_WITH_TIMEZONE", jdbc.TypesTimeWithTimezone},
				{"TIMESTAMP_WITH_TIMEZONE", jdbc.TypesTimestampWithTimezone},
				{"BINARY", jdbc.TypesBinary},
				{"VARBINARY", jdbc.TypesVarbinary},
				{"LONGVARBINARY", jdbc.TypesLongvarbinary},
				{"NULL", jdbc.TypesNull},
				{"OTHER", jdbc.TypesOther},
				{"BOOLEAN", jdbc.TypesBoolean},
				{"CLOB", jdbc.TypesClob},
				{"NCLOB", jdbc.TypesNclob},
				{"BLOB", jdbc.TypesBlob},
				{"ARRAY", jdbc.TypesArray},
				{"SQLXML", jdbc.TypesSqlxml},
			}
			for _, e := range types {
				c.Step("null-"+e.name, func() any {
					return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass, args(pv(e.value, nil)))
				})
			}
			c.Step("update-typed-nulls", func() any {
				return box(c.JDBC.UpdateArgTypes(c.Th,
					"UPDATE typed SET c_bool = ?, c_int4 = ?, c_numeric = ?, c_varchar = ?, c_date = ?, c_ts = ?, c_bytea = ? WHERE id = 1",
					args(nil, nil, nil, nil, nil, nil, nil),
					[]int32{jdbc.TypesBoolean, jdbc.TypesInteger, jdbc.TypesNumeric, jdbc.TypesVarchar, jdbc.TypesDate, jdbc.TypesTimestamp, jdbc.TypesVarbinary}))
			})
		},

		"jdbc/review-sql-parameter-value-scale": func(c *Ctx) {
			c.Step("numeric-scale-2", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(jdbc.NewSqlParameterValueScale(jdbc.TypesNumeric, 2, BD("1.23456"))))
			})
			c.Step("decimal-scale-2", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(jdbc.NewSqlParameterValueScale(jdbc.TypesDecimal, 2, BD("1.23456"))))
			})
			c.Step("nvarchar-val", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(pv(jdbc.TypesNvarchar, "nv")))
			})
			c.Step("nchar-val", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(pv(jdbc.TypesNchar, "nc")))
			})
			c.Step("clob-val", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(pv(jdbc.TypesClob, "clobtext")))
			})
			c.Step("nclob-val", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(pv(jdbc.TypesNclob, "nclobtext")))
			})
			c.Step("timetz-offsettime", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(pv(jdbc.TypesTimeWithTimezone, &offsetTimeVal{text: "13:45:10+02:00"})))
			})
			c.Step("binary-bytes", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, probe, stringClass,
					args(pv(jdbc.TypesBinary, []int8{1, 2, 3})))
			})
		},

		"jdbc/review-named-in-lists": func(c *Ctx) {
			mapOf := func(k string, v any) java.Map {
				m := java.NewLinkedHashMap()
				m.Put(k, v)
				return m
			}
			c.Step("empty-list", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					mapOf("ids", list()), integerClass)
			})
			c.Step("single-list", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					mapOf("ids", list(I(2))), integerClass)
			})
			c.Step("many-list", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					mapOf("ids", list(I(1), I(2), I(3), I(99))), integerClass)
			})
			set := java.NewLinkedHashSetOf(list(I(3), I(1)))
			c.Step("set-in-list", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					mapOf("ids", set), integerClass)
			})
			c.Step("nested-tuples", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
					mapOf("pairs", list(args(I(1), "alice"), args(I(3), "carol"))), integerClass)
			})
			c.Step("nested-tuples-with-null", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE (id, note) IN (:pairs) ORDER BY id",
					mapOf("pairs", list(args(I(1), nil), args(I(2), "second"))), integerClass)
			})
			c.Step("typed-in-list-param-source", func() any {
				return c.Named.QueryForListType(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					jdbc.NewMapSqlParameterSource().AddValueType("ids", list("1", "3"), jdbc.TypesInteger), integerClass)
			})
			c.Step("typed-in-list-sql-param-value", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					mapOf("ids", pv(jdbc.TypesInteger, list("1", "2"))), integerClass)
			})
		},

		"jdbc/review-named-and-positional-parsing": func(c *Ctx) {
			p := java.NewLinkedHashMap()
			p.Put("id", I(1))
			p.Put("k", "k")
			p.Put("txt", "hi")
			c.Step("quotes-and-escapes", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT 'it''s :id' || ' ' || E'esc\\' :k' || ' ' || :txt", p, stringClass)
			})
			c.Step("nested-block-comment", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT /* outer /* :id */ :k */ :txt", p, stringClass)
			})
			c.Step("dollar-quote-plain", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT $$:id$$ || :txt", p, stringClass)
			})
			c.Step("cast-and-type-mod", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT (:id::integer + 1)::varchar(10) || :txt", p, stringClass)
			})
			c.Step("escaped-colon-and-param", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT '\\:id' || :txt", p, stringClass)
			})
			c.Step("pos-jsonb-exists", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT c_jsonb ?? 'k' FROM typed WHERE id = ?", booleanClass, args(I(1)))
			})
			c.Step("pos-jsonb-exists-param", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT c_jsonb ?? ? FROM typed WHERE id = ?", booleanClass, args("k", I(1)))
			})
			c.Step("pos-jsonb-exists-any", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT c_jsonb ??| array['k', 'z'] FROM typed WHERE id = ?", booleanClass, args(I(1)))
			})
			c.Step("pos-jsonb-exists-all", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT c_jsonb ??& array['k'] FROM typed WHERE id = ?", booleanClass, args(I(1)))
			})
			c.Step("named-jsonb-qq", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT c_jsonb ?? :k FROM typed WHERE id = :id", p, booleanClass)
			})
			c.Step("named-jsonb-qq-pipe", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT c_jsonb ??| array[:k, 'z'] FROM typed WHERE id = :id", p, booleanClass)
			})
			c.Step("named-jsonb-q-pipe", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT c_jsonb ?| array[:k, 'z'] FROM typed WHERE id = :id", p, booleanClass)
			})
			c.Step("named-jsonb-q-amp", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT c_jsonb ?& array[:k] FROM typed WHERE id = :id", p, booleanClass)
			})
		},

		"jdbc/review-query-for-object-null-primitives": func(c *Ctx) {
			c.Step("null-int-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::integer", java.JDKClass("int")) })
			c.Step("null-long-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::bigint", java.JDKClass("long")) })
			c.Step("null-bool-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::boolean", java.JDKClass("boolean")) })
			c.Step("null-double-prim", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::double precision", java.JDKClass("double"))
			})
			c.Step("null-short-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::smallint", java.JDKClass("short")) })
			c.Step("null-byte-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::smallint", java.JDKClass("byte")) })
			c.Step("null-float-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::real", java.JDKClass("float")) })
			c.Step("nonnull-int-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT 42", java.JDKClass("int")) })
			c.Step("nonnull-bool-prim", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT true", java.JDKClass("boolean")) })
			c.Step("null-Integer-wrap", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::integer", integerClass) })
			c.Step("null-Long-wrap", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::bigint", longClass) })
			c.Step("null-Boolean-wrap", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::boolean", booleanClass) })
			c.Step("null-BigDecimal-wrap", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT NULL::numeric", bigDecimalClass) })
			c.Step("client-null-int-single", func() any { return c.Client.Sql("SELECT NULL::integer").QueryClass(java.JDKClass("int")).Single(c.Th) })
			c.Step("client-null-int-optional", func() any {
				return c.Client.Sql("SELECT NULL::integer").QueryClass(java.JDKClass("int")).Optional(c.Th)
			})
			c.Step("client-null-Integer-single", func() any { return c.Client.Sql("SELECT NULL::integer").QueryClass(integerClass).Single(c.Th) })
			c.Step("client-null-Integer-optional", func() any { return c.Client.Sql("SELECT NULL::integer").QueryClass(integerClass).Optional(c.Th) })
		},

		"jdbc/review-bigdecimal-scale": func(c *Ctx) {
			c.Run("ddl", func() {
				c.JDBC.Execute(c.Th, "CREATE TABLE scratch (id int PRIMARY KEY, n_free numeric, n_s2 numeric(12,2), n_s6 numeric(20,6))")
			})
			vals := []string{
				"1", "1.0", "1.00", "1.2300", "0", "0.00", "1E+3", "123456789012345678901234567890.1234567890",
			}
			for i, vs := range vals {
				v := BD(vs)
				id := int32(i + 1)
				if id < 8 {
					c.Step("ins-"+strconv.Itoa(int(id)), func() any {
						return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO scratch VALUES (?, ?, ?, ?)", args(I(id), v, v, v)))
					})
				} else {
					c.Step("ins-"+strconv.Itoa(int(id)), func() any {
						return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO scratch VALUES (?, ?, NULL, NULL)", args(I(id), v)))
					})
				}
			}
			fmtBD := func(d *java.BigDecimal) string {
				if d == nil {
					return "null"
				}
				return d.ToString() + "(s=" + java.IntToString(d.Scale()) + ")"
			}
			c.Step("read-all", func() any {
				return c.JDBC.Query(c.Th, "SELECT * FROM scratch ORDER BY id", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
					return java.IntToString(rs.GetIntL("id")) + ":" +
						fmtBD(rs.GetBigDecimalL("n_free")) + "|" +
						fmtBD(rs.GetBigDecimalL("n_s2")) + "|" +
						fmtBD(rs.GetBigDecimalL("n_s6"))
				}))
			})
			c.Step("for-map-row4", func() any { return c.JDBC.QueryForMap(c.Th, "SELECT * FROM scratch WHERE id = 4") })
			c.Run("drop", func() { c.JDBC.Execute(c.Th, "DROP TABLE scratch") })
		},

		"jdbc/review-timestamps-dst-epoch-future": func(c *Ctx) {
			c.Step("ins-spring-before", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(10), jdbctest.LocalDateTime("2024-03-10T01:30:00"), jdbctest.OffsetDateTime("2024-03-10T01:30:00-05:00"))))
			})
			c.Step("ins-spring-gap", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(11), jdbctest.LocalDateTime("2024-03-10T02:30:00"), jdbctest.OffsetDateTime("2024-03-10T03:30:00-04:00"))))
			})
			c.Step("ins-fall-edt", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(12), jdbc.TimestampFrom(java.InstantParse("2024-11-03T05:30:00Z")), jdbctest.OffsetDateTime("2024-11-03T01:30:00-04:00"))))
			})
			c.Step("ins-fall-est", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(13), jdbc.TimestampFrom(java.InstantParse("2024-11-03T06:30:00Z")), jdbctest.OffsetDateTime("2024-11-03T01:30:00-05:00"))))
			})
			c.Step("ins-epoch", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(14), jdbc.TimestampFrom(java.InstantParse("1970-01-01T00:00:00Z")), jdbctest.OffsetDateTime("1970-01-01T00:00:00Z"))))
			})
			c.Step("ins-pre-epoch", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(15), jdbc.TimestampFrom(java.InstantParse("1969-12-31T23:59:59.500Z")), jdbctest.OffsetDateTime("1969-12-31T23:59:59.500Z"))))
			})
			c.Step("ins-future-2500", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(16), jdbctest.LocalDateTime("2500-06-15T12:00:00"), jdbctest.OffsetDateTime("2500-06-15T12:00:00Z"))))
			})
			c.Step("ins-future-9999", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
					args(I(17), jdbctest.LocalDateTime("9999-12-31T23:59:59.999999"), jdbctest.OffsetDateTime("9999-12-31T23:59:59.999999Z"))))
			})

			ldtClass := java.JDKClass("java.time.LocalDateTime")
			odtClass := java.JDKClass("java.time.OffsetDateTime")
			instClass := java.JDKClass("java.time.Instant")
			for id := int32(10); id <= 17; id++ {
				rowId := id
				c.Step("read-"+strconv.Itoa(int(rowId)), func() any {
					return c.JDBC.QueryForObjectArgs(c.Th, "SELECT c_ts, c_tstz FROM typed WHERE id = ?",
						jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
							return list(
								java.SAny(rs.GetString(1)),
								nilIfNil(rs.GetTimestamp(1)),
								rs.GetObjectClass(1, ldtClass),
								java.SAny(rs.GetString(2)),
								nilIfNil(rs.GetTimestamp(2)),
								rs.GetObjectClass(2, odtClass),
							)
						}), args(I(rowId)))
				})
				c.Step("instant-"+strconv.Itoa(int(rowId)), func() any {
					return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT c_tstz FROM typed WHERE id = ?", instClass, args(I(rowId)))
				})
			}
		},

		"jdbc/review-localdate-pre1582": func(c *Ctx) {
			dates := []string{"1582-10-15", "1582-10-04", "1500-02-28", "1000-01-01", "0001-01-01", "-0044-03-15"}
			ldClass := java.JDKClass("java.time.LocalDate")
			for i, ds := range dates {
				id := int32(20 + i)
				d := jdbctest.LocalDate(ds)
				c.Step("ins-ld-"+strconv.Itoa(int(id)), func() any {
					return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_date) VALUES (?, ?)", args(I(id), d)))
				})
				c.Step("read-ld-"+strconv.Itoa(int(id)), func() any {
					return c.JDBC.QueryForObjectArgs(c.Th, "SELECT c_date FROM typed WHERE id = ?",
						jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
							return list(java.SAny(rs.GetString(1)), nilIfNil(rs.GetDate(1)), rs.GetObjectClass(1, ldClass))
						}), args(I(id)))
				})
				c.Step("qfo-ld-"+strconv.Itoa(int(id)), func() any {
					return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT c_date FROM typed WHERE id = ?", ldClass, args(I(id)))
				})
			}
			c.Step("ins-sqldate-1500", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_date) VALUES (?, ?)", args(I(30), jdbc.DateValueOf("1500-02-28"))))
			})
			c.Step("read-sqldate-1500", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT c_date FROM typed WHERE id = 30",
					jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
						return list(java.SAny(rs.GetString(1)), nilIfNil(rs.GetDate(1)), rs.GetObjectClass(1, ldClass))
					}))
			})
		},

		"jdbc/review-bytea-and-strings": func(c *Ctx) {
			allBytes := make([]int8, 256)
			for i := 0; i < 256; i++ {
				allBytes[i] = int8(byte(i))
			}
			c.Step("ins-empty-bytea", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_bytea) VALUES (?, ?)", args(I(40), []int8{})))
			})
			c.Step("ins-all256-bytea", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_bytea) VALUES (?, ?)", args(I(41), allBytes)))
			})
			c.Step("read-empty-bytea", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT c_bytea FROM typed WHERE id = 40", java.JDKClass("[B"))
			})
			c.Step("read-all256-bytea", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT c_bytea FROM typed WHERE id = 41", java.JDKClass("[B"))
			})

			nulAdj := "\u0001\u0002\u007f"
			quotes := "a'b''c\\d\\n"
			nonBmp := "hi 😀🎉 𠀀 e\u0301"
			c.Step("ins-nul-adj", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_text) VALUES (?, ?)", args(I(42), nulAdj)))
			})
			c.Step("ins-quotes", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_text) VALUES (?, ?)", args(I(43), quotes)))
			})
			c.Step("ins-nonbmp", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_text) VALUES (?, ?)", args(I(44), nonBmp)))
			})
			c.Step("ins-embedded-nul", func() any {
				return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO typed (id, c_text) VALUES (?, ?)", args(I(45), "a\x00b")))
			})
			c.Step("read-strings", func() any {
				return c.JDBC.QueryForListType(c.Th, "SELECT c_text FROM typed WHERE id IN (42, 43, 44) ORDER BY id", stringClass)
			})
			c.Step("nonbmp-literal-and-param", func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT '😀' || ?", stringClass, args("𠀀"))
			})
			c.Step("nonbmp-as-character", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT '😀'::text", java.JDKClass("java.lang.Character"))
			})
		},

		"jdbc/review-generated-keys-multi": func(c *Ctx) {
			kh1 := jdbc.NewKeyHolder()
			c.Step("multi-row-all-cols", func() any {
				return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
					return con.PrepareStatementKeys(
						"INSERT INTO entry (account_id, amount, memo) VALUES (1, 1.00, 'a'), (2, 2.00, 'b'), (3, 3.00, 'c')",
						jdbc.ReturnGeneratedKeys)
				}, kh1))
			})
			c.Step("kh1-key-list", func() any { return kh1.GetKeyList() })
			c.Step("kh1-get-key", func() any { return kh1.GetKey() })
			c.Step("kh1-get-keys", func() any { return kh1.GetKeys() })

			kh2 := jdbc.NewKeyHolder()
			c.Step("multi-row-named-cols", func() any {
				return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
					return con.PrepareStatementColumns(
						"INSERT INTO entry (account_id, amount, memo) VALUES (1, 4.00, 'x'), (2, 5.00, 'y')",
						[]string{"id", "memo", "created_at"})
				}, kh2))
			})
			c.Step("kh2-key-list", func() any { return kh2.GetKeyList() })

			kh3 := jdbc.NewKeyHolder()
			c.Step("named-multi-row-cols", func() any {
				return box(c.Named.UpdateKeysColumns(c.Th,
					"INSERT INTO entry (account_id, amount, memo) VALUES (:a1, :amt1, :m1), (:a2, :amt2, :m2)",
					jdbc.NewMapSqlParameterSourceValue("a1", I(1)).AddValue("amt1", BD("6.00")).AddValue("m1", "n1").
						AddValue("a2", I(2)).AddValue("amt2", BD("7.00")).AddValue("m2", "n2"),
					kh3, []string{"id", "memo"}))
			})
			c.Step("kh3-key-list", func() any { return kh3.GetKeyList() })

			kh4 := jdbc.NewKeyHolder()
			c.Step("client-multi-row-cols", func() any {
				return box(c.Client.Sql("INSERT INTO entry (account_id, amount, memo) VALUES (?, ?, ?), (?, ?, ?)").
					Params(args(I(1), BD("8.00"), "c1", I(2), BD("9.00"), "c2")).
					UpdateKeysColumns(c.Th, kh4, []string{"id", "memo"}))
			})
			c.Step("kh4-key-list", func() any { return kh4.GetKeyList() })

			kh5 := jdbc.NewKeyHolder()
			c.Step("explicit-returning-with-keys", func() any {
				return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
					return con.PrepareStatementKeys("INSERT INTO audit (what) VALUES ('r1') RETURNING id", jdbc.ReturnGeneratedKeys)
				}, kh5))
			})
			c.Step("kh5-key-list", func() any { return kh5.GetKeyList() })
		},

		"jdbc/review-batch-failure-tx-and-autocommit": func(c *Ctx) {
			five := list(
				args(I(101), "o'reilly", BD("1.00"), nil),
				args(I(102), "b102", BD("2.00"), "ok"),
				args(I(1), "dup-3rd", BD("3.00"), "boom"),
				args(I(104), "b104", BD("4.00"), "after"),
				args(I(105), "b105", BD("5.00"), "after2"),
			)
			ins := "INSERT INTO account (id, owner, balance, note) VALUES (?, ?, ?, ?)"
			c.Step("autocommit-3rd-fails", func() any { return c.JDBC.BatchUpdateArgs(c.Th, ins, five) })
			c.Step("ids-after-autocommit", func() any {
				return c.JDBC.QueryForListType(c.Th, "SELECT id FROM account WHERE id >= 100 ORDER BY id", integerClass)
			})

			c.Step("in-tx-3rd-fails-uncaught", func() any {
				return c.Tx(jdbctest.Required, func() any {
					c.JDBC.UpdateArgs(c.Th, ins, args(I(100), "pre-tx", BD("1"), "pre"))
					return c.JDBC.BatchUpdateArgs(c.Th, ins, five)
				})
			})
			c.Step("ids-after-tx", func() any {
				return c.JDBC.QueryForListType(c.Th, "SELECT id FROM account WHERE id >= 100 ORDER BY id", integerClass)
			})

			namedFive := []jdbc.SqlParameterSource{
				jdbc.NewMapSqlParameterSourceValue("id", I(111)).AddValue("o", "n1").AddValue("b", BD("1")),
				jdbc.NewMapSqlParameterSourceValue("id", I(112)).AddValue("o", "n2").AddValue("b", BD("1")),
				jdbc.NewMapSqlParameterSourceValue("id", I(1)).AddValue("o", "n3").AddValue("b", BD("1")),
				jdbc.NewMapSqlParameterSourceValue("id", I(114)).AddValue("o", "n4").AddValue("b", BD("1")),
				jdbc.NewMapSqlParameterSourceValue("id", I(115)).AddValue("o", "n5").AddValue("b", BD("1")),
			}
			c.Step("named-3rd-fails", func() any {
				return c.Named.BatchUpdate(c.Th, "INSERT INTO account (id, owner, balance) VALUES (:id, :o, :b)", namedFive)
			})

			c.Step("param-batch-size2-autocommit", func() any {
				return c.JDBC.BatchUpdateParameterized(c.Th, "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)",
					list(I(121), I(122), I(1), I(124), I(125)), 2,
					func(th *java.Thread, ps *jdbc.PreparedStatement, arg any) {
						id := *arg.(*int32)
						ps.SetInt(1, id)
						ps.SetString(2, "p"+java.IntToString(id))
						ps.SetBigDecimal(3, java.NewBigDecimalString("1"))
					})
			})
			c.Step("ids-after-batch-size2-autocommit", func() any {
				return c.JDBC.QueryForListType(c.Th, "SELECT id FROM account WHERE id >= 120 ORDER BY id", integerClass)
			})

			c.Step("param-batch-size2-in-tx", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.BatchUpdateParameterized(c.Th, "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)",
						list(I(131), I(132), I(1), I(134), I(135)), 2,
						func(th *java.Thread, ps *jdbc.PreparedStatement, arg any) {
							id := *arg.(*int32)
							ps.SetInt(1, id)
							ps.SetString(2, "p"+java.IntToString(id))
							ps.SetBigDecimal(3, java.NewBigDecimalString("1"))
						})
				})
			})
			c.Step("ids-after-batch-size2-tx", func() any {
				return c.JDBC.QueryForListType(c.Th, "SELECT id FROM account WHERE id >= 130 ORDER BY id", integerClass)
			})
		},

		"jdbc/review-batch-large-260": func(c *Ctx) {
			valid := java.NewArrayList()
			for i := 1; i <= 260; i++ {
				valid.Add(args("v-" + strconv.Itoa(i)))
			}
			c.Step("valid-260-len", func() any {
				counts := c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", valid)
				sum := 0
				for _, x := range counts {
					sum += int(x)
				}
				return strconv.Itoa(len(counts)) + "/" + strconv.Itoa(sum)
			})

			fail258 := java.NewArrayList()
			for i := 1; i <= 260; i++ {
				id := int32(1000 + i)
				if i == 258 {
					id = 1
				}
				fail258.Add(args(I(id), "bulk-"+strconv.Itoa(i), BD("1")))
			}
			c.Step("autocommit-fail-258", func() any {
				return c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", fail258)
			})
			c.Step("count-after-autocommit-258", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account WHERE id >= 1000", integerClass)
			})

			c.JDBC.Update(c.Th, "DELETE FROM account WHERE id >= 1000")
			c.Step("tx-fail-258", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", fail258)
				})
			})
			c.Step("count-after-tx-258", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account WHERE id >= 1000", integerClass)
			})
		},

		"jdbc/review-query-list-map-labels": func(c *Ctx) {
			c.Step("dup-same-case", func() any { return c.JDBC.QueryForMap(c.Th, "SELECT 1 AS x, 2 AS x") })
			c.Step("dup-first-null", func() any { return c.JDBC.QueryForMap(c.Th, "SELECT NULL::int AS x, 2 AS x") })
			c.Step("dup-mixed-case", func() any { return c.JDBC.QueryForMap(c.Th, `SELECT 1 AS x, 2 AS "X", 3 AS "MixedCase"`) })
			m := c.JDBC.QueryForMap(c.Th, `SELECT 10 AS "MixedCase", 20 AS "UPPER", 30 AS lower`)
			c.Note("keys", list(m.KeySet().ToArray()...))
			c.Note("get-lower", m.Get("mixedcase"))
			c.Note("get-upper", m.Get("MIXEDCASE"))
			c.Note("contains-mixed", B(m.ContainsKey("mIxEdCaSe")))
			c.Note("remove-case-insensitive", m.Remove("upper"))
			c.Note("keys-after-remove", list(m.KeySet().ToArray()...))
			c.Step("find-column-case", func() any {
				return c.JDBC.QueryExtract(c.Th, `SELECT 1 AS x, 2 AS "X", 3 AS "Mixed"`, jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
					rs.Next()
					return list(
						I(rs.FindColumn("x")),
						I(rs.FindColumn("X")),
						I(rs.FindColumn("mixed")),
						I(rs.FindColumn("MIXED")),
						I(rs.FindColumn("Mixed")),
					)
				}))
			})
		},

		"jdbc/review-statement-settings": func(c *Ctx) {
			c.Step("fetch-size-outside-tx", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					st.SetFetchSize(1)
					out := java.NewArrayList()
					rs := st.ExecuteQuery("SELECT id FROM account ORDER BY id")
					defer rs.Close()
					for rs.Next() {
						out.Add(I(rs.GetInt(1)))
					}
					return out
				})
			})
			c.Step("fetch-size-in-tx", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
						st.SetFetchSize(1)
						out := java.NewArrayList()
						rs := st.ExecuteQuery("SELECT id FROM account ORDER BY id")
						defer rs.Close()
						for rs.Next() {
							out.Add(I(rs.GetInt(1)))
						}
						return out
					})
				})
			})
			c.Step("max-rows-1", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					st.SetMaxRows(1)
					out := java.NewArrayList()
					rs := st.ExecuteQuery("SELECT id FROM account ORDER BY id")
					defer rs.Close()
					for rs.Next() {
						out.Add(I(rs.GetInt(1)))
					}
					return out
				})
			})
			c.Step("query-timeout-1s", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					st.SetQueryTimeout(1)
					rs := st.ExecuteQuery("SELECT 1 FROM pg_sleep(2)")
					defer rs.Close()
					rs.Next()
					return I(rs.GetInt(1))
				})
			})
		},

		"jdbc/review-rowmapper-and-extractor-edge": func(c *Ctx) {
			c.Step("mapper-sqlex-row2", func() any {
				return c.JDBC.Query(c.Th, "SELECT id FROM account ORDER BY id", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
					if rowNum == 2 {
						jdbctest.Throw(jdbc.NewSQLExceptionState("boom-sql", "22000"))
					}
					return I(rs.GetInt(1))
				}))
			})
			c.Step("mapper-runtime-in-tx", func() any {
				return c.Tx(jdbctest.Required, func() any {
					c.JDBC.UpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", args("before-mapper-fail"))
					return c.JDBC.Query(c.Th, "SELECT id FROM account ORDER BY id", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
						if rowNum == 1 {
							jdbctest.Throw(jdbctest.New[jdbctest.AppRuntimeProblem]("mapper-rt-1"))
						}
						return I(rs.GetInt(1))
					}))
				})
			})
			c.Step("mapper-error-row0", func() any {
				return c.JDBC.Query(c.Th, "SELECT id FROM account ORDER BY id", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
					jdbctest.Throw(jdbctest.New[jdbctest.AppError]("mapper-err"))
					return nil
				}))
			})
			c.Step("extractor-early-stop", func() any {
				return c.JDBC.QueryExtract(c.Th, "SELECT owner FROM account ORDER BY id", jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
					if rs.Next() {
						return java.SAny(rs.GetString(1))
					}
					return "empty"
				}))
			})
			c.Step("extractor-zero-reads", func() any {
				return c.JDBC.QueryExtract(c.Th, "SELECT owner FROM account ORDER BY id", jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
					return "untouched"
				}))
			})
			nested := java.NewArrayList()
			c.Step("handler-nested-query-in-tx", func() any {
				return c.Tx(jdbctest.Required, func() any {
					c.JDBC.QueryHandle(c.Th, "SELECT id, owner FROM account ORDER BY id", func(th *java.Thread, rs *jdbc.ResultSet) {
						id := rs.GetInt(1)
						cnt := c.JDBC.QueryForObjectTypeArgs(th, "SELECT count(*) FROM entry WHERE account_id = ?", integerClass, args(I(id)))
						nested.Add(text(rs.GetString(2)) + "=" + java.ToString(cnt))
					})
					return nested
				})
			})
			c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
		},

		"jdbc/review-real-exceptions": func(c *Ctx) {
			// Real serialization failure (40001). Sequenced as the Java
			// side is: the second thread reads first, this one then
			// reads, updates and commits, and the second thread's update
			// fails.
			c.Step("real-serialization-failure", func() any {
				t2Read := make(chan struct{})
				t1Committed := make(chan struct{})
				var readOnce sync.Once
				read := func() { readOnce.Do(func() { close(t2Read) }) }
				var t2Err any
				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer read()
					th2 := java.NewThread(context.Background(), "ser2")
					defer func() {
						if r := recover(); r != nil {
							t2Err = r
						}
					}()
					tx.Run(th2, c.TM, jdbctest.Serializable, func() any {
						c.JDBC.QueryForObjectType(th2, "SELECT balance FROM account WHERE id = 1", bigDecimalClass)
						read()
						<-t1Committed
						return box(c.JDBC.Update(th2, "UPDATE account SET balance = balance + 1 WHERE id = 1"))
					})
				}()
				<-t2Read
				c.Tx(jdbctest.Serializable, func() any {
					c.JDBC.QueryForObjectType(c.Th, "SELECT balance FROM account WHERE id = 1", bigDecimalClass)
					return box(c.JDBC.Update(c.Th, "UPDATE account SET balance = balance + 2 WHERE id = 1"))
				})
				close(t1Committed)
				wg.Wait()
				if t2Err != nil {
					panic(t2Err)
				}
				return "no-conflict"
			})

			// Real deadlock (40P01). The first thread locks row 1, the
			// second row 2; the first then asks for row 2 and waits, and
			// 300 ms later the second asks for row 1. The server's
			// deadlock check fires first for the first thread. As in
			// the recorder, the second thread commits only once the
			// first has rolled back.
			c.Step("real-deadlock", func() any {
				firstLocked := make(chan struct{})
				secondLocked := make(chan struct{})
				firstDone := make(chan struct{})
				// A thread that fails before it signals (a connection
				// timeout on a loaded machine) still signals, so that
				// the step fails instead of hanging.
				var firstOnce, secondOnce sync.Once
				lockedFirst := func() { firstOnce.Do(func() { close(firstLocked) }) }
				lockedSecond := func() { secondOnce.Do(func() { close(secondLocked) }) }
				var err1, err2 any
				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					defer close(firstDone)
					defer lockedFirst()
					th1 := java.NewThread(context.Background(), "dl1")
					defer func() { err1 = recover() }()
					tx.Run(th1, c.TM, jdbctest.Required, func() any {
						c.JDBC.Update(th1, "UPDATE account SET note = 'd1' WHERE id = 1")
						lockedFirst()
						<-secondLocked
						return box(c.JDBC.Update(th1, "UPDATE account SET note = 'd1b' WHERE id = 2"))
					})
				}()
				go func() {
					defer wg.Done()
					defer lockedSecond()
					th2 := java.NewThread(context.Background(), "dl2")
					defer func() { err2 = recover() }()
					<-firstLocked
					tx.Run(th2, c.TM, jdbctest.Required, func() any {
						c.JDBC.Update(th2, "UPDATE account SET note = 'd2' WHERE id = 2")
						lockedSecond()
						time.Sleep(300 * time.Millisecond)
						n := c.JDBC.Update(th2, "UPDATE account SET note = 'd2b' WHERE id = 1")
						<-firstDone
						return box(n)
					})
				}()
				wg.Wait()
				c.Note("second-thread-failed", B(err2 != nil))
				if err1 != nil {
					panic(err1)
				}
				return "no-deadlock"
			})

			// Real lock_timeout (55P03)
			c.Step("real-lock-timeout", func() any {
				locked := make(chan struct{})
				waiterDone := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					thH := java.NewThread(context.Background(), "holder")
					defer func() { recover() }()
					tx.Run(thH, c.TM, jdbctest.Required, func() any {
						c.JDBC.Update(thH, "UPDATE account SET note = 'held' WHERE id = 3")
						close(locked)
						<-waiterDone
						return nil
					})
				}()
				<-locked
				var wErr any
				func() {
					defer func() {
						wErr = recover()
						close(waiterDone)
						wg.Wait()
					}()
					c.Tx(jdbctest.Required, func() any {
						c.JDBC.Execute(c.Th, "SET LOCAL lock_timeout = '100ms'")
						return box(c.JDBC.Update(c.Th, "UPDATE account SET note = 'waiter' WHERE id = 3"))
					})
				}()
				if wErr != nil {
					panic(wErr)
				}
				return "no-lock-timeout"
			})

			// Real FOR UPDATE NOWAIT (55P03)
			c.Step("real-for-update-nowait", func() any {
				locked := make(chan struct{})
				waiterDone := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					thH := java.NewThread(context.Background(), "holder2")
					defer func() { recover() }()
					tx.Run(thH, c.TM, jdbctest.Required, func() any {
						c.JDBC.Update(thH, "UPDATE account SET note = 'held2' WHERE id = 3")
						close(locked)
						<-waiterDone
						return nil
					})
				}()
				<-locked
				var wErr any
				func() {
					defer func() {
						wErr = recover()
						close(waiterDone)
						wg.Wait()
					}()
					c.Tx(jdbctest.Required, func() any {
						return c.JDBC.QueryForObjectType(c.Th, "SELECT id FROM account WHERE id = 3 FOR UPDATE NOWAIT", integerClass)
					})
				}()
				if wErr != nil {
					panic(wErr)
				}
				return "no-nowait-error"
			})

			// Real statement_timeout (57014)
			c.Step("real-statement-timeout", func() any {
				return c.Tx(jdbctest.Required, func() any {
					c.JDBC.Execute(c.Th, "SET LOCAL statement_timeout = '100ms'")
					return c.JDBC.QueryForObjectType(c.Th, "SELECT 1 FROM pg_sleep(1)", integerClass)
				})
			})

			// Real connection terminated via pg_terminate_backend (57P01)
			c.Step("real-connection-terminated", func() any {
				return c.Tx(jdbctest.Required, func() any {
					pid := c.JDBC.QueryForObjectType(c.Th, "SELECT pg_backend_pid()", integerClass)
					c.OnNewThread(func(th *java.Thread) {
						c.JDBC.QueryForObjectTypeArgs(th, "SELECT pg_terminate_backend(?)", booleanClass, args(pid))
					})
					time.Sleep(100 * time.Millisecond)
					return c.JDBC.QueryForObjectType(c.Th, "SELECT 1", integerClass)
				})
			})
		},

		"jdbc/review-client-edge-cases": func(c *Ctx) {
			c.Step("indexed-gap", func() any {
				return c.Client.Sql("SELECT coalesce(?, 'n1') || '|' || coalesce(?, 'n2') || '|' || coalesce(?, 'n3')").
					ParamIndex(3, "c").ParamIndex(1, "a").
					QueryClass(stringClass).Single(c.Th)
			})
			c.Step("positional-iterable", func() any {
				return c.Client.Sql("SELECT ?").Param(listOf2(I(1), I(2))).QueryClass(stringClass).List(c.Th)
			})
			c.Step("params-list-with-iterable", func() any {
				return c.Client.Sql("SELECT ?").ParamsList(list(listOf2(I(1), I(2)))).QueryClass(stringClass).List(c.Th)
			})
			c.Step("opt-val-0", func() any { return c.Client.Sql("SELECT note FROM account WHERE id = 999").Query().OptionalValue(c.Th) })
			c.Step("opt-val-null", func() any { return c.Client.Sql("SELECT note FROM account WHERE id = 1").Query().OptionalValue(c.Th) })
			c.Step("opt-val-1", func() any { return c.Client.Sql("SELECT owner FROM account WHERE id = 1").Query().OptionalValue(c.Th) })
			c.Step("opt-val-2", func() any { return c.Client.Sql("SELECT owner FROM account ORDER BY id").Query().OptionalValue(c.Th) })
			c.Step("enum-valid", func() any { return c.Client.Sql("SELECT 'RED'::text").QueryClass(jdbctest.ColourClass).Single(c.Th) })
			c.Step("enum-empty-str", func() any { return c.Client.Sql("SELECT ''::text").QueryClass(jdbctest.ColourClass).Optional(c.Th) })
			c.Step("enum-invalid", func() any { return c.Client.Sql("SELECT 'BLUE'::text").QueryClass(jdbctest.ColourClass).Single(c.Th) })
			c.Step("simple-prop-underscore", func() any {
				return c.Client.Sql("SELECT id AS account_id, owner AS owner_name, balance AS total_balance, note AS ignored_col FROM account WHERE id = 2").
					QueryClass(ownerSummaryClass).Single(c.Th)
			})
			c.Step("template-simple-prop", func() any {
				return c.JDBC.QueryForObject(c.Th,
					"SELECT id AS account_id, owner AS OWNER_NAME, balance AS total_balance FROM account WHERE id = 1",
					jdbc.SimplePropertyRowMapper(ownerSummaryClass))
			})
		},

		"jdbc/review-datasource-pool-options": func(c *Ctx) {
			// (a) autoCommit=false
			func() {
				ds := newJdbcReviewPool(pg, map[string]string{
					"spring.datasource.hikari.maximum-pool-size": "2",
					"spring.datasource.hikari.auto-commit":       "false",
					"spring.datasource.hikari.pool-name":         "rev-ac-false",
				}, "")
				defer ds.Close()
				jt := jdbc.NewTemplate(ds)
				c.Step("ac-false-insert", func() any {
					return box(jt.Update(c.Th, "INSERT INTO audit (what) VALUES ('ac-false-uncommitted')"))
				})
				c.Peer("peer-after-ac-false", "SELECT what FROM audit ORDER BY id")
			}()

			// (b) readOnly=true
			func() {
				ds := newJdbcReviewPool(pg, map[string]string{
					"spring.datasource.hikari.maximum-pool-size": "2",
					"spring.datasource.hikari.read-only":         "true",
					"spring.datasource.hikari.pool-name":         "rev-ro-true",
				}, "")
				defer ds.Close()
				jt := jdbc.NewTemplate(ds)
				tm, err := jdbc.NewTransactionManager(ds, nil)
				if err != nil {
					panic(err)
				}
				tt := tx.NewTemplate(tm)
				c.Step("ro-true-autocommit-show", func() any {
					return jt.QueryForObjectType(c.Th, "SHOW transaction_read_only", stringClass)
				})
				c.Step("ro-true-tx-show", func() any {
					return tt.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
						return jt.QueryForObjectType(th, "SHOW transaction_read_only", stringClass)
					})
				})
				c.Step("ro-true-tx-write", func() any {
					return tt.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
						return box(jt.Update(th, "INSERT INTO audit (what) VALUES ('ro-fail')"))
					})
				})
			}()

			// (c) transactionIsolation=TRANSACTION_REPEATABLE_READ
			func() {
				ds := newJdbcReviewPool(pg, map[string]string{
					"spring.datasource.hikari.maximum-pool-size":     "2",
					"spring.datasource.hikari.transaction-isolation": "TRANSACTION_REPEATABLE_READ",
					"spring.datasource.hikari.pool-name":             "rev-iso-rr",
				}, "")
				defer ds.Close()
				c1 := ds.GetConnection(c.Th)
				defer c1.Close()
				c2 := ds.GetConnection(c.Th)
				defer c2.Close()
				c.Step("iso-rr-conn1", func() any {
					st := c1.CreateStatement()
					defer st.Close()
					rs := st.ExecuteQuery("SHOW transaction_isolation")
					defer rs.Close()
					rs.Next()
					return java.SAny(rs.GetString(1))
				})
				c.Step("iso-rr-conn2", func() any {
					st := c2.CreateStatement()
					defer st.Close()
					rs := st.ExecuteQuery("SHOW transaction_isolation")
					defer rs.Close()
					rs.Next()
					return java.SAny(rs.GetString(1))
				})
			}()

			// (d) connectionInitSql + schema
			func() {
				ds := newJdbcReviewPool(pg, map[string]string{
					"spring.datasource.hikari.maximum-pool-size":   "1",
					"spring.datasource.hikari.schema":              "public",
					"spring.datasource.hikari.connection-init-sql": "SET work_mem = '8MB'",
					"spring.datasource.hikari.pool-name":           "rev-init",
				}, "")
				defer ds.Close()
				jt := jdbc.NewTemplate(ds)
				c.Step("init-work-mem", func() any { return jt.QueryForObjectType(c.Th, "SHOW work_mem", stringClass) })
				c.Step("init-search-path", func() any { return jt.QueryForObjectType(c.Th, "SHOW search_path", stringClass) })
			}()

			// (e) stringtype=unspecified
			func() {
				ds := newJdbcReviewPool(pg, map[string]string{
					"spring.datasource.hikari.maximum-pool-size":  "1",
					"spring.datasource.hikari.connection-timeout": "2000",
					"spring.datasource.hikari.pool-name":          "rev-unspec",
				}, "stringtype=unspecified")
				defer ds.Close()
				jt := jdbc.NewTemplate(ds)
				c.Step("unspec-jsonb", func() any {
					return box(jt.UpdateArgs(c.Th, "UPDATE typed SET c_jsonb = ? WHERE id = 2", args(`{"u": 1}`)))
				})
				c.Step("unspec-uuid", func() any {
					return box(jt.UpdateArgs(c.Th, "UPDATE typed SET c_uuid = ? WHERE id = 2", args("11111111-2222-3333-4444-555555555555")))
				})
			}()
		},

		"jdbc/review-resultset-extra": func(c *Ctx) {
			c.Step("negative-scale-bd", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT 1000::numeric", bigDecimalClass)
			})
			c.Step("float-specials", func() any {
				return c.JDBC.QueryForObject(c.Th,
					"SELECT 'NaN'::float8, 'Infinity'::float8, '-Infinity'::float8, 'NaN'::numeric",
					jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
						return list(
							java.BoxDouble(rs.GetDouble(1)),
							java.BoxDouble(rs.GetDouble(2)),
							java.BoxDouble(rs.GetDouble(3)),
							rs.GetObject(1),
							rs.GetObject(4),
						)
					}))
			})
			c.Step("char-padding", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT c_char, length(c_char) FROM typed WHERE id = 1",
					jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
						s := rs.GetString(1)
						return "[" + s + "]|" + strconv.Itoa(len([]rune(s))) + "|" + java.IntToString(rs.GetInt(2))
					}))
			})
			c.Step("get-bytes-on-text", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT c_text FROM typed WHERE id = 1",
					jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
						return rs.GetBytes(1)
					}))
			})
			c.Step("get-object-money-and-interval", func() any {
				c.Step("money", func() any {
					return c.JDBC.QueryForObject(c.Th, "SELECT 12.34::money", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
						return rs.GetObject(1)
					}))
				})
				c.Step("interval", func() any {
					return c.JDBC.QueryForObject(c.Th, "SELECT interval '1 day 2 hours'", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
						return rs.GetObject(1)
					}))
				})
				return "done"
			})
		},
	}
}

// list12 stands in for the JDK's two-element immutable list, the class
// of List.of(a, b): rt/java's ListOf gives every immutable list the
// class ImmutableCollections$ListN, and the messages this scenario
// records quote the class name.
type list12 struct{ java.List }

var list12Class = java.JDKClass("java.util.ImmutableCollections$List12")

func (l *list12) Class_() *java.Class { return list12Class }

func listOf2(a, b any) java.List { return &list12{java.ListOf([]any{a, b})} }
