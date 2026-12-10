// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.math.BigDecimal;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.Statement;
import java.sql.Types;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.stream.Stream;

import com.zaxxer.hikari.HikariDataSource;
import com.zaxxer.hikari.HikariPoolMXBean;

import org.postgresql.util.PGobject;
import org.springframework.jdbc.core.BeanPropertyRowMapper;
import org.springframework.jdbc.core.ConnectionCallback;
import org.springframework.jdbc.core.SimplePropertyRowMapper;
import org.springframework.jdbc.core.StatementCallback;
import org.springframework.jdbc.core.namedparam.BeanPropertySqlParameterSource;

import jago.recorder.RecorderApplication.Scenario;

/**
 * Round 3 scenarios, written by the maker around each class of defect the
 * round 2 review found: batches, the pool's hand-off, Optional properties,
 * nested bean paths, JdbcClient streams and PGobject equality. The binary
 * transfer matrix is BinaryMatrix. Each has a Go twin of the same name in
 * rt/jdbc/r3_scenarios_test.go.
 */
final class R3Scenarios {

    private R3Scenarios() {
    }

    static boolean driver4214() {
        return org.postgresql.Driver.getVersion().contains("42.7.14");
    }

    static void register(Map<String, Scenario> s, String url, String user, String pass) {
        batches(s);
        pool(s, url, user, pass);
        mapping(s);
        streams(s);
        pgobjects(s);
    }

    // ---- Batches -------------------------------------------------------

    /** A summary of a batch outcome that does not depend on generated ids. */
    static List<Object> outcome(int[] counts, List<String> keys, Throwable failure) {
        List<Object> out = new ArrayList<>();
        int ones = 0, zeros = 0, failed = 0, other = 0, firstFailed = -1;
        if (counts != null) {
            for (int i = 0; i < counts.length; i++) {
                if (counts[i] == 1) {
                    ones++;
                } else if (counts[i] == 0) {
                    zeros++;
                } else if (counts[i] == Statement.EXECUTE_FAILED) {
                    failed++;
                    if (firstFailed < 0) {
                        firstFailed = i;
                    }
                } else {
                    other++;
                }
            }
            out.add("len=" + counts.length + " ones=" + ones + " zeros=" + zeros + " failed=" + failed + " other=" + other
                    + " firstFailed=" + firstFailed);
        } else {
            out.add("no counts");
        }
        out.add("keys=" + keys.size() + (keys.isEmpty() ? "" : " first=" + keys.get(0) + " last=" + keys.get(keys.size() - 1)));
        out.add(failure == null ? "no failure"
                : failure.getClass().getName() + ": " + failure.getMessage().replaceAll("[0-9]{4,}", "N"));
        return out;
    }

    /**
     * A keyed batch of n inserts into audit; entry failAt (when >= 0) binds a
     * null to a NOT NULL column. keys is RETURN_GENERATED_KEYS when null.
     */
    static List<Object> keyedBatch(Connection con, int n, int failAt, String[] keys) throws Exception {
        PreparedStatement ps = keys == null
                ? con.prepareStatement("INSERT INTO audit (what) VALUES (?)", Statement.RETURN_GENERATED_KEYS)
                : con.prepareStatement("INSERT INTO audit (what) VALUES (?)", keys);
        try (ps) {
            for (int i = 0; i < n; i++) {
                if (i == failAt) {
                    ps.setNull(1, Types.VARCHAR);
                } else {
                    ps.setString(1, "k" + i);
                }
                ps.addBatch();
            }
            int[] counts = null;
            Throwable failure = null;
            try {
                counts = ps.executeBatch();
            } catch (java.sql.BatchUpdateException e) {
                counts = e.getUpdateCounts();
                failure = e;
            }
            List<String> got = new ArrayList<>();
            try (ResultSet rs = ps.getGeneratedKeys()) {
                int columns = rs.getMetaData().getColumnCount();
                while (rs.next()) {
                    got.add(columns > 1 ? rs.getString("what") : "#" + rs.getRow());
                }
            }
            return outcome(counts, got, failure);
        }
    }

