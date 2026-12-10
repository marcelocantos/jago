// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.math.BigDecimal;
import java.net.http.HttpClient;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.Map;

import org.springframework.http.MediaType;
import org.springframework.http.client.JdkClientHttpRequestFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;

/** Asks the risk service whether a transfer may go ahead. */
@Component
public class RiskClient {
    private final RestClient client;

    public RiskClient(RestClient.Builder builder, LedgerProperties props) {
        HttpClient http = HttpClient.newBuilder()
            .version(HttpClient.Version.HTTP_1_1)
            .connectTimeout(Duration.ofSeconds(60))
            .build();
        JdkClientHttpRequestFactory factory = new JdkClientHttpRequestFactory(http);
        // Generous: a timeout that expires only on a loaded machine would make
        // the service's answer depend on the load (oracle/DECISIONS.md D21).
        factory.setReadTimeout(Duration.ofSeconds(300));
        this.client = builder.baseUrl(props.riskUrl()).requestFactory(factory).build();
    }

    void check(String tenant, String from, String to, BigDecimal amount) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("tenant", tenant);
        body.put("from", from);
        body.put("to", to);
        body.put("amount", amount);
        Answer answer;
        try {
            answer = client.post()
                .uri("/risk/check")
                .contentType(MediaType.APPLICATION_JSON)
                .header(Tenants.HEADER, tenant)
                .body(body)
                .retrieve()
                .body(Answer.class);
        } catch (RestClientException e) {
            // Logged: a risk failure the oracle did not induce must be explainable from the log.
            org.slf4j.LoggerFactory.getLogger(RiskClient.class).warn("risk call failed: {}", e.toString());
            throw new LedgerException.RiskUnavailable();
        }
        if (answer == null) {
            throw new LedgerException.RiskUnavailable();
        }
        if (!answer.approved()) {
            throw new LedgerException.RiskRejected(answer.reason() == null ? "unspecified" : answer.reason());
        }
    }

    record Answer(boolean approved, String reason) {
    }
}
