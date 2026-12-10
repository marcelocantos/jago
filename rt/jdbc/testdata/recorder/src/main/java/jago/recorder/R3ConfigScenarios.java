// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.lang.reflect.Constructor;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import javax.sql.DataSource;

import com.zaxxer.hikari.HikariDataSource;

import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.support.StaticListableBeanFactory;
import org.springframework.jdbc.support.SQLExceptionTranslator;

import org.springframework.boot.context.properties.bind.Bindable;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.context.properties.source.MapConfigurationPropertySource;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.support.JdbcTransactionManager;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.transaction.support.TransactionTemplate;

import jago.recorder.RecorderApplication.Scenario;

/**
 * Configuration keys the configuration audit classifies as honoured
 * (rt/jdbc/testdata/config/audit.yaml), each bound by Spring Boot's own
 * binder onto Boot's own property class and applied as Boot's
 * auto-configuration applies it. The classes moved between Boot 3 and 4,
 * so they are found by name.
 */
final class R3ConfigScenarios {

    private R3ConfigScenarios() {
    }

    static Class<?> firstClass(String... names) throws ClassNotFoundException {
        for (String n : names) {
            try {
                return Class.forName(n);
            } catch (ClassNotFoundException e) {
                // the other generation
            }
        }
        throw new ClassNotFoundException(String.join(" or ", names));
    }

    static Object bind(Map<String, Object> props, String prefix, Class<?> type) {
        return new Binder(new MapConfigurationPropertySource(props)).bind(prefix, Bindable.of(type)).get();
    }

    static HikariDataSource hikari(String url, String user, String pass, Map<String, Object> props) {
        HikariDataSource ds = new HikariDataSource();
        ds.setJdbcUrl(url);
        ds.setUsername(user);
        ds.setPassword(pass);
        new Binder(new MapConfigurationPropertySource(props)).bind("spring.datasource.hikari", Bindable.ofInstance(ds));
        return ds;
    }

