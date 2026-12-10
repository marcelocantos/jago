// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.math.BigDecimal;
import java.sql.BatchUpdateException;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Statement;
import java.sql.Timestamp;
import java.sql.Types;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import com.zaxxer.hikari.HikariDataSource;

import org.springframework.boot.context.properties.bind.Bindable;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.context.properties.source.MapConfigurationPropertySource;
import org.springframework.dao.DataAccessException;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.dao.IncorrectResultSizeDataAccessException;
import org.springframework.jdbc.BadSqlGrammarException;
import org.springframework.jdbc.CannotGetJdbcConnectionException;
import org.springframework.jdbc.IncorrectResultSetColumnCountException;
import org.springframework.jdbc.UncategorizedSQLException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.PreparedStatementCallback;
import org.springframework.jdbc.core.SqlParameterValue;
import org.springframework.jdbc.core.StatementCallback;
import org.springframework.jdbc.support.JdbcTransactionManager;
import org.springframework.transaction.TransactionStatus;
import org.springframework.transaction.TransactionSystemException;
import org.springframework.transaction.UnexpectedRollbackException;
import org.springframework.transaction.interceptor.TransactionAspectSupport;
import org.springframework.transaction.support.TransactionTemplate;

import jago.recorder.RecorderApplication.Scenario;
import jago.recorder.TxService.AppRuntimeProblem;

/**
 * Scenarios added after the first review, looking for the siblings of
 * what it found: accessors of every exception the packs raise, values
 * at the edges where Go's library and Java's answer differently (time
 * zones, UTF-16, number ranges), batch flush boundaries, statement
 * timeouts, savepoint failures, and configuration spellings.
 */
final class MoreScenarios {

    private MoreScenarios() {
    }

    /** A ResultSet read that may throw. */
    @FunctionalInterface
    interface Get {
        Object get(ResultSet rs) throws Exception;
    }

    private static Throwable caught(Ctx.Action body) {
        try {
            body.run();
        } catch (Throwable t) {
            return t;
        }
        return null;
    }

    private static List<Object> sqlAccessors(SQLException e) {
        if (e == null) {
            return null;
        }
        return Arrays.asList(e.getClass().getName(), e.getMessage(), e.getSQLState(), e.getErrorCode(),
                e.getNextException() == null ? null : e.getNextException().getMessage(), e.toString());
    }


    /** What each getter returns, or the exception it throws, as text. */
    @SafeVarargs
    private static List<Object> each(ResultSet rs, Get... getters) {
        List<Object> out = new ArrayList<>();
        for (Get g : getters) {
            try {
                Object v = g.get(rs);
                out.add(v instanceof java.util.Date || v instanceof java.time.temporal.Temporal ? String.valueOf(v) : v);
            } catch (Exception e) {
                out.add(e.getClass().getName() + ": " + e.getMessage());
            }
        }
        return out;
    }

