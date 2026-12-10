// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.provisioning.InMemoryUserDetailsManager;

@Configuration
@Profile("!adv-jdbc & !adv-reitti")
public class AdvUsers {
    @Bean
    public InMemoryUserDetailsManager userDetailsService() {
        return new InMemoryUserDetailsManager(
                User.withUsername("user").password("{noop}password").roles("USER").build(),
                User.withUsername("admin").password("{noop}adminpw").roles("ADMIN", "USER").build(),
                User.withUsername("bareadmin").password("{noop}barepw").authorities("ADMIN").build(),
                User.withUsername("empty").password("{noop}").roles("USER").build(),
                User.withUsername("colon").password("{noop}pa:ss").roles("USER").build(),
                User.withUsername("colon2").password("{noop}a:b:c").roles("USER").build(),
                User.withUsername("jürgen").password("{noop}päss").roles("USER").build(),
                User.withUsername("reader").password("{noop}readpw").authorities("perm:read").build(),
                User.withUsername("disabled").password("{noop}dispw").roles("USER").disabled(true).build());
    }
}
