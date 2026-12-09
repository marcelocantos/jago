// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.Map;

import org.apache.kafka.clients.producer.ProducerRecord;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.stereotype.Component;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;

import jago.fixture.ledger.Model.Transfer;

/** Publishes completed transfers, keyed by the debited account. Called after commit. */
@Component
public class TransferEvents {
    private static final Logger log = LoggerFactory.getLogger(TransferEvents.class);
    private final KafkaTemplate<String, String> kafka;
    private final ObjectMapper json;
    private final LedgerProperties props;

    public TransferEvents(KafkaTemplate<String, String> kafka, ObjectMapper json, LedgerProperties props) {
        this.kafka = kafka;
        this.json = json;
        this.props = props;
    }

    void completed(Transfer t) {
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
