// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.jparecorder;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import javax.sql.DataSource;

import jakarta.persistence.EntityManagerFactory;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.beans.factory.config.BeanDefinition;
import org.springframework.boot.Banner;
import org.springframework.boot.CommandLineRunner;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.annotation.Import;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.orm.jpa.JpaTransactionManager;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionManager;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

import jago.recorder.AllScenarios;
import jago.recorder.R2TxService;
import jago.recorder.RecorderApplication;
import jago.recorder.RecorderApplication.Scenario;
import jago.recorder.ReviewTxService;
import jago.recorder.TxService;

/**
 * The rt/jdbc recorder's transaction scenarios, run again with
 * JpaTransactionManager as the transaction manager: every scenario named
 * tx/NAME there is txjpa/NAME here, with the same Java. Spring Boot
 * registers HibernateJpaConfiguration's transaction manager because
 * spring-boot-starter-data-jpa and an entity (Account) are on the class
 * path; the operations use only JDBC. txjpa/jpa-wiring records what the
 * generator needs about the beans, and txjpa/jpa-synchronizations what a
 * transaction exposes through TransactionSynchronizationManager.
 */
@SpringBootApplication
@Import({TxService.class, ReviewTxService.class, R2TxService.class})
public class JpaRecorderApplication implements CommandLineRunner {

    private final JdbcTemplate jdbc;
    private final NamedParameterJdbcTemplate named;
    private final JdbcClient client;
    private final PlatformTransactionManager tm;
    private final DataSource dataSource;
    private final TxService tx;
    private final ReviewTxService reviewTx;
    private final R2TxService r2Tx;
    private final ConfigurableApplicationContext context;

    @Value("${spring.datasource.url}")
    private String url;
    @Value("${spring.datasource.username}")
    private String username;
    @Value("${spring.datasource.password}")
    private String password;

    public JpaRecorderApplication(JdbcTemplate jdbc, NamedParameterJdbcTemplate named, JdbcClient client,
            PlatformTransactionManager tm, DataSource dataSource, TxService tx, ReviewTxService reviewTx,
            R2TxService r2Tx, ConfigurableApplicationContext context) {
        this.jdbc = jdbc;
        this.named = named;
        this.client = client;
        this.tm = tm;
        this.dataSource = dataSource;
        this.tx = tx;
        this.reviewTx = reviewTx;
        this.r2Tx = r2Tx;
        this.context = context;
    }

    public static void main(String[] args) {
        SpringApplication app = new SpringApplication(JpaRecorderApplication.class);
        app.setBannerMode(Banner.Mode.OFF);
        app.setLogStartupInfo(false);
        app.run(args);
    }

    @Override
    public void run(String... args) throws Exception {
        Map<String, Scenario> all = AllScenarios.register(reviewTx, r2Tx, url, username, password);

        // tx/review-sync-writes-after-commit-and-completion ends with a
        // TransactionException thrown from beforeCommit, after which
        // JpaTransactionManager neither commits nor rolls back and the
        // connection stays out of the pool with its transaction open (its
        // locks would block every later scenario), so it is recorded last.
        String last = "tx/review-sync-writes-after-commit-and-completion";
        Map<String, Scenario> scenarios = new LinkedHashMap<>();
        for (Map.Entry<String, Scenario> e : all.entrySet()) {
            if (e.getKey().startsWith("tx/") && !e.getKey().equals(last)) {
                scenarios.put("txjpa/" + e.getKey().substring(3), e.getValue());
            }
        }
        ProviderStart.register(scenarios, url, username, password);
        scenarios.put("txjpa/jpa-wiring", c -> {
            c.note("transaction-manager-class", tm.getClass().getName());
            for (Class<?> type : List.of(PlatformTransactionManager.class, TransactionManager.class,
                    EntityManagerFactory.class, DataSource.class, JdbcTemplate.class, NamedParameterJdbcTemplate.class,
                    JdbcClient.class, org.springframework.transaction.support.TransactionTemplate.class,
                    org.springframework.orm.jpa.JpaVendorAdapter.class)) {
                String[] names = context.getBeanNamesForType(type);
                Arrays.sort(names);
                c.note("beans " + type.getName(), Arrays.asList(names));
            }
            BeanDefinition def = context.getBeanFactory().getBeanDefinition("transactionManager");
            c.note("transactionManager factory method", def.getFactoryMethodName());
            c.note("transactionManager factory bean class", String.valueOf(def.getResolvableType()));
            JpaTransactionManager jtm = (JpaTransactionManager) tm;
            c.note("data source is the DataSource bean", jtm.getDataSource() == dataSource);
            c.note("nested transactions allowed", jtm.isNestedTransactionAllowed());
            c.note("jpa dialect", jtm.getJpaDialect().getClass().getName());
            c.note("validate existing transaction", jtm.isValidateExistingTransaction());
            c.note("global rollback on participation failure", jtm.isGlobalRollbackOnParticipationFailure());
            c.note("fail early on global rollback only", jtm.isFailEarlyOnGlobalRollbackOnly());
            c.note("rollback on commit failure", jtm.isRollbackOnCommitFailure());
            c.note("default timeout", jtm.getDefaultTimeout());
            c.note("transaction synchronization", jtm.getTransactionSynchronization());
            c.note("open-in-view", context.getEnvironment().getProperty("spring.jpa.open-in-view"));
        });
        scenarios.put("txjpa/jpa-synchronizations", c -> {
            c.step("inside", () -> tx.required(() -> {
                List<Object> out = new ArrayList<>();
                out.add(TransactionSynchronizationManager.isSynchronizationActive());
                out.add(TransactionSynchronizationManager.isActualTransactionActive());
                out.add(TransactionSynchronizationManager.hasResource(dataSource));
                out.add(TransactionSynchronizationManager.getSynchronizations().size());
                jdbc.update("INSERT INTO audit (what) VALUES ('sync')");
                out.add(TransactionSynchronizationManager.getSynchronizations().size());
                List<String> order = new ArrayList<>();
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void beforeCommit(boolean readOnly) {
                        order.add("beforeCommit:" + jdbc.queryForObject("SELECT count(*) FROM audit", Long.class));
                    }

                    @Override
                    public void beforeCompletion() {
                        order.add("beforeCompletion");
                    }

                    @Override
                    public void afterCommit() {
                        order.add("afterCommit:" + jdbc.queryForObject("SELECT count(*) FROM audit", Long.class));
                    }

                    @Override
                    public void afterCompletion(int status) {
                        order.add("afterCompletion:" + status);
                        c.note("order", order);
                    }
                });
                return out;
            }));
            c.step("outside", () -> List.of(TransactionSynchronizationManager.isSynchronizationActive(),
                    TransactionSynchronizationManager.hasResource(dataSource)));
        });

        scenarios.put("txjpa/" + last.substring(3), all.get(last));

        RecorderApplication.serve(scenarios, jdbc, named, client, tm, dataSource, tx, url, username, password);
    }
}