    static void batches(Map<String, Scenario> s) {
        s.put("jdbc/r3-batch-keys-boundaries", c -> {
            for (int failAt : new int[] {-1, 0, 254, 255, 300, 599}) {
                c.step("keys-all-ac-fail-" + failAt, () -> c.jdbc.execute(
                        (ConnectionCallback<List<Object>>) con -> {
                            try {
                                return keyedBatch(con, 600, failAt, null);
                            } catch (Exception e) {
                                throw new RuntimeException(e);
                            }
                        }));
                c.step("keys-all-ac-rows-" + failAt, () -> c.jdbc.queryForObject("SELECT count(*) FROM audit", Long.class));
                c.jdbc.update("DELETE FROM audit");
                c.step("keys-id-ac-fail-" + failAt, () -> c.jdbc.execute(
                        (ConnectionCallback<List<Object>>) con -> {
                            try {
                                return keyedBatch(con, 600, failAt, new String[] {"id"});
                            } catch (Exception e) {
                                throw new RuntimeException(e);
                            }
                        }));
                c.step("keys-id-ac-rows-" + failAt, () -> c.jdbc.queryForObject("SELECT count(*) FROM audit", Long.class));
                c.jdbc.update("DELETE FROM audit");
            }
            for (int failAt : new int[] {-1, 300}) {
                c.step("keys-all-tx-fail-" + failAt, () -> c.tx.required(() -> c.jdbc.execute(
                        (ConnectionCallback<List<Object>>) con -> {
                            try {
                                return keyedBatch(con, 600, failAt, null);
                            } catch (Exception e) {
                                throw new RuntimeException(e);
                            }
                        })));
                c.step("keys-all-tx-rows-" + failAt, () -> c.jdbc.queryForObject("SELECT count(*) FROM audit", Long.class));
                c.jdbc.update("DELETE FROM audit");
            }
        });

        s.put("jdbc/r3-batch-returning-no-keys", c -> {
            for (int failAt : new int[] {-1, 0, 300}) {
                List<Object[]> rows = new ArrayList<>();
                for (int i = 0; i < 600; i++) {
                    rows.add(new Object[] {i == failAt ? null : "r" + i});
                }
                c.step("returning-fail-" + failAt, () -> {
                    try {
                        return outcome(c.jdbc.batchUpdate("INSERT INTO audit (what) VALUES (?) RETURNING id", rows),
                                List.of(), null);
                    } catch (org.springframework.dao.DataAccessException e) {
                        return outcome(((java.sql.BatchUpdateException) e.getCause()).getUpdateCounts(), List.of(), e);
                    }
                });
                c.step("returning-rows-" + failAt, () -> c.jdbc.queryForObject("SELECT count(*) FROM audit", Long.class));
                c.jdbc.update("DELETE FROM audit");
            }
            c.step("select-batch", () -> c.jdbc.batchUpdate("SELECT id FROM account WHERE id > ?",
                    List.of(new Object[] {0}, new Object[] {1000}, new Object[] {1})));
            c.step("static-update-and-select", () -> c.jdbc.batchUpdate(
                    "UPDATE account SET balance = balance WHERE id <= 2", "SELECT 1", "SELECT id FROM account WHERE id < 0"));
            c.step("keys-update-zero-rows", () -> c.jdbc.execute((ConnectionCallback<List<Object>>) con -> {
                try (PreparedStatement ps = con.prepareStatement(
                        "UPDATE account SET balance = balance WHERE id = ?", new String[] {"id"})) {
                    for (int id : new int[] {1, 999, 2}) {
                        ps.setInt(1, id);
                        ps.addBatch();
                    }
                    int[] counts = ps.executeBatch();
                    List<Object> keys = new ArrayList<>();
                    try (ResultSet rs = ps.getGeneratedKeys()) {
                        while (rs.next()) {
                            keys.add(rs.getInt(1));
                        }
                    }
                    return List.of(counts, keys);
                }
            }));
            // executeUpdate asks for at most one row: a SELECT with side
            // effects stops after the first.
            c.step("execute-update-select", () -> c.jdbc.execute((StatementCallback<Integer>) st ->
                    st.executeUpdate("SELECT nextval('audit_id_seq') FROM generate_series(1, 5)")));
            c.peer("sequence-after-execute-update", "SELECT last_value FROM audit_id_seq");
            if (!driver4214()) {
                // 42.7.14 fails this inside its protocol code; the pack refuses it there.
                c.step("prepared-multi-statement-batch", () -> c.jdbc.execute(
                        (ConnectionCallback<Object>) con -> {
                            try (PreparedStatement ps = con.prepareStatement(
                                    "INSERT INTO audit (what) VALUES (?); INSERT INTO audit (what) VALUES (?)")) {
                                for (int i = 0; i < 3; i++) {
                                    ps.setString(1, "pm" + i + "a");
                                    ps.setString(2, "pm" + i + "b");
                                    ps.addBatch();
                                }
                                try {
                                    return ps.executeBatch();
                                } catch (java.sql.BatchUpdateException e) {
                                    return List.of(e.getUpdateCounts(), e.getMessage(), String.valueOf(e.getNextException()));
                                }
                            }
                        }));
                c.step("prepared-multi-rows", () -> c.jdbc.queryForObject("SELECT count(*) FROM audit", Long.class));
            }
            c.step("static-multi-in-tx", () -> c.tx.required(() -> c.jdbc.batchUpdate(
                    "INSERT INTO audit (what) VALUES ('t1'); INSERT INTO audit (what) VALUES ('t2')")));
            c.step("static-multi-in-tx-rows", () -> c.jdbc.queryForObject("SELECT count(*) FROM audit WHERE what LIKE 't%'", Long.class));
        });

        s.put("jdbc/r3-batch-repeated-then-single", c -> {
            // A batch of several entries server-prepares its statement at
            // once, so the next execution of the same text reads binary.
            String sql = "SELECT CAST(? AS numeric) / 3";
            c.step("batch", () -> c.jdbc.execute((ConnectionCallback<Object>) con -> {
                List<Object> out = new ArrayList<>();
                try (PreparedStatement ps = con.prepareStatement(sql)) {
                    ps.setBigDecimal(1, BigDecimal.ONE);
                    ps.addBatch();
                    ps.setBigDecimal(1, BigDecimal.TEN);
                    ps.addBatch();
                    out.add(ps.executeBatch());
                }
                for (int i = 0; i < 3; i++) {
                    try (PreparedStatement ps = con.prepareStatement(sql)) {
                        ps.setBigDecimal(1, new BigDecimal("1e20"));
                        try (ResultSet rs = ps.executeQuery()) {
                            rs.next();
                            out.add(rs.getString(1) + "|" + rs.getObject(1) + "|" + rs.getBigDecimal(1));
                        }
                    }
                }
                return out;
            }));
        });
    }

