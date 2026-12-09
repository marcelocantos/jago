// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.io.IOException;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.security.core.AuthenticationException;
import org.springframework.security.web.AuthenticationEntryPoint;

/** An application's own entry point: a JSON 401 that shows which exception arrived. */
public class JsonEntryPoint implements AuthenticationEntryPoint {
    private final String label;

    public JsonEntryPoint(String label) {
        this.label = label;
    }

    @Override
    public void commence(HttpServletRequest request, HttpServletResponse response, AuthenticationException ex)
            throws IOException {
        response.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
        response.setContentType("application/json");
        response.getWriter().write("{\"error\":\"unauthorized\",\"by\":\"" + label + "\",\"exception\":\""
                + ex.getClass().getSimpleName() + "\",\"message\":\"" + ex.getMessage() + "\"}");
    }
}
