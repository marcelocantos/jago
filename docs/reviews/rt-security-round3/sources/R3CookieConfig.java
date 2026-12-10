package recorder.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;

/** Session cookie name, set against unset. */
@Configuration
@Profile({"r3cookie", "r3plain"})
public class R3CookieConfig {
    @Bean
    SecurityFilterChain cookie(HttpSecurity http) throws Exception {
        return http.csrf(csrf -> csrf.disable())
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.ALWAYS))
            .authorizeHttpRequests(a -> a.anyRequest().permitAll())
            .build();
    }
}