    // ---- The pool ------------------------------------------------------

    /** A thread that runs tasks one at a time, for scenarios that interleave threads. */
    static final class Worker {
        private final BlockingQueue<Runnable> tasks = new LinkedBlockingQueue<>();
        private final Thread thread;

        Worker() {
            thread = new Thread(() -> {
                while (true) {
                    try {
                        Runnable r = tasks.take();
                        if (r == STOP) {
                            return;
                        }
                        r.run();
                    } catch (InterruptedException e) {
                        return;
                    }
                }
            });
            thread.start();
        }

        private static final Runnable STOP = () -> { };

        /** Runs a task on the worker and waits for it. */
        <T> T call(Ctx.Producer<T> body) throws Exception {
            Object[] result = new Object[1];
            Throwable[] failure = new Throwable[1];
            java.util.concurrent.CountDownLatch done = new java.util.concurrent.CountDownLatch(1);
            tasks.add(() -> {
                try {
                    result[0] = body.get();
                } catch (Throwable t) {
                    failure[0] = t;
                }
                done.countDown();
            });
            done.await();
            if (failure[0] != null) {
                throw new IllegalStateException("worker task threw", failure[0]);
            }
            @SuppressWarnings("unchecked")
            T t = (T) result[0];
            return t;
        }

        /** Starts a task on the worker without waiting; join() waits for it. */
        java.util.concurrent.CompletableFuture<Object> start(Ctx.Producer<Object> body) {
            java.util.concurrent.CompletableFuture<Object> f = new java.util.concurrent.CompletableFuture<>();
            tasks.add(() -> {
                try {
                    f.complete(body.get());
                } catch (Throwable t) {
                    f.completeExceptionally(t);
                }
            });
            return f;
        }

