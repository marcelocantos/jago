// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Cors is the CorsConfiguration Spring registered for a mapping: what
// @CrossOrigin on the method and its class come to, after
// applyPermitDefaultValues. The witness records it resolved.
type Cors struct {
	AllowedOrigins        []string
	AllowedOriginPatterns []string
	AllowedMethods        []string
	AllowedHeaders        []string
	ExposedHeaders        []string
	AllowCredentials      *bool
	AllowPrivateNetwork   *bool
	MaxAge                *int64

	patterns []*regexp.Regexp
}

func (c *Cors) compile() error {
	if c == nil {
		return nil
	}
	if len(c.AllowedOriginPatterns) > 0 {
		return notImplemented("@CrossOrigin(originPatterns)")
	}
	return nil
}

type notImplementedError string

func (e notImplementedError) Error() string { return "web: not implemented: " + string(e) }

func notImplemented(what string) error { return notImplementedError(what) }

const (
	hOrigin       = "Origin"
	hACRMethod    = "Access-Control-Request-Method"
	hACRHeaders   = "Access-Control-Request-Headers"
	hACAOrigin    = "Access-Control-Allow-Origin"
	hACAMethods   = "Access-Control-Allow-Methods"
	hACAHeaders   = "Access-Control-Allow-Headers"
	hACExpose     = "Access-Control-Expose-Headers"
	hACACreds     = "Access-Control-Allow-Credentials"
	hACMaxAge     = "Access-Control-Max-Age"
	hACRPrivate   = "Access-Control-Request-Private-Network"
	hACAPrivate   = "Access-Control-Allow-Private-Network"
	invalidCORS   = "Invalid CORS request"
	defaultHTTP   = 80
	defaultHTTPS  = 443
	schemeHTTPS   = "https"
	schemeWSS     = "wss"
	wildcardValue = "*"
)

// isPreFlight is CorsUtils.isPreFlightRequest.
func isPreFlight(r *http.Request) bool {
	return r.Method == http.MethodOptions && r.Header.Get(hOrigin) != "" && r.Header.Get(hACRMethod) != ""
}

func portOf(scheme string, port int) int {
	if port != 0 {
		return port
	}
	if scheme == schemeHTTPS || scheme == schemeWSS {
		return defaultHTTPS
	}
	return defaultHTTP
}

// originPattern is the part of an Origin header
// UriComponentsBuilder.fromOriginHeader reads: scheme, host and port.
var originPattern = regexp.MustCompile(`^(?:([^:/?#]+):)?(?://(?:[^@/?#]*@)?(\[[^\]]*\]|[^:/?#]*)(?::([^/?#]*))?)?`)

// isCorsRequest is CorsUtils.isCorsRequest: an Origin that is not the
// request's own. ok is false for an Origin whose port is not a number,
// which Spring rejects; anything else is compared as it parses.
func (c *Ctx) isCorsRequest() (cors, ok bool) {
	origin := c.Request.Header.Get(hOrigin)
	if origin == "" {
		return false, true
	}
	m := originPattern.FindStringSubmatch(origin)
	scheme, host, port := m[1], m[2], 0
	if m[3] != "" {
		n, err := strconv.Atoi(m[3])
		if err != nil {
			return false, false
		}
		port = n
	}
	req := c.req
	same := scheme == req.GetScheme() && host == req.GetServerName() &&
		portOf(scheme, port) == portOf(req.GetScheme(), int(req.GetServerPort()))
	return !same, true
}

func (c *Ctx) rejectCors() {
	c.setStatus(http.StatusForbidden)
	if write := c.app.cfg.Java.WriteAndFlush; write != nil && c.out != nil {
		write(c, invalidCORS)
	} else {
		c.res.body = []byte(invalidCORS)
		c.res.committed = true
	}
	// DefaultCorsProcessor writes the body and flushes: chunked.
	c.res.flushed = true
}

