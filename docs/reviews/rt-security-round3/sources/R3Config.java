// Round-3 review configuration. Not part of the pack. Written only in the
// reviewer's scratch copy of the recorder.

package recorder.config;

import java.util.List;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.web.cors.CorsConfiguration;
import org.springframework.web.cors.CorsConfigurationSource;
import org.springframework.web.cors.UrlBasedCorsConfigurationSource;

/**
 * Chains the committed fixtures do not contain: first-match ordering, two
 * chains under one securityMatcher prefix, method-specific rules, role
 * prefix, CSRF repositories, form-login saved requests, session policies,
 * header writers and CORS.
 */
@Configuration
@Profile("r3")
public class R3Config {
    @Bean
    @Order(1)
    SecurityFilterChain zSecret(HttpSecurity http) throws Exception {
        return http.securityMatcher("/z/secret/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a.anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults())
            .build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain zOpen(HttpSecurity http) throws Exception {
        return http.securityMatcher("/z/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll())
            .build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain rules(HttpSecurity http) throws Exception {
        return http.securityMatcher("/rules/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a
                .requestMatchers(HttpMethod.GET, "/rules/method").permitAll()
                .requestMatchers(HttpMethod.POST, "/rules/method").authenticated()
                .requestMatchers("/rules/admin/**").denyAll()
                .requestMatchers("/rules/**").permitAll()
                .requestMatchers("/rules/late").authenticated()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults())
            .build();
    }

    @Bean
    @Order(4)
    SecurityFilterChain paths(HttpSecurity http) throws Exception {
        return http.securityMatcher("/paths/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a
                .requestMatchers("/paths/exact").permitAll()
                .requestMatchers("/paths/var/{id}").permitAll()
                .requestMatchers("/paths/end/**").denyAll()
                .requestMatchers("/paths/trail/").denyAll()
                .requestMatchers("/paths/**").permitAll()
                .anyRequest().denyAll())
            .build();
    }

    @Bean
    @Order(5)
    SecurityFilterChain authz(HttpSecurity http) throws Exception {
        return http.securityMatcher("/authz/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a
                .requestMatchers("/authz/open").permitAll()
                .requestMatchers("/authz/role").hasRole("USER")
                .requestMatchers("/authz/authority").hasAuthority("ROLE_USER")
                .requestMatchers("/authz/authoritybare").hasAuthority("USER")
                .requestMatchers("/authz/staff").hasAnyRole("ADMIN", "STAFF")
                .requestMatchers("/authz/perm").hasAuthority("perm:read")
                .anyRequest().denyAll())
            .httpBasic(Customizer.withDefaults())
            .build();
    }

    @Bean
    @Order(6)
    SecurityFilterChain headers(HttpSecurity http) throws Exception {
        return http.securityMatcher("/hdr/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll())
            .headers(h -> h
                .frameOptions(f -> f.deny())
                .contentSecurityPolicy(c -> c.policyDirectives("default-src 'self'"))
                .contentTypeOptions(Customizer.withDefaults())
                .cacheControl(Customizer.withDefaults())
                .httpStrictTransportSecurity(s -> s.includeSubDomains(true).maxAgeInSeconds(31536000))
                .referrerPolicy(r -> r.policy(org.springframework.security.web.header.writers.ReferrerPolicyHeaderWriter.ReferrerPolicy.NO_REFERRER))
                .permissionsPolicyHeader(p -> p.policy("camera=()")))
            .build();
    }

    @Bean
    @Order(7)
    SecurityFilterChain csrfSession(HttpSecurity http) throws Exception {
        return http.securityMatcher("/csrfses/**")
            .csrf(csrf -> csrf.ignoringRequestMatchers("/csrfses/ignore"))
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.IF_REQUIRED))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll())
            .build();
    }

    @Bean
    @Order(8)
    SecurityFilterChain csrfCookie(HttpSecurity http) throws Exception {
        return http.securityMatcher("/csrfck/**")
            .csrf(csrf -> csrf.csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse()))
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll())
            .build();
    }

    @Bean
    @Order(9)
    SecurityFilterChain form(HttpSecurity http) throws Exception {
        return http.securityMatcher("/login/**")
            .authorizeHttpRequests(a -> a
                .requestMatchers("/login/private").authenticated()
                .anyRequest().permitAll())
            .formLogin(f -> f
                .loginPage("/login/page")
                .loginProcessingUrl("/login/go")
                .usernameParameter("u")
                .passwordParameter("p")
                .defaultSuccessUrl("/login/home", false)
                .failureUrl("/login/page?error")
                .permitAll())
            .logout(l -> l
                .logoutUrl("/login/out")
                .logoutSuccessUrl("/login/page?out")
                .deleteCookies("JSESSIONID")
                .permitAll())
            .build();
    }

    @Bean
    @Order(10)
    SecurityFilterChain stateless(HttpSecurity http) throws Exception {
        return http.securityMatcher("/stateless/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a.anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults())
            .build();
    }

    @Bean
    @Order(11)
    SecurityFilterChain always(HttpSecurity http) throws Exception {
        return http.securityMatcher("/always/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.ALWAYS))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll())
            .build();
    }

    @Bean
    @Order(12)
    SecurityFilterChain cors(HttpSecurity http) throws Exception {
        return http.securityMatcher("/cors/**")
            .csrf(csrf -> csrf.disable())
            .cors(Customizer.withDefaults())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll())
            .build();
    }

    @Bean
    @Order(100)
    SecurityFilterChain rest(HttpSecurity http) throws Exception {
        return http.securityMatcher("/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(a -> a
                .requestMatchers("/error").permitAll()
                .anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults())
            .build();
    }

    @Bean
    CorsConfigurationSource corsConfigurationSource() {
        CorsConfiguration c = new CorsConfiguration();
        c.setAllowedOrigins(List.of("http://example.test"));
        c.setAllowedMethods(List.of("GET", "POST", "OPTIONS"));
        c.setAllowCredentials(true);
        UrlBasedCorsConfigurationSource source = new UrlBasedCorsConfigurationSource();
        source.registerCorsConfiguration("/cors/**", c);
        return source;
    }

}
