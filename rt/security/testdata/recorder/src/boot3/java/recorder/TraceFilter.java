// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.io.IOException;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.security.core.Authentication;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.web.filter.OncePerRequestFilter;

/**
 * Shows where in the chain a filter ran: it adds a response header that
 * says who the context held when the request passed, and one for the
 * way back.
 */
public class TraceFilter extends OncePerRequestFilter {
    private final String label;

    public TraceFilter(String label) {
        this.label = label;
    }

    private static String name() {
        Authentication a = SecurityContextHolder.getContext().getAuthentication();
        return a == null ? "none" : a.getName();
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        response.addHeader("X-Trace", label + "=" + name());
        chain.doFilter(request, response);
    }
}
