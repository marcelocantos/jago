// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config.corsorder;

import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;

/** What every chain of the corsorder profiles has: stateless HTTP Basic over one path prefix. */
final class Chains {
    private Chains() {
    }

    static HttpSecurity basic(HttpSecurity http, String pattern) throws Exception {
        return http.securityMatcher(pattern)
            .csrf(c -> c.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a.anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
    }
}
