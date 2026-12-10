package advprobe;

import java.util.List;
import javax.sql.DataSource;

import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.security.authentication.AnonymousAuthenticationToken;
import org.springframework.security.authentication.AuthenticationManager;
import org.springframework.security.authentication.AuthenticationProvider;
import org.springframework.security.authentication.ProviderManager;
import org.springframework.security.authentication.dao.DaoAuthenticationProvider;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.authentication.builders.AuthenticationManagerBuilder;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.core.authority.AuthorityUtils;
import org.springframework.security.core.context.SecurityContext;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.core.context.SecurityContextImpl;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.core.userdetails.UserDetails;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.crypto.argon2.Argon2PasswordEncoder;
import org.springframework.security.crypto.bcrypt.BCrypt;
import org.springframework.security.crypto.password.NoOpPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.crypto.password.Pbkdf2PasswordEncoder;
import org.springframework.security.crypto.scrypt.SCryptPasswordEncoder;
import org.springframework.security.provisioning.JdbcUserDetailsManager;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.access.AccessDeniedHandlerImpl;
import org.springframework.security.web.access.expression.WebExpressionAuthorizationManager;
import org.springframework.security.web.authentication.HttpStatusEntryPoint;
import org.springframework.security.web.authentication.www.BasicAuthenticationEntryPoint;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.HttpSessionCsrfTokenRepository;
import org.springframework.security.web.csrf.XorCsrfTokenRequestAttributeHandler;
import org.springframework.security.web.header.writers.ReferrerPolicyHeaderWriter;
import org.springframework.security.web.header.writers.XXssProtectionHeaderWriter;
import org.springframework.security.web.util.matcher.AndRequestMatcher;
import org.springframework.security.web.util.matcher.AnyRequestMatcher;
import org.springframework.security.web.util.matcher.NegatedRequestMatcher;
import org.springframework.security.web.util.matcher.OrRequestMatcher;
import org.springframework.security.web.util.matcher.RequestMatcher;
import org.springframework.web.cors.CorsConfiguration;
import org.springframework.web.cors.CorsConfigurationSource;
import org.springframework.web.cors.UrlBasedCorsConfigurationSource;

/**
 * Reviewer probe exercising 20+ modelled DSL members that DslProbe/PilotProbe do not cover.
 * Methods known to fail model lookup are isolated so every other method actually emits Go
 * and gets compiled by go build.
 */
@SuppressWarnings("deprecation")
public class AdvDslProbe {

    public CorsConfigurationSource corsSource() {
        CorsConfiguration cfg = new CorsConfiguration();
        cfg.setAllowedOrigins(List.of("https://a.example"));
        cfg.addAllowedOrigin("https://b.example");
        cfg.setAllowedOriginPatterns(List.of("https://*.c.example"));
        cfg.addAllowedOriginPattern("https://*.d.example");
        cfg.setAllowedMethods(List.of("GET", "POST"));
        cfg.addAllowedMethod("PUT");
        cfg.setAllowedHeaders(List.of("X-One"));
        cfg.addAllowedHeader("X-Two");
        cfg.setExposedHeaders(List.of("X-Exp"));
        cfg.addExposedHeader("X-Exp2");
        cfg.setAllowCredentials(Boolean.TRUE);
        cfg.setMaxAge(Long.valueOf(600L));
        cfg.applyPermitDefaultValues();
        UrlBasedCorsConfigurationSource src = new UrlBasedCorsConfigurationSource();
        src.registerCorsConfiguration("/api/**", cfg);
        return src;
    }

    public SecurityFilterChain chainA(HttpSecurity http, AuthenticationManager mgr) throws Exception {
        BasicAuthenticationEntryPoint ep = new BasicAuthenticationEntryPoint();
        ep.setRealmName("CustomRealm");
        ep.afterPropertiesSet();

        HttpSessionCsrfTokenRepository sessRepo = new HttpSessionCsrfTokenRepository();
        sessRepo.setHeaderName("X-MY-CSRF");
        sessRepo.setParameterName("_mycsrf");
        sessRepo.setSessionAttributeName("MY_ATTR");

        http.securityMatchers(m -> m.requestMatchers("/t/**"))
            .cors(c -> c.configurationSource(corsSource()))
            .csrf(c -> c
                .csrfTokenRepository(sessRepo)
                .csrfTokenRequestHandler(new XorCsrfTokenRequestAttributeHandler())
                .requireCsrfProtectionMatcher(AnyRequestMatcher.INSTANCE))
            .sessionManagement(s -> s.requireExplicitAuthenticationStrategy(false))
            .anonymous(a -> a.key("k1").principal("guest").authorities("ROLE_GUEST"))
            .logout(l -> l.invalidateHttpSession(false).clearAuthentication(false).permitAll())
            .exceptionHandling(e -> e
                .authenticationEntryPoint(new HttpStatusEntryPoint(HttpStatus.UNAUTHORIZED))
                .accessDeniedHandler(new AccessDeniedHandlerImpl())
                .defaultAuthenticationEntryPointFor(ep, AnyRequestMatcher.INSTANCE))
            .headers(h -> h
                .defaultsDisabled()
                .contentTypeOptions(Customizer.withDefaults())
                .cacheControl(c -> c.disable())
                .frameOptions(f -> f.deny())
                .contentSecurityPolicy(csp -> csp.policyDirectives("default-src 'none'").reportOnly())
                .permissionsPolicyHeader(p -> p.policy("camera=()"))
                .httpStrictTransportSecurity(s -> s.preload(true)))
            .authorizeHttpRequests(auth -> auth
                .requestMatchers("/t/full").fullyAuthenticated()
                .requestMatchers("/t/anon").anonymous()
                .requestMatchers("/t/rem").rememberMe()
                .requestMatchers("/t/notadmin").not().hasRole("ADMIN")
                .requestMatchers("/t/expr").access(new WebExpressionAuthorizationManager("hasRole('ADMIN') or isAuthenticated()"))
                .anyRequest().authenticated())
            .authenticationManager(mgr)
            .httpBasic(b -> b.authenticationEntryPoint(ep));
        return http.build();
    }

