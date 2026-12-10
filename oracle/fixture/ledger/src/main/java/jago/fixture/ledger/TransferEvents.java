// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;

import org.apache.kafka.clients.producer.ProducerRecord;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.SmartInitializingSingleton;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.stereotype.Component;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;

import jago.fixture.ledger.Model.Transfer;

/**
 * Publishes completed transfers, keyed by the debited account. Called after commit.
 *
 * <p>The producer fetches the topic's metadata before the web server starts, so a send never
 * waits for it: under load, a first send that had to fetch metadata could time out and lose the
 * event, which made the service's own behaviour depend on the machine's load.
 *
 * <p>{@code ledger.event-delay} (default 0) publishes each event that long after commit, on
 * another thread: the oracle's late-message control.
 */
@Component
public class TransferEvents implements SmartInitializingSingleton {
    private static final Logger log = LoggerFactory.getLogger(TransferEvents.class);
    // Generous: on a loaded machine the broker took over a minute to give metadata (D21).
    private static final Duration WARM_UP_LIMIT = Duration.ofSeconds(300);
    private final KafkaTemplate<String, String> kafka;
    private final ObjectMapper json;
    private final LedgerProperties props;
    private final Duration delay;

    public TransferEvents(KafkaTemplate<String, String> kafka, ObjectMapper json, LedgerProperties props,
            @Value("${ledger.event-delay:0ms}") Duration delay) {
        this.kafka = kafka;
        this.json = json;
        this.props = props;
        this.delay = delay;
    }

    @Override
    public void afterSingletonsInstantiated() {
        long deadline = System.nanoTime() + WARM_UP_LIMIT.toNanos();
        while (true) {
            try {
                kafka.partitionsFor(props.topic());
                return;
            } catch (RuntimeException e) {
                if (System.nanoTime() > deadline) {
                    throw new IllegalStateException("Kafka metadata for " + props.topic() + " unavailable", e);
                }
                log.warn("waiting for Kafka metadata: {}", e.toString());
            }
        }
    }

    void completed(Transfer t) {
        if (delay.isZero()) {
            publish(t);
            return;
        }
        CompletableFuture.delayedExecutor(delay.toMillis(), TimeUnit.MILLISECONDS).execute(() -> publish(t));
    }

    private void publish(Transfer t) {
        Map<String, Object> value = new LinkedHashMap<>();
        value.put("transferId", t.id());
        value.put("tenant", t.tenant());
        value.put("from", t.from());
        value.put("to", t.to());
        value.put("amount", t.amount());
        value.put("createdAt", t.createdAt());
        try {
            ProducerRecord<String, String> record =
                new ProducerRecord<>(props.topic(), null, t.from(), json.writeValueAsString(value));
            record.headers().add("event-type", "transfer.completed".getBytes(StandardCharsets.UTF_8));
            record.headers().add("tenant", t.tenant().getBytes(StandardCharsets.UTF_8));
            kafka.send(record);
        } catch (JsonProcessingException | RuntimeException e) {
            log.warn("transfer {} committed but its event was not published: {}", t.id(), e.toString());
        }
    }
}
