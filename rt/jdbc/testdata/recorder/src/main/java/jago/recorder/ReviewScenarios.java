// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// Scenarios written by the independent reviewer of these packs (round 1,
// docs/reviews/rt-jdbc), brought into the recorder so that their fixtures
// are recorded by it from real Spring like every other. They are as the
// reviewer wrote them, except jdbc/review-real-exceptions: its two steps
// with racing threads (the serialization failure and the deadlock) are
// sequenced here, so that which thread goes first, and so which one the
// server makes the victim, is the same in every recording.

package jago.recorder;

import java.math.BigDecimal;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Statement;
import java.sql.Timestamp;
import java.sql.Types;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.time.OffsetTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;

import com.zaxxer.hikari.HikariConfig;
import com.zaxxer.hikari.HikariDataSource;

import org.springframework.jdbc.core.BatchPreparedStatementSetter;
import org.springframework.jdbc.core.ConnectionCallback;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.PreparedStatementCallback;
import org.springframework.jdbc.core.ResultSetExtractor;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.jdbc.core.SimplePropertyRowMapper;
import org.springframework.jdbc.core.SqlParameterValue;
import org.springframework.jdbc.core.StatementCallback;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.SqlParameterSource;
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
import jago.recorder.TxService.AppError;
import jago.recorder.TxService.AppRuntimeProblem;
import jago.recorder.TxService.CheckedProblem;
import jago.recorder.TxService.SpecialProblem;
import jago.recorder.TxService.SubCheckedProblem;
import jago.recorder.TypeScenarios.Colour;

/** Independent adversarial review scenarios (30 total: 12 tx, 18 jdbc). */
final class ReviewScenarios {

    private ReviewScenarios() {
    }

    @SuppressWarnings("unchecked")
    private static <E extends Throwable> RuntimeException sneakyThrow(Throwable e) throws E {
        throw (E) e;
    }

    /** Bean with multi-word properties to test SimplePropertyRowMapper underscore mapping. */
    public static class OwnerSummary {
        private int accountId;
        private String ownerName;
        private BigDecimal totalBalance;

        public OwnerSummary() {
        }

        public int getAccountId() {
            return accountId;
        }

        public void setAccountId(int accountId) {
            this.accountId = accountId;
        }

        public String getOwnerName() {
            return ownerName;
        }

        public void setOwnerName(String ownerName) {
            this.ownerName = ownerName;
        }

        public BigDecimal getTotalBalance() {
            return totalBalance;
        }

        public void setTotalBalance(BigDecimal totalBalance) {
            this.totalBalance = totalBalance;
        }

        @Override
        public String toString() {
            return "OwnerSummary(" + accountId + "," + ownerName + "," + totalBalance + ")";
        }
    }

    private static HikariDataSource newPool(String url, String user, String pass, int maxSize, long timeoutMs,
            String poolName) {
        HikariConfig cfg = new HikariConfig();
        cfg.setJdbcUrl(url);
        cfg.setUsername(user);
        cfg.setPassword(pass);
        cfg.setMaximumPoolSize(maxSize);
        cfg.setConnectionTimeout(timeoutMs);
        cfg.setPoolName(poolName);
        return new HikariDataSource(cfg);
    }

    static void register(Map<String, Scenario> s, ReviewTxService rtx, String url, String user, String pass) {
        // ============================================================
        // TRANSACTION SCENARIOS (12)
        // ============================================================

        s.put("tx/review-requires-new-in-nested-in-required", c -> {
            // (a) REQUIRES_NEW fails, caught inside NESTED; NESTED & REQUIRED commit.
            c.step("case-a", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "a-req-1");
                c.tx.nested(() -> {
                    TxScenarios.audit(c, "a-nest-1");
                    c.step("a-rn", () -> c.tx.requiresNew(() -> {
                        TxScenarios.audit(c, "a-rn-1");
                        throw new AppRuntimeProblem("rn-fail-a");
                    }));
                    TxScenarios.audit(c, "a-nest-2");
                    return "nest-ok";
                });
                TxScenarios.audit(c, "a-req-2");
                return "req-ok";
            }));
            c.peer("peer-a", TxScenarios.WHATS);

