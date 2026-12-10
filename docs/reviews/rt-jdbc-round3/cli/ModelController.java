// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package auditweb;

import org.springframework.jdbc.core.SqlParameterValue;
import org.springframework.jdbc.core.namedparam.SqlParameterSource;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.transaction.support.DefaultTransactionDefinition;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class ModelController {
    @GetMapping("/probe")
    public String probe() {
        var a = new DefaultTransactionDefinition();
        a.setPropagationBehavior(3);
        a.setIsolationLevel(8);
        a.setTimeout(29);
        a.setReadOnly(true);
        a.setName("daily");
        var b = new DefaultTransactionDefinition(a);
        var d = new DefaultTransactionDefinition(1);
        var p = new MapSqlParameterSource();
        p.addValue("x", "a");
        p.addValue("y", "b", 12);
        SqlParameterSource values = p;
        var q = new MapSqlParameterSource("w", "d");
        q.addValues(p.getValues());
        SqlParameterSource fromMap = new MapSqlParameterSource(q.getValues());
        var v = new SqlParameterValue(12, "e");
        var scaled = new SqlParameterValue(2, 3, "f");
        return b.getPropagationBehavior() + "|" + b.getIsolationLevel() + "|" + b.getTimeout()
            + "|" + b.isReadOnly() + "|" + b.getName() + "|" + d.getPropagationBehavior()
            + "|" + values.hasValue("x") + "|" + values.getValue("x") + "|" + values.getSqlType("y")
            + "|" + fromMap.getValue("y") + "|" + ((SqlParameterSource) q).getValue("w") + "|" + v.getSqlType()
            + "|" + scaled.getValue() + "|" + TransactionSynchronizationManager.isActualTransactionActive()
            + "|" + TransactionSynchronizationManager.isSynchronizationActive()
            + "|" + TransactionSynchronizationManager.isCurrentTransactionReadOnly()
            + "|" + TransactionSynchronizationManager.getCurrentTransactionName()
            + "|" + TransactionSynchronizationManager.getCurrentTransactionIsolationLevel();
    }
}