        void stop() throws InterruptedException {
            tasks.add(STOP);
            thread.join();
        }
    }

    /** The connection's tag: its jago.tag setting, set to name if it has none. */
    static String tag(Connection con, String name) throws Exception {
        try (Statement st = con.createStatement(); ResultSet rs = st.executeQuery("SELECT current_setting('jago.tag', true)")) {
            rs.next();
            String t = rs.getString(1);
            if (t == null || t.isEmpty()) {
                st.execute("SET jago.tag = '" + name + "'");
                return "new:" + name;
            }
            return t;
        }
    }

    static void awaitWaiting(HikariPoolMXBean pool, int n) throws Exception {
        long deadline = System.nanoTime() + 10_000_000_000L;
        while (pool.getThreadsAwaitingConnection() < n) {
            if (System.nanoTime() > deadline) {
                throw new IllegalStateException("no waiter");
            }
            Thread.sleep(5);
        }
        // HikariCP counts a waiter before it polls the hand-off queue.
        Thread.sleep(50);
    }

    static HikariDataSource makePool(String url, String user, String pass, String name, int maxSize, long timeoutMs) {
        HikariDataSource ds = new HikariDataSource();
        ds.setJdbcUrl(url);
        ds.setUsername(user);
        ds.setPassword(pass);
        ds.setPoolName(name);
        ds.setMaximumPoolSize(maxSize);
        if (timeoutMs > 0) {
            ds.setConnectionTimeout(timeoutMs);
        }
        return ds;
    }

