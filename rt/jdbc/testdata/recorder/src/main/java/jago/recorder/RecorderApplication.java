// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.sql.Connection;
import java.sql.DriverManager;
import java.util.LinkedHashMap;
import java.util.Map;

import javax.sql.DataSource;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.SerializationFeature;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.Banner;
import org.springframework.boot.CommandLineRunner;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.SpringBootVersion;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.transaction.PlatformTransactionManager;

/**
 * Runs named scenarios on real Spring and writes what Spring returned or
 * threw. A line protocol on stdin and stdout, driven by ../driver:
 *
 * <pre>
 * recorder: @@ready boot=VERSION
 * recorder: @@scenario NAME        (one per scenario)
 * recorder: @@listed
 * driver:   reset                  recorder: @@reset (before the log is read for a scenario)
 * driver:   run NAME FILE          recorder: @@done NAME | @@failed NAME reason
 * driver:   quit
 * </pre>
 *
 * The driver resets the tables before each scenario and reads the
 * statement transcript and the final table contents afterwards, on its
 * own connection: this program records only values and exceptions.
 */
@SpringBootApplication
public class RecorderApplication implements CommandLineRunner {

    private final JdbcTemplate jdbc;
    private final NamedParameterJdbcTemplate named;
    private final JdbcClient client;
    private final PlatformTransactionManager tm;
    private final DataSource dataSource;
    private final TxService tx;
    private final ReviewTxService reviewTx;
    private final R2TxService r2Tx;

    @Value("${spring.datasource.url}")
    private String url;
    @Value("${spring.datasource.username}")
    private String username;
    @Value("${spring.datasource.password}")
    private String password;

    public RecorderApplication(JdbcTemplate jdbc, NamedParameterJdbcTemplate named, JdbcClient client,
            PlatformTransactionManager tm, DataSource dataSource, TxService tx, ReviewTxService reviewTx,
            R2TxService r2Tx) {
        this.jdbc = jdbc;
        this.named = named;
        this.client = client;
        this.tm = tm;
        this.dataSource = dataSource;
        this.tx = tx;
        this.reviewTx = reviewTx;
        this.r2Tx = r2Tx;
    }

    public static void main(String[] args) {
        SpringApplication app = new SpringApplication(RecorderApplication.class);
        app.setBannerMode(Banner.Mode.OFF);
        app.setLogStartupInfo(false);
        app.run(args);
    }

    @Override
    public void run(String... args) throws Exception {
        Map<String, Scenario> scenarios = AllScenarios.register(reviewTx, r2Tx, url, username, password);
        serve(scenarios, jdbc, named, client, tm, dataSource, tx, url, username, password);
    }

    /**
     * The line protocol: lists the scenarios, then runs what the driver asks
     * for. Shared with the recorder that has JPA on its class path
     * (rt/tx/testdata/jpa-recorder).
     */
    public static void serve(Map<String, Scenario> scenarios, JdbcTemplate jdbc, NamedParameterJdbcTemplate named,
            JdbcClient client, PlatformTransactionManager tm, DataSource dataSource, TxService tx, String url,
            String username, String password) throws Exception {
        ObjectMapper json = new ObjectMapper().enable(SerializationFeature.INDENT_OUTPUT);
        String peerUrl = url + (url.contains("?") ? "&" : "?") + "ApplicationName=jago-peer";

        // Fill the pool before the first scenario, so that no connection
        // is opened (with the driver's and the pool's setup statements)
        // in the middle of one.
        int poolSize = ((com.zaxxer.hikari.HikariDataSource) dataSource).getMaximumPoolSize();
        java.util.List<Connection> warm = new java.util.ArrayList<>();
        for (int i = 0; i < poolSize; i++) {
            // A loaded machine opens connections slower than the
            // pool's short connection timeout: retry, before any
            // scenario starts.
            for (int attempt = 1;; attempt++) {
                try {
                    warm.add(dataSource.getConnection());
                    break;
                } catch (java.sql.SQLTransientConnectionException e) {
                    if (attempt == 60) {
                        throw e;
                    }
                }
            }
        }
        for (Connection con : warm) {
            con.close();
        }

        System.out.println("@@ready boot=" + SpringBootVersion.getVersion());
        for (String name : scenarios.keySet()) {
            System.out.println("@@scenario " + name);
        }
        System.out.println("@@listed");
        System.out.flush();

        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        for (String line = in.readLine(); line != null; line = in.readLine()) {
            line = line.trim();
            if (line.equals("quit")) {
                break;
            }
            if (line.equals("reset")) {
                try {
                    resetPool(dataSource, poolSize);
                    System.out.println("@@reset");
                } catch (Throwable t) {
                    System.out.println("@@failed reset " + t);
                }
                System.out.flush();
                continue;
            }
            if (!line.startsWith("run ")) {
                continue;
            }
            String[] parts = line.split(" ", 3);
            String name = parts[1];
            Scenario scenario = scenarios.get(name);
            if (scenario == null) {
                System.out.println("@@failed " + name + " unknown scenario");
                System.out.flush();
                continue;
            }
            try (Connection peer = DriverManager.getConnection(peerUrl, username, password)) {
                Ctx ctx = new Ctx(jdbc, named, client, tm, dataSource, tx, peer);
                try {
                    scenario.run(ctx);
                } catch (Throwable t) {
                    // An exception that escapes a scenario is recorded like
                    // any other: the Go side must let the same one escape.
                    ctx.escaped(t);
                }
                Map<String, Object> out = new LinkedHashMap<>();
                out.put("scenario", name);
                out.put("steps", ctx.steps());
                Files.writeString(Path.of(parts[2]), escapeLoneSurrogates(json.writeValueAsString(out)) + "\n");
                System.out.println("@@done " + name);
            } catch (Throwable t) {
                System.out.println("@@failed " + name + " " + t);
            }
            System.out.flush();
        }
    }

