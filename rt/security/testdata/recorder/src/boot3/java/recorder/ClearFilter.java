// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.io.IOException;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.web.filter.OncePerRequestFilter;

/** Clears the context when asked to, wherever it is placed. */
public class ClearFilter extends OncePerRequestFilter {
    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        if (request.getHeader("X-Clear") != null) {
            SecurityContextHolder.clearContext();
        }
        chain.doFilter(request, response);
    }
}
