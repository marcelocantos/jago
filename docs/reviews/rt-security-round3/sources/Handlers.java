package handlers;

import java.io.IOException;

import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

/**
 * Custom entry point and access-denied handler. The servlet response type
 * is not in the security model; translation must refuse these methods by name.
 */
public class Handlers {
    public SecurityFilterChain chain(HttpSecurity http) throws Exception {
        return http
            .exceptionHandling(e -> e
                .authenticationEntryPoint(new Entry())
                .accessDeniedHandler(new Denied()))
            .build();
    }
}

class Entry implements org.springframework.security.web.AuthenticationEntryPoint {
    @Override
    public void commence(HttpServletRequest request, HttpServletResponse response,
            org.springframework.security.core.AuthenticationException authException) throws IOException {
        response.setStatus(401);
        response.setContentType("text/plain;charset=UTF-8");
        response.getWriter().write("entry");
    }
}

class Denied implements org.springframework.security.web.access.AccessDeniedHandler {
    @Override
    public void handle(HttpServletRequest request, HttpServletResponse response,
            org.springframework.security.access.AccessDeniedException accessDeniedException) throws IOException {
        response.setStatus(403);
        response.setContentType("text/plain;charset=UTF-8");
        response.getWriter().write("denied-by-handler");
    }
}