    public SecurityFilterChain chainB(HttpSecurity http) throws Exception {
        CookieCsrfTokenRepository cookieRepo = new CookieCsrfTokenRepository();
        cookieRepo.setCookieName("MY-XSRF");
        cookieRepo.setHeaderName("X-MY-XSRF");
        cookieRepo.setParameterName("_xsrf");
        cookieRepo.setCookiePath("/app");
        RequestMatcher combined = new OrRequestMatcher(
            new AndRequestMatcher(AnyRequestMatcher.INSTANCE),
            new NegatedRequestMatcher(AnyRequestMatcher.INSTANCE));
        http.securityMatcher(combined)
            .csrf(c -> c.csrfTokenRepository(cookieRepo).ignoringRequestMatchers(combined))
            .authorizeHttpRequests(a -> a.requestMatchers(combined).permitAll());
        return http.build();
    }

    public void globalAuth(AuthenticationManagerBuilder auth, DataSource ds, UserDetailsService uds,
            AuthenticationProvider prov, PasswordEncoder enc) throws Exception {
        auth.jdbcAuthentication()
            .dataSource(ds)
            .usersByUsernameQuery("select u,p,e from t where u=?")
            .authoritiesByUsernameQuery("select u,a from a where u=?")
            .groupAuthoritiesByUsername("select id,g,a from g where u=?")
            .rolePrefix("R_")
            .passwordEncoder(enc);
        auth.userDetailsService(uds).passwordEncoder(enc);
        auth.authenticationProvider(prov);
    }

    public JdbcUserDetailsManager jdbcManager(DataSource ds) {
        JdbcUserDetailsManager m = new JdbcUserDetailsManager(ds);
        m.setUsersByUsernameQuery("select u,p,e from t where u=?");
        m.setAuthoritiesByUsernameQuery("select u,a from a where u=?");
        m.setRolePrefix("ROLE_");
        return m;
    }

    public boolean encodersAndUsers(UserDetails existing) {
        PasswordEncoder p1 = Pbkdf2PasswordEncoder.defaultsForSpringSecurity_v5_8();
        PasswordEncoder p2 = SCryptPasswordEncoder.defaultsForSpringSecurity_v5_8();
        PasswordEncoder p3 = Argon2PasswordEncoder.defaultsForSpringSecurity_v5_8();
        PasswordEncoder p4 = NoOpPasswordEncoder.getInstance();
        String salt = BCrypt.gensalt("$2a", 4);
        String h = BCrypt.hashpw("pw", salt);
        boolean ok = BCrypt.checkpw("pw", h) && p1 != null && p2 != null && p3 != null && p4.matches("a", "a");

        UserDetails copy = User.withUserDetails(existing)
            .accountExpired(false)
            .accountLocked(false)
            .credentialsExpired(false)
            .build();
        var auths = AuthorityUtils.commaSeparatedStringToAuthorityList("ROLE_A,ROLE_B");
        AnonymousAuthenticationToken anon = new AnonymousAuthenticationToken("k", "p", auths);
        SecurityContext ctx = new SecurityContextImpl(anon);
        SecurityContext empty = SecurityContextHolder.createEmptyContext();
        SecurityContextHolder.setContext(ctx);
        return ok && copy.isEnabled() && empty != null;
    }

    public ProviderManager providers(UserDetailsService uds) {
        DaoAuthenticationProvider dao = new DaoAuthenticationProvider(uds);
        dao.setHideUserNotFoundExceptions(false);
        ProviderManager pm = new ProviderManager(dao);
        pm.setEraseCredentialsAfterAuthentication(false);
        return pm;
    }

    // Isolated methods testing known broken/missing model entries:
    public SecurityFilterChain brokenHttpMethodAndHeaderEnums(HttpSecurity http) throws Exception {
        http.headers(h -> h
                .xssProtection(x -> x.headerValue(XXssProtectionHeaderWriter.HeaderValue.ENABLED_MODE_BLOCK))
                .referrerPolicy(r -> r.policy(ReferrerPolicyHeaderWriter.ReferrerPolicy.NO_REFERRER)))
            .authorizeHttpRequests(a -> a
                .requestMatchers(HttpMethod.OPTIONS).permitAll()
                .requestMatchers(HttpMethod.GET, "/x/**").permitAll()
                .anyRequest().authenticated());
        return http.build();
    }

    public String brokenBCryptGensaltTemplate() {
        return BCrypt.gensalt(4);
    }
}
