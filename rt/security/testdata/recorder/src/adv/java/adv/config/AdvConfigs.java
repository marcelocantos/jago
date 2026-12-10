// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv.config;

import java.util.List;
import javax.sql.DataSource;

import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.authentication.builders.AuthenticationManagerBuilder;
import org.springframework.security.config.annotation.method.configuration.EnableMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfTokenRequestAttributeHandler;
import org.springframework.security.web.header.writers.CrossOriginEmbedderPolicyHeaderWriter;
import org.springframework.security.web.header.writers.CrossOriginOpenerPolicyHeaderWriter;
import org.springframework.security.web.header.writers.CrossOriginResourcePolicyHeaderWriter;
import org.springframework.security.web.header.writers.ReferrerPolicyHeaderWriter;
import org.springframework.web.cors.CorsConfiguration;
import org.springframework.web.cors.UrlBasedCorsConfigurationSource;

public class AdvConfigs {

    @Configuration
    @Profile("adv-rules")
    static class RulesConfig {
        @Bean
        SecurityFilterChain rulesChain(HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error").permitAll()
                    .requestMatchers("/overlap/open/**").permitAll()
                    .requestMatchers("/overlap/open/secret").hasRole("ADMIN")
                    .requestMatchers("/overlap/tight/secret").hasRole("ADMIN")
                    .requestMatchers("/overlap/tight/**").permitAll()
                    .requestMatchers(HttpMethod.POST, "/mpath/**").hasRole("ADMIN")
                    .requestMatchers(HttpMethod.GET, "/mpath/**").permitAll()
                    .requestMatchers(HttpMethod.PUT).hasRole("ADMIN")
                    .requestMatchers(HttpMethod.PATCH).denyAll()
                    .requestMatchers("/slash/exact").hasRole("ADMIN")
                    .requestMatchers("/slash/dir/").hasRole("ADMIN")
                    .requestMatchers("/slash/star/*").permitAll()
                    .requestMatchers("/slash/prefix*").permitAll()
                    .requestMatchers("/slash/q?").permitAll()
                    .requestMatchers("/slash/protect/q?").hasRole("ADMIN")
                    .requestMatchers("/slash/protect/**").permitAll()
                    .requestMatchers("/slash/var/{id}").permitAll()
                    .requestMatchers("/slash/num/{id:\\d+}").permitAll()
                    .requestMatchers("/slash/MixedCase").hasRole("ADMIN")
                    .requestMatchers("/slash/rest/{*tail}").permitAll()
                    .anyRequest().denyAll())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-context")
    static class ContextConfig {
        @Bean
        SecurityFilterChain contextChain(HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error", "/public/**").permitAll()
                    .requestMatchers("/admin/exact").hasRole("ADMIN")
                    .requestMatchers("/admin/dir/").hasRole("ADMIN")
                    .anyRequest().authenticated())
                .logout(l -> l.logoutUrl("/signout").logoutSuccessUrl("/public/bye").permitAll())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-chains")
    static class ChainsConfig {
        @Bean
        @Order(1)
        SecurityFilterChain looseFirst(HttpSecurity http) throws Exception {
            http.securityMatcher("/loose/**")
                .csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth.anyRequest().permitAll())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(2)
        SecurityFilterChain strictShadowed(HttpSecurity http) throws Exception {
            http.securityMatcher("/loose/secret/**")
                .csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth.anyRequest().denyAll())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(3)
        SecurityFilterChain strictFirst(HttpSecurity http) throws Exception {
            http.securityMatcher("/strict/secret/**")
                .csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth.anyRequest().hasRole("ADMIN"))
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(4)
        SecurityFilterChain looseSecond(HttpSecurity http) throws Exception {
            http.securityMatcher("/strict/**")
                .csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth.anyRequest().permitAll())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(5)
        SecurityFilterChain postOnly(HttpSecurity http) throws Exception {
            http.securityMatchers(m -> m.requestMatchers(HttpMethod.POST, "/only-post/**"))
                .csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth.anyRequest().hasRole("ADMIN"))
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-basic")
    static class BasicConfig {
        @Bean
        @Order(1)
        SecurityFilterChain statelessBasic(HttpSecurity http) throws Exception {
            http.securityMatcher("/stateless/**")
                .csrf(AbstractHttpConfigurer::disable)
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
                .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
                .httpBasic(b -> b.realmName("StatelessRealm"));
            return http.build();
        }

        @Bean
        @Order(2)
        SecurityFilterChain defaultBasic(HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-sessions")
    static class SessionsConfig {
        @Bean
        @Order(1)
        SecurityFilterChain alwaysChain(HttpSecurity http) throws Exception {
            http.securityMatcher("/pol-always/**")
                .csrf(AbstractHttpConfigurer::disable)
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.ALWAYS))
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/pol-always/open/**", "/pol-always/mk").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(2)
        SecurityFilterChain ifReqChain(HttpSecurity http) throws Exception {
            http.securityMatcher("/pol-ifreq/**")
                .csrf(AbstractHttpConfigurer::disable)
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.IF_REQUIRED))
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/pol-ifreq/open/**", "/pol-ifreq/mk").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(3)
        SecurityFilterChain neverChain(HttpSecurity http) throws Exception {
            http.securityMatcher("/pol-never/**")
                .csrf(AbstractHttpConfigurer::disable)
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.NEVER))
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/pol-never/open/**", "/pol-never/mk").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(4)
        SecurityFilterChain statelessChain(HttpSecurity http) throws Exception {
            http.securityMatcher("/pol-stateless/**")
                .csrf(AbstractHttpConfigurer::disable)
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/pol-stateless/open/**", "/pol-stateless/mk").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-csrf-session")
    static class CsrfSessionConfig {
        @Bean
        @Order(1)
        SecurityFilterChain explicitSessionCsrf(HttpSecurity http) throws Exception {
            http.securityMatcher("/sess/**")
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.IF_REQUIRED))
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/sess/csrf", "/sess/open/**").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(2)
        SecurityFilterChain defaultSessionCsrf(HttpSecurity http) throws Exception {
            http.authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error", "/csrf", "/open/**").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-csrf-cookie")
    static class CsrfCookieConfig {
        @Bean
        @Order(1)
        SecurityFilterChain xorCookie(HttpSecurity http) throws Exception {
            http.securityMatcher("/xor/**")
                .csrf(c -> c
                    .csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse())
                    .ignoringRequestMatchers("/xor/hook/**"))
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/xor/csrf", "/xor/open/**", "/xor/hook/**").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(2)
        SecurityFilterChain plainCookie(HttpSecurity http) throws Exception {
            http.securityMatcher("/plain/**")
                .csrf(c -> c
                    .csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse())
                    .csrfTokenRequestHandler(new CsrfTokenRequestAttributeHandler()))
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/plain/csrf", "/plain/open/**").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-cors")
    static class CorsConfig {
        @Bean
        UrlBasedCorsConfigurationSource corsConfigurationSource() {
            UrlBasedCorsConfigurationSource source = new UrlBasedCorsConfigurationSource();

            CorsConfiguration strict = new CorsConfiguration();
            strict.setAllowedOrigins(List.of("https://good.example"));
            strict.setAllowedMethods(List.of("GET", "POST"));
            strict.setAllowedHeaders(List.of("X-Allowed", "Authorization"));
            strict.setExposedHeaders(List.of("X-Exposed"));
            strict.setAllowCredentials(true);
            strict.setMaxAge(300L);
            source.registerCorsConfiguration("/cors/strict/**", strict);
            source.registerCorsConfiguration("/cors/open/**", strict);

            CorsConfiguration pat = new CorsConfiguration();
            pat.setAllowedOriginPatterns(List.of("https://*.app.example:[8443,9443]"));
            pat.setAllowedMethods(List.of("GET", "PUT"));
            pat.setAllowedHeaders(List.of("X-One"));
            pat.setAllowCredentials(true);
            source.registerCorsConfiguration("/cors/pattern/**", pat);

            CorsConfiguration nullOrigin = new CorsConfiguration();
            nullOrigin.setAllowedOrigins(List.of("null"));
            nullOrigin.setAllowedMethods(List.of("GET"));
            source.registerCorsConfiguration("/cors/null/**", nullOrigin);

            return source;
        }

        @Bean
        SecurityFilterChain corsChain(HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                .cors(Customizer.withDefaults())
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error", "/cors/open/**", "/cors/pattern/**", "/cors/null/**", "/cors/none-open/**").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile({ "adv-method", "adv-method-advice" })
    @EnableMethodSecurity(prePostEnabled = true, securedEnabled = true, jsr250Enabled = true)
    static class MethodSecurityConfig {
        @Bean
        SecurityFilterChain methodChain(HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error", "/method/**").permitAll()
                    .requestMatchers("/guarded/**").hasRole("ADMIN")
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-logout")
    static class LogoutConfig {
        @Bean
        @Order(1)
        SecurityFilterChain keepChain(HttpSecurity http) throws Exception {
            http.securityMatcher("/keep/**")
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.IF_REQUIRED))
                .logout(l -> l
                    .logoutUrl("/keep/out")
                    .logoutSuccessUrl("/keep/done")
                    .invalidateHttpSession(false)
                    .clearAuthentication(false)
                    .permitAll())
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/keep/csrf").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Bean
        @Order(2)
        SecurityFilterChain defaultLogoutChain(HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.IF_REQUIRED))
                .logout(l -> l
                    .logoutUrl("/signout")
                    .logoutSuccessUrl("/after-logout")
                    .permitAll())
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-headers")
    static class HeadersConfig {
        @Bean
        SecurityFilterChain headersChain(HttpSecurity http) throws Exception {
            // Unusual configurer order: authorize first, then basic, then csrf off, then headers twice.
            http.authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error", "/hdr/**").permitAll()
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults())
                .csrf(AbstractHttpConfigurer::disable)
                .headers(h -> h
                    .defaultsDisabled()
                    .contentTypeOptions(Customizer.withDefaults())
                    .cacheControl(Customizer.withDefaults())
                    .frameOptions(f -> f.deny())
                    .httpStrictTransportSecurity(hsts -> hsts.maxAgeInSeconds(3600).includeSubDomains(false).preload(true))
                    .contentSecurityPolicy(csp -> csp.policyDirectives("default-src 'none'").reportOnly())
                    .referrerPolicy(r -> r.policy(ReferrerPolicyHeaderWriter.ReferrerPolicy.STRICT_ORIGIN_WHEN_CROSS_ORIGIN))
                    .permissionsPolicyHeader(p -> p.policy("geolocation=()"))
                    .crossOriginOpenerPolicy(c -> c.policy(CrossOriginOpenerPolicyHeaderWriter.CrossOriginOpenerPolicy.SAME_ORIGIN))
                    .crossOriginEmbedderPolicy(c -> c.policy(CrossOriginEmbedderPolicyHeaderWriter.CrossOriginEmbedderPolicy.REQUIRE_CORP))
                    .crossOriginResourcePolicy(c -> c.policy(CrossOriginResourcePolicyHeaderWriter.CrossOriginResourcePolicy.SAME_SITE)))
                .headers(h -> h.frameOptions(f -> f.sameOrigin()));
            return http.build();
        }
    }

    @Configuration
    @Profile("adv-jdbc")
    static class JdbcConfig {
        @Autowired
        private DataSource dataSource;

        @Bean
        PasswordEncoder passwordEncoder() {
            return PasswordEncoderFactories.createDelegatingPasswordEncoder();
        }

        @Bean
        SecurityFilterChain jdbcChain(HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth
                    .requestMatchers("/error").permitAll()
                    .requestMatchers("/admin/**").hasRole("ADMIN")
                    .requestMatchers("/perm/**").hasAuthority("perm:read")
                    .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
            return http.build();
        }

        @Autowired
        void configureGlobal(AuthenticationManagerBuilder auth) throws Exception {
            auth.jdbcAuthentication()
                .dataSource(dataSource)
                .usersByUsernameQuery("select uname, pwd, active from sec_users where uname = ?")
                .authoritiesByUsernameQuery("select uname, auth from sec_auths where uname = ?");
        }
    }
}
