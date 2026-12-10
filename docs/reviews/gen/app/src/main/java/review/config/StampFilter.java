// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

import java.io.IOException;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.web.filter.OncePerRequestFilter;

/** A filter bean that exists only because a registrar registers it. */
public class StampFilter extends OncePerRequestFilter {
    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        response.setHeader("X-Stamp", "programmatic");
        chain.doFilter(request, response);
    }
}
