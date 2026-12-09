// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import java.util.List;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.web.cors.CorsConfiguration;
import org.springframework.web.cors.CorsConfigurationSource;
import org.springframework.web.cors.UrlBasedCorsConfigurationSource;

/** CORS through the security chain, from a CorsConfigurationSource bean. */
@Configuration
@Profile("cors")
public class CorsConfig {
    @Bean
    CorsConfigurationSource corsConfigurationSource() {
        CorsConfiguration api = new CorsConfiguration();
        api.setAllowedOrigins(List.of("https://app.example", "https://other.example"));
        api.setAllowedMethods(List.of("GET", "POST", "PUT"));
        api.setAllowedHeaders(List.of("Content-Type", "Authorization"));
        api.setExposedHeaders(List.of("X-Total", "X-Page"));
        api.setAllowCredentials(true);
        api.setMaxAge(3600L);

        CorsConfiguration open = new CorsConfiguration();
        open.setAllowedOriginPatterns(List.of("https://*.example.org"));
        open.applyPermitDefaultValues();

        CorsConfiguration any = new CorsConfiguration();
        any.setAllowedOrigins(List.of("*"));
        any.setAllowedMethods(List.of("*"));
        any.setAllowedHeaders(List.of("*"));

        UrlBasedCorsConfigurationSource source = new UrlBasedCorsConfigurationSource();
        source.registerCorsConfiguration("/api/**", api);
        source.registerCorsConfiguration("/public/**", open);
        source.registerCorsConfiguration("/a/**", any);
        return source;
    }

    @Bean
    SecurityFilterChain cors(HttpSecurity http) throws Exception {
        http.cors(Customizer.withDefaults())
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/public/**", "/error").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }
}
