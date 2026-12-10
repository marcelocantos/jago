// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
)

// doc is recorder.Doc.
type doc struct {
	owner string
	size  int32
}

// securedService stands for recorder.SecuredService,
// ClassSecuredService and Jsr250Service with the m__proxy methods the
// generator emits: each secured method has a compiled rule, checked
// before (and after) the call.
type securedService struct {
	rules map[string]*security.MethodRule
}

// guardBean dispatches the @guard.method(...) calls of the
// expressions to recorder.Guard, as generated code would.
func guardBean(th *java.Thread, bean, method string, args []any) any {
	if bean != "guard" {
		panic(java.NewIllegalStateException("no bean named " + bean))
	}
	switch method {
	case "owns":
		a, _ := args[0].(security.Authentication)
		name, _ := args[1].(string)
		return boxBool(a != nil && args[1] != nil && a.GetName() == name)
	case "longName":
		name, ok := args[0].(string)
		return boxBool(ok && java.StringLength(name) > 4)
	}
	panic(java.NewIllegalStateException("no method " + method))
}

var methodCases = map[string]security.MethodRuleArgs{
	"role":                  {PreAuthorize: "hasRole('ADMIN')"},
	"rolePrefixed":          {PreAuthorize: "hasRole('ROLE_ADMIN')"},
	"anyRole":               {PreAuthorize: "hasAnyRole('ADMIN', 'STAFF')"},
	"authority":             {PreAuthorize: "hasAuthority('perm:read')"},
	"authorityRole":         {PreAuthorize: "hasAuthority('ROLE_USER')"},
	"anyAuthority":          {PreAuthorize: "hasAnyAuthority('perm:read', 'perm:write')"},
	"authenticated":         {PreAuthorize: "isAuthenticated()"},
	"anonymous":             {PreAuthorize: "isAnonymous()"},
	"fully":                 {PreAuthorize: "isFullyAuthenticated()"},
	"rememberMe":            {PreAuthorize: "isRememberMe()"},
	"permit":                {PreAuthorize: "permitAll"},
	"permitCall":            {PreAuthorize: "permitAll()"},
	"deny":                  {PreAuthorize: "denyAll"},
	"denyCall":              {PreAuthorize: "denyAll()"},
	"and":                   {PreAuthorize: "hasRole('USER') and hasAuthority('perm:read')"},
	"or":                    {PreAuthorize: "hasRole('ADMIN') or hasAuthority('perm:read')"},
	"not":                   {PreAuthorize: "!hasRole('ADMIN')"},
	"notWord":               {PreAuthorize: "not hasRole('ADMIN')"},
	"andSym":                {PreAuthorize: "hasRole('USER') && isAuthenticated()"},
	"orSym":                 {PreAuthorize: "hasRole('ADMIN') || hasRole('STAFF')"},
	"paren":                 {PreAuthorize: "(hasRole('ADMIN') or hasRole('STAFF')) and !hasAuthority('perm:write')"},
	"precedence":            {PreAuthorize: "hasRole('ADMIN') or hasRole('USER') and hasAuthority('perm:read')"},
	"nameEq":                {PreAuthorize: "#name == authentication.name"},
	"nameEqRev":             {PreAuthorize: "authentication.name == #name"},
	"principalUsername":     {PreAuthorize: "#name == principal.username"},
	"authPrincipalUsername": {PreAuthorize: "authentication.principal.username == #name"},
	"nameNe":                {PreAuthorize: "#name != authentication.name"},
	"ownerOrAdmin":          {PreAuthorize: "hasRole('ADMIN') or #name == authentication.name"},
	"docOwner":              {PreAuthorize: "#doc.owner == authentication.name"},
	"docSize":               {PreAuthorize: "#doc.size > 3 and #doc.owner == authentication.name"},
	"numEq":                 {PreAuthorize: "#n == 5"},
	"numGt":                 {PreAuthorize: "#n > 5"},
	"numLe":                 {PreAuthorize: "#n <= 5"},
	"literalName":           {PreAuthorize: "authentication.name == 'admin'"},
	"notNull":               {PreAuthorize: "#name != null"},
	"isNull":                {PreAuthorize: "#name == null"},
	"trueLiteral":           {PreAuthorize: "true"},
	"falseLiteral":          {PreAuthorize: "false"},
	"beanOwns":              {PreAuthorize: "@guard.owns(authentication, #name)"},
	"beanLong":              {PreAuthorize: "isAuthenticated() and @guard.longName(#name)"},
	"strLt":                 {PreAuthorize: "authentication.name < 'm'"},
	"strGe":                 {PreAuthorize: "#name >= authentication.name"},
	"secured":               {Secured: []string{"ROLE_ADMIN"}},
	"securedAny":            {Secured: []string{"ROLE_STAFF", "ROLE_ADMIN"}},
	"postOwner":             {PostAuthorize: "returnObject.owner == authentication.name"},
	// A class-level @PreAuthorize and a method that overrides it.
	"classDefault":  {PreAuthorize: "hasRole('ADMIN')"},
	"classOverride": {PreAuthorize: "permitAll"},
	// JSR-250.
	"rolesAllowed":    {RolesAllowed: []string{"ADMIN"}},
	"rolesAllowedAny": {RolesAllowed: []string{"STAFF", "ADMIN"}},
	"jsrPermitAll":    {PermitAll: true},
	"jsrDenyAll":      {DenyAll: true},
}

func newSecuredService() (*securedService, error) {
	s := &securedService{rules: map[string]*security.MethodRule{}}
	for name, args := range methodCases {
		args.Method = name
		args.Beans = guardBean
		rule, err := security.NewMethodRule(&args)
		if err != nil {
			return nil, err
		}
		s.rules[name] = rule
	}
	return s, nil
}

// call is Api.method: the switch over the case name, each arm calling
// the secured method through its proxy.
func (s *securedService) call(th *java.Thread, name string, request security.HttpServletRequest) string {
	a := request.GetParameter("a")
	if a == java.NullString {
		a = ""
	}
	n := int32(0)
	if v := request.GetParameter("n"); v != java.NullString {
		n = java.ParseInt(v)
	}
	if name == "self" {
		// SecuredService.self calls this.role(): not advised.
		return "ok"
	}
	rule := s.rules[name]
	if rule == nil {
		return "no such case"
	}
	argument := java.SAny(a)
	if name == "notNull" || name == "isNull" {
		if a == "" {
			argument = nil
		}
	}
	d := &doc{owner: a, size: n}
	result := "ok"
	var returned *doc
	variables := func(path string) any {
		switch path {
		case "name":
			return argument
		case "n":
			return java.BoxInt(n)
		case "doc.owner":
			return java.SAny(d.owner)
		case "doc.size":
			return java.BoxInt(d.size)
		case "returnObject.owner":
			return java.SAny(returned.owner)
		}
		panic(java.NewIllegalStateException("no variable " + path))
	}
	rule.Before(th, variables)
	if name == "postOwner" {
		returned = &doc{owner: a, size: 1}
		result = returned.owner
	}
	rule.After(th, variables)
	return result
}

func boxBool(b bool) any { return &b }
