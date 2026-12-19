// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.listener;

import java.util.List;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.support.KafkaHeaders;
import org.springframework.messaging.handler.annotation.Header;
import org.springframework.messaging.handler.annotation.Payload;
import org.springframework.messaging.handler.annotation.SendTo;
import org.springframework.stereotype.Component;

// Listeners just inside and just outside rt/kafka's slice; each method
// name says what it varies (TestTryKafkaSlice).
@Component
public class Variants {
    @KafkaListener(id = "plain", topics = "v-plain", groupId = "g")
    public void plain(String p) {}

    @KafkaListener(topics = "v")
    public void payload(@Payload String p) {}

    @KafkaListener(topics = "v", autoStartup = "true", idIsGroup = false)
    public void defaults(String p) {}

    @KafkaListener(topics = "v", concurrency = "3")
    public void concurrency(String p) {}

    @KafkaListener(topics = "v", containerFactory = "other")
    public void factory(String p) {}

    @KafkaListener(topics = "v", errorHandler = "eh")
    public void errorHandler(String p) {}

    @KafkaListener(topics = "v", batch = "true")
    public void batch(List<String> p) {}

    @KafkaListener(topicPattern = "v.*")
    public void pattern(String p) {}

    @KafkaListener(topics = "#{'v'}")
    public void spel(String p) {}

    @KafkaListener(topics = "v", properties = "max.poll.records=1")
    public void props(String p) {}

    @KafkaListener(topics = "v")
    @SendTo("out")
    public String reply(String p) { return p; }

    @KafkaListener(topics = "v")
    public void pojo(Order o) {}

    @KafkaListener(topics = "v")
    public void header(String p, @Header(KafkaHeaders.RECEIVED_KEY) String k) {}

    @KafkaListener(topics = "v")
    public void record(ConsumerRecord<String, String> r) {}
}
