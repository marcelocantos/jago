// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"sort"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// The recorder application (testdata/recorder), written by hand in the
// shape the translator emits: the same endpoints, filters, entry
// points and users, calling the pack as translated code calls it.

func simpleName(x any) string {
	if x == nil {
		return "null"
	}
	return java.GetClass(x).GetSimpleName()
}

// describe is Api.describe.
func describe(a security.Authentication) string {
	if a == nil {
		return "auth=none"
	}
	var names []string
	for it := a.GetAuthorities().Iterator(); it.HasNext(); {
		names = append(names, it.Next().(security.GrantedAuthority).GetAuthority())
	}
	sort.Strings(names)
	return "name=" + a.GetName() + " type=" + simpleName(a) + " authenticated=" + java.BooleanToString(a.IsAuthenticated()) +
		" principal=" + simpleName(a.GetPrincipal()) + " details=" + simpleName(a.GetDetails()) +
		" authorities=[" + strings.Join(names, ", ") + "]"
}

type api struct {
	secured *securedService
	// manager is the AuthenticationManager bean, when the configuration has one.
	manager func() security.AuthenticationManager
	// boot is the recorded Boot line: Spring MVC's own behaviour around
	// the handlers differs between them.
	boot string
	// events is FormConfig.EventLog: the authentication events, in order.
	events *eventLog
}

// eventLog is recorder.config.FormConfig.EventLog.
type eventLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *eventLog) PublishEvent(th *java.Thread, event any) {
	e, ok := event.(interface {
		GetAuthentication() security.Authentication
	})
	if !ok {
		return
	}
	line := java.GetClass(event).GetSimpleName() + " " + e.GetAuthentication().GetName()
	if f, ok := event.(interface{ GetException() any }); ok {
		line += " " + java.GetClass(f.GetException()).GetSimpleName()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, line)
}

func (l *eventLog) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := "events:\n" + strings.Join(l.lines, "\n")
	l.lines = nil
	return out
}

var whoPrefixes = []string{"/public", "/api", "/admin", "/user", "/a", "/b", "/c", "/d", "/e", "/f"}

func isWho(path string) bool {
	if path == "/" {
		return true
	}
	for _, p := range whoPrefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

var safeExtensions = map[string]bool{
	"txt": true, "text": true, "yml": true, "properties": true, "csv": true, "json": true, "xml": true, "atom": true, "rss": true,
	"png": true, "jpe": true, "jpeg": true, "jpg": true, "gif": true, "wbmp": true, "bmp": true,
}

// oneSegment reports whether path is "/<segment>" + suffix.
func oneSegment(path, suffix string) bool {
	if !strings.HasSuffix(path, suffix) {
		return false
	}
	head := strings.TrimSuffix(path, suffix)
	return len(head) > 1 && head[0] == '/' && !strings.Contains(head[1:], "/")
}

// handle is the dispatcher and the controller methods of Api.
func (a *api) handle(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse) {
	out := sectest.Output(request)
	path := request.GetServletPath()
	method := request.GetMethod()
	get := method == "GET" || method == "HEAD"
	text := func(s string) {
		// Spring MVC writes a String in the media type the request
		// accepts: text/html for a browser's Accept.
		if request.GetHeader("Accept") == "text/html" {
			out.WriteBody("text/html;charset=UTF-8", s)
			return
		}
		out.WriteBody("text/plain;charset=UTF-8", s)
	}
	current := func() security.Authentication { return security.GetContext(th).GetAuthentication() }
	switch {
	case get && path == "/events" && a.events != nil:
		text(a.events.take())
	case get && strings.HasPrefix(path, "/m/") && !strings.Contains(path[3:], "/"):
		text(a.secured.call(th, path[3:], request))
	case get && (path == "/session/create" || oneSegment(path, "/session/create")):
		request.GetSession(true)
		text("session " + describe(current()))
	case get && (path == "/csrf" || oneSegment(path, "/csrf")):
		token := request.GetAttribute("org.springframework.security.web.csrf.CsrfToken").(security.CsrfToken)
		out.WriteBody("application/json", `{"headerName":"`+token.GetHeaderName()+`","parameterName":"`+token.GetParameterName()+`","token":"`+token.GetToken()+`"}`)
	case get && (path == "/public/cached" || oneSegment(path, "/cached")):
		response.SetHeader("Cache-Control", "max-age=60")
		text("cached")
	case get && (path == "/public/principal" || oneSegment(path, "/principal")):
		// @AuthenticationPrincipal UserDetails user
		name := "none"
		if user, ok := security.AuthenticationPrincipal(th).(security.UserDetails); ok {
			name = user.GetUsername()
		}
		text("principal " + name)
	case get && path == "/public/throw/denied":
		panic(java.New1((*security.AccessDeniedException).InitM, "denied by the application"))
	case get && path == "/public/throw/auth":
		panic(java.New1((*security.BadCredentialsException).InitM, "rejected by the application"))
	case method == "POST" && path == "/public/login":
		result := a.manager().Authenticate(th, security.NewUsernamePasswordAuthenticationToken(
			java.SAny(request.GetParameter("u")), java.SAny(request.GetParameter("p"))))
		text("login " + describe(result))
	case isWho(path) && method == "OPTIONS":
		if a.boot == "4.2" {
			// Spring MVC 7.1 knows the QUERY method.
			response.SetHeader("Allow", "GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS,QUERY")
			response.SetHeader("Accept-Patch", "")
			response.SetHeader("Accept-Query", "")
		} else {
			response.SetHeader("Allow", "GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS")
			response.SetHeader("Accept-Patch", "")
		}
	case isWho(path):
		// Spring MVC's protection against reflected file download: a
		// path that ends in an extension it does not know gets this.
		last := path[strings.LastIndexByte(path, '/')+1:]
		if i := strings.LastIndexByte(last, '.'); i >= 0 && strings.TrimSpace(last[i+1:]) != "" && !safeExtensions[strings.ToLower(last[i+1:])] {
			response.SetHeader("Content-Disposition", "inline;filename=f.txt")
		}
		text(method + " " + request.GetRequestURI() + " " + describe(current()))
	default:
		// Spring MVC's resource handler: its CORS processing, then 404.
		if a.boot == "3.5" {
			for _, v := range []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers"} {
				response.AddHeader("Vary", v)
			}
		}
		response.SendError(404, "No static resource "+strings.Trim(path, "/")+".")
	}
}

