// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.listener;

import org.springframework.kafka.annotation.KafkaHandler;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.stereotype.Component;

// A class-level listener dispatching on payload type: outside the slice.
@Component
@KafkaListener(topics = "v-class")
public class ClassLevel {
    @KafkaHandler
    public void on(String p) {}
}
