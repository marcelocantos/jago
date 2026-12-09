// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;

/** Several chains selected per request. */
@Configuration
public class ChainsConfig {
    @Bean
    @Order(1)
    @Profile({ "chains", "chains-default" })
    SecurityFilterChain apiChain(HttpSecurity http) throws Exception {
        http.securityMatcher("/api/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .httpBasic(basic -> basic.realmName("api"));
        return http.build();
    }

    /** Never reached for /api/special: the chain above matches first. */
    @Bean
    @Order(2)
    @Profile({ "chains", "chains-default" })
    SecurityFilterChain shadowed(HttpSecurity http) throws Exception {
        http.securityMatcher("/api/special/**", "/admin/**", "/user/**")
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/admin/**").hasRole("ADMIN")
                .requestMatchers("/api/special/**").permitAll()
                .anyRequest().authenticated())
            .httpBasic(basic -> basic.realmName("admin"));
        return http.build();
    }

    /** securityMatchers with a registry, and a matcher by method. */
    @Bean
    @Order(3)
    @Profile({ "chains", "chains-default" })
    SecurityFilterChain registry(HttpSecurity http) throws Exception {
        http.securityMatchers(matchers -> matchers
                .requestMatchers("/a/**", "/b/**")
                .requestMatchers(HttpMethod.DELETE, "/c/**"))
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth.anyRequest().denyAll());
        return http.build();
    }

    /** Everything else, in the profile that has a chain for everything else. */
    @Bean
    @Order(4)
    @Profile("chains-default")
    SecurityFilterChain rest(HttpSecurity http) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth.anyRequest().permitAll());
        return http.build();
    }
}
