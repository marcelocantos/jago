// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.sql.ResultSet;
import java.sql.ResultSetMetaData;
import java.sql.Types;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

import org.springframework.jdbc.core.SqlParameterValue;

import jago.recorder.RecorderApplication.Scenario;

/** Bind and read scenarios for each value type. */
final class TypeScenarios {

    private TypeScenarios() {
    }

    /** An enum bound as a parameter. */
    public enum Colour {
        RED, GREEN
    }

    static final String[] COLUMNS = {"c_bool", "c_int2", "c_int4", "c_int8", "c_float4", "c_float8", "c_numeric",
            "c_text", "c_varchar", "c_char", "c_date", "c_time", "c_ts", "c_tstz", "c_uuid", "c_bytea", "c_jsonb",
            "c_ints"};

    /** A ResultSet getter by column label. */
    @FunctionalInterface
    interface Getter {
        Object get(ResultSet rs, String column) throws Exception;
    }

    static final Map<String, Getter> GETTERS = new LinkedHashMap<>();
    static final Map<String, Class<?>> CLASSES = new LinkedHashMap<>();

    static {
        GETTERS.put("getString", ResultSet::getString);
        GETTERS.put("getBoolean", ResultSet::getBoolean);
        GETTERS.put("getByte", ResultSet::getByte);
        GETTERS.put("getShort", ResultSet::getShort);
        GETTERS.put("getInt", ResultSet::getInt);
        GETTERS.put("getLong", ResultSet::getLong);
        GETTERS.put("getFloat", ResultSet::getFloat);
        GETTERS.put("getDouble", ResultSet::getDouble);
        GETTERS.put("getBigDecimal", ResultSet::getBigDecimal);
        GETTERS.put("getBytes", ResultSet::getBytes);
        GETTERS.put("getDate", ResultSet::getDate);
        GETTERS.put("getTime", ResultSet::getTime);
        GETTERS.put("getTimestamp", ResultSet::getTimestamp);
        GETTERS.put("getObject", ResultSet::getObject);

        CLASSES.put("String", String.class);
        CLASSES.put("Integer", Integer.class);
        CLASSES.put("Long", Long.class);
        CLASSES.put("Short", Short.class);
        CLASSES.put("Double", Double.class);
        CLASSES.put("Float", Float.class);
        CLASSES.put("BigDecimal", BigDecimal.class);
        CLASSES.put("BigInteger", BigInteger.class);
        CLASSES.put("Boolean", Boolean.class);
        CLASSES.put("LocalDate", LocalDate.class);
        CLASSES.put("LocalTime", LocalTime.class);
        CLASSES.put("LocalDateTime", LocalDateTime.class);
        CLASSES.put("OffsetDateTime", OffsetDateTime.class);
        CLASSES.put("Instant", Instant.class);
        CLASSES.put("UUID", UUID.class);
        CLASSES.put("byte[]", byte[].class);
        CLASSES.put("Timestamp", java.sql.Timestamp.class);
        CLASSES.put("SqlDate", java.sql.Date.class);
        CLASSES.put("Object", Object.class);
    }

    static final String PROBE = "SELECT pg_typeof(v)::text || '|' || coalesce(v::text, '<null>') FROM (SELECT ? AS v) t";

