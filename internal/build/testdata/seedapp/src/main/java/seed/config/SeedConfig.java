// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Conditional;
import org.springframework.context.annotation.Configuration;

/**
 * Two candidates for one bean: the first behind a condition class of
 * the application's own, which no pack implements (an open decision
 * point of kind assertion), the second the fallback.
 */
@Configuration
public class SeedConfig {
    @Bean
    @Conditional(ExclaimCondition.class)
    public Punctuation exclaim() {
        return new Punctuation("!");
    }

    @Bean
    @org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean(Punctuation.class)
    public Punctuation period() {
        return new Punctuation(".");
    }
}
