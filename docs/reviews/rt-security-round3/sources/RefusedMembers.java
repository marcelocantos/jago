package probe;

import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

/** Members listed in refused.tsv. Each method should be refused by name. */
public class RefusedMembers {
    public SecurityFilterChain fixation(HttpSecurity http) throws Exception {
        return http.sessionManagement(s -> s.sessionFixation(f -> f.none())).build();
    }

    public SecurityFilterChain sessions(HttpSecurity http) throws Exception {
        http.sessionManagement(s -> s.maximumSessions(1));
        return http.build();
    }

    public SecurityFilterChain remember(HttpSecurity http) throws Exception {
        return http.rememberMe(Customizer.withDefaults()).build();
    }
}
