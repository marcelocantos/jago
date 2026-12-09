// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.HttpStatusEntryPoint;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;
import org.springframework.security.web.authentication.www.BasicAuthenticationEntryPoint;

import recorder.JsonDeniedHandler;
import recorder.JsonEntryPoint;
import recorder.TokenFilter;

/** Custom and default entry points and denied handlers. */
@Configuration
@Profile("handlers")
public class HandlersConfig {
    /** Custom entry point and denied handler through exceptionHandling; Basic keeps its own for bad credentials. */
    @Bean
    @Order(1)
    SecurityFilterChain a(HttpSecurity http) throws Exception {
        http.securityMatcher("/a/**")
            .csrf(csrf -> csrf.disable())
            .exceptionHandling(ex -> ex
                .authenticationEntryPoint(new JsonEntryPoint("a"))
                .accessDeniedHandler(new JsonDeniedHandler("a")))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/a/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    /** Custom entry point given to httpBasic. */
    @Bean
    @Order(2)
    SecurityFilterChain b(HttpSecurity http) throws Exception {
        http.securityMatcher("/b/**")
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/b/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .httpBasic(basic -> basic.authenticationEntryPoint(new JsonEntryPoint("b")));
        return http.build();
    }

    /** A realm name. */
    @Bean
    @Order(3)
    SecurityFilterChain c(HttpSecurity http) throws Exception {
        http.securityMatcher("/c/**")
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .httpBasic(basic -> basic.realmName("My \"Realm\""));
        return http.build();
    }

    /** The REST idiom: a bare 401, a lambda for 403, and the application's own token filter. */
    @Bean
    @Order(4)
    SecurityFilterChain d(HttpSecurity http, UserDetailsService users) throws Exception {
        http.securityMatcher("/d/**")
            .csrf(csrf -> csrf.disable())
            .exceptionHandling(ex -> ex
                .authenticationEntryPoint(new HttpStatusEntryPoint(HttpStatus.UNAUTHORIZED))
                .accessDeniedHandler((request, response, denied) -> response.setStatus(403)))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/d/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .addFilterBefore(new TokenFilter(users), UsernamePasswordAuthenticationFilter.class);
        return http.build();
    }

    /** A BasicAuthenticationEntryPoint the application built itself. */
    @Bean
    @Order(5)
    SecurityFilterChain e(HttpSecurity http) throws Exception {
        BasicAuthenticationEntryPoint entryPoint = new BasicAuthenticationEntryPoint();
        entryPoint.setRealmName("explicit");
        http.securityMatcher("/e/**")
            .csrf(csrf -> csrf.disable())
            .exceptionHandling(ex -> ex.authenticationEntryPoint(entryPoint))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/e/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }
}
