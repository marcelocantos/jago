// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed.config;

import java.io.IOException;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.web.filter.OncePerRequestFilter;

/** Adds a header to every response; registered only by StampRegistrar. */
public class StampFilter extends OncePerRequestFilter {
    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        response.setHeader("X-Stamp", "programmatic");
        chain.doFilter(request, response);
    }
}
