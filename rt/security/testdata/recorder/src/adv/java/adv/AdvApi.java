// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv;

import java.util.LinkedHashMap;
import java.util.Map;
import java.util.TreeSet;

import org.springframework.http.CacheControl;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.csrf.CsrfToken;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.context.request.ServletWebRequest;

@RestController
public class AdvApi {
    private final AdvMethodService svc;

    public AdvApi(AdvMethodService svc) {
        this.svc = svc;
    }

    static String describe(Authentication a) {
        if (a == null) {
            return "auth=none";
        }
        TreeSet<String> names = new TreeSet<>();
        for (GrantedAuthority g : a.getAuthorities()) {
            names.add(g.getAuthority());
        }
        Object p = a.getPrincipal();
        return "name=" + a.getName() + " type=" + a.getClass().getSimpleName() + " authenticated="
                + a.isAuthenticated() + " principal=" + (p == null ? "null" : p.getClass().getSimpleName())
                + " authorities=" + names;
    }

    @GetMapping({ "/csrf", "/{p}/csrf" })
    public Map<String, String> csrf(CsrfToken token) {
        Map<String, String> out = new LinkedHashMap<>();
        out.put("headerName", token.getHeaderName());
        out.put("parameterName", token.getParameterName());
        out.put("token", token.getToken());
        return out;
    }

    @GetMapping({ "/mk", "/{p}/mk" })
    public String makeSession(ServletWebRequest req) {
        req.getRequest().getSession(true);
        return "session " + describe(SecurityContextHolder.getContext().getAuthentication());
    }

    @GetMapping("/hdr/cached")
    public ResponseEntity<String> cached() {
        return ResponseEntity.ok().cacheControl(CacheControl.maxAge(java.time.Duration.ofSeconds(60)))
                .header("X-Frame-Options", "CUSTOM").body("cached");
    }

    @GetMapping("/hdr/notmod")
    public ResponseEntity<String> notMod() {
        return ResponseEntity.status(304).build();
    }

    @GetMapping("/method/{name}")
    public String callMethod(@PathVariable String name, @RequestParam(defaultValue = "") String owner,
            @RequestParam(defaultValue = "0") int level) {
        switch (name) {
        case "preHasRoleAdmin": return svc.preHasRoleAdmin();
        case "preHasRolePrefixed": return svc.preHasRolePrefixed();
        case "preHasAuthBare": return svc.preHasAuthBare();
        case "preHasAuthPrefixed": return svc.preHasAuthPrefixed();
        case "preUserNotAdmin": return svc.preUserNotAdmin();
        case "preAdminOrReadNotAnon": return svc.preAdminOrReadNotAnon();
        case "preArgOwner": return svc.preArgOwner(owner);
        case "preNestedProp": return svc.preNestedProp(new AdvItem(owner, level));
        case "preBeanRolePrefixed": return svc.preBeanRolePrefixed();
        case "preBeanRoleBare": return svc.preBeanRoleBare();
        case "preBeanRoleUser": return svc.preBeanRoleUser();
        case "postOwner": return svc.postOwner(owner).getOwner();
        case "jsrRolesAllowedBare": return svc.jsrRolesAllowedBare();
        case "jsrRolesAllowedPrefixed": return svc.jsrRolesAllowedPrefixed();
        case "securedBare": return svc.securedBare();
        case "securedPrefixed": return svc.securedPrefixed();
        case "jsrPermit": return svc.jsrPermit();
        case "jsrDeny": return svc.jsrDeny();
        default: return "unknown:" + name;
        }
    }

    @RequestMapping({ "/**" })
    public String catchAll(ServletWebRequest req) {
        return req.getRequest().getMethod() + " " + req.getRequest().getRequestURI() + " "
                + describe(SecurityContextHolder.getContext().getAuthentication());
    }
}
