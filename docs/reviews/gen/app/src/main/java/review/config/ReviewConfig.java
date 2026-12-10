// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Conditional;
import org.springframework.context.annotation.Configuration;

/** Two candidates for one bean. The first is behind a condition class no pack implements. */
@Configuration
public class ReviewConfig {
    @Bean
    @Conditional(ShoutCondition.class)
    public Mark exclaim() {
        return new Mark("!");
    }

    @Bean
    @ConditionalOnMissingBean(Mark.class)
    public Mark period() {
        return new Mark(".");
    }
}
