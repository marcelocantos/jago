// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"github.com/marcelocantos/jago/rt/java"
)

// HeadersConfigurer is the headers() configurer: the security response
// headers.
type HeadersConfigurer struct {
	http *HttpSecurity

	contentTypeOptions bool
	xss                string // "" when off
	cacheControl       bool
	hsts               *HstsConfig
	frameOptions       string // "" when off
	csp                *ContentSecurityPolicyConfig
	referrerPolicy     string
	featurePolicy      string
	permissionsPolicy  string
	coop, coep, corp   string
	custom             []headerWriter
}

func newHeadersConfigurer(h *HttpSecurity) *HeadersConfigurer {
	return &HeadersConfigurer{
		http: h, contentTypeOptions: true, xss: "0", cacheControl: true,
		hsts: &HstsConfig{maxAge: 31536000, includeSubDomains: true}, frameOptions: "DENY",
	}
}

// Headers is headers(Customizer).
func (h *HttpSecurity) Headers(customizer func(*HeadersConfigurer)) *HttpSecurity {
	h.mutable()
	if h.headers == nil {
		h.headers = newHeadersConfigurer(h)
		h.applied("headers")
	}
	customizer(h.headers)
	return h
}

// HeadersChained is the deprecated headers().
func (h *HttpSecurity) HeadersChained() *HeadersConfigurer {
	h.Headers(func(*HeadersConfigurer) {})
	return h.headers
}

func (c *HeadersConfigurer) And() *HttpSecurity { return c.http }

// Disable is headers.disable().
func (c *HeadersConfigurer) Disable() *HttpSecurity {
	c.http.headers = nil
	c.http.removed("headers")
	return c.http
}

// DefaultsDisabled is headers.defaultsDisabled().
func (c *HeadersConfigurer) DefaultsDisabled() *HeadersConfigurer {
	c.contentTypeOptions, c.xss, c.cacheControl, c.hsts, c.frameOptions = false, "", false, nil, ""
	return c
}

// ContentTypeOptionsConfig configures X-Content-Type-Options.
type ContentTypeOptionsConfig struct{ c *HeadersConfigurer }

func (o *ContentTypeOptionsConfig) Disable() *HeadersConfigurer {
	o.c.contentTypeOptions = false
	return o.c
}

// ContentTypeOptions is headers.contentTypeOptions(Customizer).
func (c *HeadersConfigurer) ContentTypeOptions(customizer func(*ContentTypeOptionsConfig)) *HeadersConfigurer {
	c.contentTypeOptions = true
	customizer(&ContentTypeOptionsConfig{c})
	return c
}

// XXssConfig configures X-XSS-Protection.
type XXssConfig struct{ c *HeadersConfigurer }

func (x *XXssConfig) Disable() *HeadersConfigurer { x.c.xss = ""; return x.c }

// HeaderValue is xssProtection.headerValue(value): the argument is the
// XXssProtectionHeaderWriter.HeaderValue constant's name or text.
func (x *XXssConfig) HeaderValue(value any) *XXssConfig {
	switch enumName(value) {
	case "DISABLED", "0":
		x.c.xss = "0"
	case "ENABLED", "1":
		x.c.xss = "1"
	case "ENABLED_MODE_BLOCK", "1; mode=block":
		x.c.xss = "1; mode=block"
	default:
		panic(illegalArgument("headerValue cannot be null"))
	}
	return x
}

// XssProtection is headers.xssProtection(Customizer).
func (c *HeadersConfigurer) XssProtection(customizer func(*XXssConfig)) *HeadersConfigurer {
	if c.xss == "" {
		c.xss = "0"
	}
	customizer(&XXssConfig{c})
	return c
}

// CacheControlConfig configures the cache headers.
type CacheControlConfig struct{ c *HeadersConfigurer }

func (o *CacheControlConfig) Disable() *HeadersConfigurer { o.c.cacheControl = false; return o.c }

// CacheControl is headers.cacheControl(Customizer).
func (c *HeadersConfigurer) CacheControl(customizer func(*CacheControlConfig)) *HeadersConfigurer {
	c.cacheControl = true
	customizer(&CacheControlConfig{c})
	return c
}

