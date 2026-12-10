// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package probe;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.AuthenticationSuccessHandler;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfTokenRequestAttributeHandler;

/**
 * The form login of the reitti pilot's SecurityConfig (pilots/reitti,
 * Spring Security 7.1) in its shape: a custom login page at /login, the
 * application's success handler (a bean here; reitti's is a lambda that
 * redirects to "/", which needs the servlet response modelled), CSRF in
 * a cookie with the plain request handler, hasAnyRole, and logout with
 * deleteCookies and permitAll. Translated by the real translator and
 * replayed (translated_test.go); recorded as the pilot-form profile.
 */
@Configuration
public class PilotForm {
    @Bean
    SecurityFilterChain pilotForm(HttpSecurity http, AuthenticationSuccessHandler pilotFormSuccess) throws Exception {
        http
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/login", "/error", "/csrf").permitAll()
                .requestMatchers("/admin/**").hasRole("ADMIN")
                .anyRequest().hasAnyRole("ADMIN", "USER"))
            .csrf(csrf -> csrf
                .csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse())
                .csrfTokenRequestHandler(new CsrfTokenRequestAttributeHandler()))
            .formLogin(form -> form
                .loginPage("/login")
                .successHandler(pilotFormSuccess))
            .logout(logout -> logout
                .deleteCookies("JSESSIONID", "remember-me", "XSRF-TOKEN")
                .permitAll());
        return http.build();
    }
}
