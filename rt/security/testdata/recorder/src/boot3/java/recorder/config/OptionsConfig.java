// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import java.util.List;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.security.authentication.ProviderManager;
import org.springframework.security.authentication.dao.DaoAuthenticationProvider;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.WebSecurityCustomizer;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.provisioning.InMemoryUserDetailsManager;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.HttpStatusEntryPoint;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.HttpSessionCsrfTokenRepository;
import org.springframework.security.web.header.writers.CrossOriginEmbedderPolicyHeaderWriter.CrossOriginEmbedderPolicy;
import org.springframework.security.web.header.writers.CrossOriginOpenerPolicyHeaderWriter.CrossOriginOpenerPolicy;
import org.springframework.security.web.header.writers.CrossOriginResourcePolicyHeaderWriter.CrossOriginResourcePolicy;

import recorder.JsonEntryPoint;

/** Options that the earlier configurations did not reach. */
@Configuration
@Profile("options")
public class OptionsConfig {
    @Bean
    WebSecurityCustomizer ignoring() {
        return (web) -> web.ignoring().requestMatchers("/f/ignored/**");
    }

    private static InMemoryUserDetailsManager local() {
        return new InMemoryUserDetailsManager(User.withUsername("local").password("{noop}pw").roles("LOCAL").build());
    }

    /** A matcher lambda for the chain, a cookie token repository with its names set, a CSRF requirement of the application's, an entry point for some requests, header policies, an anonymous key. */
    @Bean
    @Order(1)
    SecurityFilterChain a(HttpSecurity http) throws Exception {
        CookieCsrfTokenRepository tokens = new CookieCsrfTokenRepository();
        tokens.setCookieName("TOK");
        tokens.setHeaderName("X-TOK");
        tokens.setParameterName("tok");
        tokens.setCookiePath("/a");
        http.securityMatcher(request -> request.getRequestURI().startsWith("/a/"))
            .csrf(csrf -> csrf
                .csrfTokenRepository(tokens)
                .requireCsrfProtectionMatcher(request -> request.getHeader("X-Protect") != null))
            .exceptionHandling(ex -> ex.defaultAuthenticationEntryPointFor(
                new HttpStatusEntryPoint(HttpStatus.I_AM_A_TEAPOT), request -> request.getHeader("X-Tea") != null))
            .headers(headers -> headers
                .httpStrictTransportSecurity(hsts -> hsts.preload(true))
                .crossOriginOpenerPolicy(coop -> coop.policy(CrossOriginOpenerPolicy.SAME_ORIGIN))
                .crossOriginEmbedderPolicy(coep -> coep.policy(CrossOriginEmbedderPolicy.REQUIRE_CORP))
                .crossOriginResourcePolicy(corp -> corp.policy(CrossOriginResourcePolicy.SAME_SITE)))
            .anonymous(anonymous -> anonymous.key("a-key"))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/a/open/**", "/a/csrf").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    /** Logout by a matcher, with a handler, keeping the session and the authentication; users of the chain's own. */
    @Bean
    @Order(2)
    SecurityFilterChain b(HttpSecurity http) throws Exception {
        http.securityMatcher("/b/**")
            .csrf(csrf -> csrf.disable())
            .userDetailsService(local())
            .logout(logout -> logout
                .logoutRequestMatcher(request -> request.getRequestURI().endsWith("/b/bye"))
                .addLogoutHandler((request, response, authentication) ->
                    response.addHeader("X-Logout", authentication == null ? "nobody" : authentication.getName()))
                .invalidateHttpSession(false)
                .clearAuthentication(false))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/b/open/**").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    /** The session token repository with its names set. */
    @Bean
    @Order(3)
    SecurityFilterChain c(HttpSecurity http) throws Exception {
        HttpSessionCsrfTokenRepository tokens = new HttpSessionCsrfTokenRepository();
        tokens.setHeaderName("X-C");
        tokens.setParameterName("c");
        tokens.setSessionAttributeName("CTOK");
        http.securityMatcher("/c/**")
            .csrf(csrf -> csrf.csrfTokenRepository(tokens))
            .authorizeHttpRequests(auth -> auth.anyRequest().permitAll());
        return http.build();
    }

    /** An AuthenticationManager of the chain's own, whose provider does not hide an unknown user. */
    @Bean
    @Order(4)
    SecurityFilterChain d(HttpSecurity http, UserDetailsService users) throws Exception {
        DaoAuthenticationProvider provider = new DaoAuthenticationProvider(users);
        provider.setHideUserNotFoundExceptions(false);
        http.securityMatcher("/d/**")
            .csrf(csrf -> csrf.disable())
            .authenticationManager(new ProviderManager(provider))
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .httpBasic(basic -> basic.authenticationEntryPoint(new JsonEntryPoint("d")));
        return http.build();
    }

    /** A provider of the chain's own in front of the global manager. */
    @Bean
    @Order(5)
    SecurityFilterChain e(HttpSecurity http) throws Exception {
        http.securityMatcher("/e/**")
            .csrf(csrf -> csrf.disable())
            .authenticationProvider(new DaoAuthenticationProvider(local()))
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .httpBasic(basic -> basic.authenticationEntryPoint(new JsonEntryPoint("e")));
        return http.build();
    }

    /** Everything under /f, some of it ignored by the WebSecurityCustomizer. */
    @Bean
    @Order(6)
    SecurityFilterChain f(HttpSecurity http) throws Exception {
        http.securityMatcher("/f/**")
            .csrf(csrf -> csrf.disable())
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults());
        return http.build();
    }
}
