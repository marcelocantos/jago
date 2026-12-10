// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.servlet.http.HttpSession;
import java.io.IOException;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * The session as the container issues it: the cookie and what the
 * session reports of itself. Active under every "session" profile; the
 * profiles differ in server.servlet.session.* and the context path.
 */
@RestController
@Profile("session")
@RequestMapping("/rv/session")
public class SessionController {
    @GetMapping("/new")
    public String create(HttpServletRequest request) {
        HttpSession s = request.getSession();
        return "new=" + s.isNew() + " max=" + s.getMaxInactiveInterval();
    }

    @GetMapping("/peek")
    public String peek(HttpServletRequest request) {
        HttpSession s = request.getSession(false);
        return s == null ? "none" : "have max=" + s.getMaxInactiveInterval() + " attr=" + s.getAttribute("v");
    }

    @PostMapping("/set")
    public String set(HttpServletRequest request, @RequestParam String v) {
        request.getSession().setAttribute("v", v);
        return "set";
    }

    @GetMapping("/invalidate")
    public String invalidate(HttpServletRequest request) {
        HttpSession s = request.getSession(false);
        if (s == null) {
            return "none";
        }
        s.invalidate();
        return "invalidated";
    }

    @GetMapping("/change")
    public String change(HttpServletRequest request) {
        request.getSession();
        request.changeSessionId();
        return "changed";
    }

    @GetMapping("/redirect")
    public void redirect(HttpServletResponse response, @RequestParam String to) throws IOException {
        response.sendRedirect(to);
    }

    @GetMapping("/cookie")
    public String cookie(HttpServletRequest request) {
        HttpSession s = request.getSession();
        return "id-length=" + s.getId().length() + " secure=" + request.isSecure();
    }
}
