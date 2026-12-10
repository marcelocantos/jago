// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// The corsorder configurations (testdata/recorder/.../config/corsorder,
// S32): three chains, A for /a/**, B for /b/** and C for /c/**, and a
// CORS source bean that differs in how it is declared, what it is
// named, and what instantiates it first. Which chains Spring gives a
// CorsFilter is in each line's recorded .chains.txt; the proxy takes it
// from there. They are replayed on the shipping container
// (TestReplayOnWeb): what Spring answers to a preflight request that
// the chain denies is Spring MVC's doing on the error dispatch, which
// rt/web reproduces and the test container does not.

// corsOrderRoutes is the recorder's Api.who on the three prefixes.
func corsOrderRoutes(app *web.App, jdk *json.JDK) {
	app.Handle(&web.Route{Method: "public java.lang.String recorder.Api.who(org.springframework.web.context.request.ServletWebRequest)",
		Controller: apiController, Paths: []string{"/a/**", "/b/**", "/c/**"}, Handler: func(c *web.Ctx) {
			r := webjava.Request(c)
			c.Text(r.GetMethod() + " " + r.GetRequestURI() + " " + describe(security.GetContext(webThread(c)).GetAuthentication()))
		}})
}

// corsOrderSource is Sources.registered(), or Sources.wide() with /c/** too.
func corsOrderSource(wide bool) *security.UrlBasedCorsConfigurationSource {
	allowed := func() *security.CorsConfiguration {
		c := security.NewCorsConfiguration()
		c.SetAllowedOrigins([]string{"http://example.test"})
		c.SetAllowedMethods([]string{"GET", "POST"})
		return c
	}
	source := security.NewUrlBasedCorsConfigurationSource()
	source.RegisterCorsConfiguration("/b/**", allowed())
	if wide {
		source.RegisterCorsConfiguration("/c/**", allowed())
	}
	return source
}

// corsOrderChain is Chains.basic(http, pattern) with the chain's own
// cors call, if any, and build().
func corsOrderChain(w *world, pattern string, cors func(*security.CorsConfigurer)) sfc {
	h := w.config.HttpSecurity()
	h.SecurityMatcher([]string{pattern}).
		Csrf(csrfOff).
		SessionManagement(stateless).
		AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() }).
		HttpBasic(basicDefaults)
	if cors != nil {
		h.Cors(cors)
	}
	return h.Build()
}

// corsOrder is one corsorder configuration.
type corsOrder struct {
	// named: the source bean is named corsConfigurationSource; else
	// appCors, for /b/** and /c/**.
	named bool
	// declaredUrlBased: its @Bean method returns
	// UrlBasedCorsConfigurationSource; else CorsConfigurationSource.
	declaredUrlBased bool
	// a, b, c are each chain's own cors call: "" for none, "defaults",
	// "disable", "local" (a source of the chain's own) or "bean" (the
	// source bean, passed by the application).
	a, b, c string
	// built is configuration.built.
	built []int
}

func corsDefaults(*security.CorsConfigurer)  {}
func corsDisable(c *security.CorsConfigurer) { c.Disable() }

var corsOrders = map[string]corsOrder{
	"co-iface-none":         {named: true},
	"co-iface-first":        {named: true, a: "defaults"},
	"co-iface-after":        {named: true, b: "defaults"},
	"co-iface-before":       {named: true, b: "defaults"},
	"co-iface-last":         {named: true, c: "defaults"},
	"co-iface-order":        {named: true, b: "defaults", built: []int{2, 1, 0}},
	"co-iface-disable":      {named: true, b: "defaults", c: "disable"},
	"co-iface-explicit":     {named: true, b: "local"},
	"co-iface-call":         {named: true, b: "bean"},
	"co-iface-other":        {named: true, b: "defaults"},
	"co-iface-param-after":  {named: true},
	"co-iface-param-before": {named: true},
	"co-iface-enable":       {named: true, b: "defaults"},
	"co-iface-enable-after": {named: true, b: "defaults"},
	"co-url-none":           {named: true, declaredUrlBased: true},
	"co-url-after":          {named: true, declaredUrlBased: true, b: "defaults"},
	"co-url-disable":        {named: true, declaredUrlBased: true, a: "disable"},
	"co-name-iface":         {b: "bean"},
	"co-name-url":           {declaredUrlBased: true},
}

func init() {
	for name, o := range corsOrders {
		source := corsOrderSource(!o.named)
		call := func(kind string) func(*security.CorsConfigurer) {
			switch kind {
			case "defaults":
				return corsDefaults
			case "disable":
				return corsDisable
			case "local":
				return func(c *security.CorsConfigurer) { c.ConfigurationSource(corsOrderSource(false)) }
			case "bean":
				return func(c *security.CorsConfigurer) { c.ConfigurationSource(source) }
			}
			return nil
		}
		webConfigurations[name] = corsOrderRoutes
		configurations[name] = configuration{
			built: o.built,
			beans: func(args *security.ConfigurationArgs, w *world) {
				u := users()
				args.UserDetailsService, args.UserDetailsPasswordService = u, u
				w.users = u
				// What generated wiring finds in the bean definitions
				// (NewConfigurationFromContext): the bean named
				// corsConfigurationSource, and whether any bean is
				// declared as UrlBasedCorsConfigurationSource.
				if o.named {
					args.CorsConfigurationSource = source
					args.UrlBasedCorsConfigurationSource = true
				}
				args.UrlBasedCorsConfigurationSourceDeclared = o.declaredUrlBased
			},
			chains: func(w *world) []sfc {
				return []sfc{
					corsOrderChain(w, "/a/**", call(o.a)),
					corsOrderChain(w, "/b/**", call(o.b)),
					corsOrderChain(w, "/c/**", call(o.c)),
				}
			},
		}
	}
}
