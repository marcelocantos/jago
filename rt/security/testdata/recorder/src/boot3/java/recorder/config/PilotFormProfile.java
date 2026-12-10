// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.Profile;
import org.springframework.security.web.authentication.AuthenticationSuccessHandler;

/**
 * The reitti-shaped form login (probe.PilotForm) with the application's
 * success handler as reitti writes it: a redirect to "/".
 */
@Configuration
@Profile("pilot-form")
@Import(probe.PilotForm.class)
public class PilotFormProfile {
    @Bean
    AuthenticationSuccessHandler pilotFormSuccess() {
        return (request, response, authentication) -> response.sendRedirect("/");
    }
}
