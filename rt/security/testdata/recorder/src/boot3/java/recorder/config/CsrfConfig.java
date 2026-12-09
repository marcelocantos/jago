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
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfTokenRequestAttributeHandler;

/** CSRF protection left on: the default (token in the session) and the cookie repository. */
@Configuration
public class CsrfConfig {
    @Bean
    @Profile("csrf-session")
    SecurityFilterChain csrfSession(HttpSecurity http) throws Exception {
        http.authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/error", "/csrf").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(1)
    @Profile("csrf-cookie")
    SecurityFilterChain cookieDefaultHandler(HttpSecurity http) throws Exception {
        http.securityMatcher("/a/**")
            .csrf(csrf -> csrf.csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse()))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/a/open/**", "/a/csrf").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(2)
    @Profile("csrf-cookie")
    SecurityFilterChain cookiePlainHandler(HttpSecurity http) throws Exception {
        http.securityMatcher("/b/**")
            .csrf(csrf -> csrf
                .csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse())
                .csrfTokenRequestHandler(new CsrfTokenRequestAttributeHandler()))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/b/open/**", "/b/csrf").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(3)
    @Profile("csrf-cookie")
    SecurityFilterChain ignoring(HttpSecurity http) throws Exception {
        http.securityMatcher("/c/**")
            .csrf(csrf -> csrf.ignoringRequestMatchers("/c/hook/**"))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/c/open/**", "/c/hook/**", "/c/csrf").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(4)
    @Profile("csrf-cookie")
    SecurityFilterChain cookieHttpOnly(HttpSecurity http) throws Exception {
        http.securityMatcher("/d/**")
            .csrf(csrf -> csrf.csrfTokenRepository(new CookieCsrfTokenRepository()))
            .authorizeHttpRequests(auth -> auth.anyRequest().permitAll());
        return http.build();
    }
}
