// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.math.BigDecimal;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Statement;
import java.sql.Types;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

import org.springframework.jdbc.core.BatchPreparedStatementSetter;
import org.springframework.jdbc.core.ConnectionCallback;
import org.springframework.jdbc.core.PreparedStatementSetter;
import org.springframework.jdbc.core.StatementCallback;
import org.springframework.jdbc.core.PreparedStatementCallback;
import org.springframework.jdbc.core.ResultSetExtractor;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.jdbc.support.GeneratedKeyHolder;
import org.springframework.jdbc.support.KeyHolder;

import jago.recorder.RecorderApplication.Scenario;

/** JdbcTemplate scenarios. Each has a Go twin of the same name in rt/jdbc. */
final class JdbcScenarios {

    private JdbcScenarios() {
    }

    static final RowMapper<String> ACCOUNT = (rs, rowNum) -> rowNum + ":" + rs.getInt("id") + "|"
            + rs.getString("owner") + "|" + rs.getBigDecimal("balance") + "|" + rs.getBoolean("active") + "|"
            + rs.getString("note");

    static void register(Map<String, Scenario> s) {
        s.put("jdbc/update-args", c -> {
            c.step("insert", () -> c.jdbc.update(
                    "INSERT INTO account (id, owner, balance, active, note) VALUES (?, ?, ?, ?, ?)",
                    10, "dave", new BigDecimal("12.30"), true, null));
            c.step("update-two-rows", () -> c.jdbc.update("UPDATE account SET note = ? WHERE id < ?", "low", 3));
            c.step("update-no-rows", () -> c.jdbc.update("UPDATE account SET note = ? WHERE id = ?", "x", 999));
            c.step("delete", () -> c.jdbc.update("DELETE FROM entry WHERE account_id = ?", 1));
            c.step("long-arg", () -> c.jdbc.update("UPDATE account SET balance = balance + ? WHERE id = ?", 5L, 2));
        });

        s.put("jdbc/update-static", c -> {
            c.step("update", () -> c.jdbc.update("UPDATE account SET note = 'static' WHERE id = 1"));
            c.step("trailing-semicolon", () -> c.jdbc.update("UPDATE account SET note = 'semi' WHERE id = 2;"));
            c.step("question-mark-in-literal",
                    () -> c.jdbc.update("UPDATE account SET note = 'why?' WHERE id = ?", 3));
            c.step("comment-and-quotes", () -> c.jdbc.update(
                    "UPDATE account SET note = 'it''s -- not a comment' /* ? */ WHERE id = ? -- trailing ?", 1));
        });

        s.put("jdbc/execute", c -> {
            c.run("ddl", () -> c.jdbc.execute("CREATE TABLE scratch (id integer PRIMARY KEY, v text)"));
            c.run("two-statements",
                    () -> c.jdbc.execute("INSERT INTO scratch VALUES (1, 'a'); INSERT INTO scratch VALUES (2, 'b')"));
            c.step("count", () -> c.jdbc.queryForObject("SELECT count(*) FROM scratch", Integer.class));
            c.run("second-fails", () -> c.jdbc
                    .execute("INSERT INTO scratch VALUES (3, 'c'); INSERT INTO scratch VALUES (1, 'dup')"));
            c.step("count-after-failure", () -> c.jdbc.queryForObject("SELECT count(*) FROM scratch", Integer.class));
            c.step("callback", () -> c.jdbc.execute("UPDATE scratch SET v = ? WHERE id = ?",
                    (PreparedStatementCallback<Integer>) ps -> {
                        ps.setString(1, "z");
                        ps.setInt(2, 2);
                        return ps.executeUpdate();
                    }));
            c.run("drop", () -> c.jdbc.execute("DROP TABLE scratch"));
        });

        s.put("jdbc/query-rowmapper", c -> {
            c.step("all", () -> c.jdbc.query("SELECT * FROM account ORDER BY id", ACCOUNT));
            c.step("args", () -> c.jdbc.query("SELECT * FROM account WHERE balance > ? AND active = ? ORDER BY id",
                    ACCOUNT, new BigDecimal("10"), true));
            c.step("none", () -> c.jdbc.query("SELECT * FROM account WHERE id = ?", ACCOUNT, 999));
            c.step("mapper-throws-sqlexception", () -> c.jdbc.query("SELECT * FROM account ORDER BY id",
                    (rs, n) -> rs.getString("no_such_column")));
            c.step("mapper-throws-runtime", () -> c.jdbc.query("SELECT * FROM account ORDER BY id", (rs, n) -> {
                throw new IllegalStateException("mapper failed at row " + n);
            }));
        });

        s.put("jdbc/query-extractor", c -> {
            ResultSetExtractor<String> ex = rs -> {
                StringBuilder sb = new StringBuilder();
                while (rs.next()) {
                    sb.append(rs.getString(2)).append('=').append(rs.getBigDecimal(3)).append(';');
                }
                return sb.toString();
            };
            c.step("static", () -> c.jdbc.query("SELECT id, owner, balance FROM account ORDER BY id", ex));
            c.step("args", () -> c.jdbc.query("SELECT id, owner, balance FROM account WHERE id >= ? ORDER BY id", ex,
                    2));
            c.step("returns-null", () -> c.jdbc.query("SELECT 1", rs -> null));
        });

        s.put("jdbc/query-callback-handler", c -> {
            List<String> seen = new ArrayList<>();
            c.run("static", () -> c.jdbc.query("SELECT owner FROM account ORDER BY id DESC",
                    rs -> { seen.add(rs.getString(1)); }));
            c.note("seen", seen);
            List<String> seen2 = new ArrayList<>();
            c.run("args", () -> c.jdbc.query("SELECT owner FROM account WHERE id <> ? ORDER BY id",
                    rs -> { seen2.add(rs.getString("owner") + "@" + rs.getRow()); }, 2));
            c.note("seen-args", seen2);
        });

        s.put("jdbc/query-for-object-mapper", c -> {
            c.step("one", () -> c.jdbc.queryForObject("SELECT * FROM account WHERE id = ?", ACCOUNT, 2));
            c.step("zero", () -> c.jdbc.queryForObject("SELECT * FROM account WHERE id = ?", ACCOUNT, 999));
            c.step("two", () -> c.jdbc.queryForObject("SELECT * FROM account WHERE id < ? ORDER BY id", ACCOUNT, 3));
            c.step("static-one", () -> c.jdbc.queryForObject("SELECT * FROM account WHERE id = 1", ACCOUNT));
            c.step("static-zero", () -> c.jdbc.queryForObject("SELECT * FROM account WHERE id = 999", ACCOUNT));
            c.step("mapper-returns-null",
                    () -> c.jdbc.queryForObject("SELECT * FROM account WHERE id = 1", (rs, n) -> (String) null));
        });

        s.put("jdbc/query-for-object-type", c -> {
            c.step("count-integer", () -> c.jdbc.queryForObject("SELECT count(*) FROM account", Integer.class));
            c.step("count-long", () -> c.jdbc.queryForObject("SELECT count(*) FROM account", Long.class));
            c.step("string", () -> c.jdbc.queryForObject("SELECT owner FROM account WHERE id = ?", String.class, 1));
            c.step("bigdecimal",
                    () -> c.jdbc.queryForObject("SELECT balance FROM account WHERE id = ?", BigDecimal.class, 2));
            c.step("boolean", () -> c.jdbc.queryForObject("SELECT active FROM account WHERE id = ?", Boolean.class, 3));
            c.step("null-column", () -> c.jdbc.queryForObject("SELECT note FROM account WHERE id = ?", String.class, 1));
            c.step("null-integer", () -> c.jdbc.queryForObject("SELECT NULL::integer", Integer.class));
            c.step("sum-numeric-as-long", () -> c.jdbc.queryForObject("SELECT sum(id) FROM account", Long.class));
            c.step("int-as-string", () -> c.jdbc.queryForObject("SELECT id FROM account WHERE id = 1", String.class));
            c.step("numeric-as-integer",
                    () -> c.jdbc.queryForObject("SELECT balance FROM account WHERE id = 1", Integer.class));
            c.step("fraction-as-integer",
                    () -> c.jdbc.queryForObject("SELECT balance FROM account WHERE id = 2", Integer.class));
            c.step("int-as-double", () -> c.jdbc.queryForObject("SELECT id FROM account WHERE id = 2", Double.class));
            c.step("text-as-integer",
                    () -> c.jdbc.queryForObject("SELECT owner FROM account WHERE id = 1", Integer.class));
            c.step("digits-text-as-integer", () -> c.jdbc.queryForObject("SELECT '42'::text", Integer.class));
            c.step("int-as-boolean", () -> c.jdbc.queryForObject("SELECT 1", Boolean.class));
            c.step("int-as-object", () -> c.jdbc.queryForObject("SELECT 1", Object.class));
            c.step("zero-rows",
                    () -> c.jdbc.queryForObject("SELECT owner FROM account WHERE id = ?", String.class, 999));
            c.step("two-rows", () -> c.jdbc.queryForObject("SELECT owner FROM account", String.class));
            c.step("two-columns",
                    () -> c.jdbc.queryForObject("SELECT id, owner FROM account WHERE id = 1", String.class));
        });

        s.put("jdbc/query-for-list", c -> {
            c.step("maps", () -> c.jdbc.queryForList("SELECT id, owner, balance, active, note FROM account ORDER BY id"));
            c.step("maps-args", () -> c.jdbc.queryForList(
                    "SELECT id AS \"Id\", owner AS name, balance * 2 AS doubled FROM account WHERE id = ?", 2));
            c.step("maps-none", () -> c.jdbc.queryForList("SELECT * FROM account WHERE id = ?", 999));
            c.step("strings", () -> c.jdbc.queryForList("SELECT owner FROM account ORDER BY id", String.class));
            c.step("longs", () -> c.jdbc.queryForList("SELECT id FROM account WHERE id > ? ORDER BY id", Long.class, 1));
            c.step("with-nulls", () -> c.jdbc.queryForList("SELECT note FROM account ORDER BY id", String.class));
            c.step("duplicate-labels", () -> c.jdbc.queryForList("SELECT 1 AS a, 2 AS a, 3 AS \"A\""));
            c.step("unnamed-columns", () -> c.jdbc.queryForList("SELECT 1, 'x', count(*) FROM account"));
        });

        s.put("jdbc/query-for-map", c -> {
            Map<String, Object> row = c.step("one",
                    () -> c.jdbc.queryForMap("SELECT id, owner, balance FROM account WHERE id = ?", 1));
            c.note("get-upper", row.get("OWNER"));
            c.note("get-mixed", row.get("Balance"));
            c.note("contains", row.containsKey("ID"));
            c.note("keys", new ArrayList<>(row.keySet()));
            c.step("zero", () -> c.jdbc.queryForMap("SELECT * FROM account WHERE id = ?", 999));
            c.step("two", () -> c.jdbc.queryForMap("SELECT * FROM account WHERE id < 3"));
        });

        s.put("jdbc/batch-update", c -> {
            List<Object[]> rows = new ArrayList<>();
            rows.add(new Object[] {20, "u20", new BigDecimal("1.00")});
            rows.add(new Object[] {21, "u21", new BigDecimal("2.00")});
            rows.add(new Object[] {22, "u22", null});
            c.step("insert-list", () -> c.jdbc.batchUpdate(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, coalesce(?, 0))", rows));
            c.step("empty-list", () -> c.jdbc.batchUpdate("UPDATE account SET note = ? WHERE id = ?",
                    new ArrayList<Object[]>()));
            c.step("setter", () -> c.jdbc.batchUpdate("UPDATE account SET note = ? WHERE id >= ?",
                    new BatchPreparedStatementSetter() {
                        @Override
                        public void setValues(PreparedStatement ps, int i) throws SQLException {
                            ps.setString(1, "batch" + i);
                            ps.setInt(2, 20 + i);
                        }

                        @Override
                        public int getBatchSize() {
                            return 3;
                        }
                    }));
            c.step("static-statements", () -> c.jdbc.batchUpdate("UPDATE account SET note = 's1' WHERE id = 1",
                    "DELETE FROM account WHERE id = 22", "UPDATE account SET note = 's3' WHERE id = 999"));
            List<Object[]> one = new ArrayList<>();
            one.add(new Object[] {"single", 2});
            c.step("single-row", () -> c.jdbc.batchUpdate("UPDATE account SET note = ? WHERE id = ?", one));
        });

        s.put("jdbc/batch-update-failure", c -> {
            List<Object[]> rows = new ArrayList<>();
            rows.add(new Object[] {30, "u30", new BigDecimal("1.00")});
            rows.add(new Object[] {1, "dup", new BigDecimal("2.00")});
            rows.add(new Object[] {31, "u31", new BigDecimal("3.00")});
            c.step("duplicate-in-middle",
                    () -> c.jdbc.batchUpdate("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", rows));
            c.step("count-after", () -> c.jdbc.queryForObject("SELECT count(*) FROM account", Integer.class));
            c.step("static-second-fails", () -> c.jdbc.batchUpdate("UPDATE account SET note = 'b1' WHERE id = 1",
                    "UPDATE account SET balance = -1 WHERE id = 2", "UPDATE account SET note = 'b3' WHERE id = 3"));
        });

        s.put("jdbc/generated-keys", c -> {
            KeyHolder kh = new GeneratedKeyHolder();
            c.step("return-generated-keys", () -> c.jdbc.update(con -> {
                PreparedStatement ps = con.prepareStatement(
                        "INSERT INTO entry (account_id, amount, memo) VALUES (?, ?, ?)",
                        Statement.RETURN_GENERATED_KEYS);
                ps.setInt(1, 1);
                ps.setBigDecimal(2, new BigDecimal("7.25"));
                ps.setString(3, "gen");
                return ps;
            }, kh));
            c.step("get-key-many-columns", () -> kh.getKey());
            c.step("get-keys", () -> kh.getKeys());
            c.step("get-key-list", () -> kh.getKeyList());

            KeyHolder kh2 = new GeneratedKeyHolder();
            c.step("column-names", () -> c.jdbc.update(con -> {
                PreparedStatement ps = con.prepareStatement(
                        "INSERT INTO entry (account_id, amount) VALUES (?, ?)", new String[] {"id"});
                ps.setInt(1, 2);
                ps.setBigDecimal(2, new BigDecimal("1.00"));
                return ps;
            }, kh2));
            c.step("get-key", () -> kh2.getKey());
            c.step("get-key-as-long", () -> kh2.getKeyAs(Long.class));
            c.step("get-key-as-integer", () -> kh2.getKeyAs(Integer.class));
            c.step("get-keys-single", () -> kh2.getKeys());

            KeyHolder kh3 = new GeneratedKeyHolder();
            c.step("two-column-names", () -> c.jdbc.update(con -> {
                PreparedStatement ps = con.prepareStatement(
                        "INSERT INTO entry (account_id, amount) VALUES (?, ?)", new String[] {"id", "created_at"});
                ps.setInt(1, 2);
                ps.setBigDecimal(2, new BigDecimal("2.00"));
                return ps;
            }, kh3));
            c.step("get-keys-two", () -> kh3.getKeys());

            KeyHolder kh4 = new GeneratedKeyHolder();
            c.step("multi-row", () -> c.jdbc.update(con -> con.prepareStatement(
                    "INSERT INTO audit (what) VALUES ('a'), ('b')", new String[] {"id"}), kh4));
            c.step("get-key-multi-row", () -> kh4.getKey());
            c.step("get-keys-multi-row", () -> kh4.getKeys());
            c.step("get-key-list-multi-row", () -> kh4.getKeyList());

            KeyHolder kh5 = new GeneratedKeyHolder();
            c.step("no-rows", () -> c.jdbc.update(con -> {
                PreparedStatement ps = con.prepareStatement("UPDATE audit SET what = 'x' WHERE id = ?",
                        Statement.RETURN_GENERATED_KEYS);
                ps.setInt(1, 999);
                return ps;
            }, kh5));
            c.step("get-key-empty", () -> kh5.getKey());
            c.step("get-keys-empty", () -> kh5.getKeys());

            c.step("plain-creator", () -> c.jdbc.update(con -> {
                PreparedStatement ps = con.prepareStatement("UPDATE account SET note = ? WHERE id = ?");
                ps.setString(1, "creator");
                ps.setInt(2, 1);
                return ps;
            }));
        });

        s.put("jdbc/callbacks", c -> {
            c.step("connection-callback", () -> c.jdbc.execute((ConnectionCallback<String>) con -> {
                String state = con.getAutoCommit() + "/" + con.isReadOnly();
                try (PreparedStatement ps = con.prepareStatement("SELECT owner FROM account WHERE id = ?")) {
                    ps.setInt(1, 2);
                    try (ResultSet rs = ps.executeQuery()) {
                        rs.next();
                        return state + "/" + rs.getString(1);
                    }
                }
            }));
            c.step("statement-callback", () -> c.jdbc.execute(
                    (StatementCallback<Integer>) st -> st.executeUpdate("UPDATE account SET note = 'st' WHERE id = 1")));
            c.step("statement-callback-fails", () -> c.jdbc.execute(
                    (StatementCallback<Integer>) st -> st.executeUpdate("UPDATE nowhere SET x = 1")));
            c.step("connection-callback-in-tx", () -> c.tx.required(() -> c.jdbc.execute((ConnectionCallback<String>) con -> {
                boolean auto = con.getAutoCommit();
                try (Statement st = con.createStatement()) {
                    st.executeUpdate("UPDATE account SET note = 'cc' WHERE id = 2");
                }
                return "autoCommit=" + auto;
            })));
            c.step("data-source-connection-closed-uncommitted", () -> {
                try (Connection con = c.dataSource.getConnection()) {
                    con.setAutoCommit(false);
                    try (Statement st = con.createStatement()) {
                        st.executeUpdate("UPDATE account SET note = 'raw' WHERE id = 3");
                    }
                }
                return c.jdbc.queryForObject("SELECT note FROM account WHERE id = 3", String.class);
            });
            c.step("data-source-connection-committed", () -> {
                try (Connection con = c.dataSource.getConnection()) {
                    con.setAutoCommit(false);
                    try (Statement st = con.createStatement()) {
                        st.executeUpdate("UPDATE account SET note = 'raw2' WHERE id = 3");
                    }
                    con.commit();
                }
                return c.jdbc.queryForObject("SELECT note FROM account WHERE id = 3", String.class);
            });
            c.step("setter-query", () -> c.jdbc.query("SELECT owner FROM account WHERE id > ? ORDER BY id",
                    (PreparedStatementSetter) ps -> ps.setInt(1, 1), (RowMapper<String>) (rs, n) -> rs.getString(1)));
            c.step("setter-update", () -> c.jdbc.update("UPDATE account SET note = ? WHERE id = ?",
                    (PreparedStatementSetter) ps -> {
                        ps.setString(1, "pss");
                        ps.setInt(2, 1);
                    }));
            c.step("arg-types-query", () -> c.jdbc.queryForObject("SELECT owner FROM account WHERE id = ?",
                    new Object[] {"2"}, new int[] {Types.INTEGER}, String.class));
            c.step("arg-types-mismatch", () -> c.jdbc.update("UPDATE account SET note = ? WHERE id = ?",
                    new Object[] {"x", 1}, new int[] {Types.VARCHAR}));
        });

        s.put("jdbc/errors", c -> {
            c.step("bad-grammar", () -> c.jdbc.update("UPDATE acount SET note = ? WHERE id = ?", "x", 1));
            c.step("bad-grammar-static", () -> c.jdbc.queryForList("SELEC 1"));
            c.step("undefined-column", () -> c.jdbc.queryForList("SELECT nope FROM account"));
            c.step("duplicate-key", () -> c.jdbc.update(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", 1, "x", BigDecimal.ONE));
            c.step("unique-constraint", () -> c.jdbc.update(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", 50, "alice", BigDecimal.ONE));
            c.step("not-null", () -> c.jdbc.update(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", 51, null, BigDecimal.ONE));
            c.step("check", () -> c.jdbc.update("UPDATE account SET balance = ? WHERE id = ?",
                    new BigDecimal("-1"), 1));
            c.step("foreign-key", () -> c.jdbc.update(
                    "INSERT INTO entry (account_id, amount) VALUES (?, ?)", 999, BigDecimal.ONE));
            c.step("value-too-long", () -> c.jdbc.update("UPDATE entry SET memo = ? WHERE id = 1",
                    "this memo is longer than twenty characters"));
            c.step("division-by-zero", () -> c.jdbc.queryForObject("SELECT 1 / ?", Integer.class, 0));
            c.step("invalid-text", () -> c.jdbc.queryForObject("SELECT ?::integer", Integer.class, "abc"));
            c.step("type-mismatch", () -> c.jdbc.update("UPDATE account SET balance = ? WHERE id = ?", "abc", 1));
            c.step("too-few-args", () -> c.jdbc.update("UPDATE account SET note = ? WHERE id = ?", "x"));
            c.step("too-many-args", () -> c.jdbc.update("UPDATE account SET note = ? WHERE id = ?", "x", 1, 2));
            c.step("static-duplicate", () -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'x', 1)"));
            c.step("numeric-overflow", () -> c.jdbc.update("UPDATE account SET balance = ? WHERE id = ?",
                    new BigDecimal("12345678901234567890"), 1));
            c.step("update-returns-rows", () -> c.jdbc.update("SELECT 1"));
            c.step("query-returns-no-rows",
                    () -> c.jdbc.queryForList("UPDATE account SET note = 'q' WHERE id = ?", 1));
            c.run("raise", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'custom failure' USING ERRCODE = 'P0001'; END $$"));
            c.run("serialization-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'retry me' USING ERRCODE = '40001'; END $$"));
            c.run("deadlock-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'deadlock' USING ERRCODE = '40P01'; END $$"));
            c.run("lock-not-available-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'locked' USING ERRCODE = '55P03'; END $$"));
            c.run("query-canceled-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'cancelled' USING ERRCODE = '57014'; END $$"));
            c.run("connection-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'conn' USING ERRCODE = '08006'; END $$"));
            c.run("insufficient-resources-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'res' USING ERRCODE = '53000'; END $$"));
            c.run("read-only-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'ro' USING ERRCODE = '25006'; END $$"));
            c.run("with-check-code", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'wc' USING ERRCODE = '44000'; END $$"));
            c.run("detail-and-hint", () -> c.jdbc.execute(
                    "DO $$ BEGIN RAISE EXCEPTION 'with extras' USING DETAIL = 'the detail', HINT = 'the hint'; END $$"));
            c.step("still-usable", () -> c.jdbc.queryForObject("SELECT count(*) FROM account", Integer.class));
        });
    }
}