    static void pool(Map<String, Scenario> s, String url, String user, String pass) {
        s.put("jdbc/r3-pool-two-threads", c -> {
            HikariPoolMXBean mx = ((HikariDataSource) c.dataSource).getHikariPoolMXBean();
            Worker b = new Worker();
            try {
                c.step("main-1", () -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "m1");
                    }
                });
                c.step("b-1", () -> b.call(() -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "b1");
                    }
                }));
                c.step("main-2", () -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "m2");
                    }
                });
                // main holds its own; b takes the first idle one in creation order.
                c.step("main-holds-b-borrows", () -> {
                    try (Connection held = c.dataSource.getConnection()) {
                        String h = tag(held, "mh");
                        return h + "|" + b.call(() -> {
                            try (Connection con = c.dataSource.getConnection()) {
                                return tag(con, "b2");
                            }
                        });
                    }
                });
                c.step("b-two-at-once", () -> b.call(() -> {
                    try (Connection x = c.dataSource.getConnection(); Connection y = c.dataSource.getConnection()) {
                        return tag(x, "bx") + "|" + tag(y, "by");
                    }
                }));
                c.step("b-again", () -> b.call(() -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "b3");
                    }
                }));
                c.step("counts", () -> mx.getTotalConnections() + "/" + mx.getActiveConnections() + "/" + mx.getIdleConnections());
            } finally {
                b.stop();
            }
        });

        s.put("jdbc/r3-pool-waiters-fifo", c -> {
            HikariPoolMXBean mx = ((HikariDataSource) c.dataSource).getHikariPoolMXBean();
            Worker w1 = new Worker();
            Worker w2 = new Worker();
            Worker w3 = new Worker();
            try {
                List<Connection> held = new ArrayList<>();
                for (int i = 0; i < 4; i++) {
                    Connection con = c.dataSource.getConnection();
                    c.note("held-" + i, tag(con, "h" + i));
                    held.add(con);
                }
                var f1 = w1.start(() -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "w1");
                    }
                });
                awaitWaiting(mx, 1);
                var f2 = w2.start(() -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "w2");
                    }
                });
                awaitWaiting(mx, 2);
                c.note("waiting", mx.getThreadsAwaitingConnection());
                held.get(2).close();
                c.note("w1-got", f1.join());
                held.get(0).close();
                c.note("w2-got", f2.join());
                // Nobody waits: the returned connection goes onto main's own list.
                held.get(1).close();
                c.step("main-next", () -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "mn");
                    }
                });
                c.step("w3-next", () -> w3.call(() -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "w3");
                    }
                }));
                held.get(3).close();
                c.step("counts", () -> mx.getTotalConnections() + "/" + mx.getActiveConnections() + "/" + mx.getIdleConnections());
            } finally {
                w1.stop();
                w2.stop();
                w3.stop();
            }
        });

        s.put("jdbc/r3-pool-many-threads", c -> {
            List<Worker> workers = new ArrayList<>();
            for (int i = 0; i < 6; i++) {
                workers.add(new Worker());
            }
            try {
                int[][] order = {{0}, {1}, {2}, {0}, {3}, {4}, {5}, {1}, {3}, {0}, {5}};
                int step = 0;
                for (int[] o : order) {
                    int w = o[0];
                    int n = step++;
                    c.step("step-" + n + "-w" + w, () -> workers.get(w).call(() -> {
                        try (Connection con = c.dataSource.getConnection()) {
                            return tag(con, "w" + w + "s" + n);
                        }
                    }));
                }
                // Three workers hold one each at once, then return them in reverse.
                c.step("hold-three", () -> {
                    List<Connection> cons = new ArrayList<>();
                    List<String> tags = new ArrayList<>();
                    for (int w = 0; w < 3; w++) {
                        int ww = w;
                        Connection con = workers.get(w).call(() -> c.dataSource.getConnection());
                        cons.add(con);
                        tags.add(workers.get(w).call(() -> tag(con, "hold" + ww)));
                    }
                    for (int w = 2; w >= 0; w--) {
                        Connection con = cons.get(w);
                        workers.get(w).call(() -> {
                            con.close();
                            return null;
                        });
                    }
                    return tags;
                });
                c.step("after-hold", () -> workers.get(4).call(() -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "after");
                    }
                }));
            } finally {
                for (Worker w : workers) {
                    w.stop();
                }
            }
        });

        s.put("jdbc/r3-pool-eviction-replacement", c -> {
            HikariPoolMXBean mx = ((HikariDataSource) c.dataSource).getHikariPoolMXBean();
            Worker b = new Worker();
            try {
                c.step("tag-all", () -> {
                    List<Connection> cons = new ArrayList<>();
                    List<String> tags = new ArrayList<>();
                    for (int i = 0; i < 4; i++) {
                        Connection con = c.dataSource.getConnection();
                        tags.add(tag(con, "t" + i));
                        cons.add(con);
                    }
                    for (Connection con : cons) {
                        con.close();
                    }
                    return tags;
                });
                // The connection main gets next is killed under it: the pool evicts it.
                c.step("kill-own", () -> {
                    try (Connection con = c.dataSource.getConnection(); Statement st = con.createStatement()) {
                        String t = tag(con, "x");
                        try {
                            st.execute("SELECT pg_terminate_backend(pg_backend_pid())");
                            return t + "|survived";
                        } catch (java.sql.SQLException e) {
                            return t + "|" + e.getSQLState();
                        }
                    }
                });
                c.step("counts-after-kill", () -> mx.getTotalConnections() + "/" + mx.getActiveConnections());
                c.step("main-after", () -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "ma");
                    }
                });
                c.step("b-after", () -> b.call(() -> {
                    try (Connection con = c.dataSource.getConnection()) {
                        return tag(con, "ba");
                    }
                }));
                c.step("hold-four", () -> {
                    List<Connection> cons = new ArrayList<>();
                    List<String> tags = new ArrayList<>();
                    for (int i = 0; i < 4; i++) {
                        Connection con = c.dataSource.getConnection();
                        tags.add(tag(con, "n" + i));
                        cons.add(con);
                    }
                    for (Connection con : cons) {
                        con.close();
                    }
                    return tags;
                });
                c.step("counts", () -> mx.getTotalConnections() + "/" + mx.getActiveConnections() + "/" + mx.getIdleConnections());
            } finally {
                b.stop();
            }
        });

        s.put("jdbc/r3-pool-size-one", c -> {
            Worker b = new Worker();
            try (HikariDataSource one = makePool(url, user, pass, "r3-one", 1, 1000)) {
                c.step("main", () -> {
                    try (Connection con = one.getConnection()) {
                        return tag(con, "only");
                    }
                });
                // The pool exists once a connection has been asked for.
                HikariPoolMXBean mx = one.getHikariPoolMXBean();
                Connection held = one.getConnection();
                var f = b.start(() -> {
                    try (Connection con = one.getConnection()) {
                        return tag(con, "b");
                    }
                });
                awaitWaiting(mx, 1);
                held.close();
                c.note("b-got", f.join());
                c.step("timeout", () -> {
                    try (Connection a = one.getConnection()) {
                        try (Connection x = one.getConnection()) {
                            return "second";
                        }
                    }
                });
                c.step("after-timeout", () -> {
                    try (Connection con = one.getConnection()) {
                        return tag(con, "z");
                    }
                });
            } finally {
                b.stop();
            }
        });
    }

    // ---- Mapping -------------------------------------------------------

    public static class Holder {
        private int id;
        private Optional<String> name;
        private Optional<Long> amount;
        private Optional<LocalDate> day;

        public Holder() {
        }

        public int getId() { return id; }
        public void setId(int id) { this.id = id; }
        public Optional<String> getName() { return name; }
        public void setName(Optional<String> name) { this.name = name; }
        public Optional<Long> getAmount() { return amount; }
        public void setAmount(Optional<Long> amount) { this.amount = amount; }
        public Optional<LocalDate> getDay() { return day; }
        public void setDay(Optional<LocalDate> day) { this.day = day; }

        @Override
        public String toString() {
            return "Holder(" + id + "," + name + "," + amount + "," + day + ")";
        }
    }

    public record HolderRecord(int id, Optional<String> name, Optional<Long> amount, Optional<LocalDate> day) {
    }

    public static class Leaf {
        private String name;

        public Leaf(String name) { this.name = name; }
        public String getName() { return name; }
    }

    public static class Inner {
        private Leaf leaf;
        private String label;

        public Inner(Leaf leaf, String label) { this.leaf = leaf; this.label = label; }
        public Leaf getLeaf() { return leaf; }
        public String getLabel() { return label; }
    }

    public static class Outer {
        private Inner inner;
        private Optional<Inner> maybe;

        public Outer(Inner inner, Optional<Inner> maybe) { this.inner = inner; this.maybe = maybe; }
        public Inner getInner() { return inner; }
        public Optional<Inner> getMaybe() { return maybe; }
    }

    static void mapping(Map<String, Scenario> s) {
        String q = "SELECT id, name, amount, day FROM (VALUES "
                + "(1, 'one', 10, DATE '2024-01-02'), (2, NULL, NULL, NULL), (3, '', 0, DATE '1969-12-31')) AS t(id, name, amount, day) ORDER BY id";
        s.put("jdbc/r3-optional-properties", c -> {
            c.step("bean", () -> c.jdbc.query(q, new BeanPropertyRowMapper<>(Holder.class)).toString());
            c.step("record", () -> c.jdbc.query(q, new SimplePropertyRowMapper<>(HolderRecord.class)).toString());
            c.step("client-record", () -> c.client.sql(q).query(HolderRecord.class).list().toString());
            c.step("client-bean", () -> c.client.sql(q).query(Holder.class).list().toString());
            c.step("bean-text-to-long", () -> c.jdbc.query("SELECT 4 AS id, 'x' AS amount",
                    new BeanPropertyRowMapper<>(Holder.class)).toString());
        });

        s.put("jdbc/r3-named-nested-paths", c -> {
            Outer full = new Outer(new Inner(new Leaf("leaf"), "lab"), Optional.of(new Inner(null, "maybe-lab")));
            Outer nullLeaf = new Outer(new Inner(null, "lab"), Optional.empty());
            String one = "SELECT CAST(:p AS text)";
            for (String path : new String[] {"inner.label", "inner.leaf.name", "maybe.label", "maybe.leaf.name", "inner.missing", "inner.leaf"}) {
                c.step("full-" + path, () -> c.named.queryForObject(one.replace(":p", ":" + path),
                        new BeanPropertySqlParameterSource(full), String.class));
                c.step("null-leaf-" + path, () -> c.named.queryForObject(one.replace(":p", ":" + path),
                        new BeanPropertySqlParameterSource(nullLeaf), String.class));
            }
            c.step("has-value", () -> {
                BeanPropertySqlParameterSource src = new BeanPropertySqlParameterSource(nullLeaf);
                return List.of(src.hasValue("inner.label"), src.hasValue("inner.leaf.name"), src.hasValue("maybe.label"),
                        src.hasValue("inner.missing"));
            });
            c.step("client-param-source", () -> c.client.sql("SELECT CAST(:label AS text)").paramSource(new Inner(null, "x"))
                    .query(String.class).single());
        });
    }

    // ---- JdbcClient streams --------------------------------------------

    static void streams(Map<String, Scenario> s) {
        s.put("jdbc/r3-client-stream", c -> {
            HikariPoolMXBean mx = ((HikariDataSource) c.dataSource).getHikariPoolMXBean();
            String all = "SELECT owner FROM account ORDER BY id";
            c.step("closed", () -> {
                try (Stream<String> st = c.client.sql(all).query(String.class).stream()) {
                    return st.toList();
                }
            });
            c.step("active-after-closed", mx::getActiveConnections);
            c.step("close-twice", () -> {
                Stream<String> st = c.client.sql(all).query(String.class).stream();
                List<String> out = st.limit(1).toList();
                st.close();
                st.close();
                return out;
            });
            c.step("not-consumed", () -> {
                Stream<String> st = c.client.sql(all).query(String.class).stream();
                st.close();
                return mx.getActiveConnections();
            });
            c.step("open-while-other-query", () -> {
                try (Stream<String> st = c.client.sql(all).query(String.class).stream()) {
                    String other = c.jdbc.queryForObject("SELECT count(*) FROM account", String.class);
                    return other + "|" + mx.getActiveConnections() + "|" + st.count();
                }
            });
            c.step("mapper-fails", () -> {
                try (Stream<Integer> st = c.client.sql(all).query((rs, n) -> rs.getInt(1)).stream()) {
                    return st.toList();
                }
            });
            c.step("named-stream", () -> {
                try (Stream<String> st = c.client.sql("SELECT owner FROM account WHERE id > :min ORDER BY id")
                        .param("min", 1).query(String.class).stream()) {
                    return st.toList();
                }
            });
            c.step("in-tx", () -> c.tx.required(() -> {
                try (Stream<String> st = c.client.sql(all).query(String.class).stream()) {
                    c.jdbc.update("INSERT INTO audit (what) VALUES ('in-tx')");
                    return st.toList() + "|" + mx.getActiveConnections();
                }
            }));
            c.step("in-tx-closed-after", () -> {
                Stream<String>[] kept = new Stream[1];
                Object r = c.tx.required(() -> {
                    kept[0] = c.client.sql(all).query(String.class).stream();
                    return kept[0].limit(2).toList();
                });
                int before = mx.getActiveConnections();
                kept[0].close();
                return r + "|" + before + "|" + mx.getActiveConnections();
            });
            Stream<?>[] leaked = new Stream<?>[1];
            c.step("leak", () -> {
                leaked[0] = c.client.sql(all).query(String.class).stream();
                return leaked[0].toList() + "|" + mx.getActiveConnections();
            });
            c.step("query-while-leaked", () -> c.jdbc.queryForObject("SELECT count(*) FROM account", Long.class));
            c.step("active-while-leaked", mx::getActiveConnections);
            leaked[0].close();
            c.step("active-after-leak-closed", mx::getActiveConnections);
            c.step("blank-query", () -> c.client.sql("   ").query().listOfRows());
            c.step("empty-query", () -> c.client.sql("").query().listOfRows());
            c.step("blank-update", () -> c.client.sql(" ").update());
            c.step("comment-query", () -> c.client.sql("-- nothing").query().listOfRows());
        });
    }

    // ---- PGobject ------------------------------------------------------

    static PGobject pg(String type, String value) throws java.sql.SQLException {
        PGobject o = new PGobject();
        o.setType(type);
        o.setValue(value);
        return o;
    }

    static void pgobjects(Map<String, Scenario> s) {
        s.put("jdbc/r3-pgobject-equality", c -> {
            c.step("json-jsonb", () -> {
                PGobject a = pg("json", "{\"a\":1}");
                PGobject b = pg("jsonb", "{\"a\":1}");
                return List.of(a.equals(b), b.equals(a), a.hashCode() == b.hashCode(), a.hashCode(), "{\"a\":1}".hashCode());
            });
            c.step("null-values", () -> {
                PGobject a = pg("json", null);
                PGobject b = pg("text", null);
                PGobject x = pg("json", "x");
                return List.of(a.equals(b), a.equals(x), x.equals(a), a.hashCode(), "" + a);
            });
            c.step("not-pgobject", () -> List.of(pg("text", "x").equals("x"), pg("text", "x").equals(null)));
            c.step("intervals", () -> c.jdbc.queryForObject(
                    "SELECT CAST('1 day 02:00:00' AS interval), CAST('26:00:00' AS interval), CAST('1 day 02:00:00' AS interval)",
                    (rs, n) -> {
                        Object a = rs.getObject(1);
                        Object b = rs.getObject(2);
                        Object a2 = rs.getObject(3);
                        PGobject plain = pg("interval", a.toString());
                        return List.of(a.getClass().getName(), a.equals(a2), a.hashCode() == a2.hashCode(), a.hashCode(),
                                a.equals(b), plain.equals(a), a.equals(plain), plain.hashCode() == a.hashCode(),
                                a.toString(), b.toString());
                    }));
            c.step("set-value-on-interval", () -> c.jdbc.queryForObject("SELECT CAST('1 day' AS interval)",
                    (rs, n) -> {
                        PGobject a = (PGobject) rs.getObject(1);
                        int before = a.hashCode();
                        a.setValue("2 days 00:00:00.5");
                        return List.of(before, a.hashCode(), a.getValue(), a.getType());
                    }));
            c.step("in-hash-set", () -> {
                java.util.Set<Object> set = new java.util.HashSet<>();
                set.add(pg("json", "1"));
                set.add(pg("jsonb", "1"));
                set.add(pg("json", "2"));
                return set.size();
            });
        });
    }
}
