package recorder.config;

import javax.sql.DataSource;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.authentication.builders.AuthenticationManagerBuilder;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

@Configuration
@Profile("pilot-review-groups")
public class GroupConfig {
    @Autowired
    public void configure(AuthenticationManagerBuilder auth, DataSource source) throws Exception {
        auth.jdbcAuthentication().dataSource(source)
            .usersByUsernameQuery("SELECT login, secret, active, locked, expired, stale FROM accounts WHERE login = ?")
            .authoritiesByUsernameQuery("SELECT login, authority FROM direct_grants WHERE login = ?")
            .groupAuthoritiesByUsername("SELECT t.id, t.name, t.authority FROM teams t JOIN team_members m ON m.team_id = t.id WHERE m.login = ?");
    }

    @Bean
    SecurityFilterChain catalogue(HttpSecurity http) throws Exception {
        return http.csrf(c -> c.disable())
            .authorizeHttpRequests(r -> r.requestMatchers("/error").permitAll()
                .requestMatchers("/api/catalogue").hasAuthority("CATALOGUE").anyRequest().authenticated())
            .httpBasic(Customizer.withDefaults()).build();
    }
}
