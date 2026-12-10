// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.provisioning.InMemoryUserDetailsManager;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;

/**
 * Text as Spring handles it: path patterns whose '?' counts UTF-16 code
 * units and whose regex elements are java.util.regex patterns, decoded
 * path segments, header values as the container decodes them, Basic
 * credentials decoded as UTF-8 with the JDK's replacement of malformed
 * bytes, user names folded by toLowerCase, non-ASCII roles, and a
 * masked CSRF token whose unmasked bytes are not UTF-8. Every rule that
 * protects is followed by one that would let the request through, so a
 * rule that fails to match shows as a 200.
 */
@Configuration
@Profile("text")
public class TextConfig {
    @Bean
    InMemoryUserDetailsManager userDetailsService() {
        return new InMemoryUserDetailsManager(
                User.withUsername("admin").password("{noop}adminpw").roles("ADMIN", "USER").build(),
                User.withUsername("jürgen").password("{noop}päss").roles("USER").build(),
                User.withUsername("straße").password("{noop}x").roles("USER").build(),
                User.withUsername("r�").password("{noop}x").roles("USER").build(),
                User.withUsername("r��").password("{noop}x").roles("USER").build(),
                User.withUsername("r���").password("{noop}x").roles("USER").build(),
                User.withUsername("p�").password("{noop}�").roles("USER").build(),
                User.withUsername("editeur").password("{noop}x").authorities("ROLE_ÉDITEUR").build(),
                User.withUsername("editeur2").password("{noop}x").authorities("ROLE_éditeur").build(),
                User.withUsername("emoji").password("{noop}😀").roles("USER").build());
    }

    @Bean
    @Order(1)
    SecurityFilterChain textCsrf(HttpSecurity http) throws Exception {
        http.securityMatcher("/f/**")
            .csrf(c -> c.csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse()))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/f/csrf", "/f/open/**").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain text(HttpSecurity http) throws Exception {
        http.csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/error").permitAll()
                .requestMatchers("/e/q?").permitAll()
                .requestMatchers("/e/p/q?").hasRole("ADMIN")
                .requestMatchers("/e/p/**").permitAll()
                .requestMatchers("/e/two/q??").hasRole("ADMIN")
                .requestMatchers("/e/two/**").permitAll()
                .requestMatchers("/e/re/q?x*").hasRole("ADMIN")
                .requestMatchers("/e/re/**").permitAll()
                .requestMatchers("/e/cap/{id:.}").hasRole("ADMIN")
                .requestMatchers("/e/cap/**").permitAll()
                .requestMatchers("/e/ci/{id:(?i)k}").hasRole("ADMIN")
                .requestMatchers("/e/ci/**").permitAll()
                .requestMatchers("/e/cls/{id:\\w+}").hasRole("ADMIN")
                .requestMatchers("/e/cls/**").permitAll()
                .requestMatchers("/e/dot/{id:a.b}").hasRole("ADMIN")
                .requestMatchers("/e/dot/**").permitAll()
                .requestMatchers("/e/look/{id:(?!adm).+}").permitAll()
                .requestMatchers("/e/look/**").hasRole("ADMIN")
                .requestMatchers("/e/lit/café").hasRole("ADMIN")
                .requestMatchers("/e/lit/**").permitAll()
                .requestMatchers("/e/role/**").hasRole("ÉDITEUR")
                .requestMatchers("/e/open/**").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }
}
