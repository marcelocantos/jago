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

    @Value("${spring.datasource.url}")
    private String url;
    @Value("${spring.datasource.username}")
    private String username;
    @Value("${spring.datasource.password}")
    private String password;

    public RecorderApplication(JdbcTemplate jdbc, NamedParameterJdbcTemplate named, JdbcClient client,
            PlatformTransactionManager tm, DataSource dataSource, TxService tx, ReviewTxService reviewTx) {
        this.jdbc = jdbc;
        this.named = named;
        this.client = client;
        this.tm = tm;
        this.dataSource = dataSource;
        this.tx = tx;
        this.reviewTx = reviewTx;
    }

    public static void main(String[] args) {
        SpringApplication app = new SpringApplication(RecorderApplication.class);
        app.setBannerMode(Banner.Mode.OFF);
        app.setLogStartupInfo(false);
        app.run(args);
    }

    @Override
    public void run(String... args) throws Exception {
        Map<String, Scenario> scenarios = new LinkedHashMap<>();
        JdbcScenarios.register(scenarios);
        NamedScenarios.register(scenarios);
        ClientScenarios.register(scenarios);
        TypeScenarios.register(scenarios);
        TxScenarios.register(scenarios);
        ReviewScenarios.register(scenarios, reviewTx, url, username, password);
        PilotScenarios.register(scenarios);
        MoreScenarios.register(scenarios, url, username, password);

        ObjectMapper json = new ObjectMapper().enable(SerializationFeature.INDENT_OUTPUT);
        String peerUrl = url + (url.contains("?") ? "&" : "?") + "ApplicationName=jago-peer";

        // Fill the pool before the first scenario, so that no connection
        // is opened (with the driver's and the pool's setup statements)
        // in the middle of one.
        int poolSize = ((com.zaxxer.hikari.HikariDataSource) dataSource).getMaximumPoolSize();
        java.util.List<Connection> warm = new java.util.ArrayList<>();
        for (int i = 0; i < poolSize; i++) {
            warm.add(dataSource.getConnection());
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