// HstsConfig configures Strict-Transport-Security.
type HstsConfig struct {
	c                 *HeadersConfigurer
	maxAge            int64
	includeSubDomains bool
	preload           bool
}

func (o *HstsConfig) Disable() *HeadersConfigurer { o.c.hsts = nil; return o.c }
func (o *HstsConfig) MaxAgeInSeconds(seconds int64) *HstsConfig {
	if seconds < 0 {
		panic(illegalArgument("maxAgeInSeconds must be non-negative. Got " + java.LongToString(seconds)))
	}
	o.maxAge = seconds
	return o
}
func (o *HstsConfig) IncludeSubDomains(v bool) *HstsConfig { o.includeSubDomains = v; return o }
func (o *HstsConfig) Preload(v bool) *HstsConfig           { o.preload = v; return o }

// HttpStrictTransportSecurity is headers.httpStrictTransportSecurity(Customizer).
func (c *HeadersConfigurer) HttpStrictTransportSecurity(customizer func(*HstsConfig)) *HeadersConfigurer {
	if c.hsts == nil {
		c.hsts = &HstsConfig{maxAge: 31536000, includeSubDomains: true}
	}
	c.hsts.c = c
	customizer(c.hsts)
	return c
}

// FrameOptionsConfig configures X-Frame-Options.
type FrameOptionsConfig struct{ c *HeadersConfigurer }

func (o *FrameOptionsConfig) Disable() *HeadersConfigurer { o.c.frameOptions = ""; return o.c }
func (o *FrameOptionsConfig) Deny() *HeadersConfigurer    { o.c.frameOptions = "DENY"; return o.c }
func (o *FrameOptionsConfig) SameOrigin() *HeadersConfigurer {
	o.c.frameOptions = "SAMEORIGIN"
	return o.c
}

// FrameOptions is headers.frameOptions(Customizer).
func (c *HeadersConfigurer) FrameOptions(customizer func(*FrameOptionsConfig)) *HeadersConfigurer {
	if c.frameOptions == "" {
		c.frameOptions = "DENY"
	}
	customizer(&FrameOptionsConfig{c})
	return c
}

// ContentSecurityPolicyConfig configures Content-Security-Policy.
type ContentSecurityPolicyConfig struct {
	c          *HeadersConfigurer
	directives string
	reportOnly bool
}

func (o *ContentSecurityPolicyConfig) PolicyDirectives(directives string) *ContentSecurityPolicyConfig {
	if directives == java.NullString || directives == "" {
		panic(illegalArgument("policyDirectives cannot be null or empty"))
	}
	o.directives = directives
	return o
}

func (o *ContentSecurityPolicyConfig) ReportOnly() *ContentSecurityPolicyConfig {
	o.reportOnly = true
	return o
}

// ContentSecurityPolicy is headers.contentSecurityPolicy(Customizer).
func (c *HeadersConfigurer) ContentSecurityPolicy(customizer func(*ContentSecurityPolicyConfig)) *HeadersConfigurer {
	if c.csp == nil {
		c.csp = &ContentSecurityPolicyConfig{c: c, directives: "default-src 'self'"}
	}
	customizer(c.csp)
	return c
}

// ReferrerPolicyConfig configures Referrer-Policy.
type ReferrerPolicyConfig struct{ c *HeadersConfigurer }

var referrerPolicies = map[string]string{
	"NO_REFERRER": "no-referrer", "NO_REFERRER_WHEN_DOWNGRADE": "no-referrer-when-downgrade", "SAME_ORIGIN": "same-origin",
	"ORIGIN": "origin", "STRICT_ORIGIN": "strict-origin", "ORIGIN_WHEN_CROSS_ORIGIN": "origin-when-cross-origin",
	"STRICT_ORIGIN_WHEN_CROSS_ORIGIN": "strict-origin-when-cross-origin", "UNSAFE_URL": "unsafe-url",
}

