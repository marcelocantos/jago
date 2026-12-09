// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;

import org.springframework.core.Ordered;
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

/** Transaction scenarios. Each has a Go twin of the same name in rt/tx. */
final class TxScenarios {

    private TxScenarios() {
    }

    static final String COUNT = "SELECT count(*) FROM audit";
    static final String WHATS = "SELECT what FROM audit ORDER BY id";

    static int audit(Ctx c, String what) {
        return c.jdbc.update("INSERT INTO audit (what) VALUES (?)", what);
    }

    /** Records the thread-bound transaction state under a prefix. */
    static void state(Ctx c, String prefix) {
        c.note(prefix + ".actual-active", TransactionSynchronizationManager.isActualTransactionActive());
        c.note(prefix + ".sync-active", TransactionSynchronizationManager.isSynchronizationActive());
        c.note(prefix + ".read-only", TransactionSynchronizationManager.isCurrentTransactionReadOnly());
        c.note(prefix + ".name", TransactionSynchronizationManager.getCurrentTransactionName());
        c.note(prefix + ".isolation", TransactionSynchronizationManager.getCurrentTransactionIsolationLevel());
        c.step(prefix + ".status", () -> {
            TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
            return "new=" + st.isNewTransaction() + " has=" + st.hasTransaction() + " savepoint=" + st.hasSavepoint()
                    + " rollbackOnly=" + st.isRollbackOnly() + " completed=" + st.isCompleted() + " readOnly="
                    + st.isReadOnly() + " nested=" + st.isNested() + " name=" + st.getTransactionName();
        });
    }

    /** A synchronization that logs every callback. */
    static TransactionSynchronization sync(List<String> log, String name, int order) {
        return new TransactionSynchronization() {
            @Override
            public int getOrder() {
                return order;
            }

            @Override
            public void suspend() {
                log.add(name + ".suspend");
            }

            @Override
            public void resume() {
                log.add(name + ".resume");
            }

            @Override
            public void flush() {
                log.add(name + ".flush");
            }

            @Override
            public void beforeCommit(boolean readOnly) {
                log.add(name + ".beforeCommit(" + readOnly + ")");
            }

            @Override
            public void beforeCompletion() {
                log.add(name + ".beforeCompletion");
            }

            @Override
            public void afterCommit() {
                log.add(name + ".afterCommit");
            }

            @Override
            public void afterCompletion(int status) {
                log.add(name + ".afterCompletion(" + status + ")");
            }
        };
    }

    static void register(Map<String, Scenario> s) {
        s.put("tx/required-commit", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                c.peer("peer-inside", COUNT);
                audit(c, "b");
                return "done";
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/required-rollback-runtime", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                throw new AppRuntimeProblem("boom");
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/checked-exception-commits", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                throw new CheckedProblem("checked");
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/error-rolls-back", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                throw new AppError("error");
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/rollback-rules", c -> {
            c.step("rollbackFor-checked", () -> c.tx.rollbackForChecked(() -> {
                audit(c, "rollbackFor-checked");
                throw new CheckedProblem("x");
            }));
            c.step("rollbackFor-subclass", () -> c.tx.rollbackForChecked(() -> {
                audit(c, "rollbackFor-subclass");
                throw new SubCheckedProblem("x");
            }));
            c.step("rollbackFor-other-checked", () -> c.tx.rollbackForChecked(() -> {
                audit(c, "rollbackFor-other-checked");
                throw new java.io.IOException("x");
            }));
            c.step("rollbackFor-runtime-still-rolls-back", () -> c.tx.rollbackForChecked(() -> {
                audit(c, "rollbackFor-runtime");
                throw new IllegalStateException("x");
            }));
            c.step("noRollbackFor-runtime", () -> c.tx.noRollbackForRuntime(() -> {
                audit(c, "noRollbackFor-runtime");
                throw new AppRuntimeProblem("x");
            }));
            c.step("noRollbackFor-subclass", () -> c.tx.noRollbackForRuntime(() -> {
                audit(c, "noRollbackFor-subclass");
                throw new SpecialProblem("x");
            }));
            c.step("noRollbackFor-other-runtime", () -> c.tx.noRollbackForRuntime(() -> {
                audit(c, "noRollbackFor-other-runtime");
                throw new IllegalStateException("x");
            }));
            c.step("both-checked", () -> c.tx.rollbackForExceptionExceptSub(() -> {
                audit(c, "both-checked");
                throw new CheckedProblem("x");
            }));
            c.step("both-sub", () -> c.tx.rollbackForExceptionExceptSub(() -> {
                audit(c, "both-sub");
                throw new SubCheckedProblem("x");
            }));
            c.step("both-runtime", () -> c.tx.rollbackForExceptionExceptSub(() -> {
                audit(c, "both-runtime");
                throw new IllegalArgumentException("x");
            }));
            c.step("both-error", () -> c.tx.rollbackForExceptionExceptSub(() -> {
                audit(c, "both-error");
                throw new AppError("x");
            }));
            c.step("pattern-sub", () -> c.tx.rollbackForPattern(() -> {
                audit(c, "pattern-sub");
                throw new SubCheckedProblem("x");
            }));
            c.step("pattern-other", () -> c.tx.rollbackForPattern(() -> {
                audit(c, "pattern-other");
                throw new java.io.IOException("x");
            }));
            c.step("noRollback-pattern-special", () -> c.tx.noRollbackForPattern(() -> {
                audit(c, "noRollback-pattern-special");
                throw new SpecialProblem("x");
            }));
            c.step("noRollback-pattern-parent", () -> c.tx.noRollbackForPattern(() -> {
                audit(c, "noRollback-pattern-parent");
                throw new AppRuntimeProblem("x");
            }));
        });

