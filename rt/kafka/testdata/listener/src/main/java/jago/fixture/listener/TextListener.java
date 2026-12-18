// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.listener;

import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.stereotype.Component;

// A typical listener inside rt/kafka's slice: one String payload, the
// topic from a property, the default group, the default container
// factory and error handler. Each delivery prints one line, EFFECT text
// <payload> len=<n> hash=<h>, which is its observable side effect; the
// length and hash pin the decoded UTF-16 whatever the console's encoding
// does to the text. Payloads starting "fail", "cast" or "wrapped" throw,
// so the error handler's retries and fatal classification are exercised.
@Component
public class TextListener {
    @KafkaListener(topics = "${fixture.text-topic}")
    public void onText(String payload) {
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
}
