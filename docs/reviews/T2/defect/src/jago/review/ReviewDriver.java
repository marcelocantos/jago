// Review probe. Wraps the PostgreSQL JDBC driver and changes one thing,
// selected by -Djago.review.defect. Not part of the oracle.
package jago.review;

import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.sql.Connection;
import java.sql.Driver;
import java.sql.DriverManager;
import java.sql.DriverPropertyInfo;
import java.sql.PreparedStatement;
import java.sql.SQLException;
import java.sql.Statement;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Properties;
import java.util.TreeMap;
import java.util.logging.Logger;

public final class ReviewDriver implements Driver {
    static final String DEFECT = System.getProperty("jago.review.defect", "");
    static final OffsetDateTime FIXED_CLOCK = OffsetDateTime.parse("2020-01-01T00:00:00Z");

    static {
        try {
            DriverManager.registerDriver(new ReviewDriver());
        } catch (SQLException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    private final Driver pg;

    public ReviewDriver() {
        try {
            pg = (Driver) Class.forName("org.postgresql.Driver").getDeclaredConstructor().newInstance();
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    @Override
    public Connection connect(String url, Properties info) throws SQLException {
        Connection raw = pg.connect(url, info);
        if (raw == null || DEFECT.isEmpty()) {
            return raw;
        }
        System.err.println("jago-review: wrapping connection for defect " + DEFECT);
        ConnState state = new ConnState(raw);
        return (Connection) Proxy.newProxyInstance(
                Connection.class.getClassLoader(),
                new Class<?>[] {Connection.class},
                new ConnHandler(state));
    }

    @Override
    public boolean acceptsURL(String url) throws SQLException {
        return pg.acceptsURL(url);
    }

    @Override
    public DriverPropertyInfo[] getPropertyInfo(String url, Properties info) throws SQLException {
        return pg.getPropertyInfo(url, info);
    }

    @Override
    public int getMajorVersion() {
        return pg.getMajorVersion();
    }

    @Override
    public int getMinorVersion() {
        return pg.getMinorVersion();
    }

    @Override
    public boolean jdbcCompliant() {
        return pg.jdbcCompliant();
    }

    @Override
    public Logger getParentLogger() throws java.sql.SQLFeatureNotSupportedException {
        return pg.getParentLogger();
    }

    static final class SetCall {
        final Method method;
        final Object[] args;

        SetCall(Method method, Object[] args) {
            this.method = method;
            this.args = args;
        }
    }

    static final class Write {
        final String sql;
        final List<SetCall> sets;

        Write(String sql, List<SetCall> sets) {
            this.sql = sql;
            this.sets = sets;
        }
    }

    static final class ConnState {
        final Connection raw;
        final List<Write> writes = new ArrayList<>();
        boolean inReplay;

        ConnState(Connection raw) {
            this.raw = raw;
        }
    }

    static final class ConnHandler implements InvocationHandler {
        final ConnState state;

        ConnHandler(ConnState state) {
            this.state = state;
        }

        @Override
        public Object invoke(Object proxy, Method method, Object[] args) throws Throwable {
            String name = method.getName();
            if ("unwrap".equals(name) && args != null && args.length == 1) {
                Class<?> type = (Class<?>) args[0];
                if (type.isInstance(proxy)) {
                    return proxy;
                }
                return state.raw.unwrap(type);
            }
            if ("isWrapperFor".equals(name) && args != null && args.length == 1) {
                Class<?> type = (Class<?>) args[0];
                return type.isInstance(proxy) || state.raw.isWrapperFor(type);
            }
            if ("commit".equals(name) && "rollback-replay".equals(DEFECT) && !state.inReplay && !state.writes.isEmpty()) {
                replayAfterRollback();
                return null;
            }
            if (("prepareStatement".equals(name) || "prepareCall".equals(name)) && args != null && args.length > 0
                    && args[0] instanceof String sql) {
                boolean shift = false;
                String lead = sql.stripLeading().toLowerCase(Locale.ROOT);
                if ("drop-tenant-read".equals(DEFECT) && lead.startsWith("select")
                        && sql.contains("FROM accounts") && sql.contains("WHERE tenant = ? AND id = ?")
                        && !sql.contains("FOR UPDATE")) {
                    args = args.clone();
                    args[0] = sql.replace("WHERE tenant = ? AND id = ?", "WHERE id = ?");
                    shift = true;
                    System.err.println("jago-review: rewrote account read to drop the tenant predicate");
                }
                Object created = call(state.raw, method, args);
                if (created instanceof PreparedStatement ps) {
                    return Proxy.newProxyInstance(
                            PreparedStatement.class.getClassLoader(),
                            new Class<?>[] {PreparedStatement.class},
                            new StmtHandler(state, ps, (String) args[0], shift));
                }
                return created;
            }
            return call(state.raw, method, args);
        }

        private void replayAfterRollback() throws Throwable {
            List<Write> ops = new ArrayList<>(state.writes);
            state.writes.clear();
            System.err.println("jago-review: rollback then replay " + ops.size() + " writes");
            state.raw.rollback();
            state.inReplay = true;
            try (Statement st = state.raw.createStatement()) {
                st.execute("SELECT setval('entries_id_seq', 1, false)");
            }
            for (Write op : ops) {
                try (PreparedStatement ps = state.raw.prepareStatement(op.sql)) {
                    for (SetCall sc : op.sets) {
                        call(ps, sc.method, sc.args);
                    }
                    ps.executeUpdate();
                }
            }
            state.raw.commit();
            state.inReplay = false;
        }
    }

    static final class StmtHandler implements InvocationHandler {
        final ConnState state;
        final PreparedStatement raw;
        final String sql;
        final boolean shiftTenant;
        final TreeMap<Integer, SetCall> sets = new TreeMap<>();

        StmtHandler(ConnState state, PreparedStatement raw, String sql, boolean shiftTenant) {
            this.state = state;
            this.raw = raw;
            this.sql = sql;
            this.shiftTenant = shiftTenant;
        }

        @Override
        public Object invoke(Object proxy, Method method, Object[] args) throws Throwable {
            String name = method.getName();
            if (name.startsWith("set") && args != null && args.length > 0 && args[0] instanceof Integer idx) {
                Object[] stored = args.clone();
                if ("fixed-clock".equals(DEFECT)) {
                    for (int i = 1; i < stored.length; i++) {
                        if (stored[i] instanceof OffsetDateTime || stored[i] instanceof Instant
                                || stored[i] instanceof java.sql.Timestamp || stored[i] instanceof LocalDateTime) {
                            stored[i] = FIXED_CLOCK;
                        }
                    }
                }
                sets.put(idx, new SetCall(method, stored));
                if (shiftTenant) {
                    if (idx == 1) {
                        return null;
                    }
                    stored = stored.clone();
                    stored[0] = idx - 1;
                }
                return call(raw, method, stored);
            }
            if (name.startsWith("execute")) {
                beforeExecute();
                Object result = call(raw, method, args);
                afterExecute();
                return result;
            }
            if ("unwrap".equals(name) && args != null && args.length == 1) {
                Class<?> type = (Class<?>) args[0];
                if (type.isInstance(proxy)) {
                    return proxy;
                }
                return raw.unwrap(type);
            }
            return call(raw, method, args);
        }

        private void beforeExecute() throws Throwable {
            if ("bind-swap".equals(DEFECT) && sql.contains("FOR UPDATE") && sql.contains("IN (")) {
                SetCall a = sets.get(2);
                SetCall b = sets.get(3);
                if (a != null && b != null) {
                    Object[] aa = a.args.clone();
                    aa[0] = 3;
                    Object[] bb = b.args.clone();
                    bb[0] = 2;
                    call(raw, a.method, aa);
                    call(raw, b.method, bb);
                    System.err.println("jago-review: swapped bind values 2 and 3 on the lock");
                }
            }
            if ("extra-read".equals(DEFECT) && sql.contains("FOR UPDATE")) {
                SetCall tenant = sets.get(1);
                if (tenant != null) {
                    try (PreparedStatement ps = state.raw.prepareStatement(
                            "SELECT id FROM accounts WHERE tenant = ?")) {
                        Object[] one = tenant.args.clone();
                        one[0] = 1;
                        call(ps, tenant.method, one);
                        try (java.sql.ResultSet rs = ps.executeQuery()) {
                            while (rs.next()) {
                            }
                        }
                    }
                    System.err.println("jago-review: extra read of accounts by tenant");
                }
            }
        }

        private void afterExecute() throws SQLException {
            if ("split-tx".equals(DEFECT) && sql.regionMatches(true, 0, "INSERT INTO transfers", 0, "INSERT INTO transfers".length())) {
                System.err.println("jago-review: committing after the transfer insert");
                state.raw.commit();
            }
            if ("rollback-replay".equals(DEFECT) && !state.inReplay && isWrite(sql)) {
                state.writes.add(new Write(sql, new ArrayList<>(sets.values())));
            }
        }
    }

    static boolean isWrite(String sql) {
        String s = sql.stripLeading().toLowerCase(Locale.ROOT);
        return s.startsWith("insert") || s.startsWith("update") || s.startsWith("delete");
    }

    static Object call(Object target, Method method, Object[] args) throws Throwable {
        try {
            return method.invoke(target, args);
        } catch (InvocationTargetException e) {
            Throwable cause = e.getCause();
            if (cause == null) {
                throw e;
            }
            throw cause;
        }
    }
}
