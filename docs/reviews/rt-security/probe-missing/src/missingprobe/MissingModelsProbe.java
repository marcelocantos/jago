package missingprobe;

import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.header.writers.CrossOriginEmbedderPolicyHeaderWriter;
import org.springframework.security.web.header.writers.CrossOriginOpenerPolicyHeaderWriter;
import org.springframework.security.web.header.writers.CrossOriginResourcePolicyHeaderWriter;
import org.springframework.security.web.header.writers.StaticHeadersWriter;

/**
 * Tests each feature documented as "Implemented" in rt/security/README.md
 * (cross-origin policies, requestCache disabled, static headers) in its own method.
 */
public class MissingModelsProbe {
    public SecurityFilterChain reqCache(HttpSecurity http) throws Exception {
        http.requestCache(AbstractHttpConfigurer::disable)
            .authorizeHttpRequests(a -> a.anyRequest().permitAll());
        return http.build();
    }

    public SecurityFilterChain crossOriginHeaders(HttpSecurity http) throws Exception {
        http.headers(h -> h
                .crossOriginOpenerPolicy(c -> c.policy(CrossOriginOpenerPolicyHeaderWriter.CrossOriginOpenerPolicy.SAME_ORIGIN))
                .crossOriginEmbedderPolicy(c -> c.policy(CrossOriginEmbedderPolicyHeaderWriter.CrossOriginEmbedderPolicy.REQUIRE_CORP))
                .crossOriginResourcePolicy(c -> c.policy(CrossOriginResourcePolicyHeaderWriter.CrossOriginResourcePolicy.SAME_SITE)))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll());
        return http.build();
    }

    public SecurityFilterChain staticHeader(HttpSecurity http) throws Exception {
        http.headers(h -> h.addHeaderWriter(new StaticHeadersWriter("X-Custom", "1")))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll());
        return http.build();
    }
}
