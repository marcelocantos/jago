// Review probe for T2 round 2. Wraps the PostgreSQL JDBC driver and
// changes generated values. Not part of the oracle.
package jago.review2;

import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.sql.Connection;
import java.sql.Driver;
import java.sql.DriverManager;
import java.sql.DriverPropertyInfo;
import java.sql.SQLException;
import java.sql.Statement;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.time.temporal.ChronoUnit;
import java.util.Properties;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.logging.Logger;

public final class MutateDriver implements Driver {
    static final String DEFECT = System.getProperty("jago.review2.defect", "");
    static final Instant SEED = Instant.parse("2026-01-01T00:00:00Z");
    static final AtomicInteger TIME_SPLIT = new AtomicInteger();
    static final AtomicBoolean SHUFFLED = new AtomicBoolean();

    static {
        try {
            DriverManager.registerDriver(new MutateDriver());
        } catch (SQLException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    private final Driver pg;

    public MutateDriver() {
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
        System.err.println("jago-review2: wrapping connection for defect " + DEFECT);
        if ("seq-offset".equals(DEFECT)) {
            try (Statement st = raw.createStatement()) {
                st.execute("SELECT setval('entries_id_seq', 1000, false)");
            }
            System.err.println("jago-review2: entries_id_seq set so the next id is 1000");
        }
        return (Connection) Proxy.newProxyInstance(
                Connection.class.getClassLoader(),
                new Class<?>[] {Connection.class},
                new ConnHandler(raw));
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

    static final class ConnHandler implements InvocationHandler {
        final Connection raw;

        ConnHandler(Connection raw) {
            this.raw = raw;
        }

        @Override
        public Object invoke(Object proxy, Method method, Object[] args) throws Throwable {
            String name = method.getName();
            if ("unwrap".equals(name) && args != null && args.length == 1) {
                Class<?> type = (Class<?>) args[0];
                if (type.isInstance(proxy)) {
                    return proxy;
                }
                return raw.unwrap(type);
            }
            if ("isWrapperFor".equals(name) && args != null && args.length == 1) {
                Class<?> type = (Class<?>) args[0];
                return type.isInstance(proxy) || raw.isWrapperFor(type);
            }
            if (("prepareStatement".equals(name) || "prepareCall".equals(name)) && args != null && args.length > 0
                    && args[0] instanceof String) {
                Object created = call(raw, method, args);
                if (created instanceof java.sql.PreparedStatement ps) {
                    return Proxy.newProxyInstance(
                            java.sql.PreparedStatement.class.getClassLoader(),
                            new Class<?>[] {java.sql.PreparedStatement.class},
                            new StmtHandler(ps));
                }
                return created;
            }
            if ("commit".equals(name) && "shuffle-rows".equals(DEFECT) && SHUFFLED.compareAndSet(false, true)) {
                try (Statement st = raw.createStatement()) {
                    st.execute("UPDATE accounts AS a SET updated_at = b.updated_at FROM accounts AS b "
                            + "WHERE a.id IN ('a1', 'a3') AND b.id = CASE a.id WHEN 'a1' THEN 'a3' ELSE 'a1' END");
                }
                System.err.println("jago-review2: swapped updated_at between a1 and a3");
            }
            return call(raw, method, args);
        }
    }

    static final class StmtHandler implements InvocationHandler {
        final java.sql.PreparedStatement raw;

        StmtHandler(java.sql.PreparedStatement raw) {
            this.raw = raw;
        }

        @Override
        public Object invoke(Object proxy, Method method, Object[] args) throws Throwable {
            String name = method.getName();
            if (name.startsWith("set") && args != null && args.length >= 2 && args[0] instanceof Integer) {
                Object[] stored = args.clone();
                stored[1] = rewrite(stored[1]);
                return call(raw, method, stored);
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
    }

    static Object rewrite(Object value) {
        if (value == null) {
            return null;
        }
        if (value instanceof UUID id) {
            UUID next = UuidMap.rewrite(id);
            if (next != id) {
                return next;
            }
            return value;
        }
        Instant instant = instantOf(value);
        if (instant == null || SEED.equals(instant)) {
            return value;
        }
        Instant changed = switch (DEFECT) {
            case "plus1s" -> instant.plusSeconds(1);
            case "truncate-sec" -> instant.truncatedTo(ChronoUnit.SECONDS);
            case "time-split" -> instant.plusSeconds(TIME_SPLIT.getAndIncrement());
            default -> null;
        };
        if (changed == null || changed.equals(instant)) {
            return value;
        }
        return restore(value, changed);
    }

    static Instant instantOf(Object value) {
        if (value instanceof OffsetDateTime odt) {
            return odt.toInstant();
        }
        if (value instanceof Instant instant) {
            return instant;
        }
        if (value instanceof java.sql.Timestamp ts) {
            return ts.toInstant();
        }
        if (value instanceof LocalDateTime ldt) {
            return ldt.toInstant(ZoneOffset.UTC);
        }
        return null;
    }

    static Object restore(Object original, Instant changed) {
        if (original instanceof OffsetDateTime odt) {
            return changed.atOffset(odt.getOffset());
        }
        if (original instanceof Instant) {
            return changed;
        }
        if (original instanceof java.sql.Timestamp) {
            return java.sql.Timestamp.from(changed);
        }
        if (original instanceof LocalDateTime) {
            return LocalDateTime.ofInstant(changed, ZoneOffset.UTC);
        }
        return original;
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
