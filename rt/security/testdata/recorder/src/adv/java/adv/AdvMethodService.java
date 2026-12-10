// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv;

import jakarta.annotation.security.DenyAll;
import jakarta.annotation.security.PermitAll;
import jakarta.annotation.security.RolesAllowed;
import org.springframework.security.access.annotation.Secured;
import org.springframework.security.access.prepost.PostAuthorize;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.stereotype.Service;

@Service
public class AdvMethodService {
    @PreAuthorize("hasRole('ADMIN')")
    public String preHasRoleAdmin() { return "ok:preHasRoleAdmin"; }

    @PreAuthorize("hasRole('ROLE_ADMIN')")
    public String preHasRolePrefixed() { return "ok:preHasRolePrefixed"; }

    @PreAuthorize("hasAuthority('ADMIN')")
    public String preHasAuthBare() { return "ok:preHasAuthBare"; }

    @PreAuthorize("hasAuthority('ROLE_ADMIN')")
    public String preHasAuthPrefixed() { return "ok:preHasAuthPrefixed"; }

    @PreAuthorize("hasRole('USER') and not hasRole('ADMIN')")
    public String preUserNotAdmin() { return "ok:preUserNotAdmin"; }

    @PreAuthorize("(hasRole('ADMIN') or hasAuthority('perm:read')) and not isAnonymous()")
    public String preAdminOrReadNotAnon() { return "ok:preAdminOrReadNotAnon"; }

    @PreAuthorize("#owner == authentication.name")
    public String preArgOwner(String owner) { return "ok:preArgOwner:" + owner; }

    @PreAuthorize("#item.meta.owner == authentication.name and #item.level >= 5")
    public String preNestedProp(AdvItem item) { return "ok:preNestedProp:" + item.getOwner() + ":" + item.getLevel(); }

    @PreAuthorize("hasRole(@advRoles.ADMIN)")
    public String preBeanRolePrefixed() { return "ok:preBeanRolePrefixed"; }

    @PreAuthorize("hasRole(@advRoles.BARE)")
    public String preBeanRoleBare() { return "ok:preBeanRoleBare"; }

    @PreAuthorize("hasRole(@advRoles.USER)")
    public String preBeanRoleUser() { return "ok:preBeanRoleUser"; }

    @PostAuthorize("returnObject.owner == authentication.name")
    public AdvItem postOwner(String owner) { return new AdvItem(owner, 1); }

    @RolesAllowed("ADMIN")
    public String jsrRolesAllowedBare() { return "ok:jsrRolesAllowedBare"; }

    @RolesAllowed("ROLE_ADMIN")
    public String jsrRolesAllowedPrefixed() { return "ok:jsrRolesAllowedPrefixed"; }

    @Secured("ADMIN")
    public String securedBare() { return "ok:securedBare"; }

    @Secured("ROLE_ADMIN")
    public String securedPrefixed() { return "ok:securedPrefixed"; }

    @PermitAll
    public String jsrPermit() { return "ok:jsrPermit"; }

    @DenyAll
    public String jsrDeny() { return "ok:jsrDeny"; }
}