// processCors is DefaultCorsProcessor.processRequest for the mapping's
// configuration (nil for a handler without one). It reports whether
// the request goes on to the handler.
func (c *Ctx) processCors(cfg *Cors) bool {
	h := c.res.header
	for _, v := range []string{hOrigin, hACRMethod, hACRHeaders} {
		present := false
		for _, have := range h.Values("Vary") {
			if have == v {
				present = true
			}
		}
		if !present {
			h.Add("Vary", v)
		}
	}
	cors, ok := c.isCorsRequest()
	if !ok {
		c.rejectCors()
		return false
	}
	if !cors || h.Get(hACAOrigin) != "" {
		return true
	}
	r := c.Request
	preflight := isPreFlight(r)
	if cfg == nil {
		if preflight {
			c.rejectCors()
			return false
		}
		return true
	}
	allowOrigin := cfg.checkOrigin(r.Header.Get(hOrigin))
	if allowOrigin == "" {
		c.rejectCors()
		return false
	}
	method := r.Method
	if preflight {
		method = r.Header.Get(hACRMethod)
	}
	allowMethods := cfg.checkMethod(method)
	if allowMethods == nil {
		c.rejectCors()
		return false
	}
	var requested []string
	if preflight {
		for _, line := range r.Header.Values(hACRHeaders) {
			for _, name := range strings.Split(line, ",") {
				if name = strings.TrimSpace(name); name != "" {
					requested = append(requested, name)
				}
			}
		}
	} else {
		for name := range r.Header {
			requested = append(requested, name)
		}
	}
	allowHeaders, headersOK := cfg.checkHeaders(requested)
	if preflight && !headersOK {
		c.rejectCors()
		return false
	}
	h.Set(hACAOrigin, allowOrigin)
	if preflight {
		h.Set(hACAMethods, strings.Join(allowMethods, ","))
		if len(allowHeaders) > 0 {
			h.Set(hACAHeaders, strings.Join(allowHeaders, ", "))
		}
	}
	if len(cfg.ExposedHeaders) > 0 {
		h.Set(hACExpose, strings.Join(cfg.ExposedHeaders, ", "))
	}
	if cfg.AllowCredentials != nil && *cfg.AllowCredentials {
		h.Set(hACACreds, "true")
	}
	if cfg.AllowPrivateNetwork != nil && *cfg.AllowPrivateNetwork && strings.EqualFold(r.Header.Get(hACRPrivate), "true") {
		h.Set(hACAPrivate, "true")
	}
	if preflight && cfg.MaxAge != nil {
		h.Set(hACMaxAge, strconv.FormatInt(*cfg.MaxAge, 10))
	}
	return true
}

// checkOrigin is CorsConfiguration.checkOrigin: the value for
// Access-Control-Allow-Origin, or "" when the origin is not allowed.
func (cfg *Cors) checkOrigin(origin string) string {
	if origin == "" {
		return ""
	}
	trimmed := strings.TrimSuffix(origin, "/")
	for _, allowed := range cfg.AllowedOrigins {
		if allowed == wildcardValue {
			if cfg.AllowCredentials != nil && *cfg.AllowCredentials {
				// validateAllowCredentials: Spring refuses this combination
				// when the request arrives.
				panic(newJava("java.lang.IllegalArgumentException", "When allowCredentials is true, allowedOrigins cannot contain the special value \"*\" "+
					"since that cannot be set on the \"Access-Control-Allow-Origin\" response header. "+
					"To allow credentials to a set of origins, list them explicitly or consider using \"allowedOriginPatterns\" instead."))
			}
			return wildcardValue
		}
		if strings.EqualFold(trimmed, strings.TrimSuffix(allowed, "/")) {
			return origin
		}
	}
	return ""
}

// checkMethod is CorsConfiguration.checkHttpMethod: the methods for
// Access-Control-Allow-Methods, or nil when the method is not allowed.
func (cfg *Cors) checkMethod(method string) []string {
	if method == "" {
		return nil
	}
	if cfg.AllowedMethods == nil {
		// Unset: only the simple methods.
		if method == http.MethodGet || method == http.MethodHead {
			return []string{method}
		}
		return nil
	}
	for _, m := range cfg.AllowedMethods {
		if m == wildcardValue {
			return []string{method}
		}
	}
	for _, m := range cfg.AllowedMethods {
		if strings.EqualFold(m, method) {
			return cfg.AllowedMethods
		}
	}
	return nil
}

// checkHeaders is CorsConfiguration.checkHeaders.
func (cfg *Cors) checkHeaders(requested []string) (allowed []string, ok bool) {
	if len(requested) == 0 {
		return nil, true
	}
	if len(cfg.AllowedHeaders) == 0 {
		return nil, false
	}
	all := false
	for _, a := range cfg.AllowedHeaders {
		if a == wildcardValue {
			all = true
		}
	}
	for _, name := range requested {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if all {
			allowed = append(allowed, name)
			continue
		}
		for _, a := range cfg.AllowedHeaders {
			if strings.EqualFold(a, name) {
				allowed = append(allowed, name)
				break
			}
		}
	}
	return allowed, len(allowed) > 0
}
