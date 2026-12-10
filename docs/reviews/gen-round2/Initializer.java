// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

import java.util.Map;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.core.env.MapPropertySource;

public class Initializer implements ApplicationContextInitializer<ConfigurableApplicationContext> {
    @Override
    public void initialize(ConfigurableApplicationContext context) {
        context.getEnvironment().getPropertySources().addFirst(new MapPropertySource(
                "review-bootstrap", Map.of("review.greeting", "FromInitializer", "review.extension", "on")));
    }
}
