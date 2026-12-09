// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.io.IOException;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.web.access.AccessDeniedHandler;

/** An application's own denied handler: a JSON 403 that shows which exception arrived. */
public class JsonDeniedHandler implements AccessDeniedHandler {
    private final String label;

    public JsonDeniedHandler(String label) {
        this.label = label;
    }

    @Override
    public void handle(HttpServletRequest request, HttpServletResponse response, AccessDeniedException ex)
            throws IOException {
        response.setStatus(HttpServletResponse.SC_FORBIDDEN);
        response.setContentType("application/json;charset=UTF-8");
        response.getWriter().write("{\"error\":\"forbidden\",\"by\":\"" + label + "\",\"exception\":\""
                + ex.getClass().getSimpleName() + "\",\"message\":\"" + ex.getMessage() + "\"}");
    }
}
