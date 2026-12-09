// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.io.IOException;
import java.util.List;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.security.authentication.BadCredentialsException;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.authority.AuthorityUtils;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.core.userdetails.UserDetails;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.web.authentication.WebAuthenticationDetailsSource;
import org.springframework.web.filter.OncePerRequestFilter;

/**
 * The shape of a JWT filter without the JWT: it reads a bearer token,
 * and puts an authentication in the context when the token is good.
 * "Bearer u:name" loads the user through the UserDetailsService;
 * "Bearer name|ROLE_A,ROLE_B" is taken at its word.
 */
public class TokenFilter extends OncePerRequestFilter {
    private final UserDetailsService users;

    public TokenFilter(UserDetailsService users) {
        this.users = users;
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        String header = request.getHeader("Authorization");
        if (header != null && header.startsWith("Bearer ")) {
            String token = header.substring(7);
            if (token.equals("bad")) {
                response.sendError(HttpServletResponse.SC_UNAUTHORIZED, "bad token");
                return;
            }
            if (token.equals("written")) {
                response.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
                response.setContentType("application/json");
                response.getWriter().write("{\"error\":\"token\"}");
                return;
            }
            if (token.equals("throw")) {
                throw new BadCredentialsException("token rejected");
            }
            UsernamePasswordAuthenticationToken auth;
            if (token.startsWith("u:")) {
                UserDetails user = users.loadUserByUsername(token.substring(2));
                auth = new UsernamePasswordAuthenticationToken(user, null, user.getAuthorities());
            } else {
                String[] parts = token.split("\\|");
                List<GrantedAuthority> authorities = AuthorityUtils
                        .commaSeparatedStringToAuthorityList(parts.length > 1 ? parts[1] : "");
                auth = new UsernamePasswordAuthenticationToken(parts[0], null, authorities);
            }
            auth.setDetails(new WebAuthenticationDetailsSource().buildDetails(request));
            SecurityContextHolder.getContext().setAuthentication(auth);
        }
        chain.doFilter(request, response);
    }
}
