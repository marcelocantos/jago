// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package probe;

import java.util.List;

import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.authentication.AuthenticationManager;
import org.springframework.security.authentication.AuthenticationProvider;
import org.springframework.security.authentication.BadCredentialsException;
import org.springframework.security.authentication.ProviderManager;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.authentication.dao.DaoAuthenticationProvider;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.authentication.configuration.AuthenticationConfiguration;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.authority.AuthorityUtils;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.core.userdetails.UserDetails;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.core.userdetails.UsernameNotFoundException;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.provisioning.InMemoryUserDetailsManager;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.Http403ForbiddenEntryPoint;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfTokenRequestAttributeHandler;

/** The members a configuration, a login endpoint and a service commonly use. */
public class DslProbe {
    public SecurityFilterChain api(HttpSecurity http, AuthenticationProvider provider) throws Exception {
        http.securityMatcher("/api/**")
            .csrf(csrf -> csrf.disable())
            .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/api/public/**").permitAll()
                .requestMatchers("/api/admin/**").hasRole("ADMIN")
                .requestMatchers("/api/staff/**").hasAnyRole("ADMIN", "STAFF")
                .requestMatchers("/api/read").hasAuthority("perm:read")
                .requestMatchers("/api/rw").hasAnyAuthority("perm:read", "perm:write")
                .requestMatchers("/api/never").denyAll()
                .anyRequest().authenticated())
            .headers(headers -> headers
                .frameOptions(frame -> frame.sameOrigin())
                .contentSecurityPolicy(csp -> csp.policyDirectives("default-src 'self'"))
                .httpStrictTransportSecurity(hsts -> hsts.includeSubDomains(false).maxAgeInSeconds(600)))
            .authenticationProvider(provider)
            .httpBasic(basic -> basic.realmName("api"));
        return http.build();
    }

    public SecurityFilterChain web(HttpSecurity http, UserDetailsService users) throws Exception {
        http.csrf(csrf -> csrf
                .csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse())
                .csrfTokenRequestHandler(new CsrfTokenRequestAttributeHandler())
                .ignoringRequestMatchers("/hook/**"))
            .cors(Customizer.withDefaults())
            .anonymous(anonymous -> anonymous.disable())
            .logout(logout -> logout.logoutUrl("/out").logoutSuccessUrl("/bye"))
            .exceptionHandling(ex -> ex.authenticationEntryPoint(new Http403ForbiddenEntryPoint()))
            .userDetailsService(users)
            .authorizeHttpRequests(auth -> auth.anyRequest().permitAll());
        return http.build();
    }

    public AuthenticationManager manager(AuthenticationConfiguration configuration) throws Exception {
        return configuration.getAuthenticationManager();
    }

    public AuthenticationManager ownManager(UserDetailsService users, PasswordEncoder encoder) {
        DaoAuthenticationProvider provider = new DaoAuthenticationProvider(users);
        provider.setPasswordEncoder(encoder);
        return new ProviderManager(provider);
    }

    public String login(AuthenticationManager manager, String name, String password) {
        try {
            Authentication result = manager.authenticate(new UsernamePasswordAuthenticationToken(name, password));
            SecurityContextHolder.getContext().setAuthentication(result);
            return result.getName();
        } catch (BadCredentialsException e) {
            return "bad: " + e.getMessage();
        }
    }

    public String who() {
        Authentication a = SecurityContextHolder.getContext().getAuthentication();
        if (a == null || !a.isAuthenticated()) {
            return "none";
        }
        StringBuilder b = new StringBuilder(a.getName());
        for (GrantedAuthority g : a.getAuthorities()) {
            b.append(' ').append(g.getAuthority());
        }
        Object principal = a.getPrincipal();
        if (principal instanceof UserDetails) {
            b.append(' ').append(((UserDetails) principal).getUsername());
        }
        return b.toString();
    }

    public void become(String name) {
        SecurityContextHolder.getContext().setAuthentication(
            new UsernamePasswordAuthenticationToken(name, null, AuthorityUtils.createAuthorityList("ROLE_A", "ROLE_B")));
    }

    public void forget() {
        SecurityContextHolder.clearContext();
    }

    public UserDetailsService inMemory() {
        UserDetails user = User.withUsername("user").password("{noop}password").roles("USER").build();
        UserDetails admin = User.builder().username("admin").password("{noop}admin").authorities("ROLE_ADMIN").disabled(false).build();
        return new InMemoryUserDetailsManager(user, admin);
    }

    public boolean passwords(String raw) {
        PasswordEncoder encoder = PasswordEncoderFactories.createDelegatingPasswordEncoder();
        String hash = encoder.encode(raw);
        return encoder.matches(raw, hash) && !encoder.upgradeEncoding(hash);
    }

    public void refuse(boolean authenticated) {
        if (!authenticated) {
            throw new BadCredentialsException("who are you");
        }
        throw new AccessDeniedException("not you");
    }

    /** An application's own UserDetailsService. */
    public static class Users implements UserDetailsService {
        @Override
        public UserDetails loadUserByUsername(String username) throws UsernameNotFoundException {
            if (!username.equals("known")) {
                throw new UsernameNotFoundException("no user " + username);
            }
            return new User(username, "{noop}secret", List.of(new SimpleGrantedAuthority("ROLE_USER")));
        }
    }
}