        s.put("tx/empty-transaction", c -> {
            c.step("required", () -> c.tx.required(() -> "nothing"));
            c.step("read-only", () -> c.tx.readOnly(() -> "nothing"));
            c.step("requires-new-in-required", () -> c.tx.required(() -> c.tx.requiresNew(() -> "nothing")));
            c.step("nested-in-required", () -> c.tx.required(() -> c.tx.nested(() -> "nothing")));
            c.step("rollback", () -> c.tx.required(() -> {
                throw new AppRuntimeProblem("nothing to roll back");
            }));
            c.step("serializable", () -> c.tx.serializable(() -> "nothing"));
        });

        s.put("tx/read-only", c -> {
            c.step("reads", () -> c.tx.readOnly(() -> {
                Integer n = c.jdbc.queryForObject("SELECT count(*) FROM account", Integer.class);
                String ro = c.jdbc.queryForObject("SHOW transaction_read_only", String.class);
                return n + "/" + ro;
            }));
            c.step("after", () -> c.jdbc.queryForObject("SHOW transaction_read_only", String.class));
            c.step("write-escapes", () -> c.tx.readOnly(() -> audit(c, "never")));
            c.step("write-caught", () -> c.tx.readOnly(() -> {
                c.step("write", () -> audit(c, "never"));
                c.step("read-after-failure", () -> c.jdbc.queryForObject(COUNT, Integer.class));
                return "returned";
            }));
            c.step("usable-after", () -> audit(c, "after"));
        });

