// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"net/url"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// CorsConfiguration is org.springframework.web.cors.CorsConfiguration.
// A nil list is Spring's null (not configured).
type CorsConfiguration struct {
	java.Object
	allowedOrigins        []string
	allowedOriginPatterns []originPattern
	allowedMethods        []string
	// resolvedMethods is nil when every method is allowed.
	resolvedMethods     []string
	methodsSet          bool
	allowedHeaders      []string
	exposedHeaders      []string
	allowCredentials    *bool
	allowPrivateNetwork *bool
	maxAge              *int64
}

type originPattern struct {
	declared string
	pattern  *java.Pattern
}

// NewCorsConfiguration is `new CorsConfiguration()`.
func NewCorsConfiguration() *CorsConfiguration {
	c := &CorsConfiguration{resolvedMethods: []string{"GET", "HEAD"}}
	c.SetSelf(c)
	return c
}

func trimTrailingSlash(origin string) string {
	return strings.TrimSuffix(origin, "/")
}

// SetAllowedOrigins is setAllowedOrigins(List<String>); nil is null.
func (c *CorsConfiguration) SetAllowedOrigins(origins []string) {
	if origins == nil {
		c.allowedOrigins = nil
		return
	}
	c.allowedOrigins = []string{}
	for _, o := range origins {
		c.AddAllowedOrigin(o)
	}
}

// AddAllowedOrigin is addAllowedOrigin(String).
func (c *CorsConfiguration) AddAllowedOrigin(origin string) {
	if origin == java.NullString {
		return
	}
	if c.allowedOrigins == nil {
		c.allowedOrigins = []string{}
	}
	c.allowedOrigins = append(c.allowedOrigins, trimTrailingSlash(origin))
}

// SetAllowedOriginPatterns is setAllowedOriginPatterns(List<String>).
func (c *CorsConfiguration) SetAllowedOriginPatterns(patterns []string) *CorsConfiguration {
	c.allowedOriginPatterns = nil
	if patterns == nil {
		return c
	}
	c.allowedOriginPatterns = []originPattern{}
	for _, p := range patterns {
		c.AddAllowedOriginPattern(p)
	}
	return c
}

var originPortsPattern = java.PatternCompile(`(.*):\[(\*|\d+(,\d+)*)]`)

// AddAllowedOriginPattern is addAllowedOriginPattern(String): the
// java.util.regex pattern CorsConfiguration.OriginPattern builds, by the
// same string operations (\Q...\E around the value, * as .*, the port
// list as an alternation).
func (c *CorsConfiguration) AddAllowedOriginPattern(pattern string) {
	if pattern == java.NullString {
		return
	}
	pattern = trimTrailingSlash(pattern)
	value, ports, hasPorts := pattern, "", false
	if m := originPortsPattern.Matcher(pattern); m.Matches() {
		value, ports, hasPorts = m.GroupN(1), m.GroupN(2), true
	}
	regex := strings.ReplaceAll(`\Q`+value+`\E`, "*", `\E.*\Q`)
	if hasPorts {
		if ports == "*" {
			regex += `(:\d+)?`
		} else {
			regex += ":(" + strings.ReplaceAll(ports, ",", "|") + ")"
		}
	}
	c.allowedOriginPatterns = append(c.allowedOriginPatterns, originPattern{declared: pattern, pattern: java.PatternCompile(regex)})
}

// SetAllowedMethods is setAllowedMethods(List<String>).
func (c *CorsConfiguration) SetAllowedMethods(methods []string) {
	c.methodsSet = true
	if methods == nil {
		c.allowedMethods = nil
		c.resolvedMethods = []string{"GET", "HEAD"}
		return
	}
	c.allowedMethods = append([]string{}, methods...)
	if len(methods) == 0 {
		c.resolvedMethods = []string{"GET", "HEAD"}
		return
	}
	c.resolvedMethods = []string{}
	for _, m := range methods {
		if m == "*" {
			c.resolvedMethods = nil
			break
		}
		c.resolvedMethods = append(c.resolvedMethods, m)
	}
}