    /**
     * Puts the pool in the same state before every scenario, so that what a
     * scenario sees of the pool does not depend on the scenarios before it.
     * The driver asks for it before it starts reading the server's log for
     * the scenario. This thread, which runs every scenario, borrows as many
     * connections as the pool has room for (waiting for HikariCP's
     * background refill), clears the session state scenarios leave behind,
     * and returns the connections in the order the server started them,
     * which is the order HikariCP made them. HikariCP's ConcurrentBag then
     * holds them on this thread's own list oldest first, as in its shared
     * list. The Go suite does the same (rt/jdbc/jdbctest, Suite.resetPool).
     * A connection a scenario never gave back stays out of the pool, as it
     * does in HikariCP.
     */
    private static void resetPool(DataSource dataSource, int poolSize) throws Exception {
        com.zaxxer.hikari.HikariPoolMXBean pool = ((com.zaxxer.hikari.HikariDataSource) dataSource).getHikariPoolMXBean();
        int free = poolSize - pool.getActiveConnections();
        java.util.List<Connection> held = new java.util.ArrayList<>();
        java.util.Map<Connection, String> started = new java.util.HashMap<>();
        long deadline = System.nanoTime() + 60_000_000_000L;
        while (held.size() < free) {
            Connection con;
            try {
                con = dataSource.getConnection();
            } catch (java.sql.SQLTransientConnectionException e) {
                if (System.nanoTime() > deadline) {
                    throw e;
                }
                continue;
            }
            held.add(con);
            try (java.sql.Statement st = con.createStatement()) {
                st.execute("RESET jago.tag");
                st.execute("RESET work_mem");
                st.execute("DISCARD TEMP");
                st.execute("SELECT pg_advisory_unlock_all()");
                try (java.sql.ResultSet rs = st.executeQuery(
                        "SELECT to_char(backend_start, 'YYYYMMDDHH24MISSUS') || lpad(pid::text, 10, '0') FROM pg_stat_activity WHERE pid = pg_backend_pid()")) {
                    rs.next();
                    started.put(con, rs.getString(1));
                }
            }
        }
        held.sort(java.util.Comparator.comparing(started::get));
        for (Connection con : held) {
            con.close();
        }
    }

    /**
     * A Java string may hold half of a surrogate pair, which UTF-8
     * cannot carry. JSON can: it is written as an escape.
     */
    static String escapeLoneSurrogates(String text) {
        StringBuilder b = null;
        for (int i = 0; i < text.length(); i++) {
            char ch = text.charAt(i);
            boolean lone = false;
            if (Character.isHighSurrogate(ch)) {
                if (i + 1 < text.length() && Character.isLowSurrogate(text.charAt(i + 1))) {
                    if (b != null) {
                        b.append(ch).append(text.charAt(i + 1));
                    }
                    i++;
                    continue;
                }
                lone = true;
            } else if (Character.isLowSurrogate(ch)) {
                lone = true;
            }
            if (lone && b == null) {
                b = new StringBuilder(text.length() + 16).append(text, 0, i);
            }
            if (b != null) {
                if (lone) {
                    b.append(String.format("\\u%04X", (int) ch));
                } else {
                    b.append(ch);
                }
            }
        }
        return b == null ? text : b.toString();
    }

    /** One scenario. */
    @FunctionalInterface
    public interface Scenario {
        void run(Ctx c) throws Throwable;
    }
}
