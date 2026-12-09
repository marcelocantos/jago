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
import org.springframework.security.web.header.writers.ReferrerPolicyHeaderWriter.ReferrerPolicy;
import org.springframework.security.web.header.writers.StaticHeadersWriter;
import org.springframework.security.web.header.writers.XXssProtectionHeaderWriter;

/** The security response headers: defaults and the common customisations. */
@Configuration
@Profile("headers")
public class HeadersConfig {
    private static HttpSecurity open(HttpSecurity http, String prefix) throws Exception {
        return http.securityMatcher(prefix + "/**")
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers(prefix + "/secret/**").authenticated()
                .anyRequest().permitAll())
            .httpBasic(Customizer.withDefaults());
    }

    @Bean
    @Order(1)
    SecurityFilterChain defaults(HttpSecurity http) throws Exception {
        return open(http, "/a").build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain disabled(HttpSecurity http) throws Exception {
        return open(http, "/b").headers(headers -> headers.disable()).build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain customised(HttpSecurity http) throws Exception {
        return open(http, "/c").headers(headers -> headers
                .frameOptions(frame -> frame.sameOrigin())
                .contentSecurityPolicy(csp -> csp.policyDirectives("default-src 'self'; frame-ancestors 'none'"))
                .referrerPolicy(referrer -> referrer.policy(ReferrerPolicy.SAME_ORIGIN))
                .permissionsPolicyHeader(permissions -> permissions.policy("geolocation=(self)"))
                .xssProtection(xss -> xss.headerValue(XXssProtectionHeaderWriter.HeaderValue.ENABLED_MODE_BLOCK))
                .httpStrictTransportSecurity(hsts -> hsts.includeSubDomains(false).maxAgeInSeconds(600)))
            .build();
    }

    @Bean
    @Order(4)
    SecurityFilterChain switchedOff(HttpSecurity http) throws Exception {
        return open(http, "/d").headers(headers -> headers
                .cacheControl(cache -> cache.disable())
                .contentTypeOptions(options -> options.disable())
                .xssProtection(xss -> xss.disable())
                .httpStrictTransportSecurity(hsts -> hsts.disable()))
            .build();
    }

    @Bean
    @Order(5)
    SecurityFilterChain onlySome(HttpSecurity http) throws Exception {
        return open(http, "/e").headers(headers -> headers
                .defaultsDisabled()
                .cacheControl(Customizer.withDefaults())
                .addHeaderWriter(new StaticHeadersWriter("X-Custom", "one", "two")))
            .build();
    }

    @Bean
    @Order(6)
    SecurityFilterChain reportOnly(HttpSecurity http) throws Exception {
        return open(http, "/f").headers(headers -> headers
                .contentSecurityPolicy(csp -> csp.policyDirectives("script-src 'self'").reportOnly())
                .crossOriginOpenerPolicy(Customizer.withDefaults())
                .frameOptions(frame -> frame.deny()))
            .build();
    }
}
