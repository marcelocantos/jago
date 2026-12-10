// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config.corsorder;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.web.cors.CorsConfigurationSource;

/** CORS by bean order (rt/security S32): a CorsConfigurationSource bean named appCors (none named corsConfigurationSource), for /b/** and /c/**; B gives cors() that bean by calling its @Bean method. */
@Configuration
@Profile("co-name-iface")
public class NameIface {
    @Bean
    @Order(1)
    SecurityFilterChain chainA(HttpSecurity http) throws Exception {
        return Chains.basic(http, "/a/**")
            .build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain chainB(HttpSecurity http) throws Exception {
        return Chains.basic(http, "/b/**")
            .cors(c -> c.configurationSource(appCors()))
            .build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain chainC(HttpSecurity http) throws Exception {
        return Chains.basic(http, "/c/**")
            .build();
    }

    @Bean
    CorsConfigurationSource appCors() {
        return Sources.wide();
    }
}