    static void register(Map<String, Scenario> s, String url, String user, String pass) {
        s.put("jdbc/r3-config-keys", c -> {
            // spring.transaction.*: TransactionProperties customises the
            // transaction manager (TransactionManagerCustomizers).
            c.step("rollback-on-commit-failure", () -> {
                Map<String, Object> props = new LinkedHashMap<>();
                props.put("spring.transaction.rollback-on-commit-failure", "true");
                Class<?> type = firstClass("org.springframework.boot.autoconfigure.transaction.TransactionProperties",
                        "org.springframework.boot.transaction.autoconfigure.TransactionProperties");
                Object tp = bind(props, "spring.transaction", type);
                JdbcTransactionManager tm = new JdbcTransactionManager(c.dataSource);
                for (Method m : type.getMethods()) {
                    if (m.getName().equals("customize") && m.getParameterCount() == 1
                            && m.getParameterTypes()[0] == org.springframework.transaction.support.AbstractPlatformTransactionManager.class) {
                        m.invoke(tp, tm);
                    }
                }
                List<String> log = new ArrayList<>();
                try {
                    new TransactionTemplate(tm).execute(st -> {
                        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                            @Override
                            public void afterCompletion(int status) {
                                log.add("afterCompletion:" + status);
                            }
                        });
                        return c.jdbc.update("INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", 3, 997);
                    });
                    log.add("committed");
                } catch (RuntimeException e) {
                    log.add(e.getClass().getName());
                }
                log.add("rollback-on-commit-failure=" + tm.isRollbackOnCommitFailure());
                return log;
            });

            // spring.jdbc.template.*: JdbcTemplateConfiguration builds the
            // JdbcTemplate bean from JdbcProperties.
            Map<String, Object> jp = new LinkedHashMap<>();
            jp.put("spring.jdbc.template.max-rows", "2");
            jp.put("spring.jdbc.template.fetch-size", "3");
            jp.put("spring.jdbc.template.query-timeout", "1s");
            JdbcTemplate[] template = new JdbcTemplate[1];
            c.step("template-settings", () -> {
                Class<?> props = firstClass("org.springframework.boot.autoconfigure.jdbc.JdbcProperties",
                        "org.springframework.boot.jdbc.autoconfigure.JdbcProperties");
                Class<?> config = firstClass("org.springframework.boot.autoconfigure.jdbc.JdbcTemplateConfiguration",
                        "org.springframework.boot.jdbc.autoconfigure.JdbcTemplateConfiguration");
                Constructor<?> ctor = config.getDeclaredConstructor();
                ctor.setAccessible(true);
                Method make = config.getDeclaredMethod("jdbcTemplate", DataSource.class, props, ObjectProvider.class);
                make.setAccessible(true);
                // No SQLExceptionTranslator bean, as in the recorder.
                ObjectProvider<SQLExceptionTranslator> none = new StaticListableBeanFactory().getBeanProvider(SQLExceptionTranslator.class);
                template[0] = (JdbcTemplate) make.invoke(ctor.newInstance(), c.dataSource, bind(jp, "spring.jdbc", props), none);
                return List.of(template[0].getMaxRows(), template[0].getFetchSize(), template[0].getQueryTimeout());
            });
            c.step("template-max-rows", () -> template[0].queryForList("SELECT generate_series(1, 5)", Integer.class));
            c.step("template-query-timeout", () -> template[0].queryForObject("SELECT pg_sleep(3)::text", String.class));

            // spring.datasource.hikari.initialization-fail-timeout, with a
            // database that is not there.
            for (String timeout : new String[] {"1", "0", "-1"}) {
                c.step("initialization-fail-timeout " + timeout, () -> {
                    Map<String, Object> props = new LinkedHashMap<>();
                    props.put("spring.datasource.hikari.connection-timeout", "1000");
                    props.put("spring.datasource.hikari.initialization-fail-timeout", timeout);
                    props.put("spring.datasource.hikari.pool-name", "r3-init");
                    try (HikariDataSource ds = hikari("jdbc:postgresql://127.0.0.1:1/none", user, pass, props)) {
                        return new JdbcTemplate(ds).queryForObject("SELECT 1", Integer.class);
                    }
                });
            }

            // Driver properties in the URL, read back from the session.
            String q = "SELECT current_setting('search_path') || '|' || current_setting('work_mem') || '|' || "
                    + "current_setting('application_name') || '|' || "
                    + "(SELECT ssl::text FROM pg_stat_ssl WHERE pid = pg_backend_pid())";
            for (String params : new String[] {
                    "currentSchema=side&options=-c%20work_mem%3D7MB&ApplicationName=r3-app&connectTimeout=5&loginTimeout=5&sslmode=disable",
                    "sslmode=prefer", "sslmode=allow", "sslmode=require"}) {
                c.step("driver-properties " + params, () -> {
                    Map<String, Object> props = new LinkedHashMap<>();
                    props.put("spring.datasource.hikari.maximum-pool-size", "1");
                    props.put("spring.datasource.hikari.pool-name", "r3-url");
                    try (HikariDataSource ds = hikari(url + (url.contains("?") ? "&" : "?") + params, user, pass, props)) {
                        return new JdbcTemplate(ds).queryForObject(q, String.class);
                    }
                });
            }

            // The pool's own URL and credentials, bound over the ones
            // Boot built the pool from (spring.datasource.*).
            c.step("hikari-url-keys", () -> {
                Map<String, Object> props = new LinkedHashMap<>();
                props.put("spring.datasource.hikari.jdbc-url", url + (url.contains("?") ? "&" : "?") + "ApplicationName=r3-hikari-url");
                props.put("spring.datasource.hikari.username", user);
                props.put("spring.datasource.hikari.password", pass);
                props.put("spring.datasource.hikari.maximum-pool-size", "1");
                props.put("spring.datasource.hikari.pool-name", "r3-hikari-url");
                try (HikariDataSource ds = hikari(url, "nobody", "wrong", props)) {
                    return new JdbcTemplate(ds).queryForObject("SELECT current_user || '|' || current_setting('application_name')", String.class);
                }
            });

            // spring.datasource.hikari.data-source-properties: driver
            // properties pgjdbc reads by their exact name. 100 as a double
            // reads "100" from text and "100.0" from a binary result.
            c.jdbc.update("UPDATE typed SET c_float8 = 100 WHERE id = 1");
            c.step("data-source-properties prepareThreshold", () -> {
                Map<String, Object> props = new LinkedHashMap<>();
                props.put("spring.datasource.hikari.maximum-pool-size", "1");
                props.put("spring.datasource.hikari.pool-name", "r3-dsp");
                props.put("spring.datasource.hikari.data-source-properties.prepareThreshold", "1");
                try (HikariDataSource ds = hikari(url, user, pass, props)) {
                    JdbcTemplate jt = new JdbcTemplate(ds);
                    List<String> out = new ArrayList<>();
                    for (int i = 0; i < 3; i++) {
                        out.add(jt.queryForObject("SELECT c_float8 FROM typed WHERE id = ?", String.class, 1));
                    }
                    return out;
                }
            });
            // The same key lower-cased, as an environment variable gives
            // it: bound into the pool's data source properties, and
            // unknown to pgjdbc, which reads its properties by exact
            // name, so the threshold stays 5. (Without opening a
            // connection: the pack refuses the key when the pool is
            // built.)
            c.step("data-source-properties preparethreshold", () -> {
                Map<String, Object> props = new LinkedHashMap<>();
                props.put("spring.datasource.hikari.data-source-properties.preparethreshold", "1");
                try (HikariDataSource ds = hikari(url, user, pass, props)) {
                    java.util.Properties dsp = ds.getDataSourceProperties();
                    return List.of(String.valueOf(dsp.stringPropertyNames()),
                            String.valueOf(org.postgresql.PGProperty.forName("preparethreshold")),
                            org.postgresql.PGProperty.PREPARE_THRESHOLD.getInt(dsp));
                }
            });
        });
    }
}