        s.put("tx/isolation", c -> {
            c.step("default", () -> c.tx.required(() -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class)));
            c.step("serializable",
                    () -> c.tx.serializable(() -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class)));
            c.step("after-serializable", () -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class));
            c.step("repeatable-read-read-only", () -> c.tx.repeatableReadReadOnly(
                    () -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class) + "/"
                            + c.jdbc.queryForObject("SHOW transaction_read_only", String.class)));
            c.step("read-committed",
                    () -> c.tx.readCommitted(() -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class)));
            c.step("read-uncommitted",
                    () -> c.tx.readUncommitted(() -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class)));
            c.step("serializable-rollback", () -> c.tx.serializable(() -> {
                audit(c, "never");
                throw new AppRuntimeProblem("x");
            }));
            c.step("inner-isolation-ignored", () -> c.tx.required(() -> c.tx.serializable(
                    () -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class))));
            c.step("requires-new-serializable-inside", () -> c.tx.required(() -> {
                audit(c, "outer");
                return c.tx.requiresNew(() -> c.tx.serializable(
                        () -> c.jdbc.queryForObject("SHOW transaction_isolation", String.class)));
            }));
        });

        s.put("tx/required-joins", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                String inner = c.tx.required(() -> {
                    audit(c, "b");
                    return "inner";
                });
                audit(c, "c");
                return inner;
            }));
        });

        s.put("tx/inner-fails-caught", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                c.step("inner", () -> c.tx.required(() -> {
                    audit(c, "b");
                    throw new AppRuntimeProblem("inner failed");
                }));
                audit(c, "c");
                return "outer returned";
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/inner-checked-caught", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                c.step("inner", () -> c.tx.required(() -> {
                    audit(c, "b");
                    throw new CheckedProblem("inner checked");
                }));
                return "outer returned";
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/inner-fails-propagates", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                return c.tx.required(() -> {
                    audit(c, "b");
                    throw new AppRuntimeProblem("inner failed");
                });
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/requires-new-commits-outer-rolls-back", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "outer");
                c.tx.requiresNew(() -> audit(c, "inner"));
                c.peer("peer-inside", WHATS);
                throw new AppRuntimeProblem("outer failed");
            }));
            c.peer("peer-after", WHATS);
        });

        s.put("tx/requires-new-fails-outer-commits", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "outer-1");
                c.step("inner", () -> c.tx.requiresNew(() -> {
                    audit(c, "inner");
                    throw new AppRuntimeProblem("inner failed");
                }));
                audit(c, "outer-2");
                return "ok";
            }));
            c.peer("peer-after", WHATS);
        });

        s.put("tx/requires-new-no-outer", c -> {
            c.step("call", () -> c.tx.requiresNew(() -> audit(c, "only")));
        });

        s.put("tx/requires-new-chain", c -> {
            c.step("outer", () -> c.tx.required(() -> c.tx.requiresNew(() -> c.tx.requiresNew(() -> {
                audit(c, "third");
                return "deep";
            }))));
            c.step("outer-writes-after", () -> c.tx.required(() -> {
                c.tx.requiresNew(() -> audit(c, "inner-first"));
                return audit(c, "outer-last");
            }));
        });

        s.put("tx/nested-rollback", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                c.step("nested", () -> c.tx.nested(() -> {
                    audit(c, "b");
                    throw new AppRuntimeProblem("nested failed");
                }));
                audit(c, "c");
                return "ok";
            }));
            c.peer("peer-after", WHATS);
        });

        s.put("tx/nested-commit", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                c.tx.nested(() -> audit(c, "b"));
                c.tx.nested(() -> c.tx.nested(() -> audit(c, "c")));
                audit(c, "d");
                return "ok";
            }));
        });

        s.put("tx/nested-no-outer", c -> {
            c.step("commit", () -> c.tx.nested(() -> audit(c, "a")));
            c.step("rollback", () -> c.tx.nested(() -> {
                audit(c, "b");
                throw new AppRuntimeProblem("x");
            }));
        });

        s.put("tx/nested-first-statement", c -> {
            c.step("outer", () -> c.tx.required(() -> c.tx.nested(() -> audit(c, "a"))));
            c.step("outer-rollback-first", () -> c.tx.required(() -> {
                c.step("nested", () -> c.tx.nested(() -> {
                    throw new AppRuntimeProblem("nothing done");
                }));
                return audit(c, "b");
            }));
        });

        s.put("tx/nested-outer-fails", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                c.tx.nested(() -> audit(c, "nested"));
                throw new AppRuntimeProblem("outer failed");
            }));
            c.peer("peer-after", COUNT);
        });

        s.put("tx/nested-inner-required-fails", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                c.step("nested", () -> c.tx.nested(() -> {
                    audit(c, "b");
                    c.step("participant", () -> c.tx.required(() -> {
                        throw new AppRuntimeProblem("participant failed");
                    }));
                    return "nested returned";
                }));
                audit(c, "c");
                return "outer returned";
            }));
            c.peer("peer-after", WHATS);
        });

        s.put("tx/mandatory", c -> {
            c.step("without", () -> c.tx.mandatory(() -> audit(c, "never")));
            c.step("with", () -> c.tx.required(() -> c.tx.mandatory(() -> audit(c, "joined"))));
        });

        s.put("tx/never", c -> {
            c.step("without", () -> c.tx.never(() -> audit(c, "autocommit")));
            c.step("with", () -> c.tx.required(() -> {
                audit(c, "outer");
                c.step("inner", () -> c.tx.never(() -> audit(c, "never")));
                return "outer commits";
            }));
        });

        s.put("tx/supports", c -> {
            c.step("without", () -> c.tx.supports(() -> {
                state(c, "without");
                audit(c, "s1");
                return audit(c, "s2");
            }));
            c.step("without-throws", () -> c.tx.supports(() -> {
                audit(c, "s3");
                throw new AppRuntimeProblem("no transaction to roll back");
            }));
            c.step("with", () -> c.tx.required(() -> c.tx.supports(() -> {
                state(c, "with");
                return audit(c, "s4");
            })));
        });

        s.put("tx/not-supported", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "outer");
                c.tx.notSupported(() -> {
                    state(c, "suspended");
                    return audit(c, "outside");
                });
                c.peer("peer-inside", WHATS);
                state(c, "resumed");
                throw new AppRuntimeProblem("outer failed");
            }));
            c.peer("peer-after", WHATS);
            c.step("no-outer", () -> c.tx.notSupported(() -> audit(c, "plain")));
        });

        s.put("tx/set-rollback-only", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "a");
                TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                state(c, "marked");
                return "returned normally";
            }));
            c.peer("peer-after", COUNT);
            c.step("inner-marks", () -> c.tx.required(() -> {
                audit(c, "b");
                c.tx.required(() -> {
                    TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                    return null;
                });
                state(c, "outer-after-inner-mark");
                return "outer returned";
            }));
            c.peer("peer-after-inner", COUNT);
            c.step("no-transaction", () -> TransactionAspectSupport.currentTransactionStatus());
            c.step("nested-marks", () -> c.tx.required(() -> {
                audit(c, "c");
                c.tx.nested(() -> {
                    audit(c, "d");
                    TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                    return null;
                });
                return audit(c, "e");
            }));
            c.peer("peer-after-nested", WHATS);
        });

        s.put("tx/state", c -> {
            state(c, "none");
            c.tx.required(() -> {
                state(c, "required");
                c.tx.required(() -> { state(c, "required-required"); return null; });
                c.tx.requiresNew(() -> { state(c, "required-requiresNew"); return null; });
                c.tx.nested(() -> { state(c, "required-nested"); return null; });
                c.tx.readOnly(() -> { state(c, "required-readOnly"); return null; });
                c.tx.plain(() -> { state(c, "required-plain"); return null; });
                return null;
            });
            c.tx.readOnly(() -> { state(c, "readOnly"); return null; });
            c.tx.serializable(() -> { state(c, "serializable"); return null; });
            c.tx.supportsReadOnly(() -> { state(c, "supportsReadOnly"); return null; });
            c.tx.notSupported(() -> { state(c, "notSupported"); return null; });
            c.tx.nested(() -> { state(c, "nested"); return null; });
            c.tx.plain(() -> { state(c, "plain"); return null; });
        });

        s.put("tx/read-only-propagation", c -> {
            c.step("ro-then-requires-new", () -> c.tx.readOnly(() -> c.tx.requiresNew(() -> audit(c, "rw-inner"))));
            c.step("rw-then-ro-participant", () -> c.tx.required(() -> c.tx.readOnly(() -> audit(c, "ro-participant"))));
            c.step("ro-then-rw-participant", () -> c.tx.readOnly(() -> c.tx.required(() -> audit(c, "never"))));
            c.step("requires-new-read-only", () -> c.tx.required(() -> {
                audit(c, "outer");
                c.step("inner", () -> c.tx.requiresNewReadOnly(() -> audit(c, "never")));
                return "outer commits";
            }));
            c.step("supports-read-only-no-tx", () -> c.tx.supportsReadOnly(() -> audit(c, "supports-ro")));
        });

        s.put("tx/synchronization", c -> {
            List<String> log = new ArrayList<>();
            c.step("commit", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "second", 2));
                TransactionSynchronizationManager.registerSynchronization(sync(log, "first", 1));
                TransactionSynchronizationManager.registerSynchronization(sync(log, "lowest", Ordered.LOWEST_PRECEDENCE));
                audit(c, "a");
                log.add("body-done");
                return "ok";
            }));
            c.note("commit-log", new ArrayList<>(log));
            log.clear();
            c.step("rollback", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "s", 0));
                audit(c, "b");
                throw new AppRuntimeProblem("x");
            }));
            c.note("rollback-log", new ArrayList<>(log));
            log.clear();
            c.step("outside", () -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "s", 0));
                return null;
            });
            c.step("read-only", () -> c.tx.readOnly(() -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "ro", 0));
                return null;
            }));
            c.note("read-only-log", new ArrayList<>(log));
            log.clear();
            c.step("supports-without-transaction", () -> c.tx.supports(() -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "sup", 0));
                audit(c, "c");
                return null;
            }));
            c.note("supports-log", new ArrayList<>(log));
            log.clear();
            c.step("rollback-only", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "ro", 0));
                TransactionAspectSupport.currentTransactionStatus().setRollbackOnly();
                return null;
            }));
            c.note("rollback-only-log", new ArrayList<>(log));
        });

        s.put("tx/synchronization-scopes", c -> {
            List<String> log = new ArrayList<>();
            c.step("participant-and-new", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "outer", 0));
                c.tx.required(() -> {
                    TransactionSynchronizationManager.registerSynchronization(sync(log, "participant", 0));
                    return null;
                });
                log.add("after-participant");
                c.tx.requiresNew(() -> {
                    TransactionSynchronizationManager.registerSynchronization(sync(log, "new", 0));
                    audit(c, "inner");
                    return null;
                });
                log.add("after-new");
                c.tx.nested(() -> {
                    TransactionSynchronizationManager.registerSynchronization(sync(log, "nested", 0));
                    return null;
                });
                log.add("after-nested");
                c.tx.notSupported(() -> {
                    TransactionSynchronizationManager.registerSynchronization(sync(log, "not-supported", 0));
                    return null;
                });
                log.add("after-not-supported");
                return null;
            }));
            c.note("log", new ArrayList<>(log));
        });

        s.put("tx/synchronization-callbacks-use-jdbc", c -> {
            c.step("after-commit-writes", () -> c.tx.required(() -> {
                audit(c, "body");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void afterCommit() {
                        state(c, "in-after-commit");
                        audit(c, "after-commit");
                    }
                });
                return "ok";
            }));
            c.peer("peer-after-commit-writes", WHATS);
            c.step("after-commit-requires-new", () -> c.tx.required(() -> {
                audit(c, "body-2");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void afterCommit() {
                        try {
                            c.tx.requiresNew(() -> audit(c, "after-commit-new"));
                        } catch (Throwable t) {
                            throw new IllegalStateException(t);
                        }
                    }
                });
                return "ok";
            }));
            c.step("before-commit-writes", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void beforeCommit(boolean readOnly) {
                        audit(c, "before-commit");
                    }
                });
                return "ok";
            }));
            c.step("after-completion-writes", () -> c.tx.required(() -> {
                audit(c, "body-3");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void afterCompletion(int status) {
                        state(c, "in-after-completion");
                        audit(c, "after-completion-" + status);
                    }
                });
                return "ok";
            }));
            c.peer("peer-end", WHATS);
        });

        s.put("tx/synchronization-throws", c -> {
            List<String> log = new ArrayList<>();
            c.step("before-commit-throws", () -> c.tx.required(() -> {
                audit(c, "bc");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void beforeCommit(boolean readOnly) {
                        throw new AppRuntimeProblem("beforeCommit failed");
                    }
                });
                TransactionSynchronizationManager.registerSynchronization(sync(log, "other", 5));
                return "ok";
            }));
            c.note("before-commit-log", new ArrayList<>(log));
            log.clear();
            c.step("after-commit-throws", () -> c.tx.required(() -> {
                audit(c, "ac");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void afterCommit() {
                        throw new AppRuntimeProblem("afterCommit failed");
                    }
                });
                TransactionSynchronizationManager.registerSynchronization(sync(log, "other", 5));
                return "ok";
            }));
            c.note("after-commit-log", new ArrayList<>(log));
            log.clear();
            c.step("before-completion-throws", () -> c.tx.required(() -> {
                audit(c, "bcomp");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void beforeCompletion() {
                        throw new AppRuntimeProblem("beforeCompletion failed");
                    }
                });
                TransactionSynchronizationManager.registerSynchronization(sync(log, "other", 5));
                return "ok";
            }));
            c.note("before-completion-log", new ArrayList<>(log));
            log.clear();
            c.step("after-completion-throws", () -> c.tx.required(() -> {
                audit(c, "acomp");
                TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                    @Override
                    public void afterCompletion(int status) {
                        throw new AppRuntimeProblem("afterCompletion failed");
                    }
                });
                TransactionSynchronizationManager.registerSynchronization(sync(log, "other", 5));
                return "ok";
            }));
            c.note("after-completion-log", new ArrayList<>(log));
            c.peer("peer-end", WHATS);
        });

        s.put("tx/template", c -> {
            TransactionTemplate tt = new TransactionTemplate(c.tm);
            c.step("commit", () -> tt.execute(status -> {
                audit(c, "t1");
                return "new=" + status.isNewTransaction();
            }));
            c.step("exception", () -> tt.execute(status -> {
                audit(c, "t2");
                throw new AppRuntimeProblem("template failed");
            }));
            c.step("rollback-only", () -> tt.execute(status -> {
                audit(c, "t3");
                status.setRollbackOnly();
                return "marked";
            }));
            c.run("without-result", () -> tt.executeWithoutResult(status -> audit(c, "t4")));
            TransactionTemplate rn = new TransactionTemplate(c.tm);
            rn.setPropagationBehavior(TransactionDefinition.PROPAGATION_REQUIRES_NEW);
            c.step("requires-new-inside", () -> tt.execute(status -> {
                audit(c, "t5-outer");
                rn.execute(inner -> audit(c, "t5-inner"));
                status.setRollbackOnly();
                return "outer marked";
            }));
            TransactionTemplate ro = new TransactionTemplate(c.tm);
            ro.setReadOnly(true);
            ro.setIsolationLevel(TransactionDefinition.ISOLATION_REPEATABLE_READ);
            ro.setName("namedTemplate");
            c.step("read-only-named", () -> ro.execute(status -> TransactionSynchronizationManager
                    .getCurrentTransactionName() + "/"
                    + c.jdbc.queryForObject("SHOW transaction_read_only", String.class) + "/"
                    + c.jdbc.queryForObject("SHOW transaction_isolation", String.class)));
            TransactionTemplate mandatory = new TransactionTemplate(c.tm);
            mandatory.setPropagationBehavior(TransactionDefinition.PROPAGATION_MANDATORY);
            c.step("mandatory-without", () -> mandatory.execute(status -> "never"));
            c.step("inside-declarative", () -> c.tx.required(() -> tt.execute(status -> {
                audit(c, "t6");
                return "new=" + status.isNewTransaction();
            })));
            c.step("template-inner-fails-caught", () -> tt.execute(status -> {
                audit(c, "t7");
                c.step("inner", () -> tt.execute(inner -> {
                    throw new AppRuntimeProblem("inner");
                }));
                return "outer";
            }));
            c.peer("peer-end", WHATS);
        });

        s.put("tx/platform-api", c -> {
            DefaultTransactionDefinition def = new DefaultTransactionDefinition();
            def.setName("manual");
            TransactionStatus st = c.tm.getTransaction(def);
            c.note("new", st.isNewTransaction());
            c.note("completed-before", st.isCompleted());
            audit(c, "m1");
            c.run("commit", () -> c.tm.commit(st));
            c.note("completed-after", st.isCompleted());
            c.run("commit-again", () -> c.tm.commit(st));
            c.run("rollback-after-commit", () -> c.tm.rollback(st));

            TransactionStatus st2 = c.tm.getTransaction(def);
            audit(c, "m2");
            c.run("rollback", () -> c.tm.rollback(st2));

            TransactionStatus st3 = c.tm.getTransaction(def);
            audit(c, "m3");
            st3.setRollbackOnly();
            c.note("rollback-only", st3.isRollbackOnly());
            c.run("commit-marked", () -> c.tm.commit(st3));

            TransactionStatus outer = c.tm.getTransaction(def);
            audit(c, "m4");
            TransactionStatus inner = c.tm.getTransaction(new DefaultTransactionDefinition());
            c.note("inner-new", inner.isNewTransaction());
            inner.setRollbackOnly();
            c.note("outer-rollback-only", outer.isRollbackOnly());
            c.run("inner-commit", () -> c.tm.commit(inner));
            c.run("outer-commit", () -> c.tm.commit(outer));

            TransactionStatus nullDef = c.tm.getTransaction(null);
            c.note("null-definition-new", nullDef.isNewTransaction());
            audit(c, "m5");
            c.run("null-definition-commit", () -> c.tm.commit(nullDef));

            DefaultTransactionDefinition bad = new DefaultTransactionDefinition();
            c.step("bad-timeout", () -> { bad.setTimeout(-5); return null; });
            c.step("bad-propagation", () -> { bad.setPropagationBehavior(99); return null; });
            c.peer("peer-end", WHATS);
        });

        s.put("tx/savepoints", c -> {
            c.step("manual", () -> c.tx.required(() -> {
                TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
                audit(c, "sp-a");
                Object sp1 = st.createSavepoint();
                audit(c, "sp-b");
                Object sp2 = st.createSavepoint();
                audit(c, "sp-c");
                st.rollbackToSavepoint(sp2);
                st.releaseSavepoint(sp1);
                audit(c, "sp-d");
                return "ok";
            }));
            c.step("outside-transaction", () -> c.tx.supports(() -> {
                TransactionStatus st = TransactionAspectSupport.currentTransactionStatus();
                return st.createSavepoint();
            }));
            c.peer("peer-end", WHATS);
        });

        s.put("tx/statement-fails-caught", c -> {
            c.step("commit-after-failure", () -> c.tx.required(() -> {
                audit(c, "before");
                c.step("duplicate", () -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'x', 1)"));
                c.step("next-statement", () -> audit(c, "after"));
                return "returned";
            }));
            c.peer("peer-after", COUNT);
            c.step("nested-recovers", () -> c.tx.required(() -> {
                audit(c, "n-before");
                c.step("nested", () -> c.tx.nested(
                        () -> c.jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'x', 1)")));
                return audit(c, "n-after");
            }));
            c.peer("peer-end", WHATS);
        });

        s.put("tx/commit-failure", c -> {
            c.step("deferred-constraint", () -> c.tx.required(() -> {
                audit(c, "with-bad-ref");
                return c.jdbc.update("INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", 1, 999);
            }));
            c.peer("peer-after", COUNT);
            List<String> log = new ArrayList<>();
            c.step("deferred-constraint-synchronized", () -> c.tx.required(() -> {
                TransactionSynchronizationManager.registerSynchronization(sync(log, "s", 0));
                return c.jdbc.update("INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", 2, 998);
            }));
            c.note("log", log);
            c.step("usable-after", () -> audit(c, "after"));
        });

        s.put("tx/timeout", c -> {
            c.step("expires", () -> c.tx.timeoutOneSecond(() -> {
                audit(c, "before-deadline");
                Thread.sleep(1300);
                return c.jdbc.queryForObject(COUNT, Integer.class);
            }));
            c.step("within", () -> c.tx.timeoutOneSecond(() -> audit(c, "within-deadline")));
            c.step("expires-without-statement", () -> c.tx.timeoutOneSecond(() -> {
                audit(c, "committed-late");
                Thread.sleep(1300);
                return "returned";
            }));
            c.peer("peer-end", WHATS);
        });

        s.put("tx/threads", c -> {
            c.step("outer", () -> c.tx.required(() -> {
                audit(c, "main");
                c.onNewThread(() -> {
                    state(c, "other-thread");
                    audit(c, "other");
                });
                throw new AppRuntimeProblem("main failed");
            }));
            c.peer("peer-after", WHATS);
        });

        s.put("tx/connection-reuse", c -> {
            c.step("first", () -> audit(c, "1"));
            c.step("second", () -> audit(c, "2"));
            c.step("in-transaction", () -> c.tx.required(() -> audit(c, "3")));
            c.step("requires-new-pair", () -> c.tx.required(() -> {
                audit(c, "4");
                return c.tx.requiresNew(() -> audit(c, "5"));
            }));
            c.step("after", () -> audit(c, "6"));
            c.step("requires-new-pair-again", () -> c.tx.required(() -> {
                audit(c, "7");
                return c.tx.requiresNew(() -> audit(c, "8"));
            }));
        });

        s.put("tx/pool-exhausted", c -> {
            c.step("five-deep", () -> c.tx.required(() -> {
                audit(c, "d1");
                return c.tx.requiresNew(() -> {
                    audit(c, "d2");
                    return c.tx.requiresNew(() -> {
                        audit(c, "d3");
                        return c.tx.requiresNew(() -> {
                            audit(c, "d4");
                            c.step("fifth", () -> c.tx.requiresNew(() -> audit(c, "d5")));
                            c.step("template-without-transaction", () -> c.tx.notSupported(() -> audit(c, "d6")));
                            return "fourth returned";
                        });
                    });
                });
            }));
            c.peer("peer-end", WHATS);
        });
    }
}
