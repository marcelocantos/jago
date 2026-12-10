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

/** CORS by bean order (rt/security S32): declared CorsConfigurationSource; chain A's method takes the source, then HttpSecurity; no chain calls cors(). */
@Configuration
@Profile("co-iface-param-before")
public class IfaceParamBefore {
    @Bean
    @Order(1)
    SecurityFilterChain chainA(CorsConfigurationSource corsConfigurationSource, HttpSecurity http) throws Exception {
        return Chains.basic(http, "/a/**")
            .build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain chainB(HttpSecurity http) throws Exception {
        return Chains.basic(http, "/b/**")
            .build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain chainC(HttpSecurity http) throws Exception {
        return Chains.basic(http, "/c/**")
            .build();
    }

    @Bean
    CorsConfigurationSource corsConfigurationSource() {
        return Sources.registered();
    }
}
