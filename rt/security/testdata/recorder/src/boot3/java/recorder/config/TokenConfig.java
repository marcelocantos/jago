// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.security.authentication.AuthenticationManager;
import org.springframework.security.config.annotation.authentication.configuration.AuthenticationConfiguration;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.access.intercept.AuthorizationFilter;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;
import org.springframework.security.web.authentication.www.BasicAuthenticationFilter;
import org.springframework.security.web.context.SecurityContextHolderFilter;
import org.springframework.security.web.header.HeaderWriterFilter;

import recorder.ClearFilter;
import recorder.JsonDeniedHandler;
import recorder.JsonEntryPoint;
import recorder.TokenFilter;
import recorder.TraceFilter;

/** A token service: stateless, its own filter before the standard ones, filters placed around them. */
@Configuration
@Profile("token")
public class TokenConfig {
    @Bean
    AuthenticationManager authenticationManager(AuthenticationConfiguration configuration) throws Exception {
        return configuration.getAuthenticationManager();
    }

    @Bean
    SecurityFilterChain token(HttpSecurity http, UserDetailsService users) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .exceptionHandling(ex -> ex
                .authenticationEntryPoint(new JsonEntryPoint("token"))
                .accessDeniedHandler(new JsonDeniedHandler("token")))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/error").permitAll()
                .requestMatchers("/admin/**").hasRole("ADMIN")
                .anyRequest().authenticated())
            .addFilterBefore(new TokenFilter(users), UsernamePasswordAuthenticationFilter.class)
            .addFilterAfter(new ClearFilter(), TokenFilter.class)
            .addFilterBefore(new TraceFilter("before-context"), SecurityContextHolderFilter.class)
            .addFilterAfter(new TraceFilter("after-headers"), HeaderWriterFilter.class)
            .addFilterAt(new TraceFilter("at-basic"), BasicAuthenticationFilter.class)
            .addFilterAfter(new TraceFilter("after-authorization"), AuthorizationFilter.class);
        return http.build();
    }
}
