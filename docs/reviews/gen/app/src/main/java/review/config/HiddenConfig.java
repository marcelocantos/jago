// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;

/** Registered only when the profile "hidden" is active. The reference configuration does not activate it. */
@Configuration
public class HiddenConfig {
    @Bean
    @Profile("hidden")
    public HiddenToken hiddenToken() {
        return new HiddenToken();
    }
}