    static void register(Map<String, Scenario> s) {
        s.put("jdbc/session", c -> {
            for (String name : List.of("application_name", "TimeZone", "DateStyle", "extra_float_digits",
                    "client_encoding", "standard_conforming_strings", "IntervalStyle", "transaction_isolation",
                    "default_transaction_read_only", "search_path")) {
                c.step(name, () -> c.jdbc.queryForObject("SELECT current_setting(?)", String.class, name));
            }
        });

        s.put("jdbc/bind-types", c -> {
            Map<String, Object> values = new LinkedHashMap<>();
            values.put("Integer", 42);
            values.put("Integer-negative", -7);
            values.put("Long", 9000000000L);
            values.put("Short", (short) 7);
            values.put("Byte", (byte) 5);
            values.put("Double", 2.25d);
            values.put("Double-large", 1.0e20d);
            values.put("Float", 1.5f);
            values.put("Boolean-true", true);
            values.put("Boolean-false", false);
            values.put("String", "text");
            values.put("String-empty", "");
            values.put("String-unicode", "naïve — ☃");
            values.put("Character", 'c');
            values.put("BigDecimal", new BigDecimal("1234.5600"));
            values.put("BigDecimal-negative-scale", new BigDecimal("1E+3"));
            values.put("BigDecimal-zero", new BigDecimal("0.00"));
            values.put("BigInteger", new BigInteger("123456789012345678901234567890"));
            values.put("LocalDate", LocalDate.of(2024, 2, 29));
            values.put("LocalTime", LocalTime.of(13, 45, 10, 123456000));
            values.put("LocalDateTime", LocalDateTime.of(2024, 2, 29, 13, 45, 10, 500000000));
            values.put("LocalDateTime-nanos", LocalDateTime.of(2024, 2, 29, 13, 45, 10, 123456789));
            values.put("OffsetDateTime", OffsetDateTime.of(2024, 2, 29, 13, 45, 10, 0, ZoneOffset.ofHours(2)));
            values.put("ZonedDateTime", ZonedDateTime.of(2024, 7, 1, 13, 45, 10, 0, java.time.ZoneId.of("Europe/Paris")));
            values.put("Instant", Instant.parse("2024-02-29T13:45:10.5Z"));
            values.put("java.util.Date", new java.util.Date(1709214310500L));
            values.put("java.sql.Date", java.sql.Date.valueOf("2024-02-29"));
            values.put("java.sql.Time", java.sql.Time.valueOf("13:45:10"));
            values.put("java.sql.Timestamp", java.sql.Timestamp.valueOf("2024-02-29 13:45:10.5"));
            values.put("java.sql.Timestamp-summer", java.sql.Timestamp.valueOf("2024-07-01 08:00:00"));
            values.put("UUID", UUID.fromString("123e4567-e89b-12d3-a456-426614174000"));
            values.put("byte[]", new byte[] {0, 1, 127, (byte) 128, (byte) 255});
            values.put("enum", Colour.GREEN);
            values.put("null", null);
            for (Map.Entry<String, Object> e : values.entrySet()) {
                c.step(e.getKey(), () -> c.jdbc.queryForObject(PROBE, String.class, e.getValue()));
            }
        });

        s.put("jdbc/bind-sql-types", c -> {
            Map<String, Object> values = new LinkedHashMap<>();
            values.put("null-VARCHAR", new SqlParameterValue(Types.VARCHAR, null));
            values.put("null-INTEGER", new SqlParameterValue(Types.INTEGER, null));
            values.put("null-BIGINT", new SqlParameterValue(Types.BIGINT, null));
            values.put("null-NUMERIC", new SqlParameterValue(Types.NUMERIC, null));
            values.put("null-BOOLEAN", new SqlParameterValue(Types.BOOLEAN, null));
            values.put("null-DATE", new SqlParameterValue(Types.DATE, null));
            values.put("null-TIMESTAMP", new SqlParameterValue(Types.TIMESTAMP, null));
            values.put("null-OTHER", new SqlParameterValue(Types.OTHER, null));
            values.put("null-NULL", new SqlParameterValue(Types.NULL, null));
            values.put("VARCHAR-string", new SqlParameterValue(Types.VARCHAR, "abc"));
            values.put("VARCHAR-integer", new SqlParameterValue(Types.VARCHAR, 12));
            values.put("INTEGER-string", new SqlParameterValue(Types.INTEGER, "12"));
            values.put("INTEGER-long", new SqlParameterValue(Types.INTEGER, 12L));
            values.put("BIGINT-integer", new SqlParameterValue(Types.BIGINT, 12));
            values.put("NUMERIC-string", new SqlParameterValue(Types.NUMERIC, "12.50"));
            values.put("NUMERIC-integer", new SqlParameterValue(Types.NUMERIC, 12));
            values.put("DECIMAL-bigdecimal", new SqlParameterValue(Types.DECIMAL, new BigDecimal("3.10")));
            values.put("DOUBLE-integer", new SqlParameterValue(Types.DOUBLE, 3));
            values.put("BOOLEAN-string", new SqlParameterValue(Types.BOOLEAN, "true"));
            values.put("BIT-boolean", new SqlParameterValue(Types.BIT, true));
            values.put("DATE-localdate", new SqlParameterValue(Types.DATE, LocalDate.of(2024, 2, 29)));
            values.put("DATE-string", new SqlParameterValue(Types.DATE, "2024-02-29"));
            values.put("DATE-utildate", new SqlParameterValue(Types.DATE, new java.util.Date(1709214310500L)));
            values.put("TIMESTAMP-localdatetime",
                    new SqlParameterValue(Types.TIMESTAMP, LocalDateTime.of(2024, 2, 29, 13, 45, 10)));
            values.put("TIMESTAMP-utildate", new SqlParameterValue(Types.TIMESTAMP, new java.util.Date(1709214310500L)));
            values.put("TIMESTAMP-instant", new SqlParameterValue(Types.TIMESTAMP, Instant.parse("2024-02-29T13:45:10Z")));
            values.put("TIMESTAMP_WITH_TIMEZONE-instant",
                    new SqlParameterValue(Types.TIMESTAMP_WITH_TIMEZONE, Instant.parse("2024-02-29T13:45:10Z")));
            values.put("TIMESTAMP_WITH_TIMEZONE-offsetdatetime", new SqlParameterValue(Types.TIMESTAMP_WITH_TIMEZONE,
                    OffsetDateTime.of(2024, 2, 29, 13, 45, 10, 0, ZoneOffset.ofHours(2))));
            values.put("OTHER-string", new SqlParameterValue(Types.OTHER, "abc"));
            values.put("OTHER-uuid", new SqlParameterValue(Types.OTHER, UUID.fromString("123e4567-e89b-12d3-a456-426614174000")));
            values.put("OTHER-enum", new SqlParameterValue(Types.OTHER, Colour.RED));
            values.put("VARCHAR-enum", new SqlParameterValue(Types.VARCHAR, Colour.RED));
            values.put("VARBINARY-bytes", new SqlParameterValue(Types.VARBINARY, new byte[] {1, 2}));
            values.put("CHAR-string", new SqlParameterValue(Types.CHAR, "x"));
            values.put("SMALLINT-integer", new SqlParameterValue(Types.SMALLINT, 3));
            values.put("REAL-double", new SqlParameterValue(Types.REAL, 1.5d));
            for (Map.Entry<String, Object> e : values.entrySet()) {
                c.step(e.getKey(), () -> c.jdbc.queryForObject(PROBE, String.class, e.getValue()));
            }
            c.step("arg-types-array", () -> c.jdbc.update("UPDATE account SET note = ?, balance = ? WHERE id = ?",
                    new Object[] {null, "7.5", 1}, new int[] {Types.VARCHAR, Types.NUMERIC, Types.INTEGER}));
        });

        s.put("jdbc/typed-insert-read", c -> {
            c.step("insert", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_bool, c_int2, c_int4, c_int8, c_float4, c_float8, c_numeric, c_text,"
                            + " c_varchar, c_char, c_date, c_time, c_ts, c_tstz, c_uuid, c_bytea)"
                            + " VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                    3, false, (short) -3, 123456, -9000000000L, 0.1f, 0.1d, new BigDecimal("0.000001"), "t", "v", "c",
                    LocalDate.of(1999, 12, 31), LocalTime.of(23, 59, 59), LocalDateTime.of(1999, 12, 31, 23, 59, 59),
                    OffsetDateTime.of(1999, 12, 31, 23, 59, 59, 0, ZoneOffset.UTC),
                    UUID.fromString("00000000-0000-0000-0000-000000000001"), new byte[] {9, 8, 7}));
            c.step("all-nulls", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_bool, c_int2, c_int4, c_int8, c_float4, c_float8, c_numeric, c_text,"
                            + " c_varchar, c_char, c_date, c_time, c_ts, c_tstz, c_uuid, c_bytea)"
                            + " VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                    4, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null,
                    null));
            c.step("sql-timestamp", () -> c.jdbc.update("UPDATE typed SET c_ts = ?, c_tstz = ?, c_date = ? WHERE id = 3",
                    java.sql.Timestamp.valueOf("2024-07-01 08:00:00.123456789"),
                    java.sql.Timestamp.valueOf("2024-07-01 08:00:00.123456789"),
                    java.sql.Date.valueOf("2024-07-01")));
            c.step("string-into-jsonb", () -> c.jdbc.update("UPDATE typed SET c_jsonb = ? WHERE id = 3", "{\"a\": 1}"));
            c.step("string-into-jsonb-cast",
                    () -> c.jdbc.update("UPDATE typed SET c_jsonb = ?::jsonb WHERE id = 3", "{\"a\": 1}"));
            c.step("string-into-uuid", () -> c.jdbc.update("UPDATE typed SET c_uuid = ? WHERE id = 3",
                    "00000000-0000-0000-0000-000000000002"));
            c.step("string-into-int", () -> c.jdbc.update("UPDATE typed SET c_int4 = ? WHERE id = 3", "5"));
            c.step("int-into-text", () -> c.jdbc.update("UPDATE typed SET c_text = ? WHERE id = 3", 5));
            c.step("long-into-int4", () -> c.jdbc.update("UPDATE typed SET c_int4 = ? WHERE id = 3", 6L));
            c.step("int-into-numeric", () -> c.jdbc.update("UPDATE typed SET c_numeric = ? WHERE id = 3", 6));
            c.step("double-into-numeric", () -> c.jdbc.update("UPDATE typed SET c_numeric = ? WHERE id = 3", 6.5d));
            c.step("row-3", () -> c.jdbc.queryForMap("SELECT * FROM typed WHERE id = 3"));
            c.step("row-1", () -> c.jdbc.queryForMap("SELECT * FROM typed WHERE id = 1"));
            c.step("row-4", () -> c.jdbc.queryForMap("SELECT * FROM typed WHERE id = 4"));
        });

        s.put("jdbc/resultset-getters", c -> {
            for (int id = 1; id <= 2; id++) {
                int row = id;
                c.jdbc.query("SELECT * FROM typed WHERE id = ?", rs -> {
                    rs.next();
                    for (String column : COLUMNS) {
                        for (Map.Entry<String, Getter> g : GETTERS.entrySet()) {
                            c.step("r" + row + "." + column + "." + g.getKey(),
                                    () -> Arrays.asList(g.getValue().get(rs, column), rs.wasNull()));
                        }
                    }
                    return null;
                }, id);
            }
        });

        s.put("jdbc/resultset-get-object-class", c -> {
            for (int id = 1; id <= 2; id++) {
                int row = id;
                c.jdbc.query("SELECT * FROM typed WHERE id = ?", rs -> {
                    rs.next();
                    for (String column : COLUMNS) {
                        for (Map.Entry<String, Class<?>> k : CLASSES.entrySet()) {
                            c.step("r" + row + "." + column + "." + k.getKey(),
                                    () -> Arrays.asList(rs.getObject(column, k.getValue()), rs.wasNull()));
                        }
                    }
                    return null;
                }, id);
            }
        });

        s.put("jdbc/single-column-types", c -> {
            for (String column : COLUMNS) {
                for (Map.Entry<String, Class<?>> k : CLASSES.entrySet()) {
                    c.step(column + "." + k.getKey(), () -> c.jdbc
                            .queryForObject("SELECT " + column + " FROM typed WHERE id = 1", k.getValue()));
                }
            }
            for (Map.Entry<String, Class<?>> k : CLASSES.entrySet()) {
                c.step("null." + k.getKey(),
                        () -> c.jdbc.queryForObject("SELECT c_int4 FROM typed WHERE id = 2", k.getValue()));
            }
        });

        s.put("jdbc/custom-types", c -> {
            c.step("rows", () -> c.jdbc.queryForList("SELECT * FROM person ORDER BY id"));
            c.step("enum-as-string", () -> c.jdbc.queryForObject("SELECT mood FROM person WHERE id = 1", String.class));
            c.step("enum-as-object", () -> c.jdbc.queryForObject("SELECT mood FROM person WHERE id = 1", Object.class));
            c.step("metadata", () -> c.jdbc.query("SELECT mood, tags FROM person WHERE id = 1", rs -> {
                rs.next();
                ResultSetMetaData md = rs.getMetaData();
                return rs.getString(1) + "/" + rs.getObject(1).getClass().getName() + "/" + md.getColumnTypeName(1) + "/"
                        + md.getColumnType(1) + "/" + md.getColumnClassName(1) + "/" + rs.getString(2) + "/"
                        + md.getColumnTypeName(2) + "/" + md.getColumnType(2);
            }));
            c.step("bind-string-fails", () -> c.jdbc.update("UPDATE person SET mood = ? WHERE id = 2", "sad"));
            c.step("bind-cast", () -> c.jdbc.update("UPDATE person SET mood = ?::mood WHERE id = 2", "sad"));
            c.step("bind-other", () -> c.jdbc.update("UPDATE person SET mood = ? WHERE id = 2",
                    new SqlParameterValue(Types.OTHER, "calm")));
            c.step("bind-java-enum-other", () -> c.jdbc.update("UPDATE person SET name = ? WHERE id = 2",
                    new SqlParameterValue(Types.OTHER, Colour.RED)));
            c.step("java-enum-from-text", () -> c.jdbc.queryForObject("SELECT 'GREEN'::text", Colour.class));
            c.step("java-enum-bad", () -> c.jdbc.queryForObject("SELECT 'PURPLE'::text", Colour.class));
            c.step("java-enum-from-pg-enum", () -> c.jdbc.queryForObject(
                    "SELECT upper(mood::text)::text FROM person WHERE id = 1", String.class));
            c.step("where-enum", () -> c.jdbc.queryForList("SELECT name FROM person WHERE mood = ?::mood", String.class,
                    "happy"));
        });

        s.put("jdbc/resultset-navigation", c -> {
            c.jdbc.query("SELECT id, owner AS \"Owner\", balance, note, id AS dup, owner AS dup FROM account ORDER BY id", rs -> {
                c.step("row-before-next", () -> rs.getRow());
                c.step("get-before-next", () -> rs.getInt(1));
                c.step("next", () -> rs.next());
                c.step("row", () -> rs.getRow());
                c.step("by-index", () -> rs.getInt(1) + "/" + rs.getString(2) + "/" + rs.getBigDecimal(3));
                c.step("label-exact", () -> rs.getString("Owner"));
                c.step("label-lower", () -> rs.getString("owner"));
                c.step("label-upper", () -> rs.getString("OWNER"));
                c.step("duplicate-label", () -> rs.getString("dup"));
                c.step("find-column", () -> rs.findColumn("balance"));
                c.step("find-column-missing", () -> rs.findColumn("missing"));
                c.step("index-zero", () -> rs.getString(0));
                c.step("index-too-large", () -> rs.getString(7));
                c.step("was-null-false", () -> { rs.getString(2); return rs.wasNull(); });
                c.step("was-null-true", () -> { rs.getString(4); return rs.wasNull(); });
                c.step("int-of-null", () -> Arrays.asList(rs.getInt("note"), rs.wasNull()));
                ResultSetMetaData md = rs.getMetaData();
                c.step("column-count", () -> md.getColumnCount());
                List<String> cols = new ArrayList<>();
                for (int i = 1; i <= md.getColumnCount(); i++) {
                    cols.add(md.getColumnLabel(i) + "/" + md.getColumnName(i) + "/" + md.getColumnTypeName(i) + "/"
                            + md.getColumnType(i));
                }
                c.note("columns", cols);
                c.step("next-2", () -> rs.next());
                c.step("next-3", () -> rs.next());
                c.step("row-3", () -> rs.getRow());
                c.step("next-4", () -> rs.next());
                c.step("row-after-end", () -> rs.getRow());
                c.step("get-after-end", () -> rs.getInt(1));
                c.step("next-5", () -> rs.next());
                return null;
            });
            c.jdbc.query("SELECT * FROM typed WHERE id = 1", rs -> {
                rs.next();
                ResultSetMetaData md = rs.getMetaData();
                List<String> cols = new ArrayList<>();
                for (int i = 1; i <= md.getColumnCount(); i++) {
                    cols.add(md.getColumnLabel(i) + "/" + md.getColumnTypeName(i) + "/" + md.getColumnType(i) + "/"
                            + md.getColumnClassName(i));
                }
                c.note("typed-columns", cols);
                return null;
            });
        });
    }
}
