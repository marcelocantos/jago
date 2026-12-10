package outside;

import org.springframework.security.config.web.server.ServerHttpSecurity;
import org.springframework.security.web.server.SecurityWebFilterChain;

/**
 * A configurer type that is not one of the 38 claimed types and is not a
 * member of one of them, so it is not a row of refused.tsv.
 */
public class Outside {
    public SecurityWebFilterChain chain(ServerHttpSecurity http) {
        return http.authorizeExchange(exchanges -> exchanges.anyExchange().permitAll()).build();
    }
}
