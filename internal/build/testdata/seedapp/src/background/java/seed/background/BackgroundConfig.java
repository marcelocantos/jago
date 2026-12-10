// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package seed.background;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/** A bean Spring initialises in the background, on bootstrapExecutor. */
@Configuration
public class BackgroundConfig {
    @Bean(bootstrap = Bean.Bootstrap.BACKGROUND)
    public StringBuilder warmCache() {
        return new StringBuilder("warm");
    }
}