// jsonEntryPoint is recorder.JsonEntryPoint.
type jsonEntryPoint struct {
	java.Object
	label string
}

func (e *jsonEntryPoint) Commence(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, ex *security.AuthenticationException) {
	response.SetStatus(401)
	response.SetContentType("application/json")
	response.GetWriter().Write(`{"error":"unauthorized","by":"` + e.label + `","exception":"` + java.GetClass(ex.Self()).GetSimpleName() +
		`","message":"` + ex.GetMessage() + `"}`)
}

// jsonDeniedHandler is recorder.JsonDeniedHandler.
type jsonDeniedHandler struct {
	java.Object
	label string
}

func (h *jsonDeniedHandler) Handle(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, ex *security.AccessDeniedException) {
	response.SetStatus(403)
	response.SetContentType("application/json;charset=UTF-8")
	response.GetWriter().Write(`{"error":"forbidden","by":"` + h.label + `","exception":"` + java.GetClass(ex.Self()).GetSimpleName() +
		`","message":"` + ex.GetMessage() + `"}`)
}

// tokenFilter is recorder.TokenFilter: an application class that
// extends OncePerRequestFilter.
type tokenFilter struct {
	security.OncePerRequestFilter
	users security.UserDetailsService
}

var tokenFilterClass = java.NewClass("recorder.TokenFilter", "TokenFilter", java.KindClass)

func newTokenFilter(users security.UserDetailsService) *tokenFilter {
	f := &tokenFilter{users: users}
	f.SetSelf(f)
	f.Init0()
	return f
}

func (f *tokenFilter) Class_() *java.Class { return tokenFilterClass }

func (f *tokenFilter) DoFilterInternal(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, chain security.FilterChain) {
	header := request.GetHeader("Authorization")
	if header != java.NullString && strings.HasPrefix(header, "Bearer ") {
		token := header[7:]
		switch token {
		case "bad":
			response.SendError(401, "bad token")
			return
		case "written":
			response.SetStatus(401)
			response.SetContentType("application/json")
			response.GetWriter().Write(`{"error":"token"}`)
			return
		case "throw":
			panic(java.New1((*security.BadCredentialsException).InitM, "token rejected"))
		}
		var auth *security.UsernamePasswordAuthenticationToken
		if strings.HasPrefix(token, "u:") {
			user := f.users.LoadUserByUsername(th, token[2:])
			auth = security.NewAuthenticatedToken(user, nil, user.GetAuthorities())
		} else {
			parts := strings.Split(token, "|")
			authorities := ""
			if len(parts) > 1 {
				authorities = parts[1]
			}
			auth = security.NewAuthenticatedToken(parts[0], nil, security.CommaSeparatedStringToAuthorityList(authorities))
		}
		auth.SetDetails(security.BuildDetails(request))
		security.GetContext(th).SetAuthentication(auth)
	}
	chain.DoFilter(th, request, response)
}

// traceFilter is recorder.TraceFilter.
type traceFilter struct {
	security.OncePerRequestFilter
	label string
}

