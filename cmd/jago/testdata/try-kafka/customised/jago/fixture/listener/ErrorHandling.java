// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.listener;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.kafka.listener.DefaultErrorHandler;

// An application error handler changes every listener container, so it
// takes every listener out of the slice (TestTryKafkaSlice).
@Configuration
public class ErrorHandling {
    @Bean
    public DefaultErrorHandler errorHandler() {
        return new DefaultErrorHandler();
    }
}
