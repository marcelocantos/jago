// Review probe. Statements the oracle's pgjdbc/pgx test does not cover.
// Usage: java -cp postgresql.jar ExtraProbe.java JDBC_URL USER PASSWORD

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.PreparedStatement;
import java.sql.Statement;
import java.sql.Types;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.util.UUID;

public class ExtraProbe {
    public static void main(String[] args) throws Exception {
        String url = args[0];
        String user = args[1];
        String password = args[2];
        try (Connection c = DriverManager.getConnection(url, user, password)) {
            c.setAutoCommit(true);
            nulls(c);
            unicode(c);
            numerics(c);
            times(c);
            bytesAndBool(c);
            arrays(c);
            intervalAndJson(c);
            floats(c);
            reused(c);
            batch(c);
            cursor(c);
            fetchSize(c);
        }
        try (Connection c = DriverManager.getConnection(url, user, password);
                Statement s = c.createStatement()) {
            s.execute("INSERT INTO extra (id, txt) VALUES (50, 'multi-a'); INSERT INTO extra (id, txt) VALUES (51, 'multi-b')");
        }
    }

    static void nulls(Connection c) throws Exception {
        String sql = "INSERT INTO extra (id, big, txt, vc, num, flag, ts, lts, d, u, b, f, ai, at, iv, j) "
                + "VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)";
        try (PreparedStatement ps = c.prepareStatement(sql)) {
            ps.setInt(1, 1);
            ps.setNull(2, Types.BIGINT);
            ps.setNull(3, Types.VARCHAR);
            ps.setNull(4, Types.VARCHAR);
            ps.setNull(5, Types.NUMERIC);
            ps.setNull(6, Types.BOOLEAN);
            ps.setNull(7, Types.TIMESTAMP_WITH_TIMEZONE);
            ps.setNull(8, Types.TIMESTAMP);
            ps.setNull(9, Types.DATE);
            ps.setNull(10, Types.OTHER);
            ps.setNull(11, Types.BINARY);
            ps.setNull(12, Types.DOUBLE);
            ps.setNull(13, Types.ARRAY);
            ps.setNull(14, Types.ARRAY);
            ps.setNull(15, Types.OTHER);
            ps.setNull(16, Types.OTHER);
            ps.executeUpdate();
        }
    }