// AddAllowedMethod is addAllowedMethod(String).
func (c *CorsConfiguration) AddAllowedMethod(method string) {
	if method == java.NullString || strings.TrimSpace(method) == "" {
		return
	}
	if c.allowedMethods == nil {
		c.allowedMethods = []string{}
		c.resolvedMethods = []string{}
	}
	c.methodsSet = true
	c.allowedMethods = append(c.allowedMethods, method)
	if method == "*" {
		c.resolvedMethods = nil
	} else if c.resolvedMethods != nil {
		c.resolvedMethods = append(c.resolvedMethods, method)
	}
}

// SetAllowedHeaders is setAllowedHeaders(List<String>).
func (c *CorsConfiguration) SetAllowedHeaders(headers []string) {
	c.allowedHeaders = cloneList(headers)
}

// AddAllowedHeader is addAllowedHeader(String).
func (c *CorsConfiguration) AddAllowedHeader(h string) {
	if c.allowedHeaders == nil {
		c.allowedHeaders = []string{}
	}
	c.allowedHeaders = append(c.allowedHeaders, h)
}

// SetExposedHeaders is setExposedHeaders(List<String>).
func (c *CorsConfiguration) SetExposedHeaders(headers []string) {
	c.exposedHeaders = cloneList(headers)
}

// AddExposedHeader is addExposedHeader(String).
func (c *CorsConfiguration) AddExposedHeader(h string) {
	if c.exposedHeaders == nil {
		c.exposedHeaders = []string{}
	}
	c.exposedHeaders = append(c.exposedHeaders, h)
}

// SetAllowCredentials is setAllowCredentials(Boolean); nil is null.
func (c *CorsConfiguration) SetAllowCredentials(v *bool) { c.allowCredentials = v }

// SetAllowPrivateNetwork is setAllowPrivateNetwork(Boolean).
func (c *CorsConfiguration) SetAllowPrivateNetwork(v *bool) { c.allowPrivateNetwork = v }

// SetMaxAge is setMaxAge(Long); nil is null.
func (c *CorsConfiguration) SetMaxAge(seconds *int64) { c.maxAge = seconds }

func cloneList(s []string) []string {
	if s == nil {
		return nil
	}
	return append([]string{}, s...)
}

