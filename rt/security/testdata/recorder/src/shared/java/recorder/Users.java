// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.provisioning.InMemoryUserDetailsManager;

/** The users of every configuration that does not bring its own. */
@Configuration
@Profile("!userdetails & !default & !default-user & !pilot & !pilot-plain & !text")
public class Users {
    @Bean
    public InMemoryUserDetailsManager userDetailsService() {
        return new InMemoryUserDetailsManager(
                User.withUsername("user").password("{noop}password").roles("USER").build(),
                User.withUsername("admin").password("{bcrypt}$2y$10$jrqP5m89PYLRyNVkhuPaYeZq3yWQqhPswlWN2d3dPpYHugwkjbBaC")
                        .roles("ADMIN", "USER").build(),
                User.withUsername("staff").password("{noop}staff").authorities("ROLE_STAFF", "perm:read").build(),
                User.withUsername("writer").password("{noop}writer").authorities("perm:write").build(),
                User.withUsername("locked").password("{noop}locked").roles("USER").accountLocked(true).build(),
                User.withUsername("disabled").password("{noop}disabled").roles("USER").disabled(true).build(),
                User.withUsername("expired").password("{noop}expired").roles("USER").accountExpired(true).build(),
                User.withUsername("stale").password("{noop}stale").roles("USER").credentialsExpired(true).build(),
                User.withUsername("colon").password("{noop}pa:ss").roles("USER").build(),
                User.withUsername("jürgen").password("{noop}päss").roles("USER").build(),
                User.withUsername("nohash").password("plain").roles("USER").build());
    }
}
