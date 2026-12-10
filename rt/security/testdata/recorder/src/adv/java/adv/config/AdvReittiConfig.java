// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv.config;

import java.io.IOException;
import java.util.Arrays;
import java.util.List;
import java.util.concurrent.atomic.AtomicBoolean;

import jakarta.servlet.Filter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.Cookie;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpMethod;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.core.AuthenticationException;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.provisioning.InMemoryUserDetailsManager;
import org.springframework.security.web.AuthenticationEntryPoint;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.access.intercept.AuthorizationFilter;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfFilter;
import org.springframework.security.web.csrf.CsrfToken;
import org.springframework.security.web.csrf.CsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfTokenRequestAttributeHandler;
import org.springframework.security.web.servlet.util.matcher.PathPatternRequestMatcher;
import org.springframework.security.web.util.matcher.RequestMatcher;
import org.springframework.util.StringUtils;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.filter.OncePerRequestFilter;

/**
 * Reitti-shaped Spring Security configuration mirroring dedicatedcode/reitti's
 * SecurityConfig (at c34a69913b2e7567ae0e74980b986c40a59503a1) to record and
 * compare real Spring Boot 4.0.2 (Security 7.0.2), 4.1.2 (Security 7.1.2) and
 * 4.2.0 (Security 7.2.0).
 */
@Configuration
@Profile("adv-reitti")
public class AdvReittiConfig {

    private final AtomicBoolean setupNeeded = new AtomicBoolean(true);

    @Bean
    PasswordEncoder passwordEncoder() {
        return new BCryptPasswordEncoder();
    }

    @Bean
    InMemoryUserDetailsManager userDetailsService(PasswordEncoder encoder) {
        return new InMemoryUserDetailsManager(
            User.withUsername("admin").password(encoder.encode("adminpw")).roles("ADMIN").build(),
            User.withUsername("user").password(encoder.encode("userpw")).roles("USER").build(),
            User.withUsername("live").password(encoder.encode("livepw")).roles("ONLY_LIVE").build(),
            User.withUsername("memview").password(encoder.encode("mempw")).roles("MEMORY_VIEW_ONLY").build()
        );
    }

    @Bean
    CsrfTokenRepository csrfTokenRepository() {
        return CookieCsrfTokenRepository.withHttpOnlyFalse();
    }

    @RestController
    @Profile("adv-reitti")
    class SetupController {
        @PostMapping("/setup/complete")
        String complete() {
            setupNeeded.set(false);
            return "setup-completed";
        }
    }

    private static RequestMatcher tokenAuthenticatedRequest() {
        return request -> {
            String apiToken = request.getHeader("X-API-Token");
            if (apiToken != null && !apiToken.isBlank()) {
                return true;
            }
            String authHeader = request.getHeader("Authorization");
            if (authHeader != null && !authHeader.isBlank()) {
                return true;
            }
            String urlToken = request.getParameter("token");
            if (urlToken == null || urlToken.isBlank()) {
                return false;
            }
            String path = request.getRequestURI().substring(request.getContextPath().length());
            return path.startsWith("/api/");
        };
    }

    static class ReittiSessionValFilter extends OncePerRequestFilter {
        @Override
        protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
                throws ServletException, IOException {
            chain.doFilter(req, res);
        }
    }

    static class ReittiMagicFilter extends OncePerRequestFilter {
        @Override
        protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
                throws ServletException, IOException {
            chain.doFilter(req, res);
        }
    }

    static class ReittiTokenFilter extends OncePerRequestFilter {
        @Override
        protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
                throws ServletException, IOException {
            String tok = req.getHeader("X-API-Token");
            if (tok == null) {
                String auth = req.getHeader("Authorization");
                if (auth != null && auth.startsWith("Bearer ")) {
                    tok = auth.substring(7);
                }
            }
            if ("valid-api-token".equals(tok) || "valid-bearer-token".equals(tok)) {
                UsernamePasswordAuthenticationToken auth = new UsernamePasswordAuthenticationToken(
                    "tokenuser", null, List.of(new SimpleGrantedAuthority("ROLE_USER")));
                SecurityContextHolder.getContext().setAuthentication(auth);
            }
            chain.doFilter(req, res);
        }
    }

    static class ReittiUrlTokenFilter extends OncePerRequestFilter {
        @Override
        protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
                throws ServletException, IOException {
            String tok = req.getParameter("token");
            if ("valid-url-token".equals(tok)) {
                UsernamePasswordAuthenticationToken auth = new UsernamePasswordAuthenticationToken(
                    "urluser", null, List.of(new SimpleGrantedAuthority("ROLE_USER")));
                SecurityContextHolder.getContext().setAuthentication(auth);
            }
            chain.doFilter(req, res);
        }
    }

    static class ReittiSetupFilter implements Filter {
        private final AtomicBoolean needed;

        ReittiSetupFilter(AtomicBoolean needed) {
            this.needed = needed;
        }

        @Override
        public void doFilter(ServletRequest request, ServletResponse response, FilterChain chain)
                throws IOException, ServletException {
            HttpServletRequest req = (HttpServletRequest) request;
            HttpServletResponse res = (HttpServletResponse) response;
            String uri = req.getRequestURI();
            if (uri.contains("/setup") || uri.contains("/css") || uri.contains("/actuator/health")) {
                chain.doFilter(request, response);
                return;
            }
            if (needed.get()) {
                res.sendRedirect("/setup");
                return;
            }
            chain.doFilter(request, response);
        }
    }