// Policy is referrerPolicy.policy(policy): the ReferrerPolicy constant.
func (o *ReferrerPolicyConfig) Policy(policy any) *ReferrerPolicyConfig {
	v, ok := referrerPolicies[enumName(policy)]
	if !ok {
		panic(illegalArgument("policy can not be null"))
	}
	o.c.referrerPolicy = v
	return o
}

// ReferrerPolicy is headers.referrerPolicy(Customizer).
func (c *HeadersConfigurer) ReferrerPolicy(customizer func(*ReferrerPolicyConfig)) *HeadersConfigurer {
	if c.referrerPolicy == "" {
		c.referrerPolicy = "no-referrer"
	}
	customizer(&ReferrerPolicyConfig{c})
	return c
}

// PermissionsPolicyConfig configures Permissions-Policy.
type PermissionsPolicyConfig struct{ c *HeadersConfigurer }

func (o *PermissionsPolicyConfig) Policy(policy string) *PermissionsPolicyConfig {
	if policy == java.NullString || policy == "" {
		panic(illegalArgument("policy can not be null or empty"))
	}
	o.c.permissionsPolicy = policy
	return o
}

// PermissionsPolicyHeader is headers.permissionsPolicyHeader(Customizer)
// (permissionsPolicy in older code).
func (c *HeadersConfigurer) PermissionsPolicyHeader(customizer func(*PermissionsPolicyConfig)) *HeadersConfigurer {
	customizer(&PermissionsPolicyConfig{c})
	return c
}

// CrossOriginPolicyConfig configures one of the Cross-Origin-*-Policy
// headers; with no policy set, nothing is written.
type CrossOriginPolicyConfig struct {
	set    func(string)
	values map[string]string
}

func (o *CrossOriginPolicyConfig) Policy(policy any) *CrossOriginPolicyConfig {
	v, ok := o.values[enumName(policy)]
	if !ok {
		panic(illegalArgument("policy cannot be null"))
	}
	o.set(v)
	return o
}

// CrossOriginOpenerPolicy is headers.crossOriginOpenerPolicy(Customizer).
func (c *HeadersConfigurer) CrossOriginOpenerPolicy(customizer func(*CrossOriginPolicyConfig)) *HeadersConfigurer {
	customizer(&CrossOriginPolicyConfig{set: func(v string) { c.coop = v }, values: map[string]string{
		"UNSAFE_NONE": "unsafe-none", "SAME_ORIGIN_ALLOW_POPUPS": "same-origin-allow-popups", "SAME_ORIGIN": "same-origin",
	}})
	return c
}

// CrossOriginEmbedderPolicy is headers.crossOriginEmbedderPolicy(Customizer).
func (c *HeadersConfigurer) CrossOriginEmbedderPolicy(customizer func(*CrossOriginPolicyConfig)) *HeadersConfigurer {
	customizer(&CrossOriginPolicyConfig{set: func(v string) { c.coep = v }, values: map[string]string{
		"UNSAFE_NONE": "unsafe-none", "REQUIRE_CORP": "require-corp", "CREDENTIALLESS": "credentialless",
	}})
	return c
}

// CrossOriginResourcePolicy is headers.crossOriginResourcePolicy(Customizer).
func (c *HeadersConfigurer) CrossOriginResourcePolicy(customizer func(*CrossOriginPolicyConfig)) *HeadersConfigurer {
	customizer(&CrossOriginPolicyConfig{set: func(v string) { c.corp = v }, values: map[string]string{
		"CROSS_ORIGIN": "cross-origin", "SAME_ORIGIN": "same-origin", "SAME_SITE": "same-site",
	}})
	return c
}

// HeaderWriter is org.springframework.security.web.header.HeaderWriter.
type HeaderWriter interface {
	WriteHeaders(request HttpServletRequest, response HttpServletResponse)
}

// HeaderWriterFunc adapts a lambda to HeaderWriter.
type HeaderWriterFunc func(request HttpServletRequest, response HttpServletResponse)

func (f HeaderWriterFunc) WriteHeaders(request HttpServletRequest, response HttpServletResponse) {
	f(request, response)
}

