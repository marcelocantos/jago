package jago.recorder;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.sql.BatchUpdateException;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.ResultSetMetaData;
import java.sql.SQLException;
import java.sql.Statement;
import java.sql.Timestamp;
import java.sql.Types;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.time.OffsetTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;

import com.zaxxer.hikari.HikariDataSource;

import org.postgresql.util.PGobject;
import org.springframework.dao.DataAccessException;
import org.springframework.data.jdbc.core.OneToManyResultSetExtractor;
import org.springframework.jdbc.BadSqlGrammarException;
import org.springframework.jdbc.UncategorizedSQLException;
import org.springframework.jdbc.core.BeanPropertyRowMapper;
import org.springframework.jdbc.core.ConnectionCallback;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.PreparedStatementCallback;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.jdbc.core.SimplePropertyRowMapper;
import org.springframework.jdbc.core.SingleColumnRowMapper;
import org.springframework.jdbc.core.SqlParameterValue;
import org.springframework.jdbc.core.StatementCallback;
import org.springframework.jdbc.core.namedparam.BeanPropertySqlParameterSource;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.namedparam.SqlParameterSource;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.jdbc.core.simple.SimpleJdbcInsert;
import org.springframework.jdbc.datasource.DataSourceTransactionManager;
import org.springframework.jdbc.support.GeneratedKeyHolder;
import org.springframework.jdbc.support.JdbcTransactionManager;
import org.springframework.jdbc.support.KeyHolder;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.TransactionStatus;
import org.springframework.transaction.interceptor.TransactionAspectSupport;
import org.springframework.transaction.support.DefaultTransactionDefinition;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.transaction.support.TransactionTemplate;

import jago.recorder.RecorderApplication.Scenario;

/**
 * The 22 scenarios of the round 2 review (docs/reviews/rt-jdbc-round2/java/R2Scenarios.java),
 * copied unchanged except that jdbc/r2-jdbc-client-edges closes, at its end,
 * the stream it leaves open, so that the connection it holds does not stay
 * out of the pool for the scenarios recorded after it.
 */
public final class R2Scenarios {

    private R2Scenarios() {
    }

    public enum Status {
        OPEN, CLOSED, PENDING
    }

    public static class AcronymBean {
        private int id;
        private String userID;
        private String aProp;
        private boolean activeFlag;
        private Status status;
        private Optional<String> note;

        public int getId() { return id; }
        public void setId(int id) { this.id = id; }
        public String getUserID() { return userID; }
        public void setUserID(String userID) { this.userID = userID; }
        public String getaProp() { return aProp; }
        public void setaProp(String aProp) { this.aProp = aProp; }
        public boolean isActiveFlag() { return activeFlag; }
        public void setActiveFlag(boolean activeFlag) { this.activeFlag = activeFlag; }
        public Status getStatus() { return status; }
        public void setStatus(Status status) { this.status = status; }
        public Optional<String> getNote() { return note; }
        public void setNote(Optional<String> note) { this.note = note; }

        @Override
        public String toString() {
            return "AcronymBean(" + id + "," + userID + "," + aProp + "," + activeFlag + "," + status + "," + note + ")";
        }
    }

    public static class SimpleBean {
        private int id;
        private String ownerName;
        private Status status;
        private boolean flag;

        public int getId() { return id; }
        public void setId(int id) { this.id = id; }
        public String getOwnerName() { return ownerName; }
        public void setOwnerName(String ownerName) { this.ownerName = ownerName; }
        public Status getStatus() { return status; }
        public void setStatus(Status status) { this.status = status; }
        public boolean isFlag() { return flag; }
        public void setFlag(boolean flag) { this.flag = flag; }

        @Override
        public String toString() {
            return "SimpleBean(" + id + "," + ownerName + "," + status + "," + flag + ")";
        }
    }

    public record ItemRecord(int itemId, String itemName, Status status, Optional<String> tag) {
    }

    public record SimpleRecord(int itemId, String itemName, Status status) {
    }

    public static class NestedInner {
        private String label;
        private Integer count;
        public NestedInner(String label, Integer count) { this.label = label; this.count = count; }
        public String getLabel() { return label; }
        public Integer getCount() { return count; }
    }

    public static class NestedOuter {
        private Integer id;
        private String title;
        private LocalDate when;
        private BigDecimal amount;
        private Status status;
        private NestedInner inner;
        public NestedOuter(Integer id, String title, LocalDate when, BigDecimal amount, Status status, NestedInner inner) {
            this.id = id; this.title = title; this.when = when; this.amount = amount; this.status = status; this.inner = inner;
        }
        public Integer getId() { return id; }
        public String getTitle() { return title; }
        public LocalDate getWhen() { return when; }
        public BigDecimal getAmount() { return amount; }
        public Status getStatus() { return status; }
        public NestedInner getInner() { return inner; }
    }

    public static class ParentNode {
        public final int id;
        public final String name;
        public final List<String> children = new ArrayList<>();
        public ParentNode(int id, String name) { this.id = id; this.name = name; }
        @Override
        public String toString() { return id + ":" + name + ":" + children; }
    }

    public static class ParentChildExtractor extends OneToManyResultSetExtractor<ParentNode, String, Integer> {
        public ParentChildExtractor(RowMapper<ParentNode> root, RowMapper<String> child, ExpectedResults expected) {
            super(root, child, expected);
        }
        @Override
        protected Integer mapPrimaryKey(ResultSet rs) throws SQLException {
            return rs.getInt("p_id");
        }
        @Override
        protected Integer mapForeignKey(ResultSet rs) throws SQLException {
            int v = rs.getInt("c_pid");
            return rs.wasNull() ? null : v;
        }
        @Override
        protected void addChild(ParentNode root, String child) {
            root.children.add(child);
        }
    }

    @FunctionalInterface
    interface Get {
        Object get(ResultSet rs) throws Exception;
    }

    @SafeVarargs
    private static List<Object> each(ResultSet rs, Get... getters) {
        List<Object> out = new ArrayList<>();
        for (Get g : getters) {
            try {
                Object v = g.get(rs);
                if (v instanceof java.util.Date || v instanceof java.time.temporal.Temporal) {
                    out.add(v.getClass().getSimpleName() + ":" + String.valueOf(v));
                } else {
                    out.add(v);
                }
            } catch (Throwable e) {
                out.add(e.getClass().getName() + ": " + e.getMessage());
            }
        }
        return out;
    }

    private static HikariDataSource makePool(String url, String user, String pass, String urlExtra, String name, int maxSize) {
        HikariDataSource ds = new HikariDataSource();
        String u = url;
        if (urlExtra != null && !urlExtra.isEmpty()) {
            u = u + (u.contains("?") ? "&" : "?") + urlExtra;
        }
        ds.setJdbcUrl(u);
        ds.setUsername(user);
        ds.setPassword(pass);
        ds.setPoolName(name);
        ds.setMaximumPoolSize(maxSize);
        return ds;
    }

    private static String audit(Ctx c, String what) {
        c.jdbc.update("INSERT INTO audit (what) VALUES (?)", what);
        return what;
    }