    static void register(Map<String, Scenario> s, String url, String user, String pass) {

        s.put("jdbc/exception-accessors", c -> {
            Throwable dup = caught(() -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", 1, "x",
                    BigDecimal.ONE));
            c.note("duplicate", PilotScenarios.accessors(dup));
            c.note("duplicate-is", Arrays.asList(dup instanceof DuplicateKeyException,
                    dup instanceof DataIntegrityViolationException, dup instanceof DataAccessException));
            c.note("duplicate-cause-sql", sqlAccessors((SQLException) dup.getCause()));
            Throwable fk = caught(() -> c.jdbc.update("INSERT INTO entry (account_id, amount) VALUES (?, ?)", 999,
                    BigDecimal.ONE));
            c.note("foreign-key", PilotScenarios.accessors(fk));
            c.note("foreign-key-class", fk.getClass() == DataIntegrityViolationException.class);

            BadSqlGrammarException bad = (BadSqlGrammarException) caught(() -> c.jdbc.queryForList("SELECT nope FROM account"));
            c.note("bad-grammar", PilotScenarios.accessors(bad));
            c.note("bad-grammar-sql", bad.getSql());
            c.note("bad-grammar-sql-exception", sqlAccessors(bad.getSQLException()));

            UncategorizedSQLException unc = (UncategorizedSQLException) caught(() -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'custom failure' USING ERRCODE = 'P0001'; END $$"));
            c.note("uncategorized", PilotScenarios.accessors(unc));
            c.note("uncategorized-sql", unc.getSql());
            c.note("uncategorized-sql-exception", sqlAccessors(unc.getSQLException()));

            EmptyResultDataAccessException empty = (EmptyResultDataAccessException) caught(
                    () -> c.jdbc.queryForObject("SELECT id FROM account WHERE id = 99", Integer.class));
            c.note("empty", PilotScenarios.accessors(empty));
            c.note("empty-sizes", Arrays.asList(empty.getExpectedSize(), empty.getActualSize()));
            IncorrectResultSizeDataAccessException many = (IncorrectResultSizeDataAccessException) caught(
                    () -> c.jdbc.queryForObject("SELECT id FROM account", Integer.class));
            c.note("many", PilotScenarios.accessors(many));
            c.note("many-sizes", Arrays.asList(many.getExpectedSize(), many.getActualSize()));
            IncorrectResultSetColumnCountException cols = (IncorrectResultSetColumnCountException) caught(
                    () -> c.jdbc.queryForObject("SELECT id, owner FROM account WHERE id = 1", Integer.class));
            c.note("column-count", PilotScenarios.accessors(cols));
            c.note("column-counts", Arrays.asList(cols.getExpectedCount(), cols.getActualCount()));

            Throwable batch = caught(() -> c.jdbc.batchUpdate("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)",
                    List.of(new Object[] {60, "b60", BigDecimal.ONE}, new Object[] {1, "dup", BigDecimal.ONE})));
            c.note("batch", PilotScenarios.accessors(batch));
            BatchUpdateException bue = (BatchUpdateException) batch.getCause();
            c.note("batch-cause", sqlAccessors(bue));
            c.note("batch-counts", bue.getUpdateCounts());
            c.note("batch-next", sqlAccessors(bue.getNextException()));

            Throwable api = caught(() -> c.jdbc.update("UPDATE account SET note = ? WHERE id = ?", "x"));
            c.note("too-few", PilotScenarios.accessors(api));
            Throwable type = caught(() -> c.jdbc.queryForObject("SELECT owner FROM account WHERE id = 1", Integer.class));
            c.note("type-mismatch", PilotScenarios.accessors(type));

            try (HikariDataSource down = new HikariDataSource()) {
                down.setJdbcUrl("jdbc:postgresql://127.0.0.1:1/none");
                down.setUsername(user);
                down.setPassword(pass);
                down.setConnectionTimeout(250);
                down.setInitializationFailTimeout(-1);
                down.setPoolName("down-pool");
                CannotGetJdbcConnectionException noCon = (CannotGetJdbcConnectionException) caught(
                        () -> new JdbcTemplate(down).queryForList("SELECT 1"));
                c.note("no-connection-class", noCon.getClass().getName());
                c.note("no-connection-message-start", noCon.getMessage().startsWith("Failed to obtain JDBC Connection"));
                c.note("no-connection-cause-class", noCon.getCause().getClass().getName());
            }

            Throwable unexpected = caught(() -> c.tx.required(() -> {
                caught(() -> c.tx.required(() -> {
                    throw new AppRuntimeProblem("inner");
                }));
                return null;
            }));
            c.note("unexpected-rollback", PilotScenarios.accessors(unexpected));
            c.note("unexpected-rollback-is", unexpected instanceof UnexpectedRollbackException);
            TransactionSystemException tse = (TransactionSystemException) caught(() -> c.tx.required(() -> {
                TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
                Object sp = st.createSavepoint();
                caught(() -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)"));
                st.releaseSavepoint(sp);
                return null;
            }));
            c.note("system", PilotScenarios.accessors(tse));
            c.note("system-original", tse.getOriginalException() == null ? null : tse.getOriginalException().toString());
            c.note("system-application", tse.getApplicationException() == null ? null
                    : tse.getApplicationException().toString());

            // Exceptions an application constructs itself.
            IllegalStateException why = new IllegalStateException("why");
            c.note("new-data-integrity", PilotScenarios.accessors(new DataIntegrityViolationException("made")));
            c.note("new-data-integrity-cause", PilotScenarios.accessors(new DataIntegrityViolationException("made", why)));
            c.note("new-duplicate-key", PilotScenarios.accessors(new DuplicateKeyException("dk", why)));
            c.note("new-empty-result", PilotScenarios.accessors(new EmptyResultDataAccessException(2)));
            c.note("new-empty-result-message", PilotScenarios.accessors(new EmptyResultDataAccessException("none", 3)));
            c.note("new-incorrect-size", PilotScenarios.accessors(new IncorrectResultSizeDataAccessException(1, 4)));
            c.note("new-incorrect-size-message", PilotScenarios.accessors(new IncorrectResultSizeDataAccessException("m", 1, 5)));
            SQLException sql = new SQLException("reason", "42P01", 7);
            sql.setNextException(new SQLException("next reason"));
            c.note("new-sql-exception", sqlAccessors(sql));
            c.note("new-sql-exception-plain", sqlAccessors(new SQLException("only reason")));
            c.note("new-sql-exception-state", sqlAccessors(new SQLException("r", "08006")));
            c.note("new-bad-grammar", PilotScenarios.accessors(new BadSqlGrammarException("task", "SELECT x", sql)));
            c.note("new-uncategorized", PilotScenarios.accessors(new UncategorizedSQLException("task", "SELECT y", sql)));
            c.note("new-uncategorized-null-sql", PilotScenarios.accessors(new UncategorizedSQLException("task", null, sql)));
            c.note("new-cannot-get", PilotScenarios.accessors(new CannotGetJdbcConnectionException("no", sql)));
            c.note("new-cannot-get-plain", PilotScenarios.accessors(new CannotGetJdbcConnectionException("no")));
            c.note("new-system", PilotScenarios.accessors(new TransactionSystemException("sys", why)));
            DataIntegrityViolationException nested = new DataIntegrityViolationException("outer",
                    new IllegalArgumentException("middle", why));
            c.note("nested-root", nested.getRootCause().toString());
            c.note("nested-most-specific", nested.getMostSpecificCause().toString());
            c.note("no-cause-root", new DataIntegrityViolationException("alone").getRootCause() == null);
            c.note("no-cause-most-specific", new DataIntegrityViolationException("alone").getMostSpecificCause().toString());
        });

        s.put("jdbc/time-edges", c -> {
            // Local times that do not exist or exist twice in the JVM's zone
            // (America/New_York), through every getter and setter.
            String[] stamps = {"2024-03-10 02:30:00", "2024-03-10 02:00:00", "2024-03-10 02:59:59.999999",
                    "2024-03-10 03:00:00", "2024-11-03 01:30:00", "2024-11-03 01:00:00", "2024-11-03 02:00:00",
                    "1883-11-18 12:00:00", "1883-11-18 12:03:58", "1900-01-01 00:00:00", "1582-10-10 12:00:00",
                    "1500-02-28 23:59:59", "0001-01-01 00:00:00", "0044-03-15 12:00:00 BC", "12345-06-07 08:09:10",
                    "infinity", "-infinity"};
            for (String stamp : stamps) {
                c.step("ts " + stamp, () -> c.jdbc.queryForObject("SELECT ?::timestamp", (rs, n) -> each(rs, r -> r.getString(1),
                        r -> r.getTimestamp(1), r -> r.getTimestamp(1).getTime(), r -> r.getDate(1), r -> r.getDate(1).getTime(),
                        r -> r.getTime(1), r -> r.getTime(1).getTime(), r -> r.getObject(1)), stamp));
                c.step("ts-ldt " + stamp, () -> c.jdbc.queryForObject("SELECT ?::timestamp",
                        (rs, n) -> rs.getObject(1, LocalDateTime.class), stamp));
                c.step("ts-ld " + stamp, () -> c.jdbc.queryForObject("SELECT ?::timestamp",
                        (rs, n) -> rs.getObject(1, LocalDate.class), stamp));
            }
            String[] zoned = {"2024-03-10 06:30:00+00", "2024-03-10 07:00:00+00", "2024-11-03 05:30:00+00",
                    "2024-11-03 06:30:00+00", "1883-11-18 17:00:00+00", "0001-01-01 00:00:00+00", "infinity", "-infinity"};
            for (String stamp : zoned) {
                c.step("tstz " + stamp, () -> c.jdbc.queryForObject("SELECT ?::timestamptz", (rs, n) -> each(rs, r -> r.getString(1),
                        r -> r.getTimestamp(1), r -> r.getTimestamp(1).getTime(), r -> r.getDate(1), r -> r.getDate(1).getTime(),
                        r -> r.getTime(1), r -> r.getTime(1).getTime(), r -> r.getObject(1)), stamp));
                c.step("tstz-odt " + stamp, () -> c.jdbc.queryForObject("SELECT ?::timestamptz",
                        (rs, n) -> rs.getObject(1, OffsetDateTime.class), stamp));
                c.step("tstz-instant " + stamp, () -> c.jdbc.queryForObject("SELECT ?::timestamptz", Instant.class, stamp));
            }
            String[] dates = {"2024-03-10", "2024-11-03", "1883-11-18", "1582-10-10", "0001-01-01", "0044-03-15 BC",
                    "12345-06-07", "infinity", "-infinity"};
            for (String date : dates) {
                c.step("date " + date, () -> c.jdbc.queryForObject("SELECT ?::date", (rs, n) -> each(rs, r -> r.getString(1),
                        r -> r.getDate(1), r -> r.getDate(1).getTime(), r -> r.getTimestamp(1), r -> r.getTimestamp(1).getTime(),
                        r -> r.getObject(1)), date));
                c.step("date-ld " + date, () -> c.jdbc.queryForObject("SELECT ?::date",
                        (rs, n) -> rs.getObject(1, LocalDate.class), date));
            }
            String[] times = {"00:00:00", "23:59:59.999999", "24:00:00", "02:30:00", "12:00:00.5"};
            for (String time : times) {
                c.step("time " + time, () -> c.jdbc.queryForObject("SELECT ?::time", (rs, n) -> each(rs, r -> r.getString(1),
                        r -> r.getTime(1), r -> r.getTime(1).getTime(), r -> r.getTimestamp(1), r -> r.getObject(1)), time));
                c.step("time-lt " + time, () -> c.jdbc.queryForObject("SELECT ?::time",
                        (rs, n) -> rs.getObject(1, LocalTime.class), time));
            }
            for (String time : new String[] {"13:45:10+02", "00:00:00-05", "24:00:00+00"}) {
                c.step("timetz " + time, () -> c.jdbc.queryForObject("SELECT ?::timetz", (rs, n) -> each(rs, r -> r.getString(1),
                        r -> r.getTime(1), r -> r.getTime(1).getTime(), r -> r.getObject(1)), time));
                c.step("timetz-ot " + time, () -> c.jdbc.queryForObject("SELECT ?::timetz",
                        (rs, n) -> rs.getObject(1, java.time.OffsetTime.class), time));
            }
            // Binding: what each Java value becomes on the server.
            String probe = "SELECT pg_typeof(v)::text || '|' || v::text FROM (SELECT ? AS v) t";
            Map<String, Object> binds = new LinkedHashMap<>();
            binds.put("timestamp-gap", Timestamp.valueOf("2024-03-10 02:30:00"));
            binds.put("timestamp-overlap", Timestamp.valueOf("2024-11-03 01:30:00"));
            binds.put("timestamp-overlap-late", new Timestamp(Instant.parse("2024-11-03T06:30:00Z").toEpochMilli()));
            binds.put("timestamp-nanos", Timestamp.valueOf("2024-02-29 13:45:10.123456789"));
            binds.put("timestamp-old", Timestamp.valueOf("1500-02-28 23:59:59"));
            binds.put("timestamp-lmt", Timestamp.valueOf("1883-11-18 12:00:00"));
            binds.put("timestamp-year-1", Timestamp.valueOf("0001-01-01 00:00:00"));
            binds.put("timestamp-negative-millis", new Timestamp(-62198755200000L));
            binds.put("sql-date-gap-day", java.sql.Date.valueOf("2024-03-10"));
            binds.put("sql-date-old", java.sql.Date.valueOf("1500-02-28"));
            binds.put("sql-date-year-1", java.sql.Date.valueOf("0001-01-01"));
            binds.put("sql-date-millis", new java.sql.Date(1709214310500L));
            binds.put("sql-time", java.sql.Time.valueOf("23:59:59"));
            binds.put("sql-time-millis", new java.sql.Time(1709214310500L));
            binds.put("util-date-gap", new java.util.Date(Instant.parse("2024-03-10T07:00:00Z").toEpochMilli()));
            binds.put("util-date-old", new java.util.Date(-14830974000000L));
            binds.put("local-date-time-gap", LocalDateTime.of(2024, 3, 10, 2, 30));
            binds.put("local-date-time-nanos-round", LocalDateTime.of(2024, 2, 29, 23, 59, 59, 999999500));
            binds.put("local-date-time-old", LocalDateTime.of(1500, 2, 28, 23, 59, 59));
            binds.put("local-date-time-bc", LocalDateTime.of(-43, 3, 15, 12, 0));
            binds.put("local-date-time-year-12345", LocalDateTime.of(12345, 6, 7, 8, 9, 10));
            binds.put("local-date-time-max", LocalDateTime.MAX);
            binds.put("local-date-time-min", LocalDateTime.MIN);
            binds.put("local-date-max", LocalDate.MAX);
            binds.put("local-date-min", LocalDate.MIN);
            binds.put("local-date-bc", LocalDate.of(-43, 3, 15));
            binds.put("local-date-year-12345", LocalDate.of(12345, 6, 7));
            binds.put("local-time-max", LocalTime.MAX);
            binds.put("local-time-nanos-round", LocalTime.of(23, 59, 59, 999999500));
            binds.put("local-time-midnight", LocalTime.MIDNIGHT);
            binds.put("offset-date-time-max", OffsetDateTime.MAX);
            binds.put("offset-date-time-min", OffsetDateTime.MIN);
            binds.put("offset-date-time-seconds-offset", OffsetDateTime.of(2024, 1, 1, 0, 0, 0, 0,
                    ZoneOffset.ofHoursMinutesSeconds(5, 30, 15)));
            binds.put("offset-date-time-nanos-round", OffsetDateTime.of(2024, 12, 31, 23, 59, 59, 999999500, ZoneOffset.UTC));
            binds.put("instant-nanos", Instant.parse("2024-02-29T13:45:10.123456789Z"));
            binds.put("instant-old", Instant.parse("1500-02-28T23:59:59Z"));
            for (Map.Entry<String, Object> e : binds.entrySet()) {
                c.step("bind " + e.getKey(), () -> c.jdbc.queryForObject(probe, String.class, e.getValue()));
            }
            c.step("bind typed timestamp from string", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.TIMESTAMP, "2024-03-10 02:30:00")));
            c.step("bind typed date from timestamp", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.DATE, Timestamp.valueOf("2024-03-10 23:30:00"))));
            c.step("bind typed timestamp from util date", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.TIMESTAMP, new java.util.Date(1709214310500L))));
            c.step("bind typed time from local time", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.TIME, LocalTime.of(1, 2, 3, 4000))));
            // The toString of java.sql values an application prints.
            c.note("timestamp-to-string", Arrays.asList(new Timestamp(0L).toString(), new Timestamp(1L).toString(),
                    new Timestamp(-1L).toString(), Timestamp.valueOf("2024-01-01 00:00:00.1").toString(),
                    new Timestamp(253402300800000L).toString(), new java.sql.Date(0L).toString(),
                    new java.sql.Time(0L).toString(), new java.sql.Date(-62135751600000L).toString()));
        });

        s.put("jdbc/number-edges", c -> {
            String[] numerics = {"1.9", "-1.9", "0.5", "2147483647", "2147483648", "-2147483649", "32768", "128", "-129",
                    "9223372036854775807", "9223372036854775808", "1e30", "0.000001", "NaN", "1e-400", "-0.0"};
            for (String n : numerics) {
                c.step("numeric " + n, () -> c.jdbc.queryForObject("SELECT ?::numeric", (rs, row) -> each(rs, r -> r.getString(1), r -> r.getByte(1), r -> r.getShort(1), r -> r.getInt(1), r -> r.getLong(1), r -> r.getFloat(1), r -> r.getDouble(1), r -> r.getBigDecimal(1), r -> r.getBoolean(1), r -> r.getObject(1)), n));
            }
            String[] floats = {"1e20", "-1e20", "NaN", "Infinity", "-Infinity", "1.5", "-2.5", "2147483647.5", "1e-320",
                    "0.1", "100", "1e7", "1.0E-5", "123456789.125", "3.4028235e38", "9007199254740993"};
            for (String f : floats) {
                c.step("float8 " + f, () -> c.jdbc.queryForObject("SELECT ?::float8", (rs, row) -> each(rs, r -> r.getString(1), r -> r.getByte(1), r -> r.getShort(1), r -> r.getInt(1), r -> r.getLong(1), r -> r.getFloat(1), r -> r.getDouble(1), r -> r.getBigDecimal(1), r -> r.getBoolean(1), r -> r.getObject(1)), f));
                c.step("float8-string " + f, () -> c.jdbc.queryForObject("SELECT ?::float8", (rs, row) ->
                        String.valueOf(rs.getDouble(1)) + "|" + String.valueOf(rs.getFloat(1)), f));
                c.step("float4 " + f, () -> c.jdbc.queryForObject("SELECT ?::float4", (rs, row) ->
                        rs.getString(1) + "|" + String.valueOf(rs.getObject(1)) + "|" + String.valueOf(rs.getDouble(1)), f));
            }
            String[] texts = {"12", " 12 ", "+12", "12.0", "1e2", "0x10", "", "true", "TRUE", "t", "yes", "on", "1", "0",
                    "false", "f", "no", "off", "2", "y", "１２", "9223372036854775808", "1_000", "١٢"};
            for (String t : texts) {
                c.step("text [" + t + "]", () -> c.jdbc.queryForObject("SELECT ?::text", (rs, row) -> each(rs, r -> r.getInt(1), r -> r.getLong(1), r -> r.getDouble(1), r -> r.getBigDecimal(1), r -> r.getBoolean(1)), t));
            }
            // Spring's number conversions on the way out of a single-column query.
            Object[][] conversions = {
                    {"SELECT 2147483648::bigint", Integer.class}, {"SELECT 40000", Short.class}, {"SELECT 200", Byte.class},
                    {"SELECT 1.9::numeric", Integer.class}, {"SELECT 1.9::float8", Long.class},
                    {"SELECT 'NaN'::float8", Integer.class}, {"SELECT 1e20::float8", Long.class},
                    {"SELECT 1e400::numeric", Double.class}, {"SELECT 16777217", Float.class},
                    {"SELECT 9223372036854775807", Double.class}, {"SELECT 1.10::numeric", String.class},
                    {"SELECT 1e10::float8", String.class}, {"SELECT 0.1::float4", Double.class},
                    {"SELECT 0.1::float4", BigDecimal.class}, {"SELECT 1e10::float8", BigDecimal.class},
                    {"SELECT 255", java.math.BigInteger.class}, {"SELECT 1.5::numeric", java.math.BigInteger.class},
                    {"SELECT 3", Number.class}, {"SELECT 3::int8", Number.class}, {"SELECT 1.5::float4", Number.class},
                    {"SELECT '12'", Integer.class}, {"SELECT ' 12 '", Integer.class}, {"SELECT '0x1F'", Integer.class},
                    {"SELECT '1e2'", Double.class}, {"SELECT '1_0'", Long.class}, {"SELECT ''", Integer.class},
                    {"SELECT '#FF'", Integer.class}, {"SELECT '-0x10'", Long.class}, {"SELECT '010'", Integer.class},
            };
            for (Object[] conv : conversions) {
                Class<?> type = (Class<?>) conv[1];
                c.step(conv[0] + " as " + type.getSimpleName(), () -> c.jdbc.queryForObject((String) conv[0], type));
            }
            // Values out of range for the column or the declared SQL type.
            String probe = TypeScenarios.PROBE;
            c.step("long as INTEGER", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.INTEGER, 9000000000L)));
            c.step("int as SMALLINT", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.SMALLINT, 70000)));
            c.step("double as INTEGER", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.INTEGER, 1.9d)));
            c.step("decimal as BIGINT", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.BIGINT, new BigDecimal("12.7"))));
            c.step("string as DOUBLE", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.DOUBLE, "1e3")));
            c.step("nan as NUMERIC", () -> c.jdbc.queryForObject(probe, String.class,
                    new SqlParameterValue(Types.NUMERIC, Double.NaN)));
            c.step("float bind", () -> c.jdbc.queryForObject(probe, String.class, 0.1f));
            c.step("double bind", () -> c.jdbc.queryForList(
                    "SELECT pg_typeof(v)::text || '|' || v::text FROM unnest(ARRAY[?, ?, ?, ?, ?, ?]) v", String.class,
                    1.0e10d, 1.0e-5d, 100.0d, Double.MIN_VALUE, Double.MAX_VALUE, -0.0d));
            c.step("float specials bind", () -> c.jdbc.queryForList(
                    "SELECT v::text FROM unnest(ARRAY[?, ?, ?]) v", String.class,
                    Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY));
            c.step("int4 overflow in column", () -> c.jdbc.update("UPDATE typed SET c_int4 = ? WHERE id = 1", 9000000000L));
            c.step("int2 overflow in column", () -> c.jdbc.update("UPDATE typed SET c_int2 = ? WHERE id = 1", 70000));
        });

        s.put("jdbc/string-edges", c -> {
            // Lengths are counted in UTF-16 units by Java and in bytes or runes elsewhere.
            String[] values = {"é", "é", "😀", "ß", "İ", "ǅ", "a", "", "ab", "\t"};
            for (String v : values) {
                c.step("char of [" + v + "]", () -> c.jdbc.queryForObject("SELECT ?::text", Character.class, v));
                c.step("char type of [" + v + "]", () -> c.jdbc.queryForObject("SELECT ?::text", char.class, v));
            }
            c.step("character-param", () -> c.jdbc.queryForObject(TypeScenarios.PROBE, String.class, 'é'));
            c.step("character-as-char", () -> c.jdbc.queryForObject(TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.CHAR, 'x')));
            c.step("varchar-length", () -> c.jdbc.update("UPDATE entry SET memo = ? WHERE id = 1", "😀😀😀😀😀😀😀😀😀😀😀"));
            c.step("varchar-length-21", () -> c.jdbc.update("UPDATE entry SET memo = ? WHERE id = 1",
                    "ééééééééééééééééééééé"));
            // Case-insensitive column maps with letters whose case mapping is not ASCII.
            Map<String, Object> m = c.jdbc.queryForMap(
                    "SELECT 1 AS \"İD\", 2 AS \"straße\", 3 AS \"ΣΊΣΥΦΟΣ\", 4 AS \"ǅ\", 5 AS \"i\"");
            c.note("map-keys", new ArrayList<>(m.keySet()));
            for (String k : List.of("İD", "i̇d", "id", "ID", "STRASSE", "STRAßE", "σίσυφος", "σίσυφοσ", "ǆ", "Ǆ", "I", "ı")) {
                c.note("map-get " + k, m.get(k));
            }
            c.step("find-column-unicode", () -> c.jdbc.query(
                    "SELECT 1 AS \"İD\", 2 AS \"straße\", 3 AS \"ΣΊΣΥΦΟΣ\", 4 AS \"K\"", rs -> {
                        rs.next();
                        List<Object> out = new ArrayList<>();
                        for (String k : List.of("İD", "i̇d", "id", "STRASSE", "STRAßE", "σίσυφος", "K", "k")) {
                            try {
                                out.add(rs.findColumn(k));
                            } catch (SQLException e) {
                                out.add(e.getMessage());
                            }
                        }
                        return out;
                    }));
            // Named parameter names that are not plain ASCII identifiers.
            Map<String, Object> p = new LinkedHashMap<>();
            p.put("größe", 1);
            p.put("x1", 2);
            p.put("_u", 3);
            p.put("a.b", 4);
            p.put("名前", 5);
            c.step("named-unicode", () -> c.named.queryForObject("SELECT :größe + :x1 + :_u + :名前", p, Integer.class));
            c.step("named-dotted", () -> c.named.queryForObject("SELECT :a.b + 0", p, Integer.class));
            c.step("named-braced", () -> c.named.queryForObject("SELECT :{a.b} + :{x1}", p, Integer.class));
            c.step("named-adjacent", () -> c.named.queryForObject("SELECT :x1:x1", p, Integer.class));
            c.step("named-emoji-literal", () -> c.named.queryForObject("SELECT '😀:x1' || :x1", p, String.class));
            // Text the driver quotes into an error message for a failed batch.
            c.step("batch-literals", () -> c.jdbc.batchUpdate("INSERT INTO account (id, owner, balance, note) VALUES (?, ?, ?, ?)",
                    List.<Object[]>of(new Object[] {1, "o'q\\b😀", new BigDecimal("1.50"), "line\nbreak\ttab"})));
            c.step("upper-lower", () -> c.jdbc.queryForObject("SELECT upper(?) || lower(?)", String.class, "straße", "İ"));
            c.step("bytea-escape", () -> c.jdbc.queryForObject(TypeScenarios.PROBE, String.class, (Object) new byte[] {0, 39, 92, -1}));
        });

        s.put("jdbc/batch-boundaries", c -> {
            String ins = "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)";
            // The driver sends a Sync, which commits in auto-commit, after a
            // fixed number of batch entries: where exactly, shown by which
            // rows survive a failure at each position.
            for (int failAt : new int[] {254, 255, 256, 257, 510, 511, 512}) {
                List<Object[]> rows = new ArrayList<>();
                for (int i = 0; i < 520; i++) {
                    rows.add(new Object[] {i == failAt ? 1 : 2000 + i, "r" + failAt + "-" + i, BigDecimal.ONE});
                }
                c.step("fail-at-" + failAt, () -> {
                    try {
                        c.jdbc.batchUpdate(ins, rows);
                        return "no failure";
                    } catch (DataAccessException e) {
                        int[] counts = ((BatchUpdateException) e.getCause()).getUpdateCounts();
                        int ok = 0;
                        int firstFailed = -1;
                        for (int i = 0; i < counts.length; i++) {
                            if (counts[i] == 1) {
                                ok++;
                            } else if (firstFailed < 0) {
                                firstFailed = i;
                            }
                        }
                        return e.getClass().getSimpleName() + " counts=" + counts.length + " ok=" + ok + " firstFailed="
                                + firstFailed;
                    }
                });
                c.step("survivors-" + failAt, () -> c.jdbc.queryForObject(
                        "SELECT count(*) || '/' || coalesce(max(id), 0) FROM account WHERE id >= 2000", String.class));
                c.jdbc.update("DELETE FROM account WHERE id >= 2000");
            }
            // The same with a statement that returns keys, and with static statements.
            List<Object[]> whats = new ArrayList<>();
            for (int i = 0; i < 300; i++) {
                whats.add(new Object[] {"w" + i});
            }
            c.step("static-batch-300", () -> {
                String[] sql = new String[300];
                for (int i = 0; i < 300; i++) {
                    sql[i] = i == 280 ? "INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)"
                            : "INSERT INTO audit (what) VALUES ('s" + i + "')";
                }
                try {
                    c.jdbc.batchUpdate(sql);
                    return "no failure";
                } catch (DataAccessException e) {
                    return e.getClass().getSimpleName();
                }
            });
            c.step("static-survivors", () -> c.jdbc.queryForObject("SELECT count(*) FROM audit", Integer.class));
            c.step("named-batch-300", () -> {
                @SuppressWarnings("unchecked")
                Map<String, Object>[] maps = new Map[300];
                for (int i = 0; i < 300; i++) {
                    maps[i] = Map.of("id", i == 290 ? 1 : 3000 + i, "o", "n" + i, "b", BigDecimal.ONE);
                }
                try {
                    c.named.batchUpdate("INSERT INTO account (id, owner, balance) VALUES (:id, :o, :b)", maps);
                    return "no failure";
                } catch (DataAccessException e) {
                    return e.getClass().getSimpleName();
                }
            });
            c.step("named-survivors", () -> c.jdbc.queryForObject("SELECT count(*) FROM account WHERE id >= 3000",
                    Integer.class));
            c.jdbc.update("DELETE FROM account WHERE id >= 3000");
            // Batches of batches: the sizes Spring cuts and the counts it returns.
            List<Integer> ids = new ArrayList<>();
            for (int i = 0; i < 7; i++) {
                ids.add(4000 + i);
            }
            c.step("batch-size-3", () -> c.jdbc.batchUpdate(ins, ids, 3, (ps, id) -> {
                ps.setInt(1, id);
                ps.setString(2, "s" + id);
                ps.setBigDecimal(3, BigDecimal.ONE);
            }));
            c.step("batch-size-3-second-fails", () -> c.jdbc.batchUpdate(ins, List.of(4100, 4101, 4102, 4103, 1, 4105, 4106),
                    3, (ps, id) -> {
                        ps.setInt(1, id);
                        ps.setString(2, "t" + id);
                        ps.setBigDecimal(3, BigDecimal.ONE);
                    }));
            c.step("batch-size-first-fails", () -> c.jdbc.batchUpdate(ins, List.of(1, 4201, 4202, 4203), 2, (ps, id) -> {
                ps.setInt(1, id);
                ps.setString(2, "u" + id);
                ps.setBigDecimal(3, BigDecimal.ONE);
            }));
            c.step("after-batches", () -> c.jdbc.queryForList("SELECT id FROM account WHERE id >= 4000 ORDER BY id",
                    Integer.class));
            // The driver's message for a failed entry past the thousandth: how it prints the index.
            c.step("entry-number-in-message", () -> c.tx.required(() -> {
                List<Object[]> rows = new ArrayList<>();
                for (int i = 0; i < 1300; i++) {
                    rows.add(new Object[] {i == 1234 ? 1 : 5000 + i, "m" + i, BigDecimal.ONE});
                }
                try {
                    c.jdbc.batchUpdate(ins, rows);
                    return "no failure";
                } catch (DataAccessException e) {
                    String message = e.getCause().getMessage();
                    return message.substring(0, message.indexOf(" was aborted"));
                }
            }));
            c.step("parameter-number-in-message", () -> {
                StringBuilder sql = new StringBuilder("SELECT 0");
                for (int i = 0; i < 1100; i++) {
                    sql.append(" + ?");
                }
                Object[] args = new Object[1050];
                Arrays.fill(args, 1);
                return c.jdbc.queryForObject(sql.toString(), Integer.class, args);
            });
        });

        s.put("tx/default-timeout-edges", c -> {
            // A default timeout of zero is a timeout: the first statement finds it expired.
            JdbcTransactionManager zero = new JdbcTransactionManager(c.dataSource);
            zero.setDefaultTimeout(0);
            c.note("zero-default", zero.getDefaultTimeout());
            TransactionTemplate zeroTt = new TransactionTemplate(zero);
            c.step("zero-default-statement", () -> zeroTt.execute(st -> TxScenarios.audit(c, "zero-1")));
            c.step("zero-default-no-statement", () -> zeroTt.execute(st -> "nothing run"));
            TransactionTemplate override = new TransactionTemplate(zero);
            override.setTimeout(5);
            c.step("definition-overrides-zero", () -> override.execute(st -> TxScenarios.audit(c, "zero-2")));
            c.run("negative-default", () -> new JdbcTransactionManager(c.dataSource).setDefaultTimeout(-2));
            JdbcTransactionManager none = new JdbcTransactionManager(c.dataSource);
            none.setDefaultTimeout(-1);
            c.step("minus-one-is-none", () -> new TransactionTemplate(none).execute(st -> TxScenarios.audit(c, "none-1")));
            c.note("none-default", none.getDefaultTimeout());
            c.note("rollback-on-commit-failure-default", none.isRollbackOnCommitFailure());
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("jdbc/statement-timeouts", c -> {
            c.step("statement-timeout", () -> c.jdbc.execute((StatementCallback<Integer>) st -> {
                st.setQueryTimeout(1);
                try (ResultSet rs = st.executeQuery("SELECT 1 FROM pg_sleep(3)")) {
                    rs.next();
                    return rs.getInt(1);
                }
            }));
            c.step("statement-within-timeout", () -> c.jdbc.execute((StatementCallback<Integer>) st -> {
                st.setQueryTimeout(5);
                try (ResultSet rs = st.executeQuery("SELECT 7 FROM pg_sleep(0.1)")) {
                    rs.next();
                    return rs.getInt(1);
                }
            }));
            c.step("statement-timeout-zero", () -> c.jdbc.execute((StatementCallback<Integer>) st -> {
                st.setQueryTimeout(0);
                return st.getQueryTimeout();
            }));
            c.step("statement-timeout-negative", () -> c.jdbc.execute((StatementCallback<Integer>) st -> {
                st.setQueryTimeout(-1);
                return st.getQueryTimeout();
            }));
            c.step("prepared-timeout", () -> c.jdbc.execute("SELECT ? FROM pg_sleep(3)",
                    (PreparedStatementCallback<Integer>) ps -> {
                        ps.setQueryTimeout(1);
                        ps.setInt(1, 5);
                        try (ResultSet rs = ps.executeQuery()) {
                            rs.next();
                            return rs.getInt(1);
                        }
                    }));
            c.step("update-timeout", () -> c.jdbc.execute((StatementCallback<Integer>) st -> {
                st.setQueryTimeout(1);
                return st.executeUpdate("UPDATE account SET note = 'slow' FROM pg_sleep(3) WHERE id = 1");
            }));
            c.step("connection-usable-after", () -> c.jdbc.queryForObject("SELECT note FROM account WHERE id = 1", String.class));
            JdbcTemplate timed = new JdbcTemplate(c.dataSource);
            timed.setQueryTimeout(1);
            c.note("template-timeout", timed.getQueryTimeout());
            c.step("template-timeout-query", () -> timed.queryForObject("SELECT 1 FROM pg_sleep(3)", Integer.class));
            c.step("template-timeout-update", () -> timed.update("UPDATE account SET note = ? FROM pg_sleep(3) WHERE id = 2", "x"));
            c.step("template-within", () -> timed.queryForObject("SELECT 2", Integer.class));
            // In a transaction the timed-out statement leaves it aborted.
            c.step("timeout-in-transaction", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "before-timeout");
                try {
                    timed.queryForObject("SELECT 1 FROM pg_sleep(3)", Integer.class);
                } catch (DataAccessException e) {
                    c.note("inner", e.getClass().getName());
                }
                return TxScenarios.audit(c, "after-timeout");
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("tx/timeout-cancels-statement", c -> {
            // A transaction's time to live becomes each statement's query timeout.
            c.step("statement-outlives-deadline", () -> c.tx.timeoutOneSecond(() -> {
                TxScenarios.audit(c, "before-slow");
                return c.jdbc.queryForObject("SELECT 1 FROM pg_sleep(3)", Integer.class);
            }));
            c.step("slow-update-outlives-deadline", () -> c.tx.timeoutOneSecond(
                    () -> c.jdbc.update("UPDATE account SET note = ? FROM pg_sleep(3) WHERE id = 1", "late")));
            c.step("caught-then-continue", () -> c.tx.timeoutOneSecond(() -> {
                try {
                    c.jdbc.queryForObject("SELECT 1 FROM pg_sleep(3)", Integer.class);
                } catch (DataAccessException e) {
                    c.note("caught", e.getClass().getName());
                }
                return TxScenarios.audit(c, "after-cancel");
            }));
            TransactionTemplate tt = new TransactionTemplate(c.tm);
            tt.setTimeout(2);
            c.step("two-statements-share-deadline", () -> tt.execute(st -> {
                c.jdbc.queryForObject("SELECT 1 FROM pg_sleep(1.2)", Integer.class);
                return c.jdbc.queryForObject("SELECT 2 FROM pg_sleep(3)", Integer.class);
            }));
            c.step("raw-statement-not-timed", () -> c.tx.timeoutOneSecond(() -> c.jdbc.execute((Connection con) -> {
                try (Statement st = con.createStatement(); ResultSet rs = st.executeQuery("SELECT 3 FROM pg_sleep(1.5)")) {
                    rs.next();
                    return rs.getInt(1);
                }
            })));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("tx/savepoint-failures", c -> {
            // A nested scope that swallows a failed statement and returns:
            // the savepoint cannot be released in the aborted transaction.
            c.step("nested-swallows-failure", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "outer");
                c.step("nested", () -> c.tx.nested(() -> {
                    try {
                        c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                    } catch (DataAccessException e) {
                        c.note("swallowed", e.getClass().getName());
                    }
                    return "nested-returned";
                }));
                return "outer-returned";
            }));
            c.peer("peer-1", TxScenarios.WHATS);
            c.step("create-in-aborted", () -> c.tx.required(() -> {
                TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
                TxScenarios.audit(c, "x");
                try {
                    c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                } catch (DataAccessException e) {
                    c.note("swallowed-2", e.getClass().getName());
                }
                c.step("create", () -> st.createSavepoint() != null);
                return "done";
            }));
            c.step("rollback-to-released", () -> c.tx.required(() -> {
                TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
                TxScenarios.audit(c, "y");
                Object sp = st.createSavepoint();
                st.releaseSavepoint(sp);
                c.run("rollback-released", () -> st.rollbackToSavepoint(sp));
                c.run("release-again", () -> st.releaseSavepoint(sp));
                return "done";
            }));
            c.step("rollback-to-in-aborted", () -> c.tx.required(() -> {
                TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
                Object sp = st.createSavepoint();
                TxScenarios.audit(c, "z");
                try {
                    c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                } catch (DataAccessException e) {
                    c.note("swallowed-3", e.getClass().getName());
                }
                c.run("rollback-to", () -> st.rollbackToSavepoint(sp));
                c.run("release-after-rollback", () -> st.releaseSavepoint(sp));
                return TxScenarios.audit(c, "z-after");
            }));
            c.step("nested-in-nested-inner-aborts", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "n0");
                c.step("level-1", () -> c.tx.nested(() -> {
                    TxScenarios.audit(c, "n1");
                    c.step("level-2", () -> c.tx.nested(() -> {
                        try {
                            c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                        } catch (DataAccessException e) {
                            c.note("swallowed-4", e.getClass().getName());
                        }
                        return "l2";
                    }));
                    return "l1";
                }));
                return "l0";
            }));
            c.step("raw-connection-savepoints", () -> c.jdbc.execute((Connection con) -> {
                con.setAutoCommit(false);
                List<Object> out = new ArrayList<>();
                try (Statement st = con.createStatement()) {
                    st.executeUpdate("INSERT INTO audit (what) VALUES ('raw-1')");
                    java.sql.Savepoint sp = con.setSavepoint();
                    out.add(sp.getSavepointId());
                    try {
                        st.executeUpdate("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                    } catch (SQLException e) {
                        out.add(e.getSQLState());
                    }
                    try {
                        con.releaseSavepoint(sp);
                    } catch (SQLException e) {
                        out.add(e.getClass().getName() + "|" + e.getSQLState() + "|" + e.getMessage());
                    }
                    con.rollback(sp);
                    try {
                        con.rollback(sp);
                        con.releaseSavepoint(sp);
                        con.releaseSavepoint(sp);
                    } catch (SQLException e) {
                        out.add(e.getClass().getName() + "|" + e.getSQLState() + "|" + e.getMessage());
                    }
                    st.executeUpdate("INSERT INTO audit (what) VALUES ('raw-2')");
                    con.commit();
                } finally {
                    con.setAutoCommit(true);
                }
                return out;
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("jdbc/label-lookups", c -> {
            String sql = "SELECT 1 AS x, 2 AS \"X\", 3 AS dup, 4 AS dup, 5 AS \"Dup\", 'v' AS \"with space\", 7 AS \"UPPER\"";
            c.step("getters-by-label", () -> c.jdbc.query(sql, rs -> {
                rs.next();
                List<Object> out = new ArrayList<>();
                for (String label : List.of("x", "X", "dup", "DUP", "Dup", "with space", "WITH SPACE", "upper", "Upper",
                        "missing", "")) {
                    try {
                        out.add(label + "=" + rs.getObject(label) + "@" + rs.findColumn(label));
                    } catch (SQLException e) {
                        out.add(label + ": " + e.getSQLState() + " " + e.getMessage());
                    }
                }
                return out;
            }));
            c.step("int-by-label", () -> c.jdbc.query(sql, rs -> {
                rs.next();
                return Arrays.asList(rs.getInt("X"), rs.getString("DUP"), rs.getLong("upper"), rs.getString("With Space"));
            }));
            c.step("metadata", () -> c.jdbc.query(sql, rs -> {
                java.sql.ResultSetMetaData md = rs.getMetaData();
                List<Object> out = new ArrayList<>();
                for (int i = 1; i <= md.getColumnCount(); i++) {
                    out.add(md.getColumnLabel(i) + "/" + md.getColumnName(i) + "/" + md.getColumnTypeName(i));
                }
                return out;
            }));
            c.step("list-of-maps", () -> c.jdbc.queryForList(sql));
            c.step("missing-label-translated", () -> c.jdbc.query("SELECT 1 AS a", (rs, n) -> rs.getInt("b")));
            c.step("index-out-of-range", () -> c.jdbc.query("SELECT 1 AS a", (rs, n) -> rs.getInt(2)));
            c.step("index-zero", () -> c.jdbc.query("SELECT 1 AS a", (rs, n) -> rs.getInt(0)));
        });

        // pgjdbc executes a statement text as a one-shot statement the first
        // four times on a connection and as a named, server-prepared one from
        // the fifth; from the sixth the results of most column types arrive
        // in binary form, which several getters read differently. These are
        // the getter matrices of jdbc/resultset-getters and
        // jdbc/resultset-get-object-class on a statement that has been
        // executed often enough.
        s.put("jdbc/warm-getters", c -> {
            String sql = "SELECT * FROM typed WHERE id = ? /* warm getters */";
            for (int i = 0; i < 6; i++) {
                c.jdbc.queryForList(sql, 1);
            }
            for (int id = 1; id <= 2; id++) {
                int row = id;
                c.jdbc.query(sql, rs -> {
                    rs.next();
                    for (String column : TypeScenarios.COLUMNS) {
                        for (Map.Entry<String, TypeScenarios.Getter> g : TypeScenarios.GETTERS.entrySet()) {
                            c.step("r" + row + "." + column + "." + g.getKey(),
                                    () -> Arrays.asList(g.getValue().get(rs, column), rs.wasNull()));
                        }
                    }
                    return null;
                }, id);
            }
        });

        s.put("jdbc/warm-get-object-class", c -> {
            String sql = "SELECT * FROM typed WHERE id = ? /* warm classes */";
            for (int i = 0; i < 6; i++) {
                c.jdbc.queryForList(sql, 1);
            }
            for (int id = 1; id <= 2; id++) {
                int row = id;
                c.jdbc.query(sql, rs -> {
                    rs.next();
                    for (String column : TypeScenarios.COLUMNS) {
                        for (Map.Entry<String, Class<?>> k : TypeScenarios.CLASSES.entrySet()) {
                            c.step("r" + row + "." + column + "." + k.getKey(),
                                    () -> Arrays.asList(rs.getObject(column, k.getValue()), rs.wasNull()));
                        }
                    }
                    return null;
                }, id);
            }
        });

        // The count is per connection and per statement text: the same
        // query, read after each of its first eight executions.
        s.put("jdbc/warm-threshold", c -> {
            // Values the two forms print differently: 100 as a double is
            // "100" in the server's text and "100.0" from Java, and 0.1
            // as a real widens to a different double than its text parses to.
            c.jdbc.update("UPDATE typed SET c_float8 = 100, c_float4 = 0.1 WHERE id = 1");
            for (int i = 1; i <= 8; i++) {
                int n = i;
                c.step("execution-" + n, () -> c.jdbc.queryForObject(
                        "SELECT c_float8, c_float4, c_numeric, c_int4 FROM typed WHERE id = ? /* threshold */",
                        (rs, row) -> rs.getString(1) + "|" + rs.getString(2) + "|" + rs.getBigDecimal(1) + "|" + rs.getDouble(2)
                                + "|" + rs.getString(3) + "|" + rs.getString(4), 1));
            }
            // A static statement is never prepared on the server.
            for (int i = 1; i <= 7; i++) {
                int n = i;
                c.step("static-" + n, () -> c.jdbc.queryForObject(
                        "SELECT c_float8, c_float4 FROM typed WHERE id = 1 /* static */",
                        (rs, row) -> rs.getString(1) + "|" + rs.getString(2) + "|" + rs.getBigDecimal(1)));
            }
            // In a transaction, and on the connection of another thread.
            c.step("in-transaction", () -> c.tx.required(() -> c.jdbc.queryForObject(
                    "SELECT c_float8, c_float4, c_numeric, c_int4 FROM typed WHERE id = ? /* threshold */",
                    (rs, row) -> rs.getString(1) + "|" + rs.getBigDecimal(1), 1)));
            c.step("requires-new-other-connection", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "hold");
                return c.tx.requiresNew(() -> c.jdbc.queryForObject(
                        "SELECT c_float8, c_float4, c_numeric, c_int4 FROM typed WHERE id = ? /* threshold */",
                        (rs, row) -> rs.getString(1) + "|" + rs.getBigDecimal(1), 1));
            }));
            // The same text with a parameter of another type.
            for (int i = 1; i <= 7; i++) {
                int n = i;
                Object arg = (n % 2 == 0) ? (Object) "1" : (Object) 1;
                c.step("alternating-types-" + n, () -> c.jdbc.queryForObject(
                        "SELECT c_float8 FROM typed WHERE id = ?::int /* alternating */",
                        (rs, row) -> rs.getString(1), arg));
            }
        });

        s.put("jdbc/datasource-relaxed-keys", c -> {
            // Spring Boot's own binder, as it binds spring.datasource.hikari.* onto the pool.
            String[][] spellings = {
                    {"maximum-pool-size", "connection-timeout", "pool-name"},
                    {"maximumPoolSize", "connectionTimeout", "poolName"},
                    {"maximum_pool_size", "connection_timeout", "pool_name"},
                    {"MAXIMUM-POOL-SIZE", "CONNECTION-TIMEOUT", "POOL-NAME"},
                    {"maximumpoolsize", "connectiontimeout", "poolname"},
                    {"MaximumPoolSize", "ConnectionTimeout", "PoolName"},
                    {"maximum-poolSize", "connection_Timeout", "pool-Name"},
            };
            for (String[] keys : spellings) {
                Map<String, Object> props = new LinkedHashMap<>();
                props.put("spring.datasource.hikari." + keys[0], "1");
                props.put("spring.datasource.hikari." + keys[1], "250");
                props.put("spring.datasource.hikari." + keys[2], "relaxed");
                c.step("spelling " + keys[0], () -> {
                    try (HikariDataSource ds = new HikariDataSource()) {
                        ds.setJdbcUrl(url);
                        ds.setUsername(user);
                        ds.setPassword(pass);
                        new Binder(new MapConfigurationPropertySource(props))
                                .bind("spring.datasource.hikari", Bindable.ofInstance(ds));
                        JdbcTemplate jt = new JdbcTemplate(ds);
                        try (Connection held = ds.getConnection()) {
                            try {
                                jt.queryForObject("SELECT 1", Integer.class);
                                return "second connection given";
                            } catch (DataAccessException e) {
                                return e.getClass().getSimpleName() + ": " + e.getCause().getMessage();
                            }
                        }
                    }
                });
            }
            Map<String, Object> more = new LinkedHashMap<>();
            more.put("spring.datasource.hikari.autoCommit", "false");
            more.put("spring.datasource.hikari.read_only", "TRUE");
            more.put("spring.datasource.hikari.transactionIsolation", "TRANSACTION_SERIALIZABLE");
            more.put("spring.datasource.hikari.connectionInitSql", "SET work_mem = '9MB'");
            more.put("spring.datasource.hikari.maximumPoolSize", "2");
            more.put("spring.datasource.hikari.SCHEMA", "side");
            c.step("other-keys", () -> {
                try (HikariDataSource ds = new HikariDataSource()) {
                    ds.setJdbcUrl(url);
                    ds.setUsername(user);
                    ds.setPassword(pass);
                    new Binder(new MapConfigurationPropertySource(more)).bind("spring.datasource.hikari", Bindable.ofInstance(ds));
                    JdbcTemplate jt = new JdbcTemplate(ds);
                    TransactionTemplate tt = new TransactionTemplate(new JdbcTransactionManager(ds));
                    return tt.execute(st -> Arrays.asList(
                            jt.queryForObject("SHOW transaction_isolation", String.class),
                            jt.queryForObject("SHOW transaction_read_only", String.class),
                            jt.queryForObject("SHOW work_mem", String.class),
                            jt.queryForObject("SHOW search_path", String.class),
                            jt.queryForObject("SELECT count(*)::text FROM only_here", String.class)));
                }
            });
        });
    }
}
