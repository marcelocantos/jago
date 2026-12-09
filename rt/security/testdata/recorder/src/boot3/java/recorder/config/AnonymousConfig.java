// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

/** Anonymous authentication switched off, and customised. */
@Configuration
@Profile("anonymous")
public class AnonymousConfig {
    @Bean
    @Order(1)
    SecurityFilterChain off(HttpSecurity http) throws Exception {
        http.securityMatcher("/a/**")
            .csrf(csrf -> csrf.disable())
            .anonymous(anonymous -> anonymous.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/a/open/**").permitAll()
                .requestMatchers("/a/anon/**").anonymous()
                .anyRequest().authenticated());
        return http.build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain guest(HttpSecurity http) throws Exception {
        http.securityMatcher("/b/**")
            .csrf(csrf -> csrf.disable())
            .anonymous(anonymous -> anonymous.principal("guest").authorities("ROLE_GUEST"))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/b/guest/**").hasRole("GUEST")
                .requestMatchers("/b/anon/**").anonymous()
                .requestMatchers("/b/open/**").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain offWithBasic(HttpSecurity http) throws Exception {
        http.securityMatcher("/c/**")
            .csrf(csrf -> csrf.disable())
            .anonymous(anonymous -> anonymous.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/c/open/**").permitAll()
                .requestMatchers("/c/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }
}