            // (b) REQUIRES_NEW fails, uncaught by NESTED, caught by REQUIRED.
            c.step("case-b", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "b-req-1");
                c.step("b-nest", () -> c.tx.nested(() -> {
                    TxScenarios.audit(c, "b-nest-1");
                    c.tx.requiresNew(() -> {
                        TxScenarios.audit(c, "b-rn-1");
                        throw new AppRuntimeProblem("rn-fail-b");
                    });
                    return "unreachable";
                }));
                TxScenarios.audit(c, "b-req-2");
                return "req-ok-b";
            }));
            c.peer("peer-b", TxScenarios.WHATS);

            // (c) REQUIRES_NEW commits; NESTED then fails (caught by REQUIRED).
            c.step("case-c", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "c-req-1");
                c.step("c-nest", () -> c.tx.nested(() -> {
                    TxScenarios.audit(c, "c-nest-1");
                    c.tx.requiresNew(() -> TxScenarios.audit(c, "c-rn-1"));
                    throw new AppRuntimeProblem("nest-fail-c");
                }));
                TxScenarios.audit(c, "c-req-2");
                return "req-ok-c";
            }));
            c.peer("peer-c", TxScenarios.WHATS);

            // (d) REQUIRES_NEW commits, NESTED commits, outer REQUIRED fails.
            c.step("case-d", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "d-req-1");
                c.tx.nested(() -> {
                    TxScenarios.audit(c, "d-nest-1");
                    c.tx.requiresNew(() -> TxScenarios.audit(c, "d-rn-1"));
                    return "nest-ok";
                });
                throw new AppRuntimeProblem("req-fail-d");
            }));
            c.peer("peer-d", TxScenarios.WHATS);
        });

        s.put("tx/review-rollback-only-unexpected", c -> {
            // Inner REQUIRED calls setRollbackOnly; outer returns normally -> UnexpectedRollbackException.
            c.step("inner-set-rollback-only", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "u1-outer");
                c.tx.required(() -> {
                    TxScenarios.audit(c, "u1-inner");
                    TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                    return "inner-done";
                });
                TxScenarios.audit(c, "u1-after");
                return "outer-done";
            }));
            c.peer("peer-1", TxScenarios.WHATS);

            // Inner REQUIRED throws unchecked, caught by outer; outer returns normally -> UnexpectedRollbackException.
            c.step("inner-throws-caught", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "u2-outer");
                c.step("u2-inner", () -> c.tx.required(() -> {
                    TxScenarios.audit(c, "u2-inner");
                    throw new AppRuntimeProblem("boom");
                }));
                return "outer-ok";
            }));
            c.peer("peer-2", TxScenarios.WHATS);

            // Inner REQUIRED throws unchecked, caught by outer; outer throws CHECKED exception!
            c.step("inner-throws-outer-throws-checked", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "u3-outer");
                c.step("u3-inner", () -> c.tx.required(() -> {
                    throw new AppRuntimeProblem("inner-boom");
                }));
                throw new CheckedProblem("outer-checked");
            }));
            c.peer("peer-3", TxScenarios.WHATS);

            // Outer itself calls setRollbackOnly and returns normally -> silent rollback, NO exception.
            c.step("outer-self-rollback-only", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "u4-outer");
                TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                return "outer-silent";
            }));
            c.peer("peer-4", TxScenarios.WHATS);
        });

        s.put("tx/review-rollback-rules-specificity", c -> {
            c.step("noRollback-sub-of-rollback-sub", () -> rtx.rollbackForRuntimeExceptSpecial(() -> {
                TxScenarios.audit(c, "sub-commits");
                throw new SpecialProblem("sub");
            }));
            c.step("noRollback-sub-of-rollback-parent", () -> rtx.rollbackForRuntimeExceptSpecial(() -> {
                TxScenarios.audit(c, "parent-rolls-back");
                throw new AppRuntimeProblem("parent");
            }));
            c.step("rollback-sub-of-noRollback-sub", () -> rtx.noRollbackForExceptionExceptSub(() -> {
                TxScenarios.audit(c, "sub-rolls-back");
                throw new SubCheckedProblem("sub");
            }));
            c.step("rollback-sub-of-noRollback-parent", () -> rtx.noRollbackForExceptionExceptSub(() -> {
                TxScenarios.audit(c, "checked-commits");
                throw new CheckedProblem("parent");
            }));
            c.step("tie-same-checked", () -> rtx.tieSameChecked(() -> {
                TxScenarios.audit(c, "tie-checked");
                throw new CheckedProblem("tie");
            }));
            c.step("tie-same-runtime", () -> rtx.tieSameRuntime(() -> {
                TxScenarios.audit(c, "tie-runtime");
                throw new AppRuntimeProblem("tie");
            }));
            c.step("pattern-sub", () -> rtx.patternRollbackExceptSub(() -> {
                TxScenarios.audit(c, "pat-sub");
                throw new SubCheckedProblem("pat-sub");
            }));
            c.step("pattern-parent", () -> rtx.patternRollbackExceptSub(() -> {
                TxScenarios.audit(c, "pat-parent");
                throw new CheckedProblem("pat-parent");
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("tx/review-template-checked-exception", c -> {
            TransactionTemplate tt = new TransactionTemplate(c.tm);
            c.step("execute-checked", () -> tt.execute(status -> {
                TxScenarios.audit(c, "tt-checked");
                throw sneakyThrow(new CheckedProblem("sneaky-checked"));
            }));
            c.run("execute-without-result-checked", () -> tt.executeWithoutResult(status -> {
                TxScenarios.audit(c, "tt-void-checked");
                throw sneakyThrow(new CheckedProblem("sneaky-void"));
            }));
            c.step("execute-error", () -> tt.execute(status -> {
                TxScenarios.audit(c, "tt-error");
                throw new AppError("tt-err");
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("tx/review-sync-writes-after-commit-and-completion", c -> {
            // (a) Write in afterCommit and afterCompletion(COMMITTED), checking peer visibility at each stage.
            c.step("after-commit-and-completion", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "tx-main");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void afterCommit() {
                        c.peer("peer-before-ac-write", TxScenarios.WHATS);
                        TxScenarios.audit(c, "in-after-commit");
                        c.peer("peer-after-ac-write", TxScenarios.WHATS);
                    }

                    @Override
                    public void afterCompletion(int status) {
                        TxScenarios.audit(c, "in-after-completion-" + status);
                    }
                });
                return "ok";
            }));
            c.peer("peer-after-a", TxScenarios.WHATS);

            // (b) Write in afterCompletion(ROLLED_BACK) after runtime rollback.
            c.step("after-completion-on-rollback", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "tx-rb-main");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void afterCompletion(int status) {
                        TxScenarios.audit(c, "in-after-completion-rb-" + status);
                    }
                });
                throw new AppRuntimeProblem("rb");
            }));
            c.peer("peer-after-b", TxScenarios.WHATS);

            // (c) beforeCommit calls setRollbackOnly() on current status!
            c.step("before-commit-sets-rollback-only", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "tx-bc-rbo");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void beforeCommit(boolean readOnly) {
                        TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                    }
                });
                return "ok";
            }));
            c.peer("peer-after-c", TxScenarios.WHATS);
        });

        s.put("tx/review-pool-state-restoration", c -> {
            // (a) Serializable + readOnly tx, then reuse connection in plain query and read-write tx.
            c.step("ser-ro", () -> rtx.serializableReadOnly(() ->
                    c.jdbc.queryForObject("SHOW transaction_isolation", String.class) + "/"
                            + c.jdbc.queryForObject("SHOW transaction_read_only", String.class)));
            c.step("after-ser-ro-plain", () ->
                    c.jdbc.queryForObject("SHOW transaction_isolation", String.class) + "/"
                            + c.jdbc.queryForObject("SHOW transaction_read_only", String.class));
            c.step("after-ser-ro-rw-tx", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "rw-after-ser-ro");
                return c.jdbc.queryForObject("SHOW transaction_isolation", String.class) + "/"
                        + c.jdbc.queryForObject("SHOW transaction_read_only", String.class);
            }));

            // (b) Raw Connection dirty state: autoCommit=false, readOnly=true, isolation=SERIALIZABLE, closed dirty.
            c.step("raw-dirty-close", () -> {
                try (Connection con = c.dataSource.getConnection()) {
                    con.setAutoCommit(false);
                    con.setReadOnly(true);
                    con.setTransactionIsolation(Connection.TRANSACTION_SERIALIZABLE);
                    try (Statement st = con.createStatement(); ResultSet rs = st.executeQuery("SELECT 1")) {
                        rs.next();
                        return rs.getInt(1);
                    }
                }
            });
            c.step("after-raw-dirty", () -> {
                try (Connection con = c.dataSource.getConnection()) {
                    return con.getAutoCommit() + "/" + con.isReadOnly() + "/" + con.getTransactionIsolation();
                }
            });

            // (c) Raw Connection with failed SQL in manual commit closed without explicit rollback.
            c.step("raw-failed-sql-close", () -> {
                try (Connection con = c.dataSource.getConnection()) {
                    con.setAutoCommit(false);
                    try (Statement st = con.createStatement()) {
                        st.executeUpdate("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
                    } catch (SQLException expected) {
                        return expected.getSQLState();
                    }
                }
                return "no-error";
            });
            c.step("usable-after-failed-close", () -> TxScenarios.audit(c, "after-failed-close"));
        });

        s.put("tx/review-two-threads-interleaving", c -> {
            // Pool of size 1: Thread A holds tx, Thread B times out, Thread A commits, Thread B succeeds.
            try (HikariDataSource ds1 = newPool(url, user, pass, 1, 500, "rev-pool-1")) {
                JdbcTemplate jt1 = new JdbcTemplate(ds1);
                JdbcTransactionManager tm1 = new JdbcTransactionManager(ds1);
                TransactionTemplate tt1 = new TransactionTemplate(tm1);
                CountDownLatch aInTx = new CountDownLatch(1);
                CountDownLatch bDone = new CountDownLatch(1);
                AtomicReference<Object> bRes = new AtomicReference<>();

                Thread tB = new Thread(() -> {
                    try {
                        aInTx.await(5, TimeUnit.SECONDS);
                        bRes.set(tt1.execute(st -> jt1.update("INSERT INTO audit (what) VALUES (?)", "p1-b-fail")));
                    } catch (Throwable t) {
                        bRes.set(t);
                    } finally {
                        bDone.countDown();
                    }
                });
                tB.start();

                c.step("pool1-threadA", () -> tt1.execute(st -> {
                    jt1.update("INSERT INTO audit (what) VALUES (?)", "p1-a");
                    aInTx.countDown();
                    try {
                        bDone.await(5, TimeUnit.SECONDS);
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                    }
                    return "a-committed";
                }));
                tB.join(5000);
                c.step("pool1-threadB-contended", () -> {
                    Object r = bRes.get();
                    if (r instanceof Throwable t) {
                        throw t;
                    }
                    return r;
                });
                c.step("pool1-threadB-after", () -> tt1.execute(st ->
                        jt1.update("INSERT INTO audit (what) VALUES (?)", "p1-b-ok")));
            }
            c.peer("peer-after-pool1", TxScenarios.WHATS);

            // Pool of size 2: Thread A and Thread B interleave concurrently; B commits, A rolls back.
            try (HikariDataSource ds2 = newPool(url, user, pass, 2, 2000, "rev-pool-2")) {
                JdbcTemplate jt2 = new JdbcTemplate(ds2);
                JdbcTransactionManager tm2 = new JdbcTransactionManager(ds2);
                TransactionTemplate tt2 = new TransactionTemplate(tm2);
                CountDownLatch aWrote = new CountDownLatch(1);
                CountDownLatch bCommitted = new CountDownLatch(1);
                AtomicReference<List<String>> bSaw = new AtomicReference<>();
                AtomicReference<Throwable> bErr = new AtomicReference<>();

                Thread tB = new Thread(() -> {
                    try {
                        aWrote.await(5, TimeUnit.SECONDS);
                        tt2.executeWithoutResult(st -> {
                            jt2.update("INSERT INTO audit (what) VALUES (?)", "p2-b");
                            bSaw.set(jt2.queryForList("SELECT what FROM audit WHERE what LIKE 'p2-%' ORDER BY id", String.class));
                        });
                    } catch (Throwable t) {
                        bErr.set(t);
                    } finally {
                        bCommitted.countDown();
                    }
                });
                tB.start();

                c.step("pool2-threadA", () -> tt2.execute(st -> {
                    jt2.update("INSERT INTO audit (what) VALUES (?)", "p2-a");
                    aWrote.countDown();
                    try {
                        bCommitted.await(5, TimeUnit.SECONDS);
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                    }
                    List<String> aSaw = jt2.queryForList("SELECT what FROM audit WHERE what LIKE 'p2-%' ORDER BY id", String.class);
                    st.setRollbackOnly();
                    return aSaw;
                }));
                tB.join(5000);
                if (bErr.get() != null) {
                    c.note("pool2-b-err", bErr.get().toString());
                } else {
                    c.note("pool2-b-saw", bSaw.get());
                }
            }
            c.peer("peer-after-pool2", TxScenarios.WHATS);
        });

        s.put("tx/review-timeout-between-statements", c -> {
            // (a) Timeout caught inside the same tx -> holder was marked rollback-only -> UnexpectedRollbackException on return?
            c.step("timeout-caught-in-same-tx", () -> c.tx.timeoutOneSecond(() -> {
                TxScenarios.audit(c, "to-1");
                Thread.sleep(1250);
                c.step("second-stmt-expired", () -> TxScenarios.audit(c, "to-2"));
                return "returned-normally";
            }));
            c.peer("peer-a", TxScenarios.WHATS);

            // (b) TransactionTemplate with timeout=1
            TransactionTemplate tt = new TransactionTemplate(c.tm);
            tt.setTimeout(1);
            c.step("template-timeout", () -> tt.execute(st -> {
                TxScenarios.audit(c, "tt-to-1");
                try {
                    Thread.sleep(1250);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
                return c.jdbc.queryForObject(TxScenarios.COUNT, Integer.class);
            }));

            // (c) DefaultTransactionDefinition with timeout=0
            DefaultTransactionDefinition zeroDef = new DefaultTransactionDefinition();
            zeroDef.setTimeout(0);
            c.step("timeout-zero", () -> {
                TransactionStatus st = c.tm.getTransaction(zeroDef);
                try {
                    int n = TxScenarios.audit(c, "to-zero");
                    c.tm.commit(st);
                    return n;
                } catch (Throwable t) {
                    if (!st.isCompleted()) {
                        c.tm.rollback(st);
                    }
                    throw t;
                }
            });
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("tx/review-commit-exception", c -> {
            // (a) Plain DataSourceTransactionManager (no exception translation on commit) -> TransactionSystemException
            DataSourceTransactionManager plainTm = new DataSourceTransactionManager(c.dataSource);
            TransactionTemplate plainTt = new TransactionTemplate(plainTm);
            c.step("plain-tm-commit-fail", () -> plainTt.execute(st ->
                    c.jdbc.update("INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", 10, 999)));

            // (b) JdbcTransactionManager with rollbackOnCommitFailure=true vs false
            JdbcTransactionManager rbTm = new JdbcTransactionManager(c.dataSource);
            rbTm.setRollbackOnCommitFailure(true);
            TransactionTemplate rbTt = new TransactionTemplate(rbTm);
            List<String> logTrue = new ArrayList<>();
            c.step("rollback-on-commit-failure-true", () -> rbTt.execute(st -> {
                TransactionSynchronizationManager.registerSynchronization(TxScenarios.sync(logTrue, "s", 0));
                return c.jdbc.update("INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", 11, 999);
            }));
            c.note("log-true", logTrue);

            // (c) Plain DataSourceTransactionManager with rollbackOnCommitFailure=true
            DataSourceTransactionManager plainRbTm = new DataSourceTransactionManager(c.dataSource);
            plainRbTm.setRollbackOnCommitFailure(true);
            TransactionTemplate plainRbTt = new TransactionTemplate(plainRbTm);
            List<String> logPlainRb = new ArrayList<>();
            c.step("plain-tm-rollback-on-commit-failure-true", () -> plainRbTt.execute(st -> {
                TransactionSynchronizationManager.registerSynchronization(TxScenarios.sync(logPlainRb, "p", 0));
                return c.jdbc.update("INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", 12, 999);
            }));
            c.note("log-plain-rb", logPlainRb);
        });

        s.put("tx/review-savepoint-release-order", c -> {
            // (a) Three levels of NESTED, all commit.
            c.step("three-nested-commit", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "l0");
                c.tx.nested(() -> {
                    TxScenarios.audit(c, "l1");
                    c.tx.nested(() -> {
                        TxScenarios.audit(c, "l2");
                        c.tx.nested(() -> TxScenarios.audit(c, "l3"));
                        return null;
                    });
                    return null;
                });
                return "ok";
            }));

            // (b) Middle nested fails, outer nested continues with another nested.
            c.step("middle-fails-sibling-commits", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "m0");
                c.tx.nested(() -> {
                    TxScenarios.audit(c, "m1");
                    c.step("m2-fails", () -> c.tx.nested(() -> {
                        TxScenarios.audit(c, "m2");
                        throw new AppRuntimeProblem("m2");
                    }));
                    c.tx.nested(() -> TxScenarios.audit(c, "m3"));
                    return null;
                });
                return "ok";
            }));

            // (c) Manual savepoints: rollback to sp1 destroys sp2; releasing sp2 afterwards fails silently (logged) or throws?
            c.step("manual-rollback-outer-sp", () -> c.tx.required(() -> {
                TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
                TxScenarios.audit(c, "sp0");
                Object sp1 = st.createSavepoint();
                TxScenarios.audit(c, "sp1");
                Object sp2 = st.createSavepoint();
                TxScenarios.audit(c, "sp2");
                st.rollbackToSavepoint(sp1);
                c.run("release-sp2-after-sp1-rb", () -> st.releaseSavepoint(sp2));
                c.run("release-sp1", () -> st.releaseSavepoint(sp1));
                TxScenarios.audit(c, "sp3");
                return "done";
            }));

            // (d) Creating NESTED when transaction is already rollback-only!
            c.step("nested-when-rollback-only", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "rbo-0");
                TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                c.step("nested-call", () -> c.tx.nested(() -> TxScenarios.audit(c, "rbo-1")));
                return "done";
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("tx/review-sync-ordering-and-edge", c -> {
            List<String> log = new ArrayList<>();
            c.step("dedup-and-unmodifiable", () -> c.tx.required(() -> {
                TransactionSynchronization s1 = TxScenarios.sync(log, "dup", 10);
                TransactionSynchronizationManager.registerSynchronization(s1);
                TransactionSynchronizationManager.registerSynchronization(s1);
                TransactionSynchronizationManager.registerSynchronization(TxScenarios.sync(log, "early", 1));
                List<TransactionSynchronization> list = TransactionSynchronizationManager.getSynchronizations();
                c.note("sync-count", list.size());
                c.run("mutate-syncs", () -> list.clear());
                TransactionAspectSupport.currentTransactionStatus().flush();
                return "ok";
            }));
            c.note("log-1", new ArrayList<>(log));
            log.clear();

            // NOT_SUPPORTED inside REQUIRED with multiple ordered syncs: check suspend/resume order.
            c.step("suspend-resume-order", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(TxScenarios.sync(log, "b", 20));
                TransactionSynchronizationManager.registerSynchronization(TxScenarios.sync(log, "a", 5));
                c.tx.notSupported(() -> {
                    log.add("in-not-supported");
                    return null;
                });
                return "ok";
            }));
            c.note("log-2", new ArrayList<>(log));
        });

        s.put("tx/review-default-timeout-manager", c -> {
            JdbcTransactionManager tm = new JdbcTransactionManager(c.dataSource);
            tm.setDefaultTimeout(1);
            TransactionTemplate ttDefault = new TransactionTemplate(tm);
            c.step("default-timeout-expires", () -> ttDefault.execute(st -> {
                TxScenarios.audit(c, "dt-1");
                try {
                    Thread.sleep(1250);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
                return c.jdbc.queryForObject(TxScenarios.COUNT, Integer.class);
            }));

            TransactionTemplate ttOverride = new TransactionTemplate(tm);
            ttOverride.setTimeout(5);
            c.step("explicit-timeout-overrides-default", () -> ttOverride.execute(st -> {
                TxScenarios.audit(c, "dt-2");
                try {
                    Thread.sleep(1150);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
                return c.jdbc.queryForObject(TxScenarios.COUNT, Integer.class);
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        // ============================================================
        // JDBC SCENARIOS (18)
        // ============================================================

        s.put("jdbc/review-null-args-every-type", c -> {
            Map<String, Integer> types = new LinkedHashMap<>();
            types.put("BIT", Types.BIT);
            types.put("TINYINT", Types.TINYINT);
            types.put("SMALLINT", Types.SMALLINT);
            types.put("INTEGER", Types.INTEGER);
            types.put("BIGINT", Types.BIGINT);
            types.put("FLOAT", Types.FLOAT);
            types.put("REAL", Types.REAL);
            types.put("DOUBLE", Types.DOUBLE);
            types.put("NUMERIC", Types.NUMERIC);
            types.put("DECIMAL", Types.DECIMAL);
            types.put("CHAR", Types.CHAR);
            types.put("VARCHAR", Types.VARCHAR);
            types.put("LONGVARCHAR", Types.LONGVARCHAR);
            types.put("NVARCHAR", Types.NVARCHAR);
            types.put("NCHAR", Types.NCHAR);
            types.put("LONGNVARCHAR", Types.LONGNVARCHAR);
            types.put("DATE", Types.DATE);
            types.put("TIME", Types.TIME);
            types.put("TIMESTAMP", Types.TIMESTAMP);
            types.put("TIME_WITH_TIMEZONE", Types.TIME_WITH_TIMEZONE);
            types.put("TIMESTAMP_WITH_TIMEZONE", Types.TIMESTAMP_WITH_TIMEZONE);
            types.put("BINARY", Types.BINARY);
            types.put("VARBINARY", Types.VARBINARY);
            types.put("LONGVARBINARY", Types.LONGVARBINARY);
            types.put("NULL", Types.NULL);
            types.put("OTHER", Types.OTHER);
            types.put("BOOLEAN", Types.BOOLEAN);
            types.put("CLOB", Types.CLOB);
            types.put("NCLOB", Types.NCLOB);
            types.put("BLOB", Types.BLOB);
            types.put("ARRAY", Types.ARRAY);
            types.put("SQLXML", Types.SQLXML);
            for (Map.Entry<String, Integer> e : types.entrySet()) {
                c.step("null-" + e.getKey(), () -> c.jdbc.queryForObject(
                        TypeScenarios.PROBE, String.class, new SqlParameterValue(e.getValue(), null)));
            }
            c.step("update-typed-nulls", () -> c.jdbc.update(
                    "UPDATE typed SET c_bool = ?, c_int4 = ?, c_numeric = ?, c_varchar = ?, c_date = ?, c_ts = ?, c_bytea = ? WHERE id = 1",
                    new Object[] {null, null, null, null, null, null, null},
                    new int[] {Types.BOOLEAN, Types.INTEGER, Types.NUMERIC, Types.VARCHAR, Types.DATE, Types.TIMESTAMP, Types.VARBINARY}));
        });

        s.put("jdbc/review-sql-parameter-value-scale", c -> {
            c.step("numeric-scale-2", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.NUMERIC, 2, new BigDecimal("1.23456"))));
            c.step("decimal-scale-2", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.DECIMAL, 2, new BigDecimal("1.23456"))));
            c.step("nvarchar-val", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.NVARCHAR, "nv")));
            c.step("nchar-val", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.NCHAR, "nc")));
            c.step("clob-val", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.CLOB, "clobtext")));
            c.step("nclob-val", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.NCLOB, "nclobtext")));
            c.step("timetz-offsettime", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.TIME_WITH_TIMEZONE, OffsetTime.parse("13:45:10+02:00"))));
            c.step("binary-bytes", () -> c.jdbc.queryForObject(
                    TypeScenarios.PROBE, String.class,
                    new SqlParameterValue(Types.BINARY, new byte[] {1, 2, 3})));
        });

        s.put("jdbc/review-named-in-lists", c -> {
            c.step("empty-list", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", List.of()), Integer.class));
            c.step("single-list", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", List.of(2)), Integer.class));
            c.step("many-list", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", List.of(1, 2, 3, 99)), Integer.class));
            Set<Integer> set = new LinkedHashSet<>(List.of(3, 1));
            c.step("set-in-list", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", set), Integer.class));
            c.step("nested-tuples", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
                    Map.of("pairs", List.of(new Object[] {1, "alice"}, new Object[] {3, "carol"})), Integer.class));
            c.step("nested-tuples-with-null", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE (id, note) IN (:pairs) ORDER BY id",
                    Map.of("pairs", List.of(new Object[] {1, null}, new Object[] {2, "second"})), Integer.class));
            c.step("typed-in-list-param-source", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    new MapSqlParameterSource().addValue("ids", List.of("1", "3"), Types.INTEGER), Integer.class));
            c.step("typed-in-list-sql-param-value", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", new SqlParameterValue(Types.INTEGER, List.of("1", "2"))), Integer.class));
        });

        s.put("jdbc/review-named-and-positional-parsing", c -> {
            Map<String, Object> p = new LinkedHashMap<>();
            p.put("id", 1);
            p.put("k", "k");
            p.put("txt", "hi");
            c.step("quotes-and-escapes", () -> c.named.queryForObject(
                    "SELECT 'it''s :id' || ' ' || E'esc\\' :k' || ' ' || :txt", p, String.class));
            c.step("nested-block-comment", () -> c.named.queryForObject(
                    "SELECT /* outer /* :id */ :k */ :txt", p, String.class));
            c.step("dollar-quote-plain", () -> c.named.queryForObject(
                    "SELECT $$:id$$ || :txt", p, String.class));
            c.step("cast-and-type-mod", () -> c.named.queryForObject(
                    "SELECT (:id::integer + 1)::varchar(10) || :txt", p, String.class));
            c.step("escaped-colon-and-param", () -> c.named.queryForObject(
                    "SELECT '\\:id' || :txt", p, String.class));
            // PostgreSQL JSONB operators with JdbcTemplate positional ?
            c.step("pos-jsonb-exists", () -> c.jdbc.queryForObject(
                    "SELECT c_jsonb ?? 'k' FROM typed WHERE id = ?", Boolean.class, 1));
            c.step("pos-jsonb-exists-param", () -> c.jdbc.queryForObject(
                    "SELECT c_jsonb ?? ? FROM typed WHERE id = ?", Boolean.class, "k", 1));
            c.step("pos-jsonb-exists-any", () -> c.jdbc.queryForObject(
                    "SELECT c_jsonb ??| array['k', 'z'] FROM typed WHERE id = ?", Boolean.class, 1));
            c.step("pos-jsonb-exists-all", () -> c.jdbc.queryForObject(
                    "SELECT c_jsonb ??& array['k'] FROM typed WHERE id = ?", Boolean.class, 1));
            // PostgreSQL JSONB operators with NamedParameterJdbcTemplate
            c.step("named-jsonb-qq", () -> c.named.queryForObject(
                    "SELECT c_jsonb ?? :k FROM typed WHERE id = :id", p, Boolean.class));
            c.step("named-jsonb-qq-pipe", () -> c.named.queryForObject(
                    "SELECT c_jsonb ??| array[:k, 'z'] FROM typed WHERE id = :id", p, Boolean.class));
            c.step("named-jsonb-q-pipe", () -> c.named.queryForObject(
                    "SELECT c_jsonb ?| array[:k, 'z'] FROM typed WHERE id = :id", p, Boolean.class));
            c.step("named-jsonb-q-amp", () -> c.named.queryForObject(
                    "SELECT c_jsonb ?& array[:k] FROM typed WHERE id = :id", p, Boolean.class));
        });

        s.put("jdbc/review-query-for-object-null-primitives", c -> {
            c.step("null-int-prim", () -> c.jdbc.queryForObject("SELECT NULL::integer", int.class));
            c.step("null-long-prim", () -> c.jdbc.queryForObject("SELECT NULL::bigint", long.class));
            c.step("null-bool-prim", () -> c.jdbc.queryForObject("SELECT NULL::boolean", boolean.class));
            c.step("null-double-prim", () -> c.jdbc.queryForObject("SELECT NULL::double precision", double.class));
            c.step("null-short-prim", () -> c.jdbc.queryForObject("SELECT NULL::smallint", short.class));
            c.step("null-byte-prim", () -> c.jdbc.queryForObject("SELECT NULL::smallint", byte.class));
            c.step("null-float-prim", () -> c.jdbc.queryForObject("SELECT NULL::real", float.class));
            c.step("nonnull-int-prim", () -> c.jdbc.queryForObject("SELECT 42", int.class));
            c.step("nonnull-bool-prim", () -> c.jdbc.queryForObject("SELECT true", boolean.class));
            c.step("null-Integer-wrap", () -> c.jdbc.queryForObject("SELECT NULL::integer", Integer.class));
            c.step("null-Long-wrap", () -> c.jdbc.queryForObject("SELECT NULL::bigint", Long.class));
            c.step("null-Boolean-wrap", () -> c.jdbc.queryForObject("SELECT NULL::boolean", Boolean.class));
            c.step("null-BigDecimal-wrap", () -> c.jdbc.queryForObject("SELECT NULL::numeric", BigDecimal.class));
            c.step("client-null-int-single", () -> c.client.sql("SELECT NULL::integer").query(int.class).single());
            c.step("client-null-int-optional", () -> c.client.sql("SELECT NULL::integer").query(int.class).optional());
            c.step("client-null-Integer-single", () -> c.client.sql("SELECT NULL::integer").query(Integer.class).single());
            c.step("client-null-Integer-optional", () -> c.client.sql("SELECT NULL::integer").query(Integer.class).optional());
        });

        s.put("jdbc/review-bigdecimal-scale", c -> {
            c.run("ddl", () -> c.jdbc.execute(
                    "CREATE TABLE scratch (id int PRIMARY KEY, n_free numeric, n_s2 numeric(12,2), n_s6 numeric(20,6))"));
            BigDecimal[] vals = {
                    new BigDecimal("1"),
                    new BigDecimal("1.0"),
                    new BigDecimal("1.00"),
                    new BigDecimal("1.2300"),
                    new BigDecimal("0"),
                    new BigDecimal("0.00"),
                    new BigDecimal("1E+3"),
                    new BigDecimal("123456789012345678901234567890.1234567890"),
            };
            for (int i = 0; i < vals.length; i++) {
                BigDecimal v = vals[i];
                int id = i + 1;
                if (id < 8) {
                    c.step("ins-" + id, () -> c.jdbc.update(
                            "INSERT INTO scratch VALUES (?, ?, ?, ?)", id, v, v, v));
                } else {
                    c.step("ins-" + id, () -> c.jdbc.update(
                            "INSERT INTO scratch VALUES (?, ?, NULL, NULL)", id, v));
                }
            }
            c.step("read-all", () -> c.jdbc.query("SELECT * FROM scratch ORDER BY id", (rs, n) -> {
                BigDecimal a = rs.getBigDecimal("n_free");
                BigDecimal b = rs.getBigDecimal("n_s2");
                BigDecimal d = rs.getBigDecimal("n_s6");
                return rs.getInt("id") + ":"
                        + (a == null ? "null" : a.toString() + "(s=" + a.scale() + ")") + "|"
                        + (b == null ? "null" : b.toString() + "(s=" + b.scale() + ")") + "|"
                        + (d == null ? "null" : d.toString() + "(s=" + d.scale() + ")");
            }));
            c.step("for-map-row4", () -> c.jdbc.queryForMap("SELECT * FROM scratch WHERE id = 4"));
            c.run("drop", () -> c.jdbc.execute("DROP TABLE scratch"));
        });

        s.put("jdbc/review-timestamps-dst-epoch-future", c -> {
            // America/New_York DST:
            // Spring forward: 2024-03-10 02:00 -> 03:00 (02:30 does not exist)
            // Fall back:      2024-11-03 02:00 -> 01:00 (01:30 occurs twice: -04 and -05)
            c.step("ins-spring-before", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    10, LocalDateTime.of(2024, 3, 10, 1, 30, 0),
                    OffsetDateTime.of(2024, 3, 10, 1, 30, 0, 0, ZoneOffset.ofHours(-5))));
            c.step("ins-spring-gap", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    11, LocalDateTime.of(2024, 3, 10, 2, 30, 0),
                    OffsetDateTime.of(2024, 3, 10, 3, 30, 0, 0, ZoneOffset.ofHours(-4))));
            c.step("ins-fall-edt", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    12, Timestamp.from(Instant.parse("2024-11-03T05:30:00Z")), // 01:30 EDT (-04)
                    OffsetDateTime.of(2024, 11, 3, 1, 30, 0, 0, ZoneOffset.ofHours(-4))));
            c.step("ins-fall-est", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    13, Timestamp.from(Instant.parse("2024-11-03T06:30:00Z")), // 01:30 EST (-05)
                    OffsetDateTime.of(2024, 11, 3, 1, 30, 0, 0, ZoneOffset.ofHours(-5))));
            c.step("ins-epoch", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    14, Timestamp.from(Instant.EPOCH), OffsetDateTime.of(1970, 1, 1, 0, 0, 0, 0, ZoneOffset.UTC)));
            c.step("ins-pre-epoch", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    15, Timestamp.from(Instant.parse("1969-12-31T23:59:59.500Z")),
                    OffsetDateTime.parse("1969-12-31T23:59:59.500Z")));
            c.step("ins-future-2500", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    16, LocalDateTime.of(2500, 6, 15, 12, 0, 0),
                    OffsetDateTime.of(2500, 6, 15, 12, 0, 0, 0, ZoneOffset.UTC)));
            c.step("ins-future-9999", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_ts, c_tstz) VALUES (?, ?, ?)",
                    17, LocalDateTime.of(9999, 12, 31, 23, 59, 59, 999999000),
                    OffsetDateTime.of(9999, 12, 31, 23, 59, 59, 999999000, ZoneOffset.UTC)));

            for (int id = 10; id <= 17; id++) {
                int rowId = id;
                c.step("read-" + rowId, () -> c.jdbc.queryForObject(
                        "SELECT c_ts, c_tstz FROM typed WHERE id = ?",
                        (rs, n) -> Arrays.asList(
                                rs.getString(1),
                                rs.getTimestamp(1),
                                rs.getObject(1, LocalDateTime.class),
                                rs.getString(2),
                                rs.getTimestamp(2),
                                rs.getObject(2, OffsetDateTime.class)),
                        rowId));
                c.step("instant-" + rowId, () -> c.jdbc.queryForObject(
                        "SELECT c_tstz FROM typed WHERE id = ?", Instant.class, rowId));
            }
        });

        s.put("jdbc/review-localdate-pre1582", c -> {
            LocalDate[] dates = {
                    LocalDate.of(1582, 10, 15),
                    LocalDate.of(1582, 10, 4),
                    LocalDate.of(1500, 2, 28),
                    LocalDate.of(1000, 1, 1),
                    LocalDate.of(1, 1, 1),
                    LocalDate.of(-44, 3, 15),
            };
            for (int i = 0; i < dates.length; i++) {
                int id = 20 + i;
                LocalDate d = dates[i];
                c.step("ins-ld-" + id, () -> c.jdbc.update(
                        "INSERT INTO typed (id, c_date) VALUES (?, ?)", id, d));
                c.step("read-ld-" + id, () -> c.jdbc.queryForObject(
                        "SELECT c_date FROM typed WHERE id = ?",
                        (rs, n) -> Arrays.asList(
                                rs.getString(1),
                                rs.getDate(1),
                                rs.getObject(1, LocalDate.class)),
                        id));
                c.step("qfo-ld-" + id, () -> c.jdbc.queryForObject(
                        "SELECT c_date FROM typed WHERE id = ?", LocalDate.class, id));
            }
            c.step("ins-sqldate-1500", () -> c.jdbc.update(
                    "INSERT INTO typed (id, c_date) VALUES (?, ?)", 30, java.sql.Date.valueOf("1500-02-28")));
            c.step("read-sqldate-1500", () -> c.jdbc.queryForObject(
                    "SELECT c_date FROM typed WHERE id = 30",
                    (rs, n) -> Arrays.asList(rs.getString(1), rs.getDate(1), rs.getObject(1, LocalDate.class))));
        });

        s.put("jdbc/review-bytea-and-strings", c -> {
            byte[] allBytes = new byte[256];
            for (int i = 0; i < 256; i++) {
                allBytes[i] = (byte) i;
            }
            c.step("ins-empty-bytea", () -> c.jdbc.update("INSERT INTO typed (id, c_bytea) VALUES (?, ?)", 40, new byte[0]));
            c.step("ins-all256-bytea", () -> c.jdbc.update("INSERT INTO typed (id, c_bytea) VALUES (?, ?)", 41, allBytes));
            c.step("read-empty-bytea", () -> c.jdbc.queryForObject("SELECT c_bytea FROM typed WHERE id = 40", byte[].class));
            c.step("read-all256-bytea", () -> c.jdbc.queryForObject("SELECT c_bytea FROM typed WHERE id = 41", byte[].class));

            // Strings: NUL-adjacent, embedded NUL, quotes/backslashes, combining, non-BMP
            String nulAdj = "\u0001\u0002\u007f";
            String quotes = "a'b''c\\d\\n";
            String nonBmp = "hi 😀🎉 𠀀 e\u0301";
            c.step("ins-nul-adj", () -> c.jdbc.update("INSERT INTO typed (id, c_text) VALUES (?, ?)", 42, nulAdj));
            c.step("ins-quotes", () -> c.jdbc.update("INSERT INTO typed (id, c_text) VALUES (?, ?)", 43, quotes));
            c.step("ins-nonbmp", () -> c.jdbc.update("INSERT INTO typed (id, c_text) VALUES (?, ?)", 44, nonBmp));
            c.step("ins-embedded-nul", () -> c.jdbc.update("INSERT INTO typed (id, c_text) VALUES (?, ?)", 45, "a\u0000b"));
            c.step("read-strings", () -> c.jdbc.queryForList(
                    "SELECT c_text FROM typed WHERE id IN (42, 43, 44) ORDER BY id", String.class));
            c.step("nonbmp-literal-and-param", () -> c.jdbc.queryForObject(
                    "SELECT '😀' || ?", String.class, "𠀀"));
            c.step("nonbmp-as-character", () -> c.jdbc.queryForObject(
                    "SELECT '😀'::text", Character.class));
        });

        s.put("jdbc/review-generated-keys-multi", c -> {
            KeyHolder kh1 = new GeneratedKeyHolder();
            c.step("multi-row-all-cols", () -> c.jdbc.update(con -> con.prepareStatement(
                    "INSERT INTO entry (account_id, amount, memo) VALUES (1, 1.00, 'a'), (2, 2.00, 'b'), (3, 3.00, 'c')",
                    Statement.RETURN_GENERATED_KEYS), kh1));
            c.step("kh1-key-list", () -> kh1.getKeyList());
            c.step("kh1-get-key", () -> kh1.getKey());
            c.step("kh1-get-keys", () -> kh1.getKeys());

            KeyHolder kh2 = new GeneratedKeyHolder();
            c.step("multi-row-named-cols", () -> c.jdbc.update(con -> con.prepareStatement(
                    "INSERT INTO entry (account_id, amount, memo) VALUES (1, 4.00, 'x'), (2, 5.00, 'y')",
                    new String[] {"id", "memo", "created_at"}), kh2));
            c.step("kh2-key-list", () -> kh2.getKeyList());

            KeyHolder kh3 = new GeneratedKeyHolder();
            c.step("named-multi-row-cols", () -> c.named.update(
                    "INSERT INTO entry (account_id, amount, memo) VALUES (:a1, :amt1, :m1), (:a2, :amt2, :m2)",
                    new MapSqlParameterSource("a1", 1).addValue("amt1", new BigDecimal("6.00")).addValue("m1", "n1")
                            .addValue("a2", 2).addValue("amt2", new BigDecimal("7.00")).addValue("m2", "n2"),
                    kh3, new String[] {"id", "memo"}));
            c.step("kh3-key-list", () -> kh3.getKeyList());

            KeyHolder kh4 = new GeneratedKeyHolder();
            c.step("client-multi-row-cols", () -> c.client
                    .sql("INSERT INTO entry (account_id, amount, memo) VALUES (?, ?, ?), (?, ?, ?)")
                    .params(1, new BigDecimal("8.00"), "c1", 2, new BigDecimal("9.00"), "c2")
                    .update(kh4, "id", "memo"));
            c.step("kh4-key-list", () -> kh4.getKeyList());

            KeyHolder kh5 = new GeneratedKeyHolder();
            c.step("explicit-returning-with-keys", () -> c.jdbc.update(con -> con.prepareStatement(
                    "INSERT INTO audit (what) VALUES ('r1') RETURNING id",
                    Statement.RETURN_GENERATED_KEYS), kh5));
            c.step("kh5-key-list", () -> kh5.getKeyList());
        });

        s.put("jdbc/review-batch-failure-tx-and-autocommit", c -> {
            List<Object[]> five = List.of(
                    new Object[] {101, "o'reilly", new BigDecimal("1.00"), null},
                    new Object[] {102, "b102", new BigDecimal("2.00"), "ok"},
                    new Object[] {1, "dup-3rd", new BigDecimal("3.00"), "boom"},
                    new Object[] {104, "b104", new BigDecimal("4.00"), "after"},
                    new Object[] {105, "b105", new BigDecimal("5.00"), "after2"}
            );
            String ins = "INSERT INTO account (id, owner, balance, note) VALUES (?, ?, ?, ?)";
            c.step("autocommit-3rd-fails", () -> c.jdbc.batchUpdate(ins, five));
            c.step("ids-after-autocommit", () -> c.jdbc.queryForList(
                    "SELECT id FROM account WHERE id >= 100 ORDER BY id", Integer.class));

            c.step("in-tx-3rd-fails-uncaught", () -> c.tx.required(() -> {
                c.jdbc.update(ins, 100, "pre-tx", BigDecimal.ONE, "pre");
                return c.jdbc.batchUpdate(ins, five);
            }));
            c.step("ids-after-tx", () -> c.jdbc.queryForList(
                    "SELECT id FROM account WHERE id >= 100 ORDER BY id", Integer.class));

            // NamedParameterJdbcTemplate batchUpdate 3rd fails
            SqlParameterSource[] namedFive = new SqlParameterSource[] {
                    new MapSqlParameterSource("id", 111).addValue("o", "n1").addValue("b", BigDecimal.ONE),
                    new MapSqlParameterSource("id", 112).addValue("o", "n2").addValue("b", BigDecimal.ONE),
                    new MapSqlParameterSource("id", 1).addValue("o", "n3").addValue("b", BigDecimal.ONE),
                    new MapSqlParameterSource("id", 114).addValue("o", "n4").addValue("b", BigDecimal.ONE),
                    new MapSqlParameterSource("id", 115).addValue("o", "n5").addValue("b", BigDecimal.ONE),
            };
            c.step("named-3rd-fails", () -> c.named.batchUpdate(
                    "INSERT INTO account (id, owner, balance) VALUES (:id, :o, :b)", namedFive));

            // Parameterized batchUpdate with batchSize=2: 1st batch (2 rows) commits in autocommit, 2nd batch fails on 3rd row!
            c.step("param-batch-size2-autocommit", () -> c.jdbc.batchUpdate(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)",
                    List.of(121, 122, 1, 124, 125), 2,
                    (ps, id) -> {
                        ps.setInt(1, id);
                        ps.setString(2, "p" + id);
                        ps.setBigDecimal(3, BigDecimal.ONE);
                    }));
            c.step("ids-after-batch-size2-autocommit", () -> c.jdbc.queryForList(
                    "SELECT id FROM account WHERE id >= 120 ORDER BY id", Integer.class));

            // Same inside tx -> all rolled back!
            c.step("param-batch-size2-in-tx", () -> c.tx.required(() -> c.jdbc.batchUpdate(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)",
                    List.of(131, 132, 1, 134, 135), 2,
                    (ps, id) -> {
                        ps.setInt(1, id);
                        ps.setString(2, "p" + id);
                        ps.setBigDecimal(3, BigDecimal.ONE);
                    })));
            c.step("ids-after-batch-size2-tx", () -> c.jdbc.queryForList(
                    "SELECT id FROM account WHERE id >= 130 ORDER BY id", Integer.class));
        });

        s.put("jdbc/review-batch-large-260", c -> {
            List<Object[]> valid = new ArrayList<>();
            for (int i = 1; i <= 260; i++) {
                valid.add(new Object[] {"v-" + i});
            }
            c.step("valid-260-len", () -> {
                int[] counts = c.jdbc.batchUpdate("INSERT INTO audit (what) VALUES (?)", valid);
                int sum = 0;
                for (int x : counts) {
                    sum += x;
                }
                return counts.length + "/" + sum;
            });

            // 260 rows where entry index 257 (258th row, in 2nd chunk after 256!) fails in autocommit.
            List<Object[]> fail258 = new ArrayList<>();
            for (int i = 1; i <= 260; i++) {
                int id = (i == 258) ? 1 : (1000 + i);
                fail258.add(new Object[] {id, "bulk-" + i, BigDecimal.ONE});
            }
            c.step("autocommit-fail-258", () -> c.jdbc.batchUpdate(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", fail258));
            c.step("count-after-autocommit-258", () -> c.jdbc.queryForObject(
                    "SELECT count(*) FROM account WHERE id >= 1000", Integer.class));

            // Clean and repeat inside a transaction -> 0 rows survive!
            c.jdbc.update("DELETE FROM account WHERE id >= 1000");
            c.step("tx-fail-258", () -> c.tx.required(() -> c.jdbc.batchUpdate(
                    "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", fail258)));
            c.step("count-after-tx-258", () -> c.jdbc.queryForObject(
                    "SELECT count(*) FROM account WHERE id >= 1000", Integer.class));
        });

        s.put("jdbc/review-query-list-map-labels", c -> {
            c.step("dup-same-case", () -> c.jdbc.queryForMap("SELECT 1 AS x, 2 AS x"));
            c.step("dup-first-null", () -> c.jdbc.queryForMap("SELECT NULL::int AS x, 2 AS x"));
            c.step("dup-mixed-case", () -> c.jdbc.queryForMap("SELECT 1 AS x, 2 AS \"X\", 3 AS \"MixedCase\""));
            Map<String, Object> m = c.jdbc.queryForMap("SELECT 10 AS \"MixedCase\", 20 AS \"UPPER\", 30 AS lower");
            c.note("keys", new ArrayList<>(m.keySet()));
            c.note("get-lower", m.get("mixedcase"));
            c.note("get-upper", m.get("MIXEDCASE"));
            c.note("contains-mixed", m.containsKey("mIxEdCaSe"));
            c.note("remove-case-insensitive", m.remove("upper"));
            c.note("keys-after-remove", new ArrayList<>(m.keySet()));
            c.step("find-column-case", () -> c.jdbc.query("SELECT 1 AS x, 2 AS \"X\", 3 AS \"Mixed\"", rs -> {
                rs.next();
                return Arrays.asList(
                        rs.findColumn("x"),
                        rs.findColumn("X"),
                        rs.findColumn("mixed"),
                        rs.findColumn("MIXED"),
                        rs.findColumn("Mixed"));
            }));
        });

        s.put("jdbc/review-statement-settings", c -> {
            // setFetchSize inside tx vs outside tx
            c.step("fetch-size-outside-tx", () -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setFetchSize(1);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery("SELECT id FROM account ORDER BY id")) {
                    while (rs.next()) {
                        out.add(rs.getInt(1));
                    }
                }
                return out;
            }));
            c.step("fetch-size-in-tx", () -> c.tx.required(() -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setFetchSize(1);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery("SELECT id FROM account ORDER BY id")) {
                    while (rs.next()) {
                        out.add(rs.getInt(1));
                    }
                }
                return out;
            })));
            // setMaxRows(1)
            c.step("max-rows-1", () -> c.jdbc.execute((StatementCallback<List<Integer>>) st -> {
                st.setMaxRows(1);
                List<Integer> out = new ArrayList<>();
                try (ResultSet rs = st.executeQuery("SELECT id FROM account ORDER BY id")) {
                    while (rs.next()) {
                        out.add(rs.getInt(1));
                    }
                }
                return out;
            }));
            // setQueryTimeout(1) on pg_sleep(2)
            c.step("query-timeout-1s", () -> c.jdbc.execute((StatementCallback<Integer>) st -> {
                st.setQueryTimeout(1);
                try (ResultSet rs = st.executeQuery("SELECT 1 FROM pg_sleep(2)")) {
                    rs.next();
                    return rs.getInt(1);
                }
            }));
        });

        s.put("jdbc/review-rowmapper-and-extractor-edge", c -> {
            // RowMapper throws SQLException on row 2
            c.step("mapper-sqlex-row2", () -> c.jdbc.query("SELECT id FROM account ORDER BY id", (rs, rowNum) -> {
                if (rowNum == 2) {
                    throw new SQLException("boom-sql", "22000");
                }
                return rs.getInt(1);
            }));
            // RowMapper throws RuntimeException on row 1 inside tx -> rolls back
            c.step("mapper-runtime-in-tx", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "before-mapper-fail");
                return c.jdbc.query("SELECT id FROM account ORDER BY id", (rs, rowNum) -> {
                    if (rowNum == 1) {
                        throw new AppRuntimeProblem("mapper-rt-1");
                    }
                    return rs.getInt(1);
                });
            }));
            // RowMapper throws Error on row 0
            c.step("mapper-error-row0", () -> c.jdbc.query("SELECT id FROM account ORDER BY id", (rs, rowNum) -> {
                throw new AppError("mapper-err");
            }));
            // ResultSetExtractor stops early after 1 of 3 rows
            c.step("extractor-early-stop", () -> c.jdbc.query("SELECT owner FROM account ORDER BY id",
                    (ResultSetExtractor<String>) rs -> rs.next() ? rs.getString(1) : "empty"));
            // ResultSetExtractor reads 0 rows
            c.step("extractor-zero-reads", () -> c.jdbc.query("SELECT owner FROM account ORDER BY id",
                    (ResultSetExtractor<String>) rs -> "untouched"));
            // RowCallbackHandler invokes JdbcTemplate inside processRow (inside a tx)
            List<String> nested = new ArrayList<>();
            c.step("handler-nested-query-in-tx", () -> c.tx.required(() -> {
                c.jdbc.query("SELECT id, owner FROM account ORDER BY id", rs -> {
                    int id = rs.getInt(1);
                    Integer cnt = c.jdbc.queryForObject("SELECT count(*) FROM entry WHERE account_id = ?", Integer.class, id);
                    nested.add(rs.getString(2) + "=" + cnt);
                });
                return nested;
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("jdbc/review-real-exceptions", c -> {
            // Real serialization failure (40001) between two concurrent SERIALIZABLE transactions.
            // The second thread reads first; this thread then reads, updates and commits; the
            // second thread's update is the one that fails.
            c.step("real-serialization-failure", () -> {
                CountDownLatch t2Read = new CountDownLatch(1);
                CountDownLatch t1Committed = new CountDownLatch(1);
                AtomicReference<Throwable> t2Err = new AtomicReference<>();

                Thread t2 = new Thread(() -> {
                    try {
                        c.tx.serializable(() -> {
                            c.jdbc.queryForObject("SELECT balance FROM account WHERE id = 1", BigDecimal.class);
                            t2Read.countDown();
                            t1Committed.await(5, TimeUnit.SECONDS);
                            return c.jdbc.update("UPDATE account SET balance = balance + 1 WHERE id = 1");
                        });
                    } catch (Throwable t) {
                        t2Err.set(t);
                    }
                });
                t2.start();
                t2Read.await(5, TimeUnit.SECONDS);
                c.tx.serializable(() -> {
                    c.jdbc.queryForObject("SELECT balance FROM account WHERE id = 1", BigDecimal.class);
                    return c.jdbc.update("UPDATE account SET balance = balance + 2 WHERE id = 1");
                });
                t1Committed.countDown();
                t2.join(5000);
                if (t2Err.get() != null) {
                    throw t2Err.get();
                }
                return "no-conflict";
            });

            // Real deadlock (40P01) between two concurrent transactions. The first thread locks
            // row 1, the second row 2; the first then asks for row 2 and waits, and 300 ms later
            // the second asks for row 1. The server's deadlock check fires first for the one
            // that has waited longest, the first thread, which is therefore the victim.
            c.step("real-deadlock", () -> {
                CountDownLatch firstLocked = new CountDownLatch(1);
                CountDownLatch secondLocked = new CountDownLatch(1);
                CountDownLatch firstDone = new CountDownLatch(1);
                AtomicReference<Throwable> err1 = new AtomicReference<>();
                AtomicReference<Throwable> err2 = new AtomicReference<>();
                Thread t1 = new Thread(() -> {
                    try {
                        c.tx.required(() -> {
                            c.jdbc.update("UPDATE account SET note = 'd1' WHERE id = 1");
                            firstLocked.countDown();
                            secondLocked.await(5, TimeUnit.SECONDS);
                            return c.jdbc.update("UPDATE account SET note = 'd1b' WHERE id = 2");
                        });
                    } catch (Throwable t) {
                        err1.set(t);
                    } finally {
                        firstDone.countDown();
                    }
                });
                Thread t2 = new Thread(() -> {
                    try {
                        firstLocked.await(5, TimeUnit.SECONDS);
                        c.tx.required(() -> {
                            c.jdbc.update("UPDATE account SET note = 'd2' WHERE id = 2");
                            secondLocked.countDown();
                            Thread.sleep(300);
                            int n = c.jdbc.update("UPDATE account SET note = 'd2b' WHERE id = 1");
                            // The first thread has rolled back before this one commits.
                            firstDone.await(5, TimeUnit.SECONDS);
                            return n;
                        });
                    } catch (Throwable t) {
                        err2.set(t);
                    }
                });
                t1.start();
                t2.start();
                t1.join(10000);
                t2.join(10000);
                c.note("second-thread-failed", err2.get() != null);
                if (err1.get() != null) {
                    throw err1.get();
                }
                return "no-deadlock";
            });

            // Real lock_timeout (55P03)
            c.step("real-lock-timeout", () -> {
                CountDownLatch locked = new CountDownLatch(1);
                CountDownLatch waiterDone = new CountDownLatch(1);
                AtomicReference<Throwable> waiterErr = new AtomicReference<>();
                Thread holder = new Thread(() -> {
                    try {
                        c.tx.required(() -> {
                            c.jdbc.update("UPDATE account SET note = 'held' WHERE id = 3");
                            locked.countDown();
                            waiterDone.await(5, TimeUnit.SECONDS);
                            return null;
                        });
                    } catch (Throwable ignored) {
                    }
                });
                holder.start();
                locked.await(5, TimeUnit.SECONDS);
                try {
                    c.tx.required(() -> {
                        c.jdbc.execute("SET LOCAL lock_timeout = '100ms'");
                        return c.jdbc.update("UPDATE account SET note = 'waiter' WHERE id = 3");
                    });
                } catch (Throwable t) {
                    waiterErr.set(t);
                } finally {
                    waiterDone.countDown();
                    holder.join(5000);
                }
                if (waiterErr.get() != null) {
                    throw waiterErr.get();
                }
                return "no-lock-timeout";
            });

            // Real FOR UPDATE NOWAIT (55P03)
            c.step("real-for-update-nowait", () -> {
                CountDownLatch locked = new CountDownLatch(1);
                CountDownLatch waiterDone = new CountDownLatch(1);
                AtomicReference<Throwable> waiterErr = new AtomicReference<>();
                Thread holder = new Thread(() -> {
                    try {
                        c.tx.required(() -> {
                            c.jdbc.update("UPDATE account SET note = 'held2' WHERE id = 3");
                            locked.countDown();
                            waiterDone.await(5, TimeUnit.SECONDS);
                            return null;
                        });
                    } catch (Throwable ignored) {
                    }
                });
                holder.start();
                locked.await(5, TimeUnit.SECONDS);
                try {
                    c.tx.required(() -> c.jdbc.queryForObject(
                            "SELECT id FROM account WHERE id = 3 FOR UPDATE NOWAIT", Integer.class));
                } catch (Throwable t) {
                    waiterErr.set(t);
                } finally {
                    waiterDone.countDown();
                    holder.join(5000);
                }
                if (waiterErr.get() != null) {
                    throw waiterErr.get();
                }
                return "no-nowait-error";
            });

            // Real statement_timeout (57014)
            c.step("real-statement-timeout", () -> c.tx.required(() -> {
                c.jdbc.execute("SET LOCAL statement_timeout = '100ms'");
                return c.jdbc.queryForObject("SELECT 1 FROM pg_sleep(1)", Integer.class);
            }));

            // Real connection lost via pg_terminate_backend (57P01)
            c.step("real-connection-terminated", () -> c.tx.required(() -> {
                Integer pid = c.jdbc.queryForObject("SELECT pg_backend_pid()", Integer.class);
                c.onNewThread(() -> c.jdbc.queryForObject("SELECT pg_terminate_backend(?)", Boolean.class, pid));
                Thread.sleep(100);
                return c.jdbc.queryForObject("SELECT 1", Integer.class);
            }));
        });

        s.put("jdbc/review-client-edge-cases", c -> {
            // Out-of-order param(index, val) with gap at index 2
            c.step("indexed-gap", () -> c.client
                    .sql("SELECT coalesce(?, 'n1') || '|' || coalesce(?, 'n2') || '|' || coalesce(?, 'n3')")
                    .param(3, "c").param(1, "a")
                    .query(String.class).single());
            // Positional Iterable rejected
            c.step("positional-iterable", () -> c.client
                    .sql("SELECT ?")
                    .param(List.of(1, 2))
                    .query(String.class).list());
            // params(List) with nested Iterable
            c.step("params-list-with-iterable", () -> c.client
                    .sql("SELECT ?")
                    .params(List.of(List.of(1, 2)))
                    .query(String.class).list());
            // optionalValue: 0 rows, 1 null, 1 value, 2 rows
            c.step("opt-val-0", () -> c.client.sql("SELECT note FROM account WHERE id = 999").query().optionalValue());
            c.step("opt-val-null", () -> c.client.sql("SELECT note FROM account WHERE id = 1").query().optionalValue());
            c.step("opt-val-1", () -> c.client.sql("SELECT owner FROM account WHERE id = 1").query().optionalValue());
            c.step("opt-val-2", () -> c.client.sql("SELECT owner FROM account ORDER BY id").query().optionalValue());
            // Enum conversions via JdbcClient
            c.step("enum-valid", () -> c.client.sql("SELECT 'RED'::text").query(Colour.class).single());
            c.step("enum-empty-str", () -> c.client.sql("SELECT ''::text").query(Colour.class).optional());
            c.step("enum-invalid", () -> c.client.sql("SELECT 'BLUE'::text").query(Colour.class).single());
            // SimplePropertyRowMapper with underscore-to-camelCase
            c.step("simple-prop-underscore", () -> c.client
                    .sql("SELECT id AS account_id, owner AS owner_name, balance AS total_balance, note AS ignored_col FROM account WHERE id = 2")
                    .query(OwnerSummary.class).single());
            // Direct SimplePropertyRowMapper via JdbcTemplate
            c.step("template-simple-prop", () -> c.jdbc.queryForObject(
                    "SELECT id AS account_id, owner AS OWNER_NAME, balance AS total_balance FROM account WHERE id = 1",
                    new SimplePropertyRowMapper<>(OwnerSummary.class)));
        });

        s.put("jdbc/review-datasource-pool-options", c -> {
            // (a) autoCommit=false
            HikariConfig acCfg = new HikariConfig();
            acCfg.setJdbcUrl(url);
            acCfg.setUsername(user);
            acCfg.setPassword(pass);
            acCfg.setMaximumPoolSize(2);
            acCfg.setAutoCommit(false);
            acCfg.setPoolName("rev-ac-false");
            try (HikariDataSource ds = new HikariDataSource(acCfg)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                c.step("ac-false-insert", () -> jt.update("INSERT INTO audit (what) VALUES ('ac-false-uncommitted')"));
                c.peer("peer-after-ac-false", TxScenarios.WHATS);
            }

            // (b) readOnly=true
            HikariConfig roCfg = new HikariConfig();
            roCfg.setJdbcUrl(url);
            roCfg.setUsername(user);
            roCfg.setPassword(pass);
            roCfg.setMaximumPoolSize(2);
            roCfg.setReadOnly(true);
            roCfg.setPoolName("rev-ro-true");
            try (HikariDataSource ds = new HikariDataSource(roCfg)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                JdbcTransactionManager tm = new JdbcTransactionManager(ds);
                TransactionTemplate tt = new TransactionTemplate(tm);
                c.step("ro-true-autocommit-show", () -> jt.queryForObject("SHOW transaction_read_only", String.class));
                c.step("ro-true-tx-show", () -> tt.execute(st -> jt.queryForObject("SHOW transaction_read_only", String.class)));
                c.step("ro-true-tx-write", () -> tt.execute(st -> jt.update("INSERT INTO audit (what) VALUES ('ro-fail')")));
            }

            // (c) transactionIsolation=TRANSACTION_REPEATABLE_READ (check 1st and 2nd physical connection)
            HikariConfig isoCfg = new HikariConfig();
            isoCfg.setJdbcUrl(url);
            isoCfg.setUsername(user);
            isoCfg.setPassword(pass);
            isoCfg.setMaximumPoolSize(2);
            isoCfg.setTransactionIsolation("TRANSACTION_REPEATABLE_READ");
            isoCfg.setPoolName("rev-iso-rr");
            try (HikariDataSource ds = new HikariDataSource(isoCfg)) {
                try (Connection c1 = ds.getConnection(); Connection c2 = ds.getConnection()) {
                    c.step("iso-rr-conn1", () -> {
                        try (Statement st = c1.createStatement(); ResultSet rs = st.executeQuery("SHOW transaction_isolation")) {
                            rs.next();
                            return rs.getString(1);
                        }
                    });
                    c.step("iso-rr-conn2", () -> {
                        try (Statement st = c2.createStatement(); ResultSet rs = st.executeQuery("SHOW transaction_isolation")) {
                            rs.next();
                            return rs.getString(1);
                        }
                    });
                }
            }

            // (d) connectionInitSql + schema
            HikariConfig initCfg = new HikariConfig();
            initCfg.setJdbcUrl(url);
            initCfg.setUsername(user);
            initCfg.setPassword(pass);
            initCfg.setMaximumPoolSize(1);
            initCfg.setSchema("public");
            initCfg.setConnectionInitSql("SET work_mem = '8MB'");
            initCfg.setPoolName("rev-init");
            try (HikariDataSource ds = new HikariDataSource(initCfg)) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                c.step("init-work-mem", () -> jt.queryForObject("SHOW work_mem", String.class));
                c.step("init-search-path", () -> jt.queryForObject("SHOW search_path", String.class));
            }

            // (e) stringtype=unspecified in URL
            String unspecUrl = url + (url.contains("?") ? "&" : "?") + "stringtype=unspecified";
            try (HikariDataSource ds = newPool(unspecUrl, user, pass, 1, 2000, "rev-unspec")) {
                JdbcTemplate jt = new JdbcTemplate(ds);
                c.step("unspec-jsonb", () -> jt.update("UPDATE typed SET c_jsonb = ? WHERE id = 2", "{\"u\": 1}"));
                c.step("unspec-uuid", () -> jt.update("UPDATE typed SET c_uuid = ? WHERE id = 2",
                        "11111111-2222-3333-4444-555555555555"));
            }
        });

        // Scenario 30: jdbc/review-resultset-extra (duplicate labels + BigDecimal + null + closed checks + ResultSetMetaData)
        s.put("jdbc/review-resultset-extra", c -> {
            c.step("negative-scale-bd", () -> c.jdbc.queryForObject("SELECT 1000::numeric", BigDecimal.class));
            c.step("float-specials", () -> c.jdbc.queryForObject(
                    "SELECT 'NaN'::float8, 'Infinity'::float8, '-Infinity'::float8, 'NaN'::numeric",
                    (rs, n) -> Arrays.asList(
                            rs.getDouble(1), rs.getDouble(2), rs.getDouble(3),
                            rs.getObject(1), rs.getObject(4))));
            c.step("char-padding", () -> c.jdbc.queryForObject(
                    "SELECT c_char, length(c_char) FROM typed WHERE id = 1",
                    (rs, n) -> "[" + rs.getString(1) + "]|" + rs.getString(1).length() + "|" + rs.getInt(2)));
            c.step("get-bytes-on-text", () -> c.jdbc.queryForObject(
                    "SELECT c_text FROM typed WHERE id = 1",
                    (rs, n) -> rs.getBytes(1)));
            c.step("get-object-money-and-interval", () -> {
                c.step("money", () -> c.jdbc.queryForObject("SELECT 12.34::money", (rs, n) -> rs.getObject(1)));
                c.step("interval", () -> c.jdbc.queryForObject("SELECT interval '1 day 2 hours'", (rs, n) -> rs.getObject(1)));
                return "done";
            });
        });
    }
}
