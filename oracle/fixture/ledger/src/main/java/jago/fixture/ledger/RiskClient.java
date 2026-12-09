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
            .connectTimeout(Duration.ofSeconds(2))
            .build();
        JdkClientHttpRequestFactory factory = new JdkClientHttpRequestFactory(http);
        factory.setReadTimeout(Duration.ofSeconds(5));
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