    static void unicode(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, txt) VALUES (?, ?)")) {
            ps.setInt(1, 2);
            ps.setString(2, "héllo 😀 café — 中文 \\ ' \n");
            ps.executeUpdate();
        }
    }

    static void numerics(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, num) VALUES (?, ?)")) {
            ps.setInt(1, 3);
            ps.setBigDecimal(2, new java.math.BigDecimal("100.00"));
            ps.executeUpdate();
            ps.setInt(1, 4);
            ps.setBigDecimal(2, new java.math.BigDecimal("100"));
            ps.executeUpdate();
            ps.setInt(1, 5);
            ps.setObject(2, pgObject("numeric", "NaN"));
            ps.executeUpdate();
        }
    }

    static void times(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, ts) VALUES (?, ?)")) {
            ps.setInt(1, 6);
            ps.setObject(2, OffsetDateTime.parse("2026-12-10T01:00:00+14:00"));
            ps.executeUpdate();
            ps.setInt(1, 7);
            ps.setObject(2, pgObject("timestamptz", "infinity"));
            ps.executeUpdate();
        }
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, lts) VALUES (?, ?)")) {
            ps.setInt(1, 8);
            ps.setObject(2, LocalDateTime.parse("2026-06-15T23:30:00.250"));
            ps.executeUpdate();
            ps.setInt(1, 9);
            ps.setObject(2, pgObject("timestamp", "infinity"));
            ps.executeUpdate();
        }
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, d) VALUES (?, ?)")) {
            ps.setInt(1, 10);
            ps.setObject(2, LocalDate.parse("2026-12-10"));
            ps.executeUpdate();
            ps.setInt(1, 11);
            ps.setObject(2, pgObject("date", "infinity"));
            ps.executeUpdate();
        }
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, u) VALUES (?, ?)")) {
            ps.setInt(1, 40);
            ps.setObject(2, UUID.fromString("6ba7b810-9dad-11d1-80b4-00c04fd430c8"));
            ps.executeUpdate();
        }
    }

    static void bytesAndBool(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, b, flag) VALUES (?, ?, ?)")) {
            ps.setInt(1, 12);
            ps.setBytes(2, new byte[0]);
            ps.setBoolean(3, false);
            ps.executeUpdate();
            ps.setInt(1, 13);
            ps.setBytes(2, new byte[] {0, (byte) 255, 0});
            ps.setBoolean(3, true);
            ps.executeUpdate();
        }
    }

    static void arrays(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, ai) VALUES (?, ?)")) {
            ps.setInt(1, 15);
            ps.setArray(2, c.createArrayOf("int4", new Integer[] {1, null, 3}));
            ps.executeUpdate();
        }
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, at) VALUES (?, ?)")) {
            ps.setInt(1, 16);
            ps.setArray(2, c.createArrayOf("text", new String[] {"héllo", null, "😀"}));
            ps.executeUpdate();
        }
    }

    static void intervalAndJson(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, iv) VALUES (?, ?)")) {
            ps.setInt(1, 17);
            ps.setObject(2, Class.forName("org.postgresql.util.PGInterval").getConstructor(String.class)
                    .newInstance("1 years 2 mons 3 days 4 hours 0 mins 0.0 secs"));
            ps.executeUpdate();
        }
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, j) VALUES (?, ?)")) {
            ps.setInt(1, 18);
            ps.setObject(2, pgObject("jsonb", "{\"a\":1,\"b\":null}"));
            ps.executeUpdate();
        }
    }

    static void floats(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, f) VALUES (?, ?)")) {
            ps.setInt(1, 22);
            ps.setDouble(2, Double.NaN);
            ps.executeUpdate();
            ps.setInt(1, 23);
            ps.setDouble(2, Double.POSITIVE_INFINITY);
            ps.executeUpdate();
            ps.setInt(1, 24);
            ps.setDouble(2, Double.NEGATIVE_INFINITY);
            ps.executeUpdate();
        }
    }

    static void reused(Connection c) throws Exception {
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, txt) VALUES (?, ?)")) {
            ps.setInt(1, 20);
            ps.setString(2, "first");
            ps.executeUpdate();
            ps.setInt(1, 21);
            ps.setNull(2, Types.VARCHAR);
            ps.executeUpdate();
        }
    }

    static void batch(Connection c) throws Exception {
        c.setAutoCommit(false);
        try (PreparedStatement ps = c.prepareStatement("INSERT INTO extra (id, txt) VALUES (?, ?)")) {
            for (int i = 30; i < 33; i++) {
                ps.setInt(1, i);
                ps.setString(2, "batch " + i);
                ps.addBatch();
            }
            ps.executeBatch();
        }
        c.commit();
        c.setAutoCommit(true);
    }

    static void cursor(Connection c) throws Exception {
        c.setAutoCommit(false);
        try (Statement s = c.createStatement()) {
            s.execute("DECLARE review_c CURSOR FOR SELECT id FROM extra ORDER BY id");
            try (java.sql.ResultSet rs = s.executeQuery("FETCH 2 FROM review_c")) {
                while (rs.next()) {
                }
            }
            try (java.sql.ResultSet rs = s.executeQuery("FETCH 2 FROM review_c")) {
                while (rs.next()) {
                }
            }
            s.execute("CLOSE review_c");
        }
        c.commit();
        c.setAutoCommit(true);
    }

    static void fetchSize(Connection c) throws Exception {
        c.setAutoCommit(false);
        try (PreparedStatement ps = c.prepareStatement("SELECT id FROM extra ORDER BY id")) {
            ps.setFetchSize(2);
            try (java.sql.ResultSet rs = ps.executeQuery()) {
                while (rs.next()) {
                }
            }
        }
        c.commit();
        c.setAutoCommit(true);
    }

    static Object pgObject(String type, String value) throws Exception {
        Class<?> cls = Class.forName("org.postgresql.util.PGobject");
        Object o = cls.getConstructor().newInstance();
        cls.getMethod("setType", String.class).invoke(o, type);
        cls.getMethod("setValue", String.class).invoke(o, value);
        return o;
    }
}
