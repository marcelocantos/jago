// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config.only3;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;

/** The deprecated chained style and authorizeRequests, which Spring Security 6 still accepts. */
@Configuration
@Profile("legacy")
public class LegacyConfig {
    @Bean
    @SuppressWarnings({ "deprecation", "removal" })
    SecurityFilterChain legacy(HttpSecurity http) throws Exception {
        http.csrf().disable()
            .sessionManagement().sessionCreationPolicy(SessionCreationPolicy.STATELESS)
            .and()
            .authorizeRequests()
                .requestMatchers("/public/**", "/error").permitAll()
                .requestMatchers(HttpMethod.DELETE, "/api/**").hasRole("ADMIN")
                .requestMatchers("/admin/**").hasRole("ADMIN")
                .requestMatchers("/user/**").hasAnyAuthority("ROLE_USER", "perm:read")
                .requestMatchers("/a/expr/**").access("hasRole('ADMIN') or hasAuthority('perm:read')")
                .requestMatchers("/a/anon").anonymous()
                .requestMatchers("/a/deny/**").denyAll()
                .anyRequest().authenticated()
            .and()
            .httpBasic();
        return http.build();
    }
}
