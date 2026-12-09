// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.access.expression.WebExpressionAuthorizationManager;

/** HTTP Basic and the authorization rules, with and without /error open, with and without sessions. */
@Configuration
public class BasicConfig {
    @Bean
    @Profile("basic")
    SecurityFilterChain basic(HttpSecurity http) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/error").permitAll()
                .requestMatchers(HttpMethod.DELETE, "/api/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.POST, "/api/items").hasAuthority("perm:write")
                .requestMatchers(HttpMethod.OPTIONS).permitAll()
                .requestMatchers("/admin/**").hasRole("ADMIN")
                .requestMatchers("/user/**").hasAnyRole("USER", "STAFF")
                .requestMatchers("/a/deny/**").denyAll()
                .requestMatchers("/a/authority").hasAnyAuthority("perm:read", "perm:write")
                .requestMatchers("/a/exact").hasRole("ADMIN")
                .requestMatchers("/a/full/**").fullyAuthenticated()
                .requestMatchers("/a/anon").anonymous()
                .requestMatchers("/a/expr/**")
                    .access(new WebExpressionAuthorizationManager("hasRole('ADMIN') or hasAuthority('perm:read')"))
                .requestMatchers("/a/files/*.json").permitAll()
                .requestMatchers("/a/item/{id}").permitAll()
                .requestMatchers("/a/Case").permitAll()
                .requestMatchers("/a/one/*/end").permitAll()
                .requestMatchers("/missing/open/**").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Profile("basic-noerror")
    SecurityFilterChain basicNoError(HttpSecurity http) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/missing/open/**").permitAll()
                .requestMatchers("/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Profile("stateless")
    SecurityFilterChain stateless(HttpSecurity http) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/error").permitAll()
                .requestMatchers("/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Profile("no-entry-point")
    SecurityFilterChain noEntryPoint(HttpSecurity http) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/error").permitAll()
                .anyRequest().authenticated());
        return http.build();
    }

    /** A chain of the application's with the user Boot creates from spring.security.user.*. */
    @Bean
    @Profile("default-user")
    SecurityFilterChain defaultUser(HttpSecurity http) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/error").permitAll()
                .requestMatchers("/admin/**").hasRole("OPS")
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }
}
