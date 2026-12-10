// From the second independent review of rt/security
// (docs/reviews/rt-security-round2/ReviewLogin.java), unchanged below this
// header: the form-login chain the review found refused at translation.
// translated_test.go holds this copy to the original.

package probe;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

@Configuration
public class ReviewLogin {
    @Bean
    SecurityFilterChain sessions(HttpSecurity http) throws Exception {
        return http.securityMatcher("/a/**")
            .authorizeHttpRequests(r -> r.requestMatchers("/a/csrf").permitAll().anyRequest().authenticated())
            .formLogin(f -> f.loginPage("/a/form").loginProcessingUrl("/a/enter")
                .usernameParameter("account").passwordParameter("secret")
                .defaultSuccessUrl("/a/landing", true).failureUrl("/a/form?failed").permitAll())
            .logout(l -> l.logoutUrl("/a/exit").logoutSuccessUrl("/a/form?finished")
                .deleteCookies("JSESSIONID").permitAll()).build();
    }
}
