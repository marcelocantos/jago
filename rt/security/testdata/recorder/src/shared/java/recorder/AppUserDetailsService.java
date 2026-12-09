// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.userdetails.User;
import org.springframework.security.core.userdetails.UserDetails;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.core.userdetails.UsernameNotFoundException;

/**
 * An application's own UserDetailsService, as a service that keeps its
 * users in a table would write it. Passwords are BCrypt hashes.
 */
public class AppUserDetailsService implements UserDetailsService {
    private final Map<String, String[]> rows = new HashMap<>();

    public AppUserDetailsService() {
        // admin / admin, cost 10; ops / S3cret!, cost 4.
        rows.put("admin", new String[] { "$2y$10$jrqP5m89PYLRyNVkhuPaYeZq3yWQqhPswlWN2d3dPpYHugwkjbBaC", "ROLE_ADMIN,ROLE_USER", "ok" });
        rows.put("ops", new String[] { "$2y$04$GOuhU1aghFREbCk1B/51qOERYEI2i9bRcqifKEHjxHLZYwnTnIn8i", "ROLE_OPS,perm:read", "ok" });
        rows.put("gone", new String[] { "$2y$04$GOuhU1aghFREbCk1B/51qOERYEI2i9bRcqifKEHjxHLZYwnTnIn8i", "ROLE_USER", "disabled" });
        rows.put("shut", new String[] { "$2y$04$GOuhU1aghFREbCk1B/51qOERYEI2i9bRcqifKEHjxHLZYwnTnIn8i", "ROLE_USER", "locked" });
        rows.put("raw", new String[] { "not-a-bcrypt-hash", "ROLE_USER", "ok" });
    }

    @Override
    public UserDetails loadUserByUsername(String username) throws UsernameNotFoundException {
        String[] row = rows.get(username);
        if (row == null) {
            throw new UsernameNotFoundException("no user named " + username);
        }
        List<GrantedAuthority> authorities = new java.util.ArrayList<>();
        for (String a : Arrays.asList(row[1].split(","))) {
            authorities.add(new SimpleGrantedAuthority(a));
        }
        boolean enabled = !row[2].equals("disabled");
        boolean nonLocked = !row[2].equals("locked");
        return new User(username, row[0], enabled, true, true, nonLocked, authorities);
    }
}
