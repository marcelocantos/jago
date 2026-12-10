// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config.corsorder;

import java.util.List;

import org.springframework.web.cors.CorsConfiguration;
import org.springframework.web.cors.UrlBasedCorsConfigurationSource;

/** The CORS sources of the corsorder profiles: they allow http://example.test. */
final class Sources {
    private Sources() {
    }

    /** For /b/** only. */
    static UrlBasedCorsConfigurationSource registered() {
        UrlBasedCorsConfigurationSource source = new UrlBasedCorsConfigurationSource();
        source.registerCorsConfiguration("/b/**", allowed());
        return source;
    }

    /** For /b/** and /c/**. */
    static UrlBasedCorsConfigurationSource wide() {
        UrlBasedCorsConfigurationSource source = registered();
        source.registerCorsConfiguration("/c/**", allowed());
        return source;
    }

    private static CorsConfiguration allowed() {
        CorsConfiguration c = new CorsConfiguration();
        c.setAllowedOrigins(List.of("http://example.test"));
        c.setAllowedMethods(List.of("GET", "POST"));
        return c;
    }
}
