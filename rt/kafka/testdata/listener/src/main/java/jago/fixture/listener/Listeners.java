// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.listener;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.stereotype.Component;

// Each delivery prints one line, EFFECT <listener> <payload>, which is the
// listener's observable side effect. A payload starting "fail" throws, so
// the container's error handling is exercised.
@Component
public class Listeners {
    private final ObjectMapper mapper;

    public Listeners(ObjectMapper mapper) {
        this.mapper = mapper;
    }

    @KafkaListener(topics = "${fixture.text-topic}")
    public void onText(String payload) {
        // The length and hash pin the decoded UTF-16 exactly, whatever
        // the console's encoding does to the text.
        System.out.println("EFFECT text " + payload + " len=" + payload.length() + " hash=" + payload.hashCode());
        if (payload.startsWith("fail")) {
            throw new IllegalStateException("refused " + payload);
        }
        if (payload.startsWith("cast")) {
            Object o = payload;
            Integer i = (Integer) o; // ClassCastException: not retried
            System.out.println("unreachable " + i);
        }
        if (payload.startsWith("wrapped")) {
            throw new RuntimeException("outer", new ClassCastException("inner"));
        }
    }

    @KafkaListener(topics = "orders", groupId = "${fixture.orders-group}")
    public void onOrder(String json) throws JsonProcessingException {
        Order order = mapper.readValue(json, Order.class);
        System.out.println("EFFECT order " + order.getId() + " " + order.getQuantity());
        if (order.getQuantity() < 0) {
            throw new IllegalArgumentException("negative quantity " + order.getId());
        }
    }
}