var traceFilterClass = java.NewClass("recorder.TraceFilter", "TraceFilter", java.KindClass)

func newTraceFilter(label string) *traceFilter {
	f := &traceFilter{label: label}
	f.SetSelf(f)
	f.Init0()
	return f
}

func (f *traceFilter) Class_() *java.Class { return traceFilterClass }

func (f *traceFilter) DoFilterInternal(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, chain security.FilterChain) {
	name := "none"
	if a := security.GetContext(th).GetAuthentication(); a != nil {
		name = a.GetName()
	}
	response.AddHeader("X-Trace", f.label+"="+name)
	chain.DoFilter(th, request, response)
}

// clearFilter is recorder.ClearFilter.
type clearFilter struct {
	security.OncePerRequestFilter
}

var clearFilterClass = java.NewClass("recorder.ClearFilter", "ClearFilter", java.KindClass)

func newClearFilter() *clearFilter {
	f := &clearFilter{}
	f.SetSelf(f)
	f.Init0()
	return f
}

func (f *clearFilter) Class_() *java.Class { return clearFilterClass }

func (f *clearFilter) DoFilterInternal(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse, chain security.FilterChain) {
	if request.GetHeader("X-Clear") != java.NullString {
		security.ClearContext(th)
	}
	chain.DoFilter(th, request, response)
}

// The standard filter classes a configuration names.
var (
	usernamePasswordAuthenticationFilter = java.JDKClass("org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter")
	securityContextHolderFilterClass     = java.JDKClass("org.springframework.security.web.context.SecurityContextHolderFilter")
	headerWriterFilterClass              = java.JDKClass("org.springframework.security.web.header.HeaderWriterFilter")
	basicAuthenticationFilterClass       = java.JDKClass("org.springframework.security.web.authentication.www.BasicAuthenticationFilter")
	authorizationFilterClass             = java.JDKClass("org.springframework.security.web.access.intercept.AuthorizationFilter")
)

const adminHash = "$2y$10$jrqP5m89PYLRyNVkhuPaYeZq3yWQqhPswlWN2d3dPpYHugwkjbBaC"
const opsHash = "$2y$04$GOuhU1aghFREbCk1B/51qOERYEI2i9bRcqifKEHjxHLZYwnTnIn8i"

// users is recorder.Users.
func users() *security.InMemoryUserDetailsManager {
	b := security.UserWithUsername
	return security.NewInMemoryUserDetailsManager([]security.UserDetails{
		b("user").Password("{noop}password").Roles([]string{"USER"}).Build(),
		b("admin").Password("{bcrypt}" + adminHash).Roles([]string{"ADMIN", "USER"}).Build(),
		b("staff").Password("{noop}staff").Authorities([]string{"ROLE_STAFF", "perm:read"}).Build(),
		b("writer").Password("{noop}writer").Authorities([]string{"perm:write"}).Build(),
		b("locked").Password("{noop}locked").Roles([]string{"USER"}).AccountLocked(true).Build(),
		b("disabled").Password("{noop}disabled").Roles([]string{"USER"}).Disabled(true).Build(),
		b("expired").Password("{noop}expired").Roles([]string{"USER"}).AccountExpired(true).Build(),
		b("stale").Password("{noop}stale").Roles([]string{"USER"}).CredentialsExpired(true).Build(),
		b("colon").Password("{noop}pa:ss").Roles([]string{"USER"}).Build(),
		b("jürgen").Password("{noop}päss").Roles([]string{"USER"}).Build(),
		b("nohash").Password("plain").Roles([]string{"USER"}).Build(),
	})
}

// appUserDetailsService is recorder.AppUserDetailsService.
type appUserDetailsService struct {
	java.Object
	rows map[string][3]string
}

func newAppUserDetailsService() *appUserDetailsService {
	return &appUserDetailsService{rows: map[string][3]string{
		"admin": {adminHash, "ROLE_ADMIN,ROLE_USER", "ok"},
		"ops":   {opsHash, "ROLE_OPS,perm:read", "ok"},
		"gone":  {opsHash, "ROLE_USER", "disabled"},
		"shut":  {opsHash, "ROLE_USER", "locked"},
		"raw":   {"not-a-bcrypt-hash", "ROLE_USER", "ok"},
	}}
}

func (s *appUserDetailsService) LoadUserByUsername(th *java.Thread, username string) security.UserDetails {
	row, ok := s.rows[username]
	if !ok {
		panic(java.New1((*security.UsernameNotFoundException).InitM, "no user named "+username))
	}
	authorities := java.NewArrayList()
	for _, a := range strings.Split(row[1], ",") {
		authorities.Add(security.NewSimpleGrantedAuthority(a))
	}
	return security.NewUserFull(username, row[0], row[2] != "disabled", true, true, row[2] != "locked", authorities)
}