    public static void register(Map<String, Scenario> s, R2TxService r2tx, String url, String user, String pass) {

        // 1. jdbc/r2-batch-generated-keys
        s.put("jdbc/r2-batch-generated-keys", c -> {
            c.step("batch-return-generated-keys", () -> c.jdbc.execute((ConnectionCallback<List<Object>>) con -> {
                try (PreparedStatement ps = con.prepareStatement(
                        "INSERT INTO audit (what) VALUES (?)", Statement.RETURN_GENERATED_KEYS)) {
                    for (String w : List.of("gk1", "gk2", "gk3")) {
                        ps.setString(1, w);
                        ps.addBatch();
                    }
                    int[] counts = ps.executeBatch();
                    List<Object> keys = new ArrayList<>();
                    try (ResultSet rs = ps.getGeneratedKeys()) {
                        while (rs.next()) {
                            keys.add(rs.getInt("id") + ":" + rs.getString("what"));
                        }
                    }
                    return List.of(counts, keys);
                }
            }));
            c.step("batch-return-named-columns", () -> c.jdbc.execute((ConnectionCallback<List<Object>>) con -> {
                try (PreparedStatement ps = con.prepareStatement(
                        "INSERT INTO entry (account_id, amount, memo) VALUES (?, ?, ?)",
                        new String[]{"id", "memo"})) {
                    for (int i = 1; i <= 3; i++) {
                        ps.setInt(1, 1);
                        ps.setBigDecimal(2, BigDecimal.valueOf(i));
                        ps.setString(3, "bm" + i);
                        ps.addBatch();
                    }
                    int[] counts = ps.executeBatch();
                    List<Object> keys = new ArrayList<>();
                    try (ResultSet rs = ps.getGeneratedKeys()) {
                        while (rs.next()) {
                            keys.add(rs.getLong(1) + ":" + rs.getString(2));
                        }
                    }
                    return List.of(counts, keys);
                }
            }));
        });

        // 2. jdbc/r2-batch-boundaries-deep
        s.put("jdbc/r2-batch-boundaries-deep", c -> {
            String ins = "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)";
            for (int failAt : new int[]{0, 254, 510, 511, 765, 767, 769}) {
                List<Object[]> rows = new ArrayList<>();
                for (int i = 0; i < 770; i++) {
                    rows.add(new Object[]{i == failAt ? 1 : 10000 + i, "b" + failAt + "-" + i, BigDecimal.ONE});
                }
                c.step("ac-770-fail-" + failAt, () -> {
                    try {
                        c.jdbc.batchUpdate(ins, rows);
                        return "no-failure";
                    } catch (DataAccessException e) {
                        int[] counts = ((BatchUpdateException) e.getCause()).getUpdateCounts();
                        int ok = 0, failed = 0, firstFail = -1;
                        for (int i = 0; i < counts.length; i++) {
                            if (counts[i] == 1) ok++;
                            else if (counts[i] == Statement.EXECUTE_FAILED) {
                                failed++;
                                if (firstFail < 0) firstFail = i;
                            }
                        }
                        return e.getClass().getSimpleName() + "|len=" + counts.length + "|ok=" + ok + "|fail=" + failed + "|firstFail=" + firstFail;
                    }
                });
                c.step("ac-770-survivors-" + failAt, () -> c.jdbc.queryForObject(
                        "SELECT count(*) || '/' || coalesce(max(id), 0) FROM account WHERE id >= 10000", String.class));
                c.jdbc.update("DELETE FROM account WHERE id >= 10000");
            }
            for (int failAt : new int[]{0, 260, 519}) {
                List<Object[]> rows = new ArrayList<>();
                for (int i = 0; i < 520; i++) {
                    rows.add(new Object[]{i == failAt ? 1 : 20000 + i, "tx" + failAt + "-" + i, BigDecimal.ONE});
                }
                c.step("tx-520-fail-" + failAt, () -> {
                    try {
                        return c.tx.required(() -> c.jdbc.batchUpdate(ins, rows));
                    } catch (DataAccessException e) {
                        int[] counts = ((BatchUpdateException) e.getCause()).getUpdateCounts();
                        int ok = 0, failed = 0, firstFail = -1;
                        for (int i = 0; i < counts.length; i++) {
                            if (counts[i] == 1) ok++;
                            else if (counts[i] == Statement.EXECUTE_FAILED) {
                                failed++;
                                if (firstFail < 0) firstFail = i;
                            }
                        }
                        return e.getClass().getSimpleName() + "|len=" + counts.length + "|ok=" + ok + "|fail=" + failed + "|firstFail=" + firstFail;
                    }
                });
                c.step("tx-520-survivors-" + failAt, () -> c.jdbc.queryForObject(
                        "SELECT count(*) FROM account WHERE id >= 20000", Integer.class));
            }
            c.step("empty-static-batch", () -> c.jdbc.execute((StatementCallback<int[]>) Statement::executeBatch));
            c.step("empty-prepared-batch", () -> c.jdbc.execute(ins, (PreparedStatementCallback<int[]>) PreparedStatement::executeBatch));
            c.step("empty-list-batch", () -> c.jdbc.batchUpdate(ins, List.of()));
            c.step("empty-param-batch", () -> c.jdbc.batchUpdate(ins, List.<Integer>of(), 3, (ps, id) -> {}));
            c.step("exact-multiple-param-batch", () -> c.jdbc.batchUpdate(ins, List.of(30001, 30002, 30003, 30004, 30005, 30006), 3, (ps, id) -> {
                ps.setInt(1, id);
                ps.setString(2, "em" + id);
                ps.setBigDecimal(3, BigDecimal.ONE);
            }));
        });

        // 3. jdbc/r2-batch-returning-and-multi
        s.put("jdbc/r2-batch-returning-and-multi", c -> {
            c.step("ps-batch-select-ac", () -> c.jdbc.batchUpdate("SELECT id FROM account WHERE id = ?",
                    List.of(new Object[]{1}, new Object[]{2})));
            c.step("ps-batch-returning-ac", () -> c.jdbc.batchUpdate(
                    "INSERT INTO audit (what) VALUES (?) RETURNING id",
                    List.of(new Object[]{"ret1"}, new Object[]{"ret2"})));
            c.step("ps-batch-returning-tx", () -> c.tx.required(() -> c.jdbc.batchUpdate(
                    "INSERT INTO audit (what) VALUES (?) RETURNING id",
                    List.of(new Object[]{"rettx1"}, new Object[]{"rettx2"}))));
            c.step("static-batch-multi-stmt", () -> c.jdbc.batchUpdate(
                    "INSERT INTO audit (what) VALUES ('ms1'); INSERT INTO audit (what) VALUES ('ms2')",
                    "INSERT INTO audit (what) VALUES ('ms3')"));
            try (HikariDataSource ds = makePool(url, user, pass, "reWriteBatchedInserts=false", "r2-rew-false", 2)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                c.step("rewrite-false-batch", () -> jt.batchUpdate("INSERT INTO audit (what) VALUES (?)",
                        List.of(new Object[]{"rf1"}, new Object[]{"rf2"})));
            }
        });

        // 4. jdbc/r2-binary-threshold-numeric-floats
        s.put("jdbc/r2-binary-threshold-numeric-floats", c -> {
            try (HikariDataSource ds = makePool(url, user, pass, "prepareThreshold=5", "r2-bin-num", 1)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                // Numeric extremes: run 1 (text) vs run 7 (binary)
                String[] nums = {"1.00000000000000000000", "1e-50", "1e50", "NaN", "Infinity", "-Infinity", "-0.0000", "9223372036854775807", "-9223372036854775808"};
                for (String n : nums) {
                    // Use fresh SQL per value? No, to compare pre- vs post-threshold for the SAME value,
                    // execute the same SQL 7 times passing `n` on exec 1 and exec 7!
                    // Using a single parameterized SQL with a dedicated connection warms it across calls.
                }
                // Warm one SQL per type by executing 6 times with a harmless value, capturing exec 1 vs exec 7 on a fresh pool for exec 1!
                // Even cleaner: on a fresh single-conn pool, exec 1..7 on the exact same SQL for each value?
                // Let's use distinct SQL alias per value ("SELECT ?::numeric AS v_i") so exec 1 is guaranteed text and exec 7 is guaranteed binary!
                for (int i = 0; i < nums.length; i++) {
                    String n = nums[i];
                    String sql = "SELECT ?::numeric AS n_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getBoolean(1), r -> r.getByte(1), r -> r.getShort(1),
                                r -> r.getInt(1), r -> r.getLong(1), r -> r.getFloat(1), r -> r.getDouble(1),
                                r -> r.getBigDecimal(1), r -> r.getObject(1)), n);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("numeric-pre " + n, pre);
                    c.note("numeric-post " + n, post);
                }
                String[] f4s = {"NaN", "Infinity", "-Infinity", "-0.0", "1e-40", "3.4028235e38", "0.1", "1e20"};
                for (int i = 0; i < f4s.length; i++) {
                    String f = f4s[i];
                    String sql = "SELECT ?::float4 AS f4_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getBoolean(1), r -> r.getInt(1), r -> r.getLong(1),
                                r -> r.getFloat(1), r -> r.getDouble(1), r -> r.getBigDecimal(1), r -> r.getObject(1)), f);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("float4-pre " + f, pre);
                    c.note("float4-post " + f, post);
                }
                String[] f8s = {"NaN", "Infinity", "-Infinity", "-0.0", "1e-320", "1.7976931348623157e308", "0.1", "1e20"};
                for (int i = 0; i < f8s.length; i++) {
                    String f = f8s[i];
                    String sql = "SELECT ?::float8 AS f8_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getBoolean(1), r -> r.getInt(1), r -> r.getLong(1),
                                r -> r.getFloat(1), r -> r.getDouble(1), r -> r.getBigDecimal(1), r -> r.getObject(1)), f);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("float8-pre " + f, pre);
                    c.note("float8-post " + f, post);
                }
                Object[][] ints = {
                        {"int2-min", "int2", "-32768"}, {"int2-max", "int2", "32767"}, {"int2-one", "int2", "1"},
                        {"int4-min", "int4", "-2147483648"}, {"int4-max", "int4", "2147483647"}, {"int4-zero", "int4", "0"},
                        {"int8-min", "int8", "-9223372036854775808"}, {"int8-max", "int8", "9223372036854775807"},
                };
                for (int i = 0; i < ints.length; i++) {
                    String label = (String) ints[i][0];
                    String pgType = (String) ints[i][1];
                    String val = (String) ints[i][2];
                    String sql = "SELECT ?::" + pgType + " AS i_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getBoolean(1), r -> r.getByte(1), r -> r.getShort(1),
                                r -> r.getInt(1), r -> r.getLong(1), r -> r.getFloat(1), r -> r.getDouble(1),
                                r -> r.getBigDecimal(1), r -> r.getObject(1)), val);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note(label + "-pre", pre);
                    c.note(label + "-post", post);
                }
            }
        });

        // 5. jdbc/r2-binary-threshold-temporal
        s.put("jdbc/r2-binary-threshold-temporal", c -> {
            try (HikariDataSource ds = makePool(url, user, pass, "prepareThreshold=5", "r2-bin-time", 1)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                String[] tsVals = {"2024-03-10 02:30:00", "2024-11-03 01:30:00", "1969-12-31 23:59:59.123456",
                        "1883-11-18 12:00:00", "0044-03-15 12:00:00 BC", "infinity", "-infinity", "12345-06-07 08:09:10.123456"};
                for (int i = 0; i < tsVals.length; i++) {
                    String v = tsVals[i];
                    String sql = "SELECT ?::timestamp AS ts_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getTimestamp(1), r -> r.getTimestamp(1).getTime(),
                                r -> r.getDate(1), r -> r.getTime(1), r -> r.getObject(1, LocalDateTime.class)), v);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("ts-pre " + v, pre);
                    c.note("ts-post " + v, post);
                }
                String[] tstzVals = {"2024-03-10 06:30:00+00", "2024-11-03 05:30:00+00", "2024-11-03 06:30:00+00",
                        "1969-12-31 23:59:59.123456+00", "0044-03-15 12:00:00+00 BC", "infinity", "-infinity"};
                for (int i = 0; i < tstzVals.length; i++) {
                    String v = tstzVals[i];
                    String sql = "SELECT ?::timestamptz AS tz_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getTimestamp(1), r -> r.getTimestamp(1).getTime(),
                                r -> r.getDate(1), r -> r.getTime(1), r -> r.getObject(1, OffsetDateTime.class)), v);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("tstz-pre " + v, pre);
                    c.note("tstz-post " + v, post);
                }
                String[] dateVals = {"infinity", "-infinity", "0044-03-15 BC", "1582-10-04", "1582-10-15", "1969-12-31", "1970-01-01", "12345-06-07"};
                for (int i = 0; i < dateVals.length; i++) {
                    String v = dateVals[i];
                    String sql = "SELECT ?::date AS d_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getDate(1), r -> r.getDate(1).getTime(),
                                r -> r.getTimestamp(1), r -> r.getObject(1, LocalDate.class)), v);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("date-pre " + v, pre);
                    c.note("date-post " + v, post);
                }
                String[] timeVals = {"00:00:00", "12:34:56.789123", "23:59:59.999999", "24:00:00"};
                for (int i = 0; i < timeVals.length; i++) {
                    String v = timeVals[i];
                    String sql = "SELECT ?::time AS tm_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getTime(1), r -> r.getTime(1).getTime(),
                                r -> r.getTimestamp(1), r -> r.getObject(1, LocalTime.class)), v);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("time-pre " + v, pre);
                    c.note("time-post " + v, post);
                }
                String[] timetzVals = {"13:45:10.5+02", "00:00:00-05", "24:00:00+00", "12:00:00+05:30:15"};
                for (int i = 0; i < timetzVals.length; i++) {
                    String v = timetzVals[i];
                    String sql = "SELECT ?::timetz AS ttz_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getTime(1), r -> r.getTime(1).getTime(),
                                r -> r.getObject(1, OffsetTime.class)), v);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("timetz-pre " + v, pre);
                    c.note("timetz-post " + v, post);
                }
            }
        });

        // 6. jdbc/r2-binary-threshold-bytea-uuid-arrays-bool
        s.put("jdbc/r2-binary-threshold-bytea-uuid-arrays-bool", c -> {
            try (HikariDataSource ds = makePool(url, user, pass, "prepareThreshold=5", "r2-bin-misc", 1)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                String[] byteaVals = {"\\x", "\\x00017f80ff", "\\x68656c6c6f"};
                for (int i = 0; i < byteaVals.length; i++) {
                    String v = byteaVals[i];
                    String sql = "SELECT ?::bytea AS b_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getBytes(1), r -> r.getString(1), r -> r.getObject(1)), v);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("bytea-pre " + i, pre);
                    c.note("bytea-post " + i, post);
                }
                String[] uuidVals = {"00000000-0000-0000-0000-000000000000", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"};
                for (int i = 0; i < uuidVals.length; i++) {
                    String v = uuidVals[i];
                    String sql = "SELECT ?::uuid AS u_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getObject(1), r -> r.getObject(1, UUID.class)), v);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("uuid-pre " + i, pre);
                    c.note("uuid-post " + i, post);
                }
                for (int i = 0; i < 2; i++) {
                    boolean b = i == 0;
                    String sql = "SELECT ?::bool AS bo_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> r.getBoolean(1), r -> r.getInt(1), r -> r.getByte(1), r -> r.getObject(1)), b);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("bool-pre " + b, pre);
                    c.note("bool-post " + b, post);
                }
                String[][] arrays = {
                        {"int2[]", "{-32768,0,32767,NULL}"}, {"int4[]", "{-2147483648,1,NULL}"},
                        {"int8[]", "{9223372036854775807,NULL}"}, {"float4[]", "{0.1,NaN,Infinity,NULL}"},
                        {"float8[]", "{0.1,1e20,NaN,NULL}"}, {"text[]", "{a,\"b,c\",NULL,\"\"}"},
                        {"bool[]", "{true,false,NULL}"}, {"numeric[]", "{1.50,NaN,NULL}"},
                        {"bytea[]", "{\"\\\\x00ff\",NULL}"}, {"int4[]-empty", "{}"},
                };
                for (int i = 0; i < arrays.length; i++) {
                    String pgType = arrays[i][0].replace("-empty", "");
                    String val = arrays[i][1];
                    String sql = "SELECT ?::" + pgType + " AS arr_" + i;
                    List<Object> pre = null, post = null;
                    for (int iter = 1; iter <= 7; iter++) {
                        List<Object> got = jt.queryForObject(sql, (rs, rn) -> each(rs,
                                r -> r.getString(1), r -> String.valueOf(r.getObject(1))), val);
                        if (iter == 1) pre = got;
                        if (iter == 7) post = got;
                    }
                    c.note("arr-pre " + arrays[i][0], pre);
                    c.note("arr-post " + arrays[i][0], post);
                }
            }
            // Dedicated pools: prepareThreshold=1, prepareThreshold=0, binaryTransfer=false, preparedStatementCacheQueries=2
            try (HikariDataSource ds = makePool(url, user, pass, "prepareThreshold=1", "r2-pt1", 1)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                List<String> out = new ArrayList<>();
                for (int i = 1; i <= 3; i++) {
                    out.add(jt.queryForObject("SELECT ?::float8", (rs, rn) -> rs.getString(1), "1e20"));
                }
                c.note("pt1-float8", out);
            }
            try (HikariDataSource ds = makePool(url, user, pass, "prepareThreshold=0", "r2-pt0", 1)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                List<String> out = new ArrayList<>();
                for (int i = 1; i <= 7; i++) {
                    out.add(jt.queryForObject("SELECT ?::float8", (rs, rn) -> rs.getString(1), "1e20"));
                }
                c.note("pt0-float8", out);
            }
            try (HikariDataSource ds = makePool(url, user, pass, "binaryTransfer=false&prepareThreshold=1", "r2-btf", 1)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                List<String> out = new ArrayList<>();
                for (int i = 1; i <= 4; i++) {
                    out.add(jt.queryForObject("SELECT ?::float8", (rs, rn) -> rs.getString(1), "1e20"));
                }
                c.note("btfalse-float8", out);
            }
            try (HikariDataSource ds = makePool(url, user, pass, "prepareThreshold=2&preparedStatementCacheQueries=2", "r2-lru", 1)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                // Execute q1 twice (count=2, prepared), then q2 & q3 evict q1 from 2-entry LRU, then q1 again should be text (count=1)!
                String q1 = "SELECT ?::float8 AS q1";
                jt.queryForObject(q1, (rs, rn) -> rs.getString(1), "1e20");
                jt.queryForObject(q1, (rs, rn) -> rs.getString(1), "1e20");
                String q1Warm = jt.queryForObject(q1, (rs, rn) -> rs.getString(1), "1e20");
                jt.queryForObject("SELECT ?::int AS q2", (rs, rn) -> rs.getInt(1), 1);
                jt.queryForObject("SELECT ?::int AS q3", (rs, rn) -> rs.getInt(1), 2);
                String q1AfterEvict = jt.queryForObject(q1, (rs, rn) -> rs.getString(1), "1e20");
                c.note("lru-eviction", List.of(q1Warm, q1AfterEvict));
            }
        });

        // 7. jdbc/r2-pool-session-state-and-thread-bag
        s.put("jdbc/r2-pool-session-state-and-thread-bag", c -> {
            try (HikariDataSource ds = makePool(url, user, pass, "", "r2-bag", 2)) {
                // Pre-open 2 connections
                Connection c1 = ds.getConnection();
                Connection c2 = ds.getConnection();
                c1.close();
                c2.close();

                // Main thread sets session state, temp table, advisory lock, then returns conn.
                c.step("threadA-set-state", () -> {
                    try (Connection con = ds.getConnection(); Statement st = con.createStatement()) {
                        st.execute("SET work_mem = '16MB'");
                        st.execute("CREATE TEMP TABLE r2_tmp (v int)");
                        st.execute("INSERT INTO r2_tmp VALUES (77)");
                        st.execute("SELECT pg_advisory_lock(99911)");
                    }
                    return "set";
                });
                // Thread B borrows while main has returned: gets other conn (or steals), verify isolation, returns it.
                c.step("threadB-check", () -> {
                    AtomicReference<Object> res = new AtomicReference<>();
                    c.onNewThread(() -> {
                        try (Connection con = ds.getConnection(); Statement st = con.createStatement()) {
                            String wm;
                            try (ResultSet rs = st.executeQuery("SHOW work_mem")) {
                                rs.next();
                                wm = rs.getString(1);
                            }
                            boolean tryLock;
                            try (ResultSet rs = st.executeQuery("SELECT pg_try_advisory_lock(99911)")) {
                                rs.next();
                                tryLock = rs.getBoolean(1);
                            }
                            if (tryLock) {
                                st.execute("SELECT pg_advisory_unlock(99911)");
                            }
                            res.set(wm + "|tryLock=" + tryLock);
                        }
                    });
                    return res.get();
                });
                // Thread A borrows again: Hikari thread-local bag hands A back its own connection!
                c.step("threadA-reborrow", () -> {
                    try (Connection con = ds.getConnection(); Statement st = con.createStatement()) {
                        String wm;
                        try (ResultSet rs = st.executeQuery("SHOW work_mem")) {
                            rs.next();
                            wm = rs.getString(1);
                        }
                        int tmpVal;
                        try (ResultSet rs = st.executeQuery("SELECT v FROM r2_tmp")) {
                            rs.next();
                            tmpVal = rs.getInt(1);
                        }
                        boolean unlocked;
                        try (ResultSet rs = st.executeQuery("SELECT pg_advisory_unlock(99911)")) {
                            rs.next();
                            unlocked = rs.getBoolean(1);
                        }
                        st.execute("DROP TABLE r2_tmp");
                        st.execute("RESET work_mem");
                        return wm + "|tmp=" + tmpVal + "|unlocked=" + unlocked;
                    }
                });

                // Dirty state tests on single-connection pool
                try (HikariDataSource ds1 = makePool(url, user, pass, "", "r2-dirty", 1)) {
                    // 1) autoCommit=false, uncommitted insert, close()
                    c.step("dirty-uncommitted", () -> {
                        try (Connection con = ds1.getConnection()) {
                            con.setAutoCommit(false);
                            try (Statement st = con.createStatement()) {
                                st.executeUpdate("INSERT INTO audit (what) VALUES ('dirty-uncommitted')");
                            }
                        }
                        try (Connection con = ds1.getConnection()) {
                            return "ac=" + con.getAutoCommit();
                        }
                    });
                    // 2) autoCommit=false, aborted tx (25P02), close()
                    c.step("dirty-aborted-tx", () -> {
                        try (Connection con = ds1.getConnection()) {
                            con.setAutoCommit(false);
                            try (Statement st = con.createStatement()) {
                                st.executeUpdate("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                            } catch (SQLException ignored) {}
                        }
                        try (Connection con = ds1.getConnection(); Statement st = con.createStatement(); ResultSet rs = st.executeQuery("SELECT 42")) {
                            rs.next();
                            return "ac=" + con.getAutoCommit() + "|val=" + rs.getInt(1);
                        }
                    });
                    // 3) setReadOnly(true) mid-tx throws 25001; setReadOnly(true) before tx + close restores readOnly=false
                    c.step("dirty-readonly-midtx", () -> {
                        try (Connection con = ds1.getConnection()) {
                            con.setAutoCommit(false);
                            try (Statement st = con.createStatement()) {
                                st.executeUpdate("INSERT INTO audit (what) VALUES ('ro-mid')");
                            }
                            con.setReadOnly(true);
                            return "no-err";
                        }
                    });
                    c.step("dirty-readonly-restore", () -> {
                        try (Connection con = ds1.getConnection()) {
                            con.setReadOnly(true);
                            con.setAutoCommit(false);
                            try (Statement st = con.createStatement(); ResultSet rs = st.executeQuery("SELECT 1")) {
                                rs.next();
                            }
                        }
                        try (Connection con = ds1.getConnection(); Statement st = con.createStatement()) {
                            boolean ro = con.isReadOnly();
                            int n = st.executeUpdate("INSERT INTO audit (what) VALUES ('after-ro-restore')");
                            return "ro=" + ro + "|ins=" + n;
                        }
                    });
                    // 4) setTransactionIsolation(SERIALIZABLE), close() -> restored
                    c.step("dirty-isolation-restore", () -> {
                        try (Connection con = ds1.getConnection()) {
                            con.setTransactionIsolation(Connection.TRANSACTION_SERIALIZABLE);
                        }
                        try (Connection con = ds1.getConnection()) {
                            return con.getTransactionIsolation();
                        }
                    });
                    // 5) setAutoCommit(false), setReadOnly(true), setReadOnly(false), insert, close() -> MUST roll back!
                    c.step("dirty-readonly-toggle-uncommitted", () -> {
                        try (Connection con = ds1.getConnection()) {
                            con.setAutoCommit(false);
                            con.setReadOnly(true);
                            con.setReadOnly(false);
                            try (Statement st = con.createStatement()) {
                                st.executeUpdate("INSERT INTO audit (what) VALUES ('ro-toggle-rollback')");
                            }
                        }
                        return "closed";
                    });
                    // 6) Raw SQL BEGIN while autoCommit=true, insert, close()
                    c.step("dirty-raw-begin-autocommit", () -> {
                        try (Connection con = ds1.getConnection(); Statement st = con.createStatement()) {
                            st.execute("BEGIN");
                            st.executeUpdate("INSERT INTO audit (what) VALUES ('raw-begin')");
                        }
                        try (Connection con = ds1.getConnection(); Statement st = con.createStatement()) {
                            // Check if tx is still open or rolled back by checking txid / trying ROLLBACK
                            st.execute("ROLLBACK");
                            return "after-raw-begin";
                        }
                    });
                }
            }
            c.peer("peer-audit", "SELECT what FROM audit ORDER BY id");
        });

        // 8. tx/r2-propagation-matrix-edges
        s.put("tx/r2-propagation-matrix-edges", c -> {
            // REQUIRES_NEW inside rollback-only outer REQUIRED
            c.step("rn-inside-rollback-only", () -> c.tx.required(() -> {
                audit(c, "outer-ro-1");
                TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                c.tx.requiresNew(() -> audit(c, "rn-inside-ro-commits"));
                return "outer-done";
            }));
            c.peer("peer-after-rn-ro", "SELECT what FROM audit ORDER BY id");

            // NESTED inside rollback-only outer REQUIRED -> CannotCreateTransactionException
            c.step("nested-inside-rollback-only", () -> c.tx.required(() -> {
                audit(c, "outer-ro-2");
                TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                return c.tx.nested(() -> audit(c, "nested-should-not-run"));
            }));

            // 2-level NESTED inside NESTED
            c.step("nested-in-nested", () -> c.tx.required(() -> {
                audit(c, "n-outer");
                c.tx.nested(() -> {
                    audit(c, "n-mid-1");
                    c.step("n-inner-fail", () -> c.tx.nested(() -> {
                        audit(c, "n-inner-rollback");
                        throw new TxService.AppRuntimeProblem("inner-nested");
                    }));
                    audit(c, "n-mid-2");
                    return "mid-ok";
                });
                return "outer-ok";
            }));
            c.peer("peer-after-nested-in-nested", "SELECT what FROM audit ORDER BY id");

            // NESTED savepoint release failure after caught DB abort (25P02)
            c.step("nested-release-after-db-abort", () -> c.tx.required(() -> {
                audit(c, "na-outer");
                return c.tx.nested(() -> {
                    try {
                        c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                    } catch (DataAccessException ignored) {}
                    return "returning-normally-to-release-savepoint";
                });
            }));

            // NOT_SUPPORTED suspending outer REQUIRED with active synchronisations
            List<String> syncLog = new ArrayList<>();
            c.step("not-supported-with-sync", () -> c.tx.required(() -> {
                audit(c, "ns-outer-1");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public void suspend() { syncLog.add("suspend"); }
                    @Override public void resume() { syncLog.add("resume"); }
                    @Override public void beforeCommit(boolean ro) { syncLog.add("beforeCommit:" + ro); }
                    @Override public void afterCommit() { syncLog.add("afterCommit"); }
                    @Override public void afterCompletion(int st) { syncLog.add("afterCompletion:" + st); }
                });
                c.tx.notSupported(() -> {
                    syncLog.add("in-ns:actual=" + TransactionSynchronizationManager.isActualTransactionActive()
                            + ",sync=" + TransactionSynchronizationManager.isSynchronizationActive());
                    audit(c, "ns-inner-autocommit");
                    c.peer("peer-during-ns", "SELECT what FROM audit WHERE what LIKE 'ns-%' ORDER BY id");
                    return null;
                });
                audit(c, "ns-outer-2");
                throw new TxService.AppRuntimeProblem("outer-rolls-back-after-ns");
            }));
            c.note("ns-sync-log", syncLog);
            c.peer("peer-after-ns", "SELECT what FROM audit WHERE what LIKE 'ns-%' ORDER BY id");

            // SUPPORTS without outer tx vs with outer tx
            c.step("supports-no-outer", () -> c.tx.supports(() -> {
                boolean actual = TransactionSynchronizationManager.isActualTransactionActive();
                boolean sync = TransactionSynchronizationManager.isSynchronizationActive();
                audit(c, "sup-no-outer");
                return "actual=" + actual + ",sync=" + sync;
            }));
            c.step("supports-in-required-fails", () -> c.tx.required(() -> {
                audit(c, "sup-in-req-1");
                try {
                    c.tx.supports(() -> {
                        audit(c, "sup-in-req-2");
                        throw new TxService.AppRuntimeProblem("sup-fail");
                    });
                } catch (TxService.AppRuntimeProblem ignored) {}
                return "outer-returns";
            }));

            // MANDATORY & NEVER edge combinations
            c.step("mandatory-no-outer", () -> c.tx.mandatory(() -> "nope"));
            c.step("mandatory-inside-not-supported", () -> c.tx.required(() ->
                    c.tx.notSupported(() -> c.tx.mandatory(() -> "nope"))));
            c.step("never-inside-required", () -> c.tx.required(() -> c.tx.never(() -> "nope")));
            c.step("never-inside-not-supported", () -> c.tx.required(() ->
                    c.tx.notSupported(() -> c.tx.never(() -> "ok-in-ns"))));
            c.step("never-inside-supports-no-outer", () -> c.tx.supports(() -> c.tx.never(() -> "ok-in-sup")));
        });

        // 9. tx/r2-unexpected-rollback-and-rules
        s.put("tx/r2-unexpected-rollback-and-rules", c -> {
            // Participating REQUIRED marks setRollbackOnly -> UnexpectedRollbackException
            c.step("inner-required-setRollbackOnly", () -> c.tx.required(() -> {
                audit(c, "ur-1");
                c.tx.required(() -> {
                    TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                    return "inner-ok";
                });
                return "outer-ok";
            }));
            // Participating MANDATORY marks setRollbackOnly -> UnexpectedRollbackException
            c.step("inner-mandatory-setRollbackOnly", () -> c.tx.required(() -> {
                audit(c, "ur-2");
                c.tx.mandatory(() -> {
                    TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                    return "inner-ok";
                });
                return "outer-ok";
            }));
            // Outer marks itself rollbackOnly -> silent rollback, NO UnexpectedRollbackException
            c.step("outer-self-setRollbackOnly", () -> c.tx.required(() -> {
                audit(c, "ur-3");
                TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                return "outer-silent";
            }));
            // Multi-level checked exception rules: CheckedProblem(rollback) > SubCheckedProblem(noRollback) > SubSubCheckedProblem(rollback)
            c.step("rule-checked", () -> r2tx.multiLevelCheckedRules(() -> {
                audit(c, "ml-checked");
                throw new TxService.CheckedProblem("c");
            }));
            c.step("rule-subchecked", () -> r2tx.multiLevelCheckedRules(() -> {
                audit(c, "ml-subchecked");
                throw new TxService.SubCheckedProblem("sc");
            }));
            c.step("rule-subsubchecked", () -> r2tx.multiLevelCheckedRules(() -> {
                audit(c, "ml-subsubchecked");
                throw new R2TxService.SubSubCheckedProblem("ssc");
            }));
            // noRollbackFor = Error.class
            c.step("rule-no-rollback-error", () -> r2tx.noRollbackForError(() -> {
                audit(c, "nr-error");
                throw new TxService.AppError("e");
            }));
            // rollbackForClassName package+class substring
            c.step("rule-package-substring", () -> r2tx.rollbackForPackageSubstring(() -> {
                audit(c, "pkg-sub");
                throw new TxService.SubCheckedProblem("ps");
            }));
            c.peer("peer-end", "SELECT what FROM audit ORDER BY id");
        });

        // 10. tx/r2-timeout-readonly-isolation
        s.put("tx/r2-timeout-readonly-isolation", c -> {
            // Timeout expiring between statements
            c.step("timeout-between-stmts", () -> c.tx.timeoutOneSecond(() -> {
                audit(c, "to-1");
                Thread.sleep(1250);
                return audit(c, "to-2-never-sent");
            }));
            // Timeout inherited by participating inner REQUIRED
            c.step("timeout-inherited-inner", () -> c.tx.timeoutOneSecond(() -> {
                audit(c, "to-in-1");
                return c.tx.required(() -> {
                    Thread.sleep(1250);
                    return audit(c, "to-in-2-never-sent");
                });
            }));
            // REQUIRES_NEW with 3s timeout inside 1s outer: inner succeeds after 1.2s, outer then times out!
            c.step("rn-own-timeout-then-outer-expires", () -> c.tx.timeoutOneSecond(() -> {
                audit(c, "to-rn-outer-1");
                String inner = r2tx.requiresNewTimeout3(() -> {
                    Thread.sleep(1250);
                    return audit(c, "to-rn-inner-ok");
                });
                c.note("rn-inner-res", inner);
                return audit(c, "to-rn-outer-expired");
            }));
            // Read-only attempting INSERT, UPDATE, CREATE TEMP TABLE, SELECT FOR UPDATE
            c.step("ro-insert", () -> c.tx.readOnly(() -> c.jdbc.update("INSERT INTO audit (what) VALUES ('ro')")));
            c.step("ro-update", () -> c.tx.readOnly(() -> c.jdbc.update("UPDATE account SET note = 'ro' WHERE id = 1")));
            c.step("ro-temp-table", () -> c.tx.readOnly(() -> {
                c.jdbc.execute("CREATE TEMP TABLE ro_t (x int)");
                return "ok";
            }));
            c.step("ro-for-update", () -> c.tx.readOnly(() ->
                    c.jdbc.queryForList("SELECT id FROM account WHERE id = 1 FOR UPDATE", Integer.class)));

            // Isolation nesting & restoration
            c.step("isolation-nesting", () -> {
                List<Object> levels = new ArrayList<>();
                c.tx.serializable(() -> {
                    levels.add("outer:" + c.jdbc.queryForObject("SHOW transaction_isolation", String.class));
                    r2tx.requiresNewRepeatableRead(() -> {
                        levels.add("inner-rr:" + c.jdbc.queryForObject("SHOW transaction_isolation", String.class));
                        r2tx.requiresNewReadUncommitted(() -> {
                            levels.add("inner-ru:" + c.jdbc.queryForObject("SHOW transaction_isolation", String.class));
                            return null;
                        });
                        return null;
                    });
                    levels.add("outer-after:" + c.jdbc.queryForObject("SHOW transaction_isolation", String.class));
                    return null;
                });
                levels.add("restored:" + c.jdbc.queryForObject("SHOW transaction_isolation", String.class));
                return levels;
            });
            c.peer("peer-end", "SELECT what FROM audit ORDER BY id");
        });

        // 11. tx/r2-sync-callback-exceptions-and-deferred-commit
        s.put("tx/r2-sync-callback-exceptions-and-deferred-commit", c -> {
            // 1) beforeCommit of sync 1 throws -> sync 2 beforeCommit skipped, BOTH beforeCompletion and afterCompletion(ROLLED_BACK) run!
            List<String> log1 = new ArrayList<>();
            c.step("sync-beforeCommit-throws", () -> c.tx.required(() -> {
                audit(c, "sc-bc-throw");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 1; }
                    @Override public void beforeCommit(boolean ro) { log1.add("s1:bc"); throw new IllegalStateException("bc-boom"); }
                    @Override public void beforeCompletion() { log1.add("s1:bcomp"); }
                    @Override public void afterCommit() { log1.add("s1:ac"); }
                    @Override public void afterCompletion(int st) { log1.add("s1:acomp:" + st); }
                });
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 2; }
                    @Override public void beforeCommit(boolean ro) { log1.add("s2:bc"); }
                    @Override public void beforeCompletion() { log1.add("s2:bcomp"); }
                    @Override public void afterCommit() { log1.add("s2:ac"); }
                    @Override public void afterCompletion(int st) { log1.add("s2:acomp:" + st); }
                });
                return "ok";
            }));
            c.note("log-beforeCommit", log1);

            // 2) beforeCompletion throws -> swallowed, commit proceeds
            List<String> log2 = new ArrayList<>();
            c.step("sync-beforeCompletion-throws", () -> c.tx.required(() -> {
                audit(c, "sc-bcomp-throw");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 1; }
                    @Override public void beforeCompletion() { log2.add("s1:bcomp"); throw new RuntimeException("bcomp-boom"); }
                    @Override public void afterCommit() { log2.add("s1:ac"); }
                    @Override public void afterCompletion(int st) { log2.add("s1:acomp:" + st); }
                });
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 2; }
                    @Override public void beforeCompletion() { log2.add("s2:bcomp"); }
                    @Override public void afterCommit() { log2.add("s2:ac"); }
                    @Override public void afterCompletion(int st) { log2.add("s2:acomp:" + st); }
                });
                return "ok";
            }));
            c.note("log-beforeCompletion", log2);

            // 3) afterCommit throws -> row committed, exception propagates, afterCompletion(COMMITTED) still runs!
            List<String> log3 = new ArrayList<>();
            c.step("sync-afterCommit-throws", () -> c.tx.required(() -> {
                audit(c, "sc-ac-throw");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 1; }
                    @Override public void afterCommit() { log3.add("s1:ac"); throw new IllegalStateException("ac-boom"); }
                    @Override public void afterCompletion(int st) { log3.add("s1:acomp:" + st); }
                });
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 2; }
                    @Override public void afterCommit() { log3.add("s2:ac"); }
                    @Override public void afterCompletion(int st) { log3.add("s2:acomp:" + st); }
                });
                return "ok";
            }));
            c.note("log-afterCommit", log3);

            // 4) afterCompletion throws -> swallowed, next sync's afterCompletion still runs
            List<String> log4 = new ArrayList<>();
            c.step("sync-afterCompletion-throws", () -> c.tx.required(() -> {
                audit(c, "sc-acomp-throw");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 1; }
                    @Override public void afterCompletion(int st) { log4.add("s1:acomp:" + st); throw new RuntimeException("acomp-boom"); }
                });
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public int getOrder() { return 2; }
                    @Override public void afterCompletion(int st) { log4.add("s2:acomp:" + st); }
                });
                return "ok";
            }));
            c.note("log-afterCompletion", log4);

            // 5) Deferred FK commit failure across 4 manager variants: JdbcTM / PlainTM x rollbackOnCommitFailure false/true
            for (boolean plain : new boolean[]{false, true}) {
                for (boolean rb : new boolean[]{false, true}) {
                    DataSourceTransactionManager tm = plain
                            ? new DataSourceTransactionManager(c.dataSource)
                            : new JdbcTransactionManager(c.dataSource);
                    tm.setRollbackOnCommitFailure(rb);
                    TransactionTemplate tt = new TransactionTemplate(tm);
                    List<String> defLog = new ArrayList<>();
                    c.step("deferred-plain=" + plain + "-rb=" + rb, () -> tt.execute(st -> {
                        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                            @Override public void afterCompletion(int status) { defLog.add("acomp:" + status); }
                        });
                        c.jdbc.update("INSERT INTO deferred_ref (id, account_id) VALUES (10, 9999)");
                        return "inserted";
                    }));
                    c.note("deferred-log-plain=" + plain + "-rb=" + rb, defLog);
                }
            }
            c.peer("peer-end", "SELECT what FROM audit ORDER BY id");
        });

        // 12. tx/r2-connection-dropped-mid-transaction
        s.put("tx/r2-connection-dropped-mid-transaction", c -> {
            // Case A: terminated mid-transaction before next statement
            List<String> logA = new ArrayList<>();
            c.step("drop-mid-tx-next-stmt", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public void afterCompletion(int status) { logA.add("acomp:" + status); }
                });
                audit(c, "drop-mid-1");
                int pid = c.jdbc.queryForObject("SELECT pg_backend_pid()", Integer.class);
                c.peer("kill-mid", "SELECT pg_terminate_backend(" + pid + ")::text");
                Thread.sleep(150);
                return c.jdbc.queryForObject("SELECT 1", Integer.class);
            }));
            c.note("drop-mid-log", logA);
            c.step("pool-recovered-after-mid", () -> c.tx.required(() -> audit(c, "recovered-after-mid")));

            // Case B: terminated right before COMMIT (body returns normally)
            List<String> logB = new ArrayList<>();
            c.step("drop-before-commit", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override public void afterCompletion(int status) { logB.add("acomp:" + status); }
                });
                audit(c, "drop-commit-1");
                int pid = c.jdbc.queryForObject("SELECT pg_backend_pid()", Integer.class);
                c.peer("kill-before-commit", "SELECT pg_terminate_backend(" + pid + ")::text");
                Thread.sleep(150);
                return "returning-for-commit";
            }));
            c.note("drop-commit-log", logB);
            c.step("pool-recovered-after-commit", () -> c.tx.required(() -> audit(c, "recovered-after-commit")));
            c.peer("peer-end", "SELECT what FROM audit ORDER BY id");
        });

        // 13. jdbc/r2-exception-translation-exhaustive
        s.put("jdbc/r2-exception-translation-exhaustive", c -> {
            Map<String, Ctx.Action> cases = new LinkedHashMap<>();
            cases.put("23505-dup", () -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)"));
            cases.put("23503-fk", () -> c.jdbc.update("INSERT INTO entry (account_id, amount) VALUES (999, 1)"));
            cases.put("23502-notnull", () -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (99, NULL, 1)"));
            cases.put("23514-check", () -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (99, 'neg', -5)"));
            cases.put("22001-trunc", () -> c.jdbc.update("INSERT INTO entry (account_id, amount, memo) VALUES (1, 1, '123456789012345678901')"));
            cases.put("22003-range", () -> c.jdbc.update("UPDATE typed SET c_int2 = 40000 WHERE id = 1"));
            cases.put("22012-div0", () -> c.jdbc.queryForObject("SELECT 1 / 0", Integer.class));
            cases.put("22P02-syntax", () -> c.jdbc.queryForObject("SELECT 'abc'::int", Integer.class));
            cases.put("42601-grammar", () -> c.jdbc.queryForList("SELECT FROM WHERE"));
            cases.put("42P01-table", () -> c.jdbc.queryForList("SELECT * FROM no_such_table_r2"));
            cases.put("42703-column", () -> c.jdbc.queryForList("SELECT no_such_col FROM account"));
            cases.put("42883-func", () -> c.jdbc.queryForList("SELECT no_such_func_r2(1)"));
            cases.put("42501-priv", () -> c.jdbc.execute("DO $$ BEGIN RAISE EXCEPTION 'permission denied' USING ERRCODE = '42501'; END $$"));
            cases.put("40001-ser", () -> c.jdbc.execute("DO $$ BEGIN RAISE EXCEPTION 'could not serialize' USING ERRCODE = '40001'; END $$"));
            cases.put("40P01-deadlock", () -> c.jdbc.execute("DO $$ BEGIN RAISE EXCEPTION 'deadlock detected' USING ERRCODE = '40P01'; END $$"));
            cases.put("57014-cancel", () -> c.jdbc.execute("DO $$ BEGIN RAISE EXCEPTION 'canceling statement' USING ERRCODE = '57014'; END $$"));
            cases.put("P0001-custom", () -> c.jdbc.execute("DO $$ BEGIN RAISE EXCEPTION 'my custom error' USING ERRCODE = 'P0001'; END $$"));
            cases.put("25006-readonly", () -> c.tx.readOnly(() -> c.jdbc.update("INSERT INTO audit (what) VALUES ('ro')")));
            cases.put("53300-res", () -> c.jdbc.execute("DO $$ BEGIN RAISE EXCEPTION 'too many connections' USING ERRCODE = '53300'; END $$"));
            cases.put("54000-limit", () -> c.jdbc.execute("DO $$ BEGIN RAISE EXCEPTION 'program limit exceeded' USING ERRCODE = '54000'; END $$"));

            for (Map.Entry<String, Ctx.Action> e : cases.entrySet()) {
                c.step(e.getKey(), () -> {
                    try {
                        e.getValue().run();
                        return "no-error";
                    } catch (DataAccessException ex) {
                        List<Object> info = new ArrayList<>();
                        info.add(ex.getClass().getName());
                        info.add(ex.getMessage());
                        info.add(ex.getMostSpecificCause().getClass().getName());
                        info.add(ex.getMostSpecificCause().getMessage());
                        if (ex.getCause() instanceof SQLException sq) {
                            info.add("state=" + sq.getSQLState() + ",code=" + sq.getErrorCode());
                        }
                        if (ex instanceof BadSqlGrammarException b) {
                            info.add("sql=" + b.getSql());
                        } else if (ex instanceof UncategorizedSQLException u) {
                            info.add("sql=" + u.getSql());
                        }
                        return info;
                    }
                });
            }
            // Real 55P03 lock_not_available via FOR UPDATE NOWAIT while another tx holds row lock
            c.step("55P03-nowait", () -> {
                CountDownLatch locked = new CountDownLatch(1);
                CountDownLatch release = new CountDownLatch(1);
                Thread holder = new Thread(() -> {
                    try {
                        c.tx.required(() -> {
                            c.jdbc.queryForObject("SELECT id FROM account WHERE id = 1 FOR UPDATE", Integer.class);
                            locked.countDown();
                            release.await(5, TimeUnit.SECONDS);
                            return null;
                        });
                    } catch (Throwable ignored) {}
                });
                holder.start();
                locked.await(5, TimeUnit.SECONDS);
                try {
                    return c.tx.required(() -> c.jdbc.queryForObject("SELECT id FROM account WHERE id = 1 FOR UPDATE NOWAIT", Integer.class));
                } finally {
                    release.countDown();
                    holder.join(5000);
                }
            });
        });

        // 14. jdbc/r2-bean-property-row-mapper-edges
        s.put("jdbc/r2-bean-property-row-mapper-edges", c -> {
            // Acronym & space & case & underscore matching
            c.step("bprm-acronym-underscore", () -> c.jdbc.queryForObject(
                    "SELECT 1 AS id, 'u1' AS user_i_d, 'p1' AS a_prop, true AS active_flag, 'OPEN' AS status",
                    new BeanPropertyRowMapper<>(AcronymBean.class)));
            c.step("bprm-acronym-flat", () -> c.jdbc.queryForObject(
                    "SELECT 2 AS ID, 'u2' AS USERID, 'p2' AS \"a prop\", false AS activeflag, 1 AS status",
                    new BeanPropertyRowMapper<>(AcronymBean.class)));
            // Optional<String> property on BeanPropertyRowMapper (non-null and null)
            c.step("bprm-optional-present", () -> c.jdbc.queryForObject(
                    "SELECT 3 AS id, 'hello' AS note",
                    new BeanPropertyRowMapper<>(AcronymBean.class)));
            c.step("bprm-optional-null", () -> c.jdbc.queryForObject(
                    "SELECT 4 AS id, NULL::text AS note",
                    new BeanPropertyRowMapper<>(AcronymBean.class)));
            // Primitive NULL with primitivesDefaultedForNullValue=false (default) vs true
            c.step("bprm-prim-null-default", () -> c.jdbc.queryForObject(
                    "SELECT NULL::int AS id, 'x' AS owner_name",
                    new BeanPropertyRowMapper<>(SimpleBean.class)));
            BeanPropertyRowMapper<SimpleBean> defaulted = new BeanPropertyRowMapper<>(SimpleBean.class);
            defaulted.setPrimitivesDefaultedForNullValue(true);
            c.step("bprm-prim-null-defaulted", () -> c.jdbc.queryForObject(
                    "SELECT NULL::int AS id, 'x' AS owner_name, NULL::bool AS flag",
                    defaulted));
            // checkFullyPopulated=true (missing vs present)
            c.step("bprm-fully-populated-missing", () -> c.jdbc.queryForObject(
                    "SELECT 5 AS id, 'ok' AS owner_name",
                    new BeanPropertyRowMapper<>(SimpleBean.class, true)));
            c.step("bprm-fully-populated-ok", () -> c.jdbc.queryForObject(
                    "SELECT 5 AS id, 'ok' AS owner_name, 'PENDING' AS status, true AS flag",
                    new BeanPropertyRowMapper<>(SimpleBean.class, true)));
            // Enum mapping edge cases: valid, whitespace, empty, null, invalid name, valid ordinal, negative ordinal, OOB ordinal
            c.step("bprm-enum-whitespace", () -> c.jdbc.queryForObject("SELECT 1 AS id, ' CLOSED ' AS status", new BeanPropertyRowMapper<>(SimpleBean.class)));
            c.step("bprm-enum-empty", () -> c.jdbc.queryForObject("SELECT 1 AS id, '' AS status", new BeanPropertyRowMapper<>(SimpleBean.class)));
            c.step("bprm-enum-null", () -> c.jdbc.queryForObject("SELECT 1 AS id, NULL::text AS status", new BeanPropertyRowMapper<>(SimpleBean.class)));
            c.step("bprm-enum-invalid", () -> c.jdbc.queryForObject("SELECT 1 AS id, 'NOPE' AS status", new BeanPropertyRowMapper<>(SimpleBean.class)));
            c.step("bprm-enum-ordinal-ok", () -> c.jdbc.queryForObject("SELECT 1 AS id, 2 AS status", new BeanPropertyRowMapper<>(SimpleBean.class)));
            c.step("bprm-enum-ordinal-neg", () -> c.jdbc.queryForObject("SELECT 1 AS id, -1 AS status", new BeanPropertyRowMapper<>(SimpleBean.class)));
            c.step("bprm-enum-ordinal-oob", () -> c.jdbc.queryForObject("SELECT 1 AS id, 9 AS status", new BeanPropertyRowMapper<>(SimpleBean.class)));

            // SimplePropertyRowMapper on Java records
            c.step("sprm-record-underscore", () -> c.jdbc.queryForObject(
                    "SELECT 10 AS item_id, 'widget' AS item_name, 'OPEN' AS status",
                    new SimplePropertyRowMapper<>(SimpleRecord.class)));
            c.step("sprm-record-camel", () -> c.jdbc.queryForObject(
                    "SELECT 11 AS itemId, 'gadget' AS itemName, 'CLOSED' AS status",
                    new SimplePropertyRowMapper<>(SimpleRecord.class)));
            c.step("sprm-record-prim-null", () -> c.jdbc.queryForObject(
                    "SELECT NULL::int AS item_id, 'x' AS item_name, 'OPEN' AS status",
                    new SimplePropertyRowMapper<>(SimpleRecord.class)));
            c.step("sprm-record-optional", () -> c.jdbc.queryForObject(
                    "SELECT 12 AS item_id, 'opt' AS item_name, 'PENDING' AS status, 't1' AS tag",
                    new SimplePropertyRowMapper<>(ItemRecord.class)));
            c.step("sprm-record-optional-null", () -> c.jdbc.queryForObject(
                    "SELECT 13 AS item_id, 'opt2' AS item_name, 'OPEN' AS status, NULL::text AS tag",
                    new SimplePropertyRowMapper<>(ItemRecord.class)));
        });

        // 15. jdbc/r2-single-column-and-query-for-map-edges
        s.put("jdbc/r2-single-column-and-query-for-map-edges", c -> {
            // SingleColumnRowMapper conversions
            c.step("sc-int-to-long", () -> c.jdbc.queryForObject("SELECT 42", new SingleColumnRowMapper<>(Long.class)));
            c.step("sc-int-to-byte-ok", () -> c.jdbc.queryForObject("SELECT 127", new SingleColumnRowMapper<>(Byte.class)));
            c.step("sc-int-to-byte-overflow", () -> c.jdbc.queryForObject("SELECT 128", new SingleColumnRowMapper<>(Byte.class)));
            c.step("sc-int-to-bigdec", () -> c.jdbc.queryForObject("SELECT 42", new SingleColumnRowMapper<>(BigDecimal.class)));
            c.step("sc-int-to-bigint", () -> c.jdbc.queryForObject("SELECT 42", new SingleColumnRowMapper<>(BigInteger.class)));
            c.step("sc-text-to-uuid", () -> c.jdbc.queryForObject("SELECT 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11'::text", new SingleColumnRowMapper<>(UUID.class)));
            c.step("sc-text-to-enum", () -> c.jdbc.queryForObject("SELECT 'CLOSED'::text", new SingleColumnRowMapper<>(Status.class)));
            c.step("sc-date-to-instant", () -> c.jdbc.queryForObject("SELECT '2024-03-01'::date", new SingleColumnRowMapper<>(Instant.class)));
            c.step("sc-time-to-instant", () -> c.jdbc.queryForObject("SELECT '10:00:00'::time", new SingleColumnRowMapper<>(Instant.class)));
            c.step("sc-ts-to-instant", () -> c.jdbc.queryForObject("SELECT '2024-03-01 10:00:00'::timestamp", new SingleColumnRowMapper<>(Instant.class)));
            c.step("sc-bytea-to-string", () -> c.jdbc.queryForObject("SELECT '\\x6162'::bytea", new SingleColumnRowMapper<>(String.class)));

            // queryForObject row/col counts
            c.step("qfo-0-rows", () -> c.jdbc.queryForObject("SELECT id FROM account WHERE id = 999", Integer.class));
            c.step("qfo-1-null", () -> c.jdbc.queryForObject("SELECT note FROM account WHERE id = 1", String.class));
            c.step("qfo-2-rows", () -> c.jdbc.queryForObject("SELECT id FROM account WHERE id IN (1, 2)", Integer.class));
            c.step("qfo-2-cols", () -> c.jdbc.queryForObject("SELECT id, owner FROM account WHERE id = 1", Integer.class));

            // queryForMap case-insensitivity, aliases, duplicates
            Map<String, Object> m1 = c.jdbc.queryForMap("SELECT id AS \"AcctId\", owner AS acct_owner FROM account WHERE id = 1");
            c.note("qfm-keys", new ArrayList<>(m1.keySet()));
            c.note("qfm-lookups", List.of(m1.get("AcctId"), m1.get("acctid"), m1.get("ACCTID"), m1.containsKey("ACCT_OWNER")));
            c.step("qfm-dup-same", () -> c.jdbc.queryForMap("SELECT 1 AS dup, 2 AS dup"));
            c.step("qfm-dup-case", () -> c.jdbc.queryForMap("SELECT 1 AS a, 2 AS \"A\""));

            // ResultSetMetaData getColumnLabel vs getColumnName
            c.step("rsmd-label-vs-name", () -> c.jdbc.query("SELECT id AS acct_id, owner AS \"OwnerName\" FROM account WHERE id = 1", rs -> {
                ResultSetMetaData md = rs.getMetaData();
                return List.of(
                        md.getColumnLabel(1), md.getColumnName(1),
                        md.getColumnLabel(2), md.getColumnName(2));
            }));
        });

        // 16. jdbc/r2-named-params-parsing-and-expansion
        s.put("jdbc/r2-named-params-parsing-and-expansion", c -> {
            Map<String, Object> base = Map.of("a", 10, "b", "hi");
            c.step("quotes-and-comments", () -> c.named.queryForObject(
                    "SELECT ':a' || ''' :a ''' || /* :a */ :b -- :a\n || :a::text", base, String.class));
            c.step("double-quoted-ident", () -> c.named.queryForObject(
                    "SELECT :a AS \":b\"", base, Integer.class));
            c.step("dollar-quote", () -> c.named.queryForObject(
                    "SELECT $$:a$$ || :b", base, String.class));
            c.step("dollar-tag-quote", () -> c.named.queryForObject(
                    "SELECT $tag$:a$tag$ || :b", base, String.class));
            c.step("casts-and-braced", () -> c.named.queryForObject(
                    "SELECT (:a)::int + :{a}::numeric(10,2)", base, BigDecimal.class));
            c.step("escaped-colon", () -> c.named.queryForObject(
                    "SELECT '\\:a' || :b", base, String.class));
            c.step("escaped-colon-unquoted", () -> c.named.queryForObject(
                    "SELECT :a + 1 /* end */", base, Integer.class));
            c.step("jsonb-ops-with-named", () -> c.named.queryForObject(
                    "SELECT ('{\"k\":1}'::jsonb ?? 'k')::text || '|' || ('{\"k\":1}'::jsonb ?| ARRAY['k'])::text || '|' || ('{\"k\":1}'::jsonb ?& ARRAY['k'])::text || '|' || :b",
                    base, String.class));
            c.step("ampersand-param", () -> c.named.queryForObject("SELECT &a + 5", base, Integer.class));
            c.step("invalid-braced-colon", () -> c.named.queryForObject("SELECT :{a:b}", base, Integer.class));
            c.step("unterminated-braced", () -> c.named.queryForObject("SELECT :{a", base, Integer.class));

            // Collection expansion: list, set, singleton, empty, Object[] tuples, List<List>
            c.step("in-list", () -> c.named.queryForList("SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", List.of(1, 3)), Integer.class));
            Set<Integer> idSet = new LinkedHashSet<>(List.of(2, 3));
            c.step("in-set", () -> c.named.queryForList("SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", idSet), Integer.class));
            c.step("in-empty", () -> c.named.queryForList("SELECT id FROM account WHERE id IN (:ids)",
                    Map.of("ids", Collections.emptyList()), Integer.class));
            c.step("in-tuples-array", () -> c.named.queryForList("SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
                    Map.of("pairs", List.of(new Object[]{1, "alice"}, new Object[]{3, "carol"})), Integer.class));
            c.step("in-nested-lists", () -> c.named.queryForList("SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
                    Map.of("pairs", List.of(List.of(1, "alice"), List.of(2, "bob"))), Integer.class));

            // Typed nulls in MapSqlParameterSource & SqlParameterValue
            MapSqlParameterSource typedNulls = new MapSqlParameterSource()
                    .addValue("ni", null, Types.INTEGER)
                    .addValue("nd", null, Types.DATE)
                    .addValue("nv", null, Types.VARCHAR)
                    .addValue("nb", null, Types.BINARY)
                    .addValue("nn", null, Types.NUMERIC)
                    .addValue("no", null, Types.OTHER);
            c.step("typed-nulls-source", () -> c.named.queryForObject(
                    "SELECT pg_typeof(:ni)::text || '|' || pg_typeof(:nd)::text || '|' || pg_typeof(:nv)::text || '|' || pg_typeof(:nb)::text || '|' || pg_typeof(:nn)::text || '|' || coalesce(:no::text, 'NULL')",
                    typedNulls, String.class));
            c.step("spv-in-map", () -> c.named.queryForObject(
                    "SELECT pg_typeof(:x)::text || '|' || coalesce(:x::text, 'NULL')",
                    Map.of("x", new SqlParameterValue(Types.NUMERIC, null)), String.class));

            // BeanPropertySqlParameterSource with null properties and nested dot paths
            NestedOuter fullBean = new NestedOuter(7, "ok", LocalDate.of(2024, 5, 1), new BigDecimal("9.50"), Status.OPEN, new NestedInner("sub", 3));
            c.step("bean-nested-full", () -> c.named.queryForObject(
                    "SELECT :id || '|' || :title || '|' || :when::text || '|' || :amount::text || '|' || :inner.label || '|' || :inner.count",
                    new BeanPropertySqlParameterSource(fullBean), String.class));
            NestedOuter nullBean = new NestedOuter(null, null, null, null, null, null);
            c.step("bean-null-props", () -> c.named.queryForObject(
                    "SELECT pg_typeof(:id)::text || '|' || pg_typeof(:title)::text || '|' || pg_typeof(:when)::text || '|' || pg_typeof(:amount)::text",
                    new BeanPropertySqlParameterSource(nullBean), String.class));
            c.step("bean-null-intermediate", () -> c.named.queryForObject(
                    "SELECT coalesce(:inner.label, 'none')",
                    new BeanPropertySqlParameterSource(nullBean), String.class));
        });

        // 17. jdbc/r2-simple-jdbc-insert-edges
        s.put("jdbc/r2-simple-jdbc-insert-edges", c -> {
            // 1) withoutTableColumnMetaDataAccess + usingColumns + usingGeneratedKeyColumns
            SimpleJdbcInsert noMeta = new SimpleJdbcInsert(c.dataSource)
                    .withTableName("audit")
                    .withoutTableColumnMetaDataAccess()
                    .usingColumns("what")
                    .usingGeneratedKeyColumns("id");
            c.step("sji-no-meta-key", () -> noMeta.executeAndReturnKey(Map.of("what", "nm1")));
            c.step("sji-no-meta-holder", () -> noMeta.executeAndReturnKeyHolder(Map.of("what", "nm2")).getKeys());

            // 2) non-public schema "side" + quoted identifiers + executeBatch(Map[])
            SimpleJdbcInsert sideIns = new SimpleJdbcInsert(c.dataSource)
                    .withSchemaName("side")
                    .withTableName("only_here")
                    .usingColumns("label")
                    .usingGeneratedKeyColumns("id")
                    .usingQuotedIdentifiers();
            c.step("sji-side-key", () -> sideIns.executeAndReturnKey(Map.of("label", "s1")));
            @SuppressWarnings("unchecked")
            Map<String, Object>[] batchMaps = new Map[]{Map.of("label", "sb1"), Map.of("label", "sb2")};
            c.step("sji-side-batch-maps", () -> sideIns.executeBatch(batchMaps));

            // 3) mixed-case keys, extra ignored keys, DB defaults on gadget
            SimpleJdbcInsert gadgetIns = new SimpleJdbcInsert(c.dataSource)
                    .withTableName("gadget")
                    .usingGeneratedKeyColumns("id");
            Map<String, Object> gRow = new LinkedHashMap<>();
            gRow.put("NAME", "gizmo");
            gRow.put("extra_ignored_col", "ignored");
            c.step("sji-gadget-mixed-case", () -> gadgetIns.executeAndReturnKey(gRow));

            // 4) executeBatch(SqlParameterSource[])
            SimpleJdbcInsert auditBatch = new SimpleJdbcInsert(c.dataSource)
                    .withTableName("audit")
                    .usingGeneratedKeyColumns("id");
            SqlParameterSource[] srcs = new SqlParameterSource[]{
                    new MapSqlParameterSource("what", "bs1"),
                    new MapSqlParameterSource("what", "bs2")
            };
            c.step("sji-batch-sources", () -> auditBatch.executeBatch(srcs));

            // 5) Error cases: mutate after compile, compile without table name, usingColumns including generated key
            c.step("sji-mutate-after-compile", () -> {
                auditBatch.setTableName("other");
                return "no-err";
            });
            c.step("sji-no-table", () -> {
                new SimpleJdbcInsert(c.dataSource).compile();
                return "no-err";
            });
            c.step("sji-key-in-columns", () -> new SimpleJdbcInsert(c.dataSource)
                    .withTableName("audit")
                    .usingColumns("id", "what")
                    .usingGeneratedKeyColumns("id")
                    .executeAndReturnKey(Map.of("what", "kic")));
        });

        // 18. jdbc/r2-jdbc-client-edges
        s.put("jdbc/r2-jdbc-client-edges", c -> {
            // Out-of-order and sparse positional indices
            c.step("jc-param-out-of-order", () -> c.client.sql("SELECT ?::int || ':' || ?::text")
                    .param(2, "two").param(1, 1).query(String.class).single());
            c.step("jc-param-sparse", () -> c.client.sql("SELECT coalesce(?::text, 'N1') || ':' || coalesce(?::text, 'N2') || ':' || ?::text")
                    .param(3, "three").query(String.class).single());
            c.step("jc-param-index-type", () -> c.client.sql("SELECT pg_typeof(?)::text || ':' || coalesce(?::text, 'NULL')")
                    .param(1, null, Types.INTEGER).param(2, null, Types.VARCHAR).query(String.class).single());
            c.step("jc-params-list", () -> c.client.sql("SELECT ?::int + ?::int")
                    .params(List.of(10, 20)).query(Integer.class).single());
            c.step("jc-param-name-type", () -> c.client.sql("SELECT pg_typeof(:v)::text")
                    .param("v", null, Types.DATE).query(String.class).single());
            c.step("jc-param-source-bean", () -> c.client.sql("SELECT :itemId || ':' || :itemName")
                    .paramSource(new SimpleRecord(9, "rec", Status.OPEN)).query(String.class).single());

            // ResultQuerySpec
            c.step("jc-listOfRows", () -> c.client.sql("SELECT id, owner FROM account WHERE id <= 2 ORDER BY id").query().listOfRows());
            c.step("jc-singleRow-ok", () -> c.client.sql("SELECT id, owner FROM account WHERE id = 1").query().singleRow());
            c.step("jc-singleRow-0", () -> c.client.sql("SELECT id FROM account WHERE id = 99").query().singleRow());
            c.step("jc-singleRow-2", () -> c.client.sql("SELECT id FROM account WHERE id <= 2").query().singleRow());
            c.step("jc-singleColumn", () -> c.client.sql("SELECT owner FROM account ORDER BY id").query().singleColumn());
            c.step("jc-singleValue-null", () -> c.client.sql("SELECT note FROM account WHERE id = 1").query().singleValue());
            c.step("jc-optionalValue-null", () -> c.client.sql("SELECT note FROM account WHERE id = 1").query().optionalValue());
            c.step("jc-optionalValue-0", () -> c.client.sql("SELECT id FROM account WHERE id = 99").query().optionalValue());
            c.step("jc-optionalValue-2", () -> c.client.sql("SELECT id FROM account WHERE id <= 2").query().optionalValue());

            // MappedQuerySpec: set, stream, optional, record
            c.step("jc-mapped-set", () -> c.client.sql("SELECT active FROM account ORDER BY id").query(Boolean.class).set());
            java.util.stream.Stream<?>[] leaked = new java.util.stream.Stream<?>[1];
            c.step("jc-mapped-stream", () -> {
                java.util.stream.Stream<String> stream = c.client.sql("SELECT owner FROM account ORDER BY id").query(String.class).stream();
                leaked[0] = stream;
                return stream.toList();
            });
            c.step("jc-mapped-record", () -> c.client.sql("SELECT 5 AS item_id, 'x' AS item_name, 'CLOSED' AS status").query(SimpleRecord.class).single());

            // Update + KeyHolder
            KeyHolder kh1 = new GeneratedKeyHolder();
            c.step("jc-update-pos-keys", () -> List.of(
                    c.client.sql("INSERT INTO audit (what) VALUES (?)").param("jcp").update(kh1, "id"),
                    kh1.getKey()));
            KeyHolder kh2 = new GeneratedKeyHolder();
            c.step("jc-update-named-keys", () -> List.of(
                    c.client.sql("INSERT INTO audit (what) VALUES (:w)").param("w", "jcn").update(kh2, "id"),
                    kh2.getKey()));

            // Error cases
            c.step("jc-blank-sql", () -> c.client.sql("   ").query().listOfRows());
            c.step("jc-mix-pos-named", () -> c.client.sql("SELECT :a").param(1).param("a", 2).query().listOfRows());
            c.step("jc-mix-named-source", () -> c.client.sql("SELECT :a").param("a", 1).paramSource(Map.of("a", 2)).query().listOfRows());
            c.step("jc-pos-iterable", () -> c.client.sql("SELECT ?").param(List.of(1, 2)).query().listOfRows());
            if (leaked[0] != null) {
                leaked[0].close();
            }
        });

        // 19. jdbc/r2-one-to-many-extractor-edges
        s.put("jdbc/r2-one-to-many-extractor-edges", c -> {
            RowMapper<ParentNode> rootMapper = (rs, n) -> new ParentNode(rs.getInt("p_id"), rs.getString("p_name"));
            RowMapper<String> childMapper = (rs, n) -> rs.getString("c_val");
            String multiSql = "SELECT a.id AS p_id, a.owner AS p_name, e.account_id AS c_pid, e.memo AS c_val " +
                    "FROM account a LEFT JOIN entry e ON e.account_id = a.id ORDER BY a.id, e.id";
            String oneSql = "SELECT a.id AS p_id, a.owner AS p_name, e.account_id AS c_pid, e.memo AS c_val " +
                    "FROM account a LEFT JOIN entry e ON e.account_id = a.id WHERE a.id = 1 ORDER BY a.id, e.id";
            String zeroSql = "SELECT a.id AS p_id, a.owner AS p_name, e.account_id AS c_pid, e.memo AS c_val " +
                    "FROM account a LEFT JOIN entry e ON e.account_id = a.id WHERE a.id = 999 ORDER BY a.id, e.id";

            for (OneToManyResultSetExtractor.ExpectedResults exp : OneToManyResultSetExtractor.ExpectedResults.values()) {
                c.step("o2m-" + exp + "-multi", () -> c.jdbc.query(multiSql, new ParentChildExtractor(rootMapper, childMapper, exp)));
                c.step("o2m-" + exp + "-one", () -> c.jdbc.query(oneSql, new ParentChildExtractor(rootMapper, childMapper, exp)));
                c.step("o2m-" + exp + "-zero", () -> c.jdbc.query(zeroSql, new ParentChildExtractor(rootMapper, childMapper, exp)));
            }
            c.step("o2m-null-root", () -> new ParentChildExtractor(null, childMapper, OneToManyResultSetExtractor.ExpectedResults.ANY));
            c.step("o2m-null-child", () -> new ParentChildExtractor(rootMapper, null, OneToManyResultSetExtractor.ExpectedResults.ANY));
        });

        // 20. jdbc/r2-statement-fetchsize-maxrows-cursors
        s.put("jdbc/r2-statement-fetchsize-maxrows-cursors", c -> {
            String fiveSql = "SELECT g FROM generate_series(1, 5) g";
            c.step("cursor-fetch2-in-tx", () -> c.tx.required(() -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setFetchSize(2);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery(fiveSql)) {
                    while (rs.next()) out.add(rs.getInt(1));
                }
                return out;
            })));
            c.step("cursor-early-close", () -> c.tx.required(() -> c.jdbc.execute((ConnectionCallback<List<Integer>>) con -> {
                List<Integer> out = new ArrayList<>();
                try (Statement st = con.createStatement()) {
                    st.setFetchSize(2);
                    try (ResultSet rs = st.executeQuery(fiveSql)) {
                        if (rs.next()) out.add(rs.getInt(1));
                    }
                    try (ResultSet rs2 = st.executeQuery("SELECT 99")) {
                        if (rs2.next()) out.add(rs2.getInt(1));
                    }
                }
                return out;
            })));
            c.step("cursor-fetch2-max3", () -> c.tx.required(() -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setFetchSize(2);
                st.setMaxRows(3);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery(fiveSql)) {
                    while (rs.next()) out.add(rs.getInt(1));
                }
                return out;
            })));
            c.step("cursor-fetch5-max2", () -> c.tx.required(() -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setFetchSize(5);
                st.setMaxRows(2);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery(fiveSql)) {
                    while (rs.next()) out.add(rs.getInt(1));
                }
                return out;
            })));
            c.step("fetch2-autocommit", () -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setFetchSize(2);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery(fiveSql)) {
                    while (rs.next()) out.add(rs.getInt(1));
                }
                return out;
            }));
            c.step("max2-autocommit", () -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setMaxRows(2);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery(fiveSql)) {
                    while (rs.next()) out.add(rs.getInt(1));
                }
                return out;
            }));
            c.step("neg-fetchsize", () -> c.jdbc.execute((StatementCallback<Integer>) st -> { st.setFetchSize(-1); return 0; }));
            c.step("neg-maxrows", () -> c.jdbc.execute((StatementCallback<Integer>) st -> { st.setMaxRows(-1); return 0; }));
            JdbcTemplate limited = new JdbcTemplate(c.dataSource);
            limited.setFetchSize(2);
            limited.setMaxRows(3);
            c.step("template-settings-in-conn-cb", () -> c.tx.required(() -> limited.execute((ConnectionCallback<List<Integer>>) con -> {
                try (Statement st = con.createStatement(); ResultSet rs = st.executeQuery(fiveSql)) {
                    List<Integer> out = new ArrayList<>();
                    while (rs.next()) out.add(rs.getInt(1));
                    return out;
                }
            })));
        });

        // 21. jdbc/r2-multi-statement-and-callbacks
        s.put("jdbc/r2-multi-statement-and-callbacks", c -> {
            c.step("multi-stmt-execute", () -> c.jdbc.execute((StatementCallback<List<Object>>) st -> {
                boolean hasRs = st.execute("INSERT INTO audit (what) VALUES ('m1'); INSERT INTO audit (what) VALUES ('m2')");
                return List.of(hasRs, st.getUpdateCount());
            }));
            c.step("multi-stmt-prepared", () -> c.jdbc.execute(
                    "INSERT INTO audit (what) VALUES (?); INSERT INTO audit (what) VALUES (?)",
                    (PreparedStatementCallback<List<Object>>) ps -> {
                        ps.setString(1, "mp1");
                        ps.setString(2, "mp2");
                        boolean hasRs = ps.execute();
                        return List.of(hasRs, ps.getUpdateCount());
                    }));
            c.step("multi-stmt-second-fails-ac", () -> c.jdbc.execute((StatementCallback<Boolean>) st ->
                    st.execute("INSERT INTO audit (what) VALUES ('m-rollback'); INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)")));
            c.step("conn-cb-close-suppressed", () -> c.jdbc.execute((ConnectionCallback<List<Object>>) con -> {
                con.close();
                boolean closed = con.isClosed();
                try (Statement st = con.createStatement(); ResultSet rs = st.executeQuery("SELECT 7")) {
                    rs.next();
                    return List.of(closed, rs.getInt(1));
                }
            }));
            c.step("ps-execute-query-vs-update", () -> c.jdbc.execute("SELECT ?", (PreparedStatementCallback<List<Object>>) ps -> {
                ps.setInt(1, 55);
                boolean hasRs = ps.execute();
                int uc = ps.getUpdateCount();
                int val = -1;
                try (ResultSet rs = ps.getResultSet()) {
                    if (rs != null && rs.next()) val = rs.getInt(1);
                }
                return List.of(hasRs, uc, val);
            }));
            c.step("empty-sql", () -> c.jdbc.execute((StatementCallback<List<Object>>) st -> {
                boolean hasRs = st.execute("");
                return List.of(hasRs, st.getUpdateCount());
            }));
            c.step("comment-only-sql", () -> c.jdbc.execute((StatementCallback<List<Object>>) st -> {
                boolean hasRs = st.execute("-- just a comment");
                return List.of(hasRs, st.getUpdateCount());
            }));
            c.peer("peer-end", "SELECT what FROM audit ORDER BY id");
        });

        // 22. jdbc/r2-pgobject-interval-money-arrays-enums
        s.put("jdbc/r2-pgobject-interval-money-arrays-enums", c -> {
            // PGobject binding & reading
            for (String[] pair : new String[][]{
                    {"json", "{\"a\":1}"}, {"jsonb", "{\"b\":2}"}, {"uuid", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"},
                    {"xml", "<x>1</x>"}, {"bit", "101"}, {"varbit", "1100"},
                    {"interval", "1 day 02:03:04"}, {"money", "$12.34"}, {"jsonb", null}
            }) {
                PGobject pgo = new PGobject();
                pgo.setType(pair[0]);
                pgo.setValue(pair[1]);
                c.step("pgobj-bind-" + pair[0] + "-" + pair[1], () -> c.jdbc.queryForObject(
                        "SELECT pg_typeof(v)::text || '|' || coalesce(v::text, 'NULL') FROM (SELECT ? AS v) t",
                        String.class, pgo));
            }
            PGobject a = new PGobject(); a.setType("jsonb"); a.setValue("{\"a\":1}");
            PGobject b = new PGobject(); b.setType("jsonb"); b.setValue("{\"a\":1}");
            PGobject d = new PGobject(); d.setType("json"); d.setValue("{\"a\":1}");
            c.note("pgobj-eq", List.of(a.equals(b), a.equals(d), a.hashCode() == b.hashCode(), a.toString()));

            // Interval extremes
            for (String iv : new String[]{
                    "0", "1 year 2 mons 3 days 04:05:06.789", "-1 year -2 mons -3 days -04:05:06.5",
                    "1 mon -1 day", "00:00:00.000001", "-00:00:00.5", "100:30:00"
            }) {
                c.step("interval " + iv, () -> c.jdbc.queryForObject("SELECT ?::interval", (rs, n) -> each(rs,
                        r -> r.getString(1), r -> r.getObject(1)), iv));
            }

            // Money extremes (including >= $1,000 with commas!)
            for (String mon : new String[]{"0.00", "12.34", "-12.34", "1234567.89", "-1234567.89"}) {
                c.step("money " + mon, () -> c.jdbc.queryForObject("SELECT ?::money", (rs, n) -> each(rs,
                        r -> r.getString(1), r -> r.getDouble(1), r -> r.getBigDecimal(1), r -> r.getObject(1)), mon));
            }

            // Custom enum mood & ResultSetMetaData
            c.step("enum-mood", () -> c.jdbc.queryForObject("SELECT mood FROM person WHERE id = 1", (rs, n) -> each(rs,
                    r -> r.getString(1), r -> r.getObject(1),
                    r -> r.getMetaData().getColumnType(1), r -> r.getMetaData().getColumnTypeName(1),
                    r -> r.getMetaData().getColumnClassName(1))));
            c.step("rsmd-types", () -> c.jdbc.query(
                    "SELECT a.id AS serial_id, e.id AS bigserial_id, t.c_uuid, t.c_jsonb, t.c_ints, t.c_numeric, t.c_tstz " +
                            "FROM audit a RIGHT JOIN entry e ON false RIGHT JOIN typed t ON t.id = 1 LIMIT 1",
                    rs -> {
                        ResultSetMetaData md = rs.getMetaData();
                        List<Object> cols = new ArrayList<>();
                        for (int i = 1; i <= md.getColumnCount(); i++) {
                            cols.add(md.getColumnLabel(i) + "|" + md.getColumnType(i) + "|" +
                                    md.getColumnTypeName(i) + "|" + md.getColumnClassName(i));
                        }
                        return cols;
                    }));
        });
    }
}