// ApplyPermitDefaultValues is applyPermitDefaultValues().
func (c *CorsConfiguration) ApplyPermitDefaultValues() *CorsConfiguration {
	if c.allowedOrigins == nil && c.allowedOriginPatterns == nil {
		c.allowedOrigins = []string{"*"}
	}
	if c.allowedMethods == nil {
		c.allowedMethods = []string{"GET", "HEAD", "POST"}
		c.resolvedMethods = []string{"GET", "HEAD", "POST"}
	}
	if c.allowedHeaders == nil {
		c.allowedHeaders = []string{"*"}
	}
	if c.maxAge == nil {
		v := int64(1800)
		c.maxAge = &v
	}
	return c
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// checkOrigin is CorsConfiguration.checkOrigin: the value for
// Access-Control-Allow-Origin, or false.
func (c *CorsConfiguration) checkOrigin(origin string) (string, bool) {
	if !hasText(origin) {
		return "", false
	}
	toCheck := trimTrailingSlash(origin)
	if len(c.allowedOrigins) > 0 {
		if containsString(c.allowedOrigins, "*") {
			if c.allowCredentials != nil && *c.allowCredentials {
				panic(illegalArgument("When allowCredentials is true, allowedOrigins cannot contain the special value \"*\" " +
					"since that cannot be set on the \"Access-Control-Allow-Origin\" response header. " +
					"To allow credentials to a set of origins, list them explicitly " +
					"or consider using \"allowedOriginPatterns\" instead."))
			}
			if c.allowPrivateNetwork != nil && *c.allowPrivateNetwork {
				panic(illegalArgument("When allowPrivateNetwork is true, allowedOrigins cannot contain the special value \"*\" " +
					"as it is not recommended from a security perspective. " +
					"To allow private network access to a set of origins, list them explicitly " +
					"or consider using \"allowedOriginPatterns\" instead."))
			}
			return "*", true
		}
		for _, allowed := range c.allowedOrigins {
			if equalsIgnoreCase(toCheck, allowed) {
				return origin, true
			}
		}
	}
	for _, p := range c.allowedOriginPatterns {
		if p.declared == "*" || p.pattern.Matcher(toCheck).Matches() {
			return origin, true
		}
	}
	return "", false
}

// checkMethod is CorsConfiguration.checkHttpMethod.
func (c *CorsConfiguration) checkMethod(method string, present bool) ([]string, bool) {
	if !present {
		return nil, false
	}
	if c.resolvedMethods == nil {
		return []string{method}, true
	}
	if containsString(c.resolvedMethods, method) {
		return c.resolvedMethods, true
	}
	return nil, false
}

// checkHeaders is CorsConfiguration.checkHeaders; ok is false for null.
func (c *CorsConfiguration) checkHeaders(requested []string) ([]string, bool) {
	if len(requested) == 0 {
		return []string{}, true
	}
	if len(c.allowedHeaders) == 0 {
		return nil, false
	}
	any := containsString(c.allowedHeaders, "*")
	var result []string
	for _, h := range requested {
		if strings.TrimSpace(h) == "" {
			continue
		}
		h = strings.TrimSpace(h)
		if any {
			result = append(result, h)
			continue
		}
		for _, allowed := range c.allowedHeaders {
			if equalsIgnoreCase(h, allowed) {
				result = append(result, h)
				break
			}
		}
	}
	return result, len(result) > 0
}

// CorsConfigurationSource is org.springframework.web.cors.CorsConfigurationSource.
type CorsConfigurationSource interface {
	// GetCorsConfiguration returns the configuration for a request, or nil.
	GetCorsConfiguration(request HttpServletRequest) *CorsConfiguration
}

// CorsConfigurationSourceFunc adapts a function (a lambda) to CorsConfigurationSource.
type CorsConfigurationSourceFunc func(request HttpServletRequest) *CorsConfiguration

func (f CorsConfigurationSourceFunc) GetCorsConfiguration(r HttpServletRequest) *CorsConfiguration {
	return f(r)
}

// UrlBasedCorsConfigurationSource maps path patterns to configurations.
type UrlBasedCorsConfigurationSource struct {
	java.Object
	patterns []string
	configs  []*CorsConfiguration
}

// NewUrlBasedCorsConfigurationSource is `new UrlBasedCorsConfigurationSource()`.
func NewUrlBasedCorsConfigurationSource() *UrlBasedCorsConfigurationSource {
	s := &UrlBasedCorsConfigurationSource{}
	s.SetSelf(s)
	return s
}

// RegisterCorsConfiguration is registerCorsConfiguration(pattern, config).
func (s *UrlBasedCorsConfigurationSource) RegisterCorsConfiguration(pattern string, config *CorsConfiguration) {
	if err := antPatternError(pattern); err != nil {
		panic(illegalArgument(err.Error()))
	}
	// The CorsFilter matches the mappings with AntPathMatcher.
	checkAntBound("UrlBasedCorsConfigurationSource.registerCorsConfiguration", pattern)
	for i, p := range s.patterns {
		if p == pattern {
			s.configs[i] = config
			return
		}
	}
	s.patterns = append(s.patterns, pattern)
	s.configs = append(s.configs, config)
}

// GetCorsConfiguration returns the first registered configuration
// whose pattern matches the lookup path.
func (s *UrlBasedCorsConfigurationSource) GetCorsConfiguration(request HttpServletRequest) *CorsConfiguration {
	path := servletLookupPath(request)
	for i, p := range s.patterns {
		if antMatch(p, path) {
			return s.configs[i]
		}
	}
	return nil
}

// corsFilter is org.springframework.web.filter.CorsFilter with
// DefaultCorsProcessor.
type corsFilter struct {
	source CorsConfigurationSource
}

func (f *corsFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	oncePerRequest(th, request, response, chain, &onceArgs{
		name: "org.springframework.web.filter.CorsFilter",
		filter: func(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
			config := f.source.GetCorsConfiguration(request)
			valid := corsProcess(config, request, response)
			if !valid || isPreFlight(request) {
				return
			}
			chain.DoFilter(th, request, response)
		},
	})
}

func isPreFlight(request HttpServletRequest) bool {
	_, origin := header(request, "Origin")
	_, method := header(request, "Access-Control-Request-Method")
	return request.GetMethod() == "OPTIONS" && origin && method
}

func defaultPort(scheme string, port int) int {
	if port == -1 {
		switch scheme {
		case "http", "ws":
			return 80
		case "https", "wss":
			return 443
		}
	}
	return port
}

// isCorsRequest is CorsUtils.isCorsRequest: an Origin that differs
// from the request's own scheme, host and port.
func isCorsRequest(request HttpServletRequest) bool {
	origin, ok := header(request, "Origin")
	if !ok {
		return false
	}
	var scheme, host string
	port := -1
	if u, err := url.Parse(origin); err == nil {
		scheme, host = u.Scheme, u.Hostname()
		if p := u.Port(); p != "" {
			port = int(java.ParseInt(p))
		}
	}
	reqScheme := request.GetScheme()
	return !(reqScheme == scheme && request.GetServerName() == host &&
		defaultPort(reqScheme, int(request.GetServerPort())) == defaultPort(scheme, port))
}

func corsReject(response HttpServletResponse) {
	response.SetStatus(403)
	w := response.GetWriter()
	w.Write("Invalid CORS request")
	w.Flush()
}

// corsProcess is DefaultCorsProcessor.processRequest.
func corsProcess(config *CorsConfiguration, request HttpServletRequest, response HttpServletResponse) bool {
	if config == nil && line().preflightWithoutConfigPasses {
		// Spring Framework 7: a path with no CORS configuration is left
		// alone: no Vary headers, and a preflight request is not rejected
		// (the filter still answers it without going further).
		return true
	}
	vary := response.GetHeaders("Vary")
	for _, v := range []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers"} {
		if !containsString(vary, v) {
			response.AddHeader("Vary", v)
		}
	}
	if !isCorsRequest(request) {
		return true
	}
	if response.GetHeader("Access-Control-Allow-Origin") != java.NullString {
		return true
	}
	preFlight := isPreFlight(request)
	if config == nil {
		if preFlight && !line().preflightWithoutConfigPasses {
			corsReject(response)
			return false
		}
		return true
	}
	origin, _ := header(request, "Origin")
	allowOrigin, ok := config.checkOrigin(origin)
	if !ok {
		corsReject(response)
		return false
	}
	method, methodPresent := request.GetMethod(), true
	if preFlight {
		method, methodPresent = header(request, "Access-Control-Request-Method")
		methodPresent = methodPresent && method != ""
	}
	allowMethods, ok := config.checkMethod(method, methodPresent)
	if !ok {
		corsReject(response)
		return false
	}
	var requested []string
	if preFlight {
		if v, has := header(request, "Access-Control-Request-Headers"); has {
			for _, h := range strings.Split(v, ",") {
				if h = strings.TrimSpace(h); h != "" {
					requested = append(requested, h)
				}
			}
		}
	}
	allowHeaders, ok := config.checkHeaders(requested)
	if preFlight && !ok {
		corsReject(response)
		return false
	}
	response.SetHeader("Access-Control-Allow-Origin", allowOrigin)
	if preFlight {
		response.SetHeader("Access-Control-Allow-Methods", strings.Join(allowMethods, ","))
	}
	if preFlight && len(allowHeaders) > 0 {
		response.SetHeader("Access-Control-Allow-Headers", strings.Join(allowHeaders, ", "))
	}
	if len(config.exposedHeaders) > 0 {
		response.SetHeader("Access-Control-Expose-Headers", strings.Join(config.exposedHeaders, ", "))
	}
	if config.allowCredentials != nil && *config.allowCredentials {
		response.SetHeader("Access-Control-Allow-Credentials", "true")
	}
	if config.allowPrivateNetwork != nil && *config.allowPrivateNetwork &&
		equalsIgnoreCase(orEmpty(request.GetHeader("Access-Control-Request-Private-Network")), "true") {
		response.SetHeader("Access-Control-Allow-Private-Network", "true")
	}
	if preFlight && config.maxAge != nil {
		response.SetHeader("Access-Control-Max-Age", java.LongToString(*config.maxAge))
	}
	return true
}