// StaticHeadersWriter is the class of that name for one header: the
// values are added unless the response already has the header.
type StaticHeadersWriter struct {
	java.Object
	write headerWriter
}

// NewStaticHeadersWriter is `new StaticHeadersWriter(headerName, headerValues...)`.
func NewStaticHeadersWriter(name string, values []string) *StaticHeadersWriter {
	if name == java.NullString {
		panic(illegalArgument("headerName cannot be null"))
	}
	if len(values) == 0 {
		panic(illegalArgument("headerValues cannot be null or empty"))
	}
	w := &StaticHeadersWriter{write: staticHeader(name, values...)}
	w.SetSelf(w)
	return w
}

func (w *StaticHeadersWriter) WriteHeaders(request HttpServletRequest, response HttpServletResponse) {
	w.write(request, response)
}

// AddHeaderWriter is headers.addHeaderWriter(HeaderWriter): the writer
// runs after the built-in ones, as Spring adds it.
func (c *HeadersConfigurer) AddHeaderWriter(w HeaderWriter) *HeadersConfigurer {
	if w == nil {
		panic(illegalArgument("headerWriter cannot be null"))
	}
	c.custom = append(c.custom, w.WriteHeaders)
	return c
}

// AddStaticHeader is headers.addHeaderWriter(new StaticHeadersWriter(name, values...)).
func (c *HeadersConfigurer) AddStaticHeader(name string, values []string) *HeadersConfigurer {
	if len(values) == 0 {
		panic(illegalArgument("headerValues cannot be null or empty"))
	}
	c.custom = append(c.custom, staticHeader(name, values...))
	return c
}

// enumName reads the name of an enum constant however the translated
// code passes it.
func enumName(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case interface{ Name() string }:
		return x.Name()
	case interface{ ToString() string }:
		return x.ToString()
	}
	return ""
}

func (c *HeadersConfigurer) build() Filter {
	var writers []headerWriter
	if c.contentTypeOptions {
		writers = append(writers, staticHeader("X-Content-Type-Options", "nosniff"))
	}
	if c.xss != "" {
		writers = append(writers, staticHeader("X-XSS-Protection", c.xss))
	}
	if c.cacheControl {
		writers = append(writers, cacheControlWriter)
	}
	if c.hsts != nil {
		writers = append(writers, hstsWriter(c.hsts.maxAge, c.hsts.includeSubDomains, c.hsts.preload))
	}
	if c.frameOptions != "" {
		// XFrameOptionsHeaderWriter sets the header whatever the
		// application wrote (the other writers keep an existing header).
		mode := c.frameOptions
		writers = append(writers, func(request HttpServletRequest, response HttpServletResponse) {
			response.SetHeader("X-Frame-Options", mode)
		})
	}
	if c.csp != nil {
		name := "Content-Security-Policy"
		if c.csp.reportOnly {
			name += "-Report-Only"
		}
		writers = append(writers, staticHeader(name, c.csp.directives))
	}
	if c.referrerPolicy != "" {
		writers = append(writers, staticHeader("Referrer-Policy", c.referrerPolicy))
	}
	if c.featurePolicy != "" {
		writers = append(writers, staticHeader("Feature-Policy", c.featurePolicy))
	}
	if c.permissionsPolicy != "" {
		writers = append(writers, staticHeader("Permissions-Policy", c.permissionsPolicy))
	}
	if c.coop != "" {
		writers = append(writers, staticHeader("Cross-Origin-Opener-Policy", c.coop))
	}
	if c.coep != "" {
		writers = append(writers, staticHeader("Cross-Origin-Embedder-Policy", c.coep))
	}
	if c.corp != "" {
		writers = append(writers, staticHeader("Cross-Origin-Resource-Policy", c.corp))
	}
	writers = append(writers, c.custom...)
	if len(writers) == 0 {
		panic(illegalState("Headers security is enabled, but no headers will be added. Either add headers or disable headers security"))
	}
	return &headerWriterFilter{writers: writers}
}