    static class ReittiLoginThrottleFilter extends OncePerRequestFilter {
        @Override
        protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
                throws ServletException, IOException {
            chain.doFilter(req, res);
        }
    }

    static class ReittiCsrfCookieFilter extends OncePerRequestFilter {
        private final CsrfTokenRepository repo;

        ReittiCsrfCookieFilter(CsrfTokenRepository repo) {
            this.repo = repo;
        }

        @Override
        protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
                throws ServletException, IOException {
            CsrfToken token = (CsrfToken) req.getAttribute(CsrfToken.class.getName());
            if (token != null) {
                String value = token.getToken();
                if (StringUtils.hasText(value) && !value.equals(cookieToken(req))) {
                    repo.saveToken(token, req, res);
                }
            }
            chain.doFilter(req, res);
        }

        private String cookieToken(HttpServletRequest req) {
            Cookie[] cookies = req.getCookies();
            if (cookies == null) {
                return null;
            }
            return Arrays.stream(cookies)
                .filter(c -> "XSRF-TOKEN".equals(c.getName()))
                .map(Cookie::getValue)
                .findFirst()
                .orElse(null);
        }
    }

    static class ReittiEntryPoint implements AuthenticationEntryPoint {
        @Override
        public void commence(HttpServletRequest req, HttpServletResponse res, AuthenticationException ex)
                throws IOException {
            if ("true".equals(req.getHeader("HX-Request"))) {
                res.setHeader("HX-Redirect", "/login");
                res.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
            } else if (req.getRequestURI().startsWith("/api/")) {
                res.sendError(HttpServletResponse.SC_UNAUTHORIZED, "Unauthorized");
            } else {
                res.sendRedirect("/login");
            }
        }
    }

    @Bean
    SecurityFilterChain reittiFilterChain(HttpSecurity http, CsrfTokenRepository csrfTokenRepository) throws Exception {
        ReittiSessionValFilter sessionValFilter = new ReittiSessionValFilter();
        ReittiMagicFilter magicFilter = new ReittiMagicFilter();
        ReittiTokenFilter tokenFilter = new ReittiTokenFilter();
        ReittiUrlTokenFilter urlTokenFilter = new ReittiUrlTokenFilter();
        ReittiSetupFilter setupFilter = new ReittiSetupFilter(setupNeeded);

        http
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/login", "/access", "/error").permitAll()
                .requestMatchers("/css/**", "/setup/**", "/actuator/health").permitAll()
                .requestMatchers("/api/v1/reitti-integration/notify/**").permitAll()
                .requestMatchers("/").hasAnyRole("ADMIN", "USER", "FULL_ACCESS", "ONLY_LIVE")
                .requestMatchers(HttpMethod.GET, "/api/v1/visits/**").hasAnyRole("ADMIN", "USER", "FULL_ACCESS", "ONLY_LIVE")
                .requestMatchers("/settings/logging", "/settings/logging/**").hasRole("ADMIN")
                .requestMatchers("/settings/**").hasAnyRole("ADMIN", "USER")
                .requestMatchers(HttpMethod.POST, "/memories", "/memories/*").hasAnyRole("ADMIN", "USER")
                .requestMatchers(HttpMethod.DELETE, "/memories/*").hasAnyRole("ADMIN", "USER")
                .requestMatchers("/memories/{id}", "/memories/fragments/empty").hasAnyRole("ADMIN", "USER", "MEMORY_VIEW_ONLY")
                .requestMatchers("/api/v1/tiles/**").authenticated()
                .anyRequest().hasAnyRole("ADMIN", "USER")
            )
            .addFilterBefore(sessionValFilter, AuthorizationFilter.class)
            .addFilterBefore(magicFilter, ReittiSessionValFilter.class)
            .addFilterBefore(tokenFilter, ReittiMagicFilter.class)
            .addFilterBefore(urlTokenFilter, ReittiTokenFilter.class)
            .addFilterBefore(setupFilter, ReittiSessionValFilter.class)
            .addFilterBefore(new ReittiLoginThrottleFilter(), UsernamePasswordAuthenticationFilter.class)
            .addFilterAfter(new ReittiCsrfCookieFilter(csrfTokenRepository), CsrfFilter.class)
            .csrf(csrf -> csrf
                .csrfTokenRepository(csrfTokenRepository)
                .csrfTokenRequestHandler(new CsrfTokenRequestAttributeHandler())
                .ignoringRequestMatchers(
                    tokenAuthenticatedRequest(),
                    PathPatternRequestMatcher.withDefaults().matcher("/api/v1/reitti-integration/notify/**")))
            .formLogin(form -> form
                .loginPage("/login")
                .successHandler((req, res, auth) -> res.sendRedirect("/")))
            .exceptionHandling(eh -> eh.authenticationEntryPoint(new ReittiEntryPoint()))
            .logout(logout -> logout
                .deleteCookies("JSESSIONID", "remember-me", "XSRF-TOKEN")
                .permitAll());

        return http.build();
    }
}
