// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.listener;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.stereotype.Component;

// A listener whose container behaviour is inside the slice (literal
// topic, groupId from a property) but whose body parses JSON with
// Boot's ObjectMapper: the body, not the container, decides whether it
// converts. Each delivery prints EFFECT order <id> <quantity>.
@Component
public class OrderListener {
    private final ObjectMapper mapper;

    public OrderListener(ObjectMapper mapper) {
        this.mapper = mapper;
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
