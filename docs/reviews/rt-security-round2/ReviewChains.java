package probe;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.header.writers.ReferrerPolicyHeaderWriter.ReferrerPolicy;

@Configuration
public class ReviewChains {
    private SecurityFilterChain chain(HttpSecurity http, String prefix, String policy, String header) throws Exception {
        http.securityMatcher(prefix + "/**").csrf(c -> c.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .httpBasic(Customizer.withDefaults());
        http.authorizeHttpRequests(r -> {
            r.requestMatchers(prefix + "/public/**").permitAll();
            switch (policy) {
                case "open" -> r.anyRequest().permitAll();
                case "signed" -> r.anyRequest().authenticated();
                case "user" -> r.anyRequest().hasRole("USER");
                case "staff" -> r.anyRequest().hasAnyRole("ADMIN", "STAFF");
                case "read" -> r.anyRequest().hasAuthority("perm:read");
                default -> throw new IllegalArgumentException(policy);
            }
        });
        http.headers(h -> {
            switch (header) {
                case "frame" -> h.frameOptions(f -> f.sameOrigin());
                case "csp" -> h.contentSecurityPolicy(c -> c.policyDirectives("default-src 'self'"));
                case "referrer" -> h.referrerPolicy(r -> r.policy(ReferrerPolicy.SAME_ORIGIN));
                case "permissions" -> h.permissionsPolicyHeader(p -> p.policy("camera=()"));
                case "defaults" -> { }
                default -> throw new IllegalArgumentException(header);
            }
        });
        return http.build();
    }

    @Bean
    @Order(1)
    SecurityFilterChain openDefaults(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/open/defaults", "open", "defaults");
    }

    @Bean
    @Order(2)
    SecurityFilterChain openFrame(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/open/frame", "open", "frame");
    }

    @Bean
    @Order(3)
    SecurityFilterChain openCsp(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/open/csp", "open", "csp");
    }

    @Bean
    @Order(4)
    SecurityFilterChain openReferrer(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/open/referrer", "open", "referrer");
    }

    @Bean
    @Order(5)
    SecurityFilterChain openPermissions(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/open/permissions", "open", "permissions");
    }

    @Bean
    @Order(6)
    SecurityFilterChain signedDefaults(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/signed/defaults", "signed", "defaults");
    }

    @Bean
    @Order(7)
    SecurityFilterChain signedFrame(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/signed/frame", "signed", "frame");
    }

    @Bean
    @Order(8)
    SecurityFilterChain signedCsp(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/signed/csp", "signed", "csp");
    }

    @Bean
    @Order(9)
    SecurityFilterChain signedReferrer(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/signed/referrer", "signed", "referrer");
    }

    @Bean
    @Order(10)
    SecurityFilterChain signedPermissions(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/signed/permissions", "signed", "permissions");
    }

    @Bean
    @Order(11)
    SecurityFilterChain userDefaults(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/user/defaults", "user", "defaults");
    }

    @Bean
    @Order(12)
    SecurityFilterChain userFrame(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/user/frame", "user", "frame");
    }

    @Bean
    @Order(13)
    SecurityFilterChain userCsp(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/user/csp", "user", "csp");
    }

    @Bean
    @Order(14)
    SecurityFilterChain userReferrer(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/user/referrer", "user", "referrer");
    }

    @Bean
    @Order(15)
    SecurityFilterChain userPermissions(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/user/permissions", "user", "permissions");
    }

    @Bean
    @Order(16)
    SecurityFilterChain staffDefaults(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/staff/defaults", "staff", "defaults");
    }

    @Bean
    @Order(17)
    SecurityFilterChain staffFrame(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/staff/frame", "staff", "frame");
    }

    @Bean
    @Order(18)
    SecurityFilterChain staffCsp(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/staff/csp", "staff", "csp");
    }

    @Bean
    @Order(19)
    SecurityFilterChain staffReferrer(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/staff/referrer", "staff", "referrer");
    }

    @Bean
    @Order(20)
    SecurityFilterChain staffPermissions(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/staff/permissions", "staff", "permissions");
    }

    @Bean
    @Order(21)
    SecurityFilterChain readDefaults(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/read/defaults", "read", "defaults");
    }

    @Bean
    @Order(22)
    SecurityFilterChain readFrame(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/read/frame", "read", "frame");
    }

    @Bean
    @Order(23)
    SecurityFilterChain readCsp(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/read/csp", "read", "csp");
    }

    @Bean
    @Order(24)
    SecurityFilterChain readReferrer(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/read/referrer", "read", "referrer");
    }

    @Bean
    @Order(25)
    SecurityFilterChain readPermissions(HttpSecurity http) throws Exception {
        return chain(http, "/api/review/read/permissions", "read", "permissions");
    }
}
