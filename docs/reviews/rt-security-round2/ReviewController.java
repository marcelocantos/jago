package probe;

import java.util.List;
import org.springframework.http.HttpMethod;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.core.userdetails.UserDetails;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.provisioning.InMemoryUserDetailsManager;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.cors.CorsConfiguration;
import org.springframework.web.cors.UrlBasedCorsConfigurationSource;

@RestController
public class ReviewController {
    @GetMapping("/api/review/model")
    public String summary() {
        UserDetails original = User.builder().username("reader").password("{noop}fixture")
            .roles("USER").disabled(false).accountLocked(false).accountExpired(false)
            .credentialsExpired(false).build();
        UserDetails copy = User.withUserDetails(original).authorities("perm:read").build();
        InMemoryUserDetailsManager users = new InMemoryUserDetailsManager(copy);
        users.createUser(User.withUsername("catalogue").password("{noop}catalogue").roles("CATALOGUE").build());
        UserDetailsService service = users;
        UserDetails stored = service.loadUserByUsername("reader");
        PasswordEncoder passwords = PasswordEncoderFactories.createDelegatingPasswordEncoder();
        return stored.getUsername() + "|" + stored.isEnabled() + "|" + stored.isAccountNonExpired()
            + "|" + stored.isAccountNonLocked() + "|" + stored.isCredentialsNonExpired()
            + "|" + stored.getAuthorities().size() + "|" + users.userExists("catalogue")
            + "|" + passwords.matches("fixture", stored.getPassword())
            + "|" + passwords.upgradeEncoding(stored.getPassword()) + "|" + HttpMethod.GET.name();
    }

    public UrlBasedCorsConfigurationSource cors() {
        CorsConfiguration c = new CorsConfiguration();
        c.setAllowedOriginPatterns(List.of("https://*.review.invalid")).addAllowedOriginPattern("https://review.invalid");
        c.setAllowedOrigins(List.of("https://client.invalid"));
        c.addAllowedOrigin("https://other.invalid");
        c.setAllowedMethods(List.of("GET"));
        c.addAllowedMethod(HttpMethod.POST);
        c.setAllowedHeaders(List.of("Accept"));
        c.addAllowedHeader("Content-Type");
        c.setExposedHeaders(List.of("Content-Language"));
        c.addExposedHeader("ETag");
        c.setAllowCredentials(false);
        c.setAllowPrivateNetwork(false);
        UrlBasedCorsConfigurationSource source = new UrlBasedCorsConfigurationSource();
        source.registerCorsConfiguration("/catalogue/**", c);
        return source;
    }
}
