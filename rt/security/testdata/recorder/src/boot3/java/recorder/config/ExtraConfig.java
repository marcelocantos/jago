// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.security.authorization.AuthorizationDecision;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;

import recorder.TokenFilter;

/**
 * What the first batch of configurations left out: logout (on by
 * default in every chain), the request cache, path variables and
 * wildcards in rules, a rule given as a lambda, CSRF together with an
 * explicit session policy.
 */
@Configuration
@Profile("extra")
public class ExtraConfig {
    @Bean
    @Order(1)
    SecurityFilterChain a(HttpSecurity http) throws Exception {
        http.securityMatcher("/a/**", "/logout")
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/a/item/{id:\\d+}").permitAll()
                .requestMatchers("/a/pair/{x}-{y}").permitAll()
                .requestMatchers("/a/star/*").permitAll()
                .requestMatchers("/a/q?").permitAll()
                .requestMatchers("/a/pre*fix/x").permitAll()
                .requestMatchers("/a/lambda/**").access((authentication, context) ->
                    new AuthorizationDecision(context.getRequest().getHeader("X-Let-In") != null))
                .requestMatchers("/a/anonrole/**").hasAuthority("ROLE_ANONYMOUS")
                .requestMatchers("/a/notadmin/**").not().hasRole("ADMIN")
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    /** CSRF on, an explicit session policy, a logout URL and a success handler of the application's. */
    @Bean
    @Order(2)
    SecurityFilterChain b(HttpSecurity http) throws Exception {
        http.securityMatcher("/b/**")
            .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.IF_REQUIRED))
            .logout(logout -> logout
                .logoutUrl("/b/signout")
                .logoutSuccessHandler((request, response, authentication) -> {
                    response.setStatus(200);
                    response.getWriter().write("bye " + (authentication == null ? "nobody" : authentication.getName()));
                }))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/b/open/**", "/b/csrf").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    /** Logout switched off. */
    @Bean
    @Order(3)
    SecurityFilterChain c(HttpSecurity http) throws Exception {
        http.securityMatcher("/c/**")
            .csrf(csrf -> csrf.disable())
            .logout(logout -> logout.disable())
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    /** A logout URL and success URL, no Basic: the redirect. */
    @Bean
    @Order(4)
    SecurityFilterChain d(HttpSecurity http, UserDetailsService users) throws Exception {
        http.securityMatcher("/d/**")
            .csrf(csrf -> csrf.disable())
            .logout(logout -> logout.logoutUrl("/d/out").logoutSuccessUrl("/d/open/bye").permitAll())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/d/open/**").permitAll()
                .anyRequest().authenticated())
            .addFilterBefore(new TokenFilter(users), UsernamePasswordAuthenticationFilter.class);
        return http.build();
    }

    /** The request cache switched off. */
    @Bean
    @Order(5)
    SecurityFilterChain e(HttpSecurity http) throws Exception {
        http.securityMatcher("/e/**")
            .csrf(csrf -> csrf.disable())
            .requestCache(cache -> cache.disable())
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }
}
