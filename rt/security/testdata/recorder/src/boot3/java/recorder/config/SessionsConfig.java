// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;

/** One chain per session creation policy: /a ALWAYS, /b IF_REQUIRED, /c NEVER, /d STATELESS. */
@Configuration
@Profile("sessions")
public class SessionsConfig {
    private static SecurityFilterChain policy(HttpSecurity http, String prefix, SessionCreationPolicy policy)
            throws Exception {
        http.securityMatcher(prefix + "/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(session -> session.sessionCreationPolicy(policy))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers(prefix + "/open/**").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(1)
    SecurityFilterChain always(HttpSecurity http) throws Exception {
        return policy(http, "/a", SessionCreationPolicy.ALWAYS);
    }

    @Bean
    @Order(2)
    SecurityFilterChain ifRequired(HttpSecurity http) throws Exception {
        return policy(http, "/b", SessionCreationPolicy.IF_REQUIRED);
    }

    @Bean
    @Order(3)
    SecurityFilterChain never(HttpSecurity http) throws Exception {
        return policy(http, "/c", SessionCreationPolicy.NEVER);
    }

    @Bean
    @Order(4)
    SecurityFilterChain stateless(HttpSecurity http) throws Exception {
        return policy(http, "/d", SessionCreationPolicy.STATELESS);
    }
}
