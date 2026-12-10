// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import org.springframework.security.access.annotation.Secured;
import org.springframework.security.access.prepost.PostAuthorize;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.stereotype.Service;

/** One method per method-security expression that is recorded. */
@Service
public class SecuredService {
    @PreAuthorize("hasRole('ADMIN')") public String role() { return "ok"; }
    @PreAuthorize("hasRole('ROLE_ADMIN')") public String rolePrefixed() { return "ok"; }
    @PreAuthorize("hasAnyRole('ADMIN', 'STAFF')") public String anyRole() { return "ok"; }
    @PreAuthorize("hasAuthority('perm:read')") public String authority() { return "ok"; }
    @PreAuthorize("hasAuthority('ROLE_USER')") public String authorityRole() { return "ok"; }
    @PreAuthorize("hasAnyAuthority('perm:read', 'perm:write')") public String anyAuthority() { return "ok"; }
    @PreAuthorize("isAuthenticated()") public String authenticated() { return "ok"; }
    @PreAuthorize("isAnonymous()") public String anonymous() { return "ok"; }
    @PreAuthorize("isFullyAuthenticated()") public String fully() { return "ok"; }
    @PreAuthorize("isRememberMe()") public String rememberMe() { return "ok"; }
    @PreAuthorize("permitAll") public String permit() { return "ok"; }
    @PreAuthorize("permitAll()") public String permitCall() { return "ok"; }
    @PreAuthorize("denyAll") public String deny() { return "ok"; }
    @PreAuthorize("denyAll()") public String denyCall() { return "ok"; }
    @PreAuthorize("hasRole('USER') and hasAuthority('perm:read')") public String and() { return "ok"; }
    @PreAuthorize("hasRole('ADMIN') or hasAuthority('perm:read')") public String or() { return "ok"; }
    @PreAuthorize("!hasRole('ADMIN')") public String not() { return "ok"; }
    @PreAuthorize("not hasRole('ADMIN')") public String notWord() { return "ok"; }
    @PreAuthorize("hasRole('USER') && isAuthenticated()") public String andSym() { return "ok"; }
    @PreAuthorize("hasRole('ADMIN') || hasRole('STAFF')") public String orSym() { return "ok"; }
    @PreAuthorize("(hasRole('ADMIN') or hasRole('STAFF')) and !hasAuthority('perm:write')") public String paren() { return "ok"; }
    @PreAuthorize("hasRole('ADMIN') or hasRole('USER') and hasAuthority('perm:read')") public String precedence() { return "ok"; }
    @PreAuthorize("#name == authentication.name") public String nameEq(String name) { return "ok"; }
    @PreAuthorize("authentication.name == #name") public String nameEqRev(String name) { return "ok"; }
    @PreAuthorize("#name == principal.username") public String principalUsername(String name) { return "ok"; }
    @PreAuthorize("authentication.principal.username == #name") public String authPrincipalUsername(String name) { return "ok"; }
    @PreAuthorize("#name != authentication.name") public String nameNe(String name) { return "ok"; }
    @PreAuthorize("hasRole('ADMIN') or #name == authentication.name") public String ownerOrAdmin(String name) { return "ok"; }
    @PreAuthorize("#doc.owner == authentication.name") public String docOwner(Doc doc) { return "ok"; }
    @PreAuthorize("#doc.size > 3 and #doc.owner == authentication.name") public String docSize(Doc doc) { return "ok"; }
    @PreAuthorize("#n == 5") public String numEq(int n) { return "ok"; }
    @PreAuthorize("#n > 5") public String numGt(int n) { return "ok"; }
    @PreAuthorize("#n <= 5") public String numLe(int n) { return "ok"; }
    @PreAuthorize("authentication.name == 'admin'") public String literalName() { return "ok"; }
    @PreAuthorize("#name != null") public String notNull(String name) { return "ok"; }
    @PreAuthorize("#name == null") public String isNull(String name) { return "ok"; }
    @PreAuthorize("true") public String trueLiteral() { return "ok"; }
    @PreAuthorize("false") public String falseLiteral() { return "ok"; }
    @PreAuthorize("@guard.owns(authentication, #name)") public String beanOwns(String name) { return "ok"; }
    @PreAuthorize("isAuthenticated() and @guard.longName(#name)") public String beanLong(String name) { return "ok"; }
    @PreAuthorize("authentication.name < 'm'") public String strLt() { return "ok"; }
    @PreAuthorize("#name >= authentication.name") public String strGe(String name) { return "ok"; }
    @Secured("ROLE_ADMIN") public String secured() { return "ok"; }
    @Secured({ "ROLE_STAFF", "ROLE_ADMIN" }) public String securedAny() { return "ok"; }
    @PostAuthorize("returnObject.owner == authentication.name") public Doc postOwner(String owner) { return new Doc(owner, 1); }

    /** A call on this is not advised: Spring's proxy is bypassed. */
    public String self() { return this.role(); }
}
