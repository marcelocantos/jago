// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.math.BigDecimal;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.util.UUID;

/**
 * Runs the proxy test's script through pgjdbc. proxy_test.go runs the same
 * script through pgx; the proxy must record the same thing for both.
 * Keep the two in step: same statements, same values, same order.
 *
 * Usage: java -cp postgresql.jar JdbcProbe.java JDBC_URL USER PASSWORD
 */
public class JdbcProbe {
    static final String INSERT = "INSERT INTO probe (id, big, txt, vc, num, flag, ts, lts, d, u, b, f) "
            + "VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)";

    public static void main(String[] args) throws Exception {
        try (Connection c = DriverManager.getConnection(args[0], args[1], args[2])) {
            // 1. A committed transaction with every type.
            c.setAutoCommit(false);
            try (PreparedStatement ps = c.prepareStatement(INSERT)) {
                ps.setInt(1, 1);
                ps.setLong(2, 9000000000L);
                ps.setString(3, "héllo");
                ps.setString(4, "v");
                ps.setBigDecimal(5, new BigDecimal("123.4500"));
                ps.setBoolean(6, true);
                ps.setObject(7, OffsetDateTime.parse("2026-12-10T10:00:00.123456+11:00"));
                ps.setObject(8, LocalDateTime.parse("2026-12-10T10:00:00.5"));
                ps.setObject(9, LocalDate.parse("2026-12-10"));
                ps.setObject(10, UUID.fromString("5c03e3c3-2321-4351-94aa-04a66f59ff5e"));
                ps.setBytes(11, new byte[] {1, 2, 3});
                ps.setDouble(12, 1.5);
                ps.executeUpdate();
            }
            try (PreparedStatement ps = c.prepareStatement("UPDATE probe SET num = ? WHERE id = ?")) {
                ps.setBigDecimal(1, new BigDecimal("-0.5"));
                ps.setInt(2, 1);
                ps.executeUpdate();
            }
            try (PreparedStatement ps = c.prepareStatement("SELECT id, num FROM probe WHERE id = ? FOR UPDATE")) {
                ps.setInt(1, 1);
                try (ResultSet rs = ps.executeQuery()) {
                    while (rs.next()) {
                    }
                }
            }
            c.commit();

            // 2. A rolled-back transaction.
            try (PreparedStatement ps = c.prepareStatement("INSERT INTO probe (id, txt) VALUES (?, ?)")) {
                ps.setInt(1, 2);
                ps.setString(2, "gone");
                ps.executeUpdate();
            }
            c.rollback();

            // 3. A transaction that fails on a duplicate key and rolls back.
            try (PreparedStatement ps = c.prepareStatement("INSERT INTO probe (id, txt) VALUES (?, ?)")) {
                ps.setInt(1, 1);
                ps.setString(2, "duplicate");
                ps.executeUpdate();
                throw new IllegalStateException("duplicate insert succeeded");
            } catch (SQLException e) {
                c.rollback();
            }

            // 4. A serializable transaction.
            c.setTransactionIsolation(Connection.TRANSACTION_SERIALIZABLE);
            try (PreparedStatement ps = c.prepareStatement("UPDATE probe SET txt = ? WHERE id = ?")) {
                ps.setString(1, "serial");
                ps.setInt(2, 1);
                ps.executeUpdate();
            }
            c.commit();
            c.setTransactionIsolation(Connection.TRANSACTION_READ_COMMITTED);

            // 5. Autocommit: nulls, and enough repeats of one statement that
            // pgjdbc switches to a named server-side statement.
            c.setAutoCommit(true);
            try (PreparedStatement ps = c.prepareStatement("INSERT INTO probe (id, txt, num, u) VALUES (?, ?, ?, ?)")) {
                for (int i = 10; i < 17; i++) {
                    ps.setInt(1, i);
                    if (i == 10) {
                        ps.setNull(2, java.sql.Types.VARCHAR);
                    } else {
                        ps.setString(2, "row " + i);
                    }
                    ps.setBigDecimal(3, new BigDecimal(i).movePointLeft(1));
                    ps.setObject(4, UUID.fromString("00000000-0000-4000-8000-0000000000" + i));
                    ps.executeUpdate();
                }
            }

            // 6. A pipelined batch in one transaction.
            c.setAutoCommit(false);
            try (PreparedStatement ps = c.prepareStatement("INSERT INTO probe (id, txt) VALUES (?, ?)")) {
                for (int i = 20; i < 23; i++) {
                    ps.setInt(1, i);
                    ps.setString(2, "batch " + i);
                    ps.addBatch();
                }
                ps.executeBatch();
            }
            c.commit();

            // 7. A read in a transaction, then a delete.
            try (PreparedStatement ps = c.prepareStatement("SELECT count(*) FROM probe WHERE id >= ?")) {
                ps.setInt(1, 10);
                try (ResultSet rs = ps.executeQuery()) {
                    while (rs.next()) {
                    }
                }
            }
            try (PreparedStatement ps = c.prepareStatement("DELETE FROM probe WHERE id = ?")) {
                ps.setInt(1, 22);
                ps.executeUpdate();
            }
            c.commit();
        }
    }
}
