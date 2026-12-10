// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.util.LinkedHashMap;
import java.util.Map;

import jago.recorder.RecorderApplication.Scenario;

/** Every scenario of the recorder, in the order they are recorded. */
public final class AllScenarios {

    private AllScenarios() {
    }

    public static Map<String, Scenario> register(ReviewTxService reviewTx, R2TxService r2Tx, String url, String username,
            String password) throws Exception {
        Map<String, Scenario> scenarios = new LinkedHashMap<>();
        JdbcScenarios.register(scenarios);
        NamedScenarios.register(scenarios);
        ClientScenarios.register(scenarios);
        TypeScenarios.register(scenarios);
        TxScenarios.register(scenarios);
        ReviewScenarios.register(scenarios, reviewTx, url, username, password);
        PilotScenarios.register(scenarios);
        MoreScenarios.register(scenarios, url, username, password);
        R2Scenarios.register(scenarios, r2Tx, url, username, password);
        BinaryMatrix.register(scenarios);
        R3Scenarios.register(scenarios, url, username, password);
        R3ConfigScenarios.register(scenarios, url, username, password);
        R4PoolScenarios.register(scenarios, url, username, password);
        return scenarios;
    }
}
