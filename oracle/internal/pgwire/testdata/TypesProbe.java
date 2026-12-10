// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.math.BigDecimal;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.Statement;
import java.sql.Timestamp;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.util.UUID;

import org.postgresql.PGStatement;
import org.postgresql.util.PGInterval;
import org.postgresql.util.PGobject;

/**
 * The type and protocol shapes of the equivalence test, through pgjdbc.
 * types_test.go runs the same rows through pgx; the proxy must record one
 * thing for both. Keep the two in step: same column, same value, same
 * order. Each insert sets one column, so a mismatch names its type.
 *
 * Usage: java -cp postgresql.jar TypesProbe.java JDBC_URL USER PASSWORD
 */
public class TypesProbe {
    static Connection c;
    static int id = 0;

    static PGobject obj(String type, String value) throws Exception {
        PGobject o = new PGobject();
        o.setType(type);
        o.setValue(value);
        return o;
    }

    static void one(String column, Object value) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO kinds (id, " + column + ") VALUES (?, ?)")) {
            ps.setInt(1, ++id);
            ps.setObject(2, value);
            ps.executeUpdate();
        }
    }

    public static void main(String[] args) throws Exception {
        c = DriverManager.getConnection(args[0], args[1], args[2]);
        c.setAutoCommit(true);

        one("c_interval", new PGInterval(1, 2, 3, 4, 0, 0));
        one("c_interval", obj("interval", "-1 days +02:03:00.5"));
        one("c_tstz", obj("timestamptz", "infinity"));
        one("c_tstz", obj("timestamptz", "-infinity"));
        one("c_ts", obj("timestamp", "infinity"));
        one("c_date", obj("date", "-infinity"));
        one("c_ts", LocalDateTime.parse("1969-07-20T20:17:40.123456"));
        one("c_ts", LocalDateTime.parse("1600-03-01T00:00:00"));
        one("c_tstz", OffsetDateTime.parse("1901-12-13T20:45:52.000001Z"));
        one("c_date", LocalDate.parse("1900-01-01"));
        one("c_time", LocalTime.parse("04:05:06.789"));
        one("c_timetz", obj("timetz", "04:05:06+11"));
        one("c_num", new BigDecimal("123456789012345678901234567890.123456789"));
        one("c_num", new BigDecimal("-0.000001"));
        one("c_num", new BigDecimal("30.00"));
        one("c_float", -0.0d);
        one("c_float", Double.NaN);
        one("c_money", obj("money", "$1,234.56"));
        one("c_bit", obj("bit", "101"));
        one("c_varbit", obj("varbit", "1101001"));
        one("c_inet", obj("inet", "192.168.0.1/24"));
        one("c_inet", obj("inet", "::1"));
        one("c_cidr", obj("cidr", "10.0.0.0/8"));
        one("c_mac", obj("macaddr", "08:00:2b:01:02:03"));
        one("c_mac8", obj("macaddr8", "08:00:2b:01:02:03:04:05"));
        one("c_mood", obj("mood", "happy"));
        one("c_pair", obj("pair", "(1,\"a b\")"));
        one("c_posint", obj("posint", "7"));
        one("c_json", obj("json", "{\"b\": 1, \"a\": [true, null]}"));
        one("c_jsonb", obj("jsonb", "{\"b\": 1, \"a\": [true, null]}"));
        one("c_char", "ab");
        one("c_bytea", new byte[] {0, (byte) 255, 0});
        one("c_int4arr", c.createArrayOf("int4", new Integer[] {1, null, 3}));
        one("c_textarr", c.createArrayOf("text", new String[] {"h\"i", null, "a,b", "{x}"}));
        one("c_numarr", c.createArrayOf("numeric", new BigDecimal[] {new BigDecimal("1.50"), new BigDecimal("-2")}));
        one("c_uuidarr", c.createArrayOf("uuid", new UUID[] {UUID.fromString("5c03e3c3-2321-4351-94aa-04a66f59ff5e")}));
        one("c_int2d", c.createArrayOf("int4", new Integer[][] {{1, 2}, {3, 4}}));
        one("c_moodarr", obj("mood[]", "{happy,sad}"));
        one("c_int4range", obj("int4range", "[1,4]"));
        one("c_int4range", obj("int4range", "[3,)"));
        one("c_int4range", obj("int4range", "empty"));
        one("c_numrange", obj("numrange", "(1.5,2.50]"));
        one("c_tstzrange", obj("tstzrange", "[\"2026-12-10 10:00:00+11\",\"2026-12-11 00:00:00+00\")"));
        one("c_daterange", obj("daterange", "[2026-01-01,2026-01-31]"));
        one("c_int8range", obj("int8range", "(0,10)"));
        one("c_multi", obj("int4multirange", "{[1,3),[5,8)}"));

        // A select read with a fetch size: one logical statement.
        c.setAutoCommit(false);
        try (PreparedStatement ps = c.prepareStatement("SELECT id FROM kinds WHERE id <= ? ORDER BY id")) {
            ps.setFetchSize(4);
            ps.setInt(1, 40);
            try (ResultSet rs = ps.executeQuery()) {
                while (rs.next()) {
                }
            }
        }
        c.commit();

        // Two statements in one string.
        c.setAutoCommit(true);
        try (Statement s = c.createStatement()) {
            s.execute("INSERT INTO kinds (id, c_char) VALUES (900, 'm1'); INSERT INTO kinds (id, c_char) VALUES (901, 'm2')");
        }
        c.close();
    }
}
