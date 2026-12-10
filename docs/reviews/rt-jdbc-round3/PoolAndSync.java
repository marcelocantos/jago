// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.recorder;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import com.zaxxer.hikari.HikariDataSource;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

final class PoolAndSync {
    static void register(Map<String, RecorderApplication.Scenario> cases, String url, String user, String pass) {
        cases.put("jdbc/audit-keepalive-broken", c -> {
            var pools = new ArrayList<HikariDataSource>();
            try {
                for (int interval : new int[]{0, 30000}) {
                    var ds = new HikariDataSource();
                    pools.add(ds);
                    ds.setJdbcUrl(url);
                    ds.setUsername(user);
                    ds.setPassword(pass);
                    ds.setMaximumPoolSize(1);
                    ds.setMinimumIdle(0);
                    ds.setPoolName("audit-" + interval);
                    ds.setConnectionTimeout(500);
                    ds.setKeepaliveTime(interval);
                    var jdbc = new JdbcTemplate(ds);
                    int pid;
                    try (var held = ds.getConnection(); var stmt = held.createStatement();
                            var rs = stmt.executeQuery("SELECT pg_backend_pid()")) {
                        rs.next();
                        pid = rs.getInt(1);
                        c.step("contention-" + interval, () -> jdbc.queryForObject("SELECT 41", Integer.class));
                    }
                    c.step("invalidate-" + interval, () -> c.jdbc.queryForObject("SELECT pg_terminate_backend(?)", Boolean.class, pid));
                }
                Thread.sleep(34000);
                for (var ds : pools) {
                    c.note("idle-" + ds.getPoolName(), ds.getHikariPoolMXBean().getIdleConnections());
                    c.step("recovered-" + ds.getPoolName(), () -> new JdbcTemplate(ds).queryForObject("SELECT 42", Integer.class));
                }
            } finally {
                pools.forEach(HikariDataSource::close);
            }
        });
        cases.put("tx/audit-sync-checked-rule", c -> {
            var order = new ArrayList<String>();
            c.step("checked", () -> c.tx.rollbackForChecked(() -> {
                for (String label : List.of("b", "a", "late")) {
                    TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                        public int getOrder() { return label.equals("late") ? 9 : 1; }
                        public void beforeCompletion() { order.add(label + "/before"); }
                        public void afterCompletion(int status) { order.add(label + "/" + status); }
                    });
                }
                c.jdbc.update("INSERT INTO audit (what) VALUES ('checked')");
                throw new TxService.CheckedProblem("review");
            }));
            c.note("callbacks", String.join(",", order));
            c.peer("committed", "SELECT what FROM audit ORDER BY id");
        });
    }
}
