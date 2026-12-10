// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import java.util.ArrayList;
import java.util.List;

import java.io.IOException;

import jakarta.servlet.Filter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletResponse;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.context.event.EventListener;
import org.springframework.core.annotation.Order;
import org.springframework.security.authentication.event.AbstractAuthenticationEvent;
import org.springframework.security.authentication.event.AbstractAuthenticationFailureEvent;
import org.springframework.security.authentication.event.LogoutSuccessEvent;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.access.intercept.AuthorizationFilter;
import org.springframework.stereotype.Component;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfTokenRequestAttributeHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Form login, as the pilot (reitti) uses it: a custom login page, the
 * saved request, success and failure handlers (the default ones, URLs,
 * and the application's own), CSRF in a cookie with the plain request
 * handler and its rotation at login, session fixation protection,
 * logout with permitAll and deleteCookies, hasAnyRole, and the
 * authentication events an application listener receives.
 */
@Configuration
@Profile("form")
public class FormConfig {

    /** Every authentication event, in order; GET /events returns and clears them. */
    @RestController
    @Profile("form")
    public static class EventLog {
        private final List<String> events = new ArrayList<>();

        @EventListener
        public synchronized void on(AbstractAuthenticationEvent event) {
            String line = event.getClass().getSimpleName() + " " + event.getAuthentication().getName();
            if (event instanceof AbstractAuthenticationFailureEvent failure) {
                line += " " + failure.getException().getClass().getSimpleName();
            }
            this.events.add(line);
        }

        @EventListener
        public synchronized void onLogout(LogoutSuccessEvent event) {
            // A LogoutSuccessEvent is an AbstractAuthenticationEvent: logged above.
        }

        @GetMapping("/events")
        public synchronized String events() {
            String out = String.join("\n", this.events);
            this.events.clear();
            return "events:\n" + out;
        }
    }

    /**
     * A plain Filter that is a bean and is also placed in a chain, as the
     * pilot's SetupFilter is: Spring Boot registers it as a servlet filter
     * of its own (REQUEST dispatches), and the chain runs it again, on
     * the error dispatch too. It marks the response each time it runs.
     */
    @Component
    @Profile("form")
    public static class BeanFilter implements Filter {
        @Override
        public void doFilter(ServletRequest request, ServletResponse response, FilterChain chain)
                throws IOException, ServletException {
            ((HttpServletResponse) response).addHeader("X-Bean-Filter", request.getDispatcherType().name());
            chain.doFilter(request, response);
        }
    }

    @Bean
    @Order(1)
    SecurityFilterChain formCookie(HttpSecurity http, BeanFilter beanFilter) throws Exception {
        http.securityMatcher("/a/**")
            .csrf(c -> c.csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse())
                .csrfTokenRequestHandler(new CsrfTokenRequestAttributeHandler()))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/a/csrf", "/a/open/**").permitAll()
                .requestMatchers("/a/admin/**").hasAnyRole("ADMIN", "STAFF")
                .requestMatchers("/a/user/**").hasRole("USER")
                .anyRequest().authenticated())
            .formLogin(f -> f.loginPage("/a/login").permitAll())
            .logout(l -> l.logoutUrl("/a/logout").deleteCookies("JSESSIONID", "XSRF-TOKEN").permitAll())
            .addFilterBefore(beanFilter, AuthorizationFilter.class);
        return http.build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain formSession(HttpSecurity http) throws Exception {
        http.securityMatcher("/b/**")
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/b/csrf", "/b/signin").permitAll()
                .anyRequest().authenticated())
            .formLogin(f -> f.loginPage("/b/signin")
                .loginProcessingUrl("/b/do-login")
                .usernameParameter("u")
                .passwordParameter("p")
                .defaultSuccessUrl("/b/home", true)
                .failureUrl("/b/signin?bad"));
        return http.build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain formHandlers(HttpSecurity http) throws Exception {
        http.securityMatcher("/c/**")
            .csrf(c -> c.disable())
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/c/login").permitAll()
                .requestMatchers("/c/admin/**").hasRole("ADMIN")
                .anyRequest().hasAnyRole("ADMIN", "USER"))
            .formLogin(f -> f.loginPage("/c/login")
                .successHandler((request, response, authentication) -> response.sendRedirect("/c/landing"))
                .failureHandler((request, response, exception) -> {
                    response.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
                    response.setContentType("text/plain");
                    response.getWriter().write("failed " + exception.getClass().getSimpleName());
                }))
            .exceptionHandling(e -> e.authenticationEntryPoint((request, response, ex) -> {
                if ("true".equals(request.getHeader("HX-Request"))) {
                    response.setHeader("HX-Redirect", "/c/login");
                    response.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
                } else if (request.getRequestURI().startsWith("/c/api/")) {
                    response.sendError(HttpServletResponse.SC_UNAUTHORIZED, "Unauthorized");
                } else {
                    response.sendRedirect("/c/login");
                }
            }))
            .logout(l -> l.logoutUrl("/c/logout").permitAll());
        return http.build();
    }

    @Bean
    @Order(4)
    SecurityFilterChain formRest(HttpSecurity http) throws Exception {
        http.csrf(c -> c.disable())
            .authorizeHttpRequests(auth -> auth.anyRequest().permitAll());
        return http.build();
    }
}
