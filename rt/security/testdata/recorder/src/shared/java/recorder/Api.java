// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.util.LinkedHashMap;
import java.util.Map;
import java.util.TreeSet;

import org.springframework.beans.factory.ObjectProvider;
import org.springframework.http.CacheControl;
import org.springframework.http.ResponseEntity;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.authentication.AuthenticationManager;
import org.springframework.security.authentication.BadCredentialsException;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.csrf.CsrfToken;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.context.request.ServletWebRequest;

/**
 * The endpoints every configuration is recorded against. Most paths
 * answer with who the security context says is calling, so a recorded
 * body shows what the filter chain left in the context.
 */
@RestController
public class Api {
    private final SecuredService secured;
    private final ClassSecuredService classSecured;
    private final Jsr250Service jsr250;
    private final ObjectProvider<AuthenticationManager> manager;

    public Api(SecuredService secured, ClassSecuredService classSecured, Jsr250Service jsr250,
            ObjectProvider<AuthenticationManager> manager) {
        this.secured = secured;
        this.classSecured = classSecured;
        this.jsr250 = jsr250;
        this.manager = manager;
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
        Object d = a.getDetails();
        return "name=" + a.getName() + " type=" + a.getClass().getSimpleName() + " authenticated="
                + a.isAuthenticated() + " principal=" + (p == null ? "null" : p.getClass().getSimpleName())
                + " details=" + (d == null ? "null" : d.getClass().getSimpleName()) + " authorities=" + names;
    }

    @RequestMapping({ "/", "/public/**", "/api/**", "/admin/**", "/user/**", "/a/**", "/b/**", "/c/**", "/d/**",
            "/e/**", "/f/**" })
    public String who(ServletWebRequest req) {
        return req.getRequest().getMethod() + " " + req.getRequest().getRequestURI() + " "
                + describe(SecurityContextHolder.getContext().getAuthentication());
    }

    @GetMapping({ "/session/create", "/{p}/session/create" })
    public String session(ServletWebRequest req) {
        req.getRequest().getSession();
        return "session " + describe(SecurityContextHolder.getContext().getAuthentication());
    }

    @GetMapping({ "/csrf", "/{p}/csrf" })
    public Map<String, String> csrf(CsrfToken token) {
        Map<String, String> out = new LinkedHashMap<>();
        out.put("headerName", token.getHeaderName());
        out.put("parameterName", token.getParameterName());
        out.put("token", token.getToken());
        return out;
    }

    @GetMapping({ "/public/cached", "/{p}/cached" })
    public ResponseEntity<String> cached() {
        return ResponseEntity.ok().cacheControl(CacheControl.maxAge(java.time.Duration.ofSeconds(60))).body("cached");
    }

    /** A handler parameter resolved from the security context. */
    @GetMapping({ "/public/principal", "/{p}/principal" })
    public String principal(@org.springframework.security.core.annotation.AuthenticationPrincipal org.springframework.security.core.userdetails.UserDetails user) {
        return "principal " + (user == null ? "none" : user.getUsername());
    }

    @GetMapping("/public/throw/denied")
    public String throwDenied() {
        throw new AccessDeniedException("denied by the application");
    }

    @GetMapping("/public/throw/auth")
    public String throwAuth() {
        throw new BadCredentialsException("rejected by the application");
    }

    /** The login endpoint of a token service: authenticate through the AuthenticationManager bean. */
    @PostMapping("/public/login")
    public String login(@RequestParam String u, @RequestParam String p) {
        Authentication result = manager.getObject().authenticate(new UsernamePasswordAuthenticationToken(u, p));
        return "login " + describe(result);
    }

    @GetMapping("/m/{name}")
    public String method(@PathVariable String name, @RequestParam(defaultValue = "") String a,
            @RequestParam(defaultValue = "0") int n) {
        switch (name) {
        case "role": return secured.role();
        case "rolePrefixed": return secured.rolePrefixed();
        case "anyRole": return secured.anyRole();
        case "authority": return secured.authority();
        case "authorityRole": return secured.authorityRole();
        case "anyAuthority": return secured.anyAuthority();
        case "authenticated": return secured.authenticated();
        case "anonymous": return secured.anonymous();
        case "fully": return secured.fully();
        case "rememberMe": return secured.rememberMe();
        case "permit": return secured.permit();
        case "permitCall": return secured.permitCall();
        case "deny": return secured.deny();
        case "denyCall": return secured.denyCall();
        case "and": return secured.and();
        case "or": return secured.or();
        case "not": return secured.not();
        case "notWord": return secured.notWord();
        case "andSym": return secured.andSym();
        case "orSym": return secured.orSym();
        case "paren": return secured.paren();
        case "precedence": return secured.precedence();
        case "nameEq": return secured.nameEq(a);
        case "nameEqRev": return secured.nameEqRev(a);
        case "principalUsername": return secured.principalUsername(a);
        case "authPrincipalUsername": return secured.authPrincipalUsername(a);
        case "nameNe": return secured.nameNe(a);
        case "ownerOrAdmin": return secured.ownerOrAdmin(a);
        case "docOwner": return secured.docOwner(new Doc(a, n));
        case "docSize": return secured.docSize(new Doc(a, n));
        case "numEq": return secured.numEq(n);
        case "numGt": return secured.numGt(n);
        case "numLe": return secured.numLe(n);
        case "literalName": return secured.literalName();
        case "notNull": return secured.notNull(a.isEmpty() ? null : a);
        case "isNull": return secured.isNull(a.isEmpty() ? null : a);
        case "trueLiteral": return secured.trueLiteral();
        case "falseLiteral": return secured.falseLiteral();
        case "beanOwns": return secured.beanOwns(a);
        case "beanLong": return secured.beanLong(a);
        case "strLt": return secured.strLt();
        case "strGe": return secured.strGe(a);
        case "secured": return secured.secured();
        case "securedAny": return secured.securedAny();
        case "postOwner": return secured.postOwner(a).getOwner();
        case "self": return secured.self();
        case "classDefault": return classSecured.inherited();
        case "classOverride": return classSecured.overridden();
        case "rolesAllowed": return jsr250.rolesAllowed();
        case "rolesAllowedAny": return jsr250.rolesAllowedAny();
        case "jsrPermitAll": return jsr250.permitAll();
        case "jsrDenyAll": return jsr250.denyAll();
        default: return "no such case";
        }
    }
}
