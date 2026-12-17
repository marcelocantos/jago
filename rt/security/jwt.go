// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
)

// JWT resource-server authentication, recorded from Spring Security
// 6.5.11 (oauth2-jose, oauth2-resource-server) against the FACT pilot
// on 127.0.0.1. A remote jwk-set-uri and issuer-uri stay refused by
// name: this decoder verifies an RS256 token with the RSA public key
// from public-key-location.

const (
	bearerFilterClass = "org.springframework.security.oauth2.server.resource.web.authentication.BearerTokenAuthenticationFilter"
	// jwtClockSkew is JwtTimestampValidator's default, 60 seconds.
	// A token is expired when now.minus(skew).isAfter(exp), and not-yet
	// valid when now.plus(skew).isBefore(nbf). Equal to the skew is
	// still valid (Instant.isAfter / isBefore are strict).
	jwtClockSkew   = 60 * time.Second
	bearerErrorURI = "https://tools.ietf.org/html/rfc6750#section-3.1"
)

// DefaultBearerTokenResolver's pattern, compiled CASE_INSENSITIVE.
var authorizationPattern = regexp.MustCompile(`(?i)^Bearer (?P<token>[a-zA-Z0-9-._~+/]+=*)$`)

// Jwt is org.springframework.security.oauth2.jwt.Jwt. GetCredentials
// of the authentication returns this, which is what FACT's
// SpringRolesProvider casts.
type Jwt struct {
	java.Object
	claims    map[string]any
	expiresAt time.Time
	notBefore time.Time
}

// GetClaimAsStringList is Jwt.getClaimAsStringList, the ClaimAccessor
// default recorded from oauth2-core 6.5.11. A missing claim is null.
// A JSON array becomes an ArrayList of the toString of each non-null
// element. Anything else, a string included, is a singleton of toString.
func (j *Jwt) GetClaimAsStringList(name string) java.List {
	v, ok := j.claims[name]
	if !ok || v == nil {
		return nil
	}
	if arr, ok := v.([]any); ok {
		list := java.NewArrayList()
		for _, e := range arr {
			if e == nil {
				continue
			}
			list.Add(claimToString(e))
		}
		return list
	}
	return java.CollectionsSingletonList(claimToString(v))
}

func claimToString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(x)
	}
}

// JwtAuthenticationToken is the authenticated token the bearer filter
// puts in the context. Its credentials are the Jwt.
type JwtAuthenticationToken struct {
	AbstractAuthenticationToken
	jwt *Jwt
}

func newJwtAuthentication(j *Jwt) *JwtAuthenticationToken {
	t := &JwtAuthenticationToken{jwt: j}
	t.SetSelf(t)
	t.InitAuthorities(nil)
	t.authenticated = true
	return t
}

func (t *JwtAuthenticationToken) GetPrincipal() any   { return t.jwt }
func (t *JwtAuthenticationToken) GetCredentials() any { return t.jwt }

// GetName is JwtAuthenticationToken.getName: the subject claim.
func (t *JwtAuthenticationToken) GetName() string {
	if s, ok := t.jwt.claims["sub"].(string); ok {
		return s
	}
	return ""
}

// OAuth2AuthenticationException is the failure a bearer token raises.
// BearerTokenAuthenticationEntryPoint reads OAuth2Error; an
// InsufficientAuthenticationException does not have one, and the
// header is then just "Bearer".
type OAuth2AuthenticationException struct {
	AuthenticationException
	code, description, uri string
}

func (e *OAuth2AuthenticationException) InitOAuth2(code, description, uri string) {
	e.InitM(description)
	e.code, e.description, e.uri = code, description, uri
}

func (e *OAuth2AuthenticationException) OAuth2Error() (string, string, string) {
	return e.code, e.description, e.uri
}

func newInvalidToken(description string) *OAuth2AuthenticationException {
	return java.New3((*OAuth2AuthenticationException).InitOAuth2, "invalid_token", description, bearerErrorURI)
}

// BearerTokenAuthenticationEntryPoint is the entry point of a JWT
// resource server. It sets the status; it does not sendError, so the
// body stays empty (recorded).
type BearerTokenAuthenticationEntryPoint struct{ java.Object }

// NewBearerTokenAuthenticationEntryPoint is `new BearerTokenAuthenticationEntryPoint()`.
func NewBearerTokenAuthenticationEntryPoint() *BearerTokenAuthenticationEntryPoint {
	e := &BearerTokenAuthenticationEntryPoint{}
	e.SetSelf(e)
	return e
}

func (e *BearerTokenAuthenticationEntryPoint) Commence(th *java.Thread, request HttpServletRequest, response HttpServletResponse, ex *AuthenticationException) {
	response.AddHeader("WWW-Authenticate", wwwAuthenticate(ex))
	response.SetStatus(401)
}

// wwwAuthenticate is BearerTokenAuthenticationEntryPoint's header.
// No OAuth2 error (a missing token that the authorization filter
// rejected) is "Bearer" with no attributes.
func wwwAuthenticate(ex *AuthenticationException) string {
	if ex == nil || ex.Self() == nil {
		return "Bearer"
	}
	src, ok := ex.Self().(interface{ OAuth2Error() (string, string, string) })
	if !ok {
		return "Bearer"
	}
	code, desc, uri := src.OAuth2Error()
	var b strings.Builder
	b.WriteString("Bearer")
	n := 0
	add := func(k, v string) {
		if strings.TrimSpace(v) == "" {
			return
		}
		if n == 0 {
			b.WriteByte(' ')
		} else {
			b.WriteString(", ")
		}
		n++
		b.WriteString(k)
		b.WriteString(`="`)
		b.WriteString(v)
		b.WriteString(`"`)
	}
	add("error", code)
	add("error_description", desc)
	add("error_uri", uri)
	return b.String()
}

// bearerAuthenticationFilter is BearerTokenAuthenticationFilter.
type bearerAuthenticationFilter struct {
	key        *rsa.PublicKey
	entryPoint AuthenticationEntryPoint
	// now overrides the clock. The zero value is time.Now. Tests set
	// it; a generated service leaves it nil.
	now func() time.Time
}

func (f *bearerAuthenticationFilter) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now()
}

func (f *bearerAuthenticationFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	oncePerRequest(th, request, response, chain, &onceArgs{
		name:   bearerFilterClass,
		filter: f.doFilterInternal,
	})
}

func (f *bearerAuthenticationFilter) doFilterInternal(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	var token string
	var present bool
	failed := attempt(func() { token, present = resolveBearer(request) })
	if failed != nil {
		ClearContext(th)
		f.entryPoint.Commence(th, request, response, failed.As_AuthenticationException())
		return
	}
	if !present {
		chain.DoFilter(th, request, response)
		return
	}
	failed = attempt(func() {
		jwt := decodeJwt(token, f.key, f.clock())
		authn := newJwtAuthentication(jwt)
		authn.SetDetails(BuildDetails(request))
		ctx := NewSecurityContext()
		ctx.SetAuthentication(authn)
		SetContext(th, ctx)
	})
	if failed != nil {
		ClearContext(th)
		f.entryPoint.Commence(th, request, response, failed.As_AuthenticationException())
		return
	}
	chain.DoFilter(th, request, response)
}

// resolveBearer is DefaultBearerTokenResolver with the header only
// (form and query parameters are off by default). No Authorization, or
// one that is not Bearer, is absent. A Bearer header the pattern
// refuses is "Bearer token is malformed".
func resolveBearer(request HttpServletRequest) (string, bool) {
	h, ok := header(request, "Authorization")
	if !ok || !startsWithIgnoreCase(java.StringTrim(h), "bearer") {
		return "", false
	}
	m := authorizationPattern.FindStringSubmatch(h)
	if m == nil {
		panic(newInvalidToken("Bearer token is malformed"))
	}
	return m[authorizationPattern.SubexpIndex("token")], true
}

// decodeJwt is NimbusJwtDecoder.decode for a public-key RS256 decoder,
// then JwtTimestampValidator. The messages are the ones the FACT JVM
// put in WWW-Authenticate.
func decodeJwt(token string, key *rsa.PublicKey, now time.Time) *Jwt {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		panic(decodeFailure("Malformed token"))
	}
	headerJSON, err := decodeJWTPart(parts[0])
	if err != nil {
		panic(decodeFailure("Malformed token"))
	}
	var header struct {
		Alg string `json:"alg"`
	}
	if json.Unmarshal(headerJSON, &header) != nil || header.Alg == "" {
		panic(decodeFailure("Malformed token"))
	}
	if strings.EqualFold(header.Alg, "none") || parts[2] == "" {
		panic(newInvalidToken("Unsupported algorithm of " + header.Alg))
	}
	if !strings.EqualFold(header.Alg, "RS256") {
		panic(decodeFailure("Signed JWT rejected: Another algorithm expected, or no matching key(s) found"))
	}
	sig, err := decodeJWTPart(parts[2])
	if err != nil {
		panic(decodeFailure("Malformed token"))
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) != nil {
		panic(decodeFailure("Signed JWT rejected: Invalid signature"))
	}
	payloadJSON, err := decodeJWTPart(parts[1])
	if err != nil {
		panic(decodeFailure("Malformed payload"))
	}
	dec := json.NewDecoder(strings.NewReader(string(payloadJSON)))
	dec.UseNumber()
	var claims map[string]any
	if err := dec.Decode(&claims); err != nil || claims == nil {
		panic(decodeFailure("Malformed payload"))
	}
	exp := unixClaim(claims["exp"])
	nbf := unixClaim(claims["nbf"])
	if !exp.IsZero() && now.Add(-jwtClockSkew).After(exp) {
		panic(decodeFailure("Jwt expired at " + exp.UTC().Format(time.RFC3339)))
	}
	if !nbf.IsZero() && now.Add(jwtClockSkew).Before(nbf) {
		panic(decodeFailure("Jwt used before " + nbf.UTC().Format(time.RFC3339)))
	}
	j := &Jwt{claims: claims, expiresAt: exp, notBefore: nbf}
	j.SetSelf(j)
	return j
}

func decodeFailure(detail string) *OAuth2AuthenticationException {
	return newInvalidToken("An error occurred while attempting to decode the Jwt: " + detail)
}

func decodeJWTPart(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

func unixClaim(v any) time.Time {
	n, ok := v.(json.Number)
	if !ok {
		return time.Time{}
	}
	sec, err := n.Int64()
	if err != nil {
		f, ferr := n.Float64()
		if ferr != nil {
			return time.Time{}
		}
		sec = int64(f)
	}
	return time.Unix(sec, 0).UTC()
}

// loadRSAPublicKey reads spring.security.oauth2.resourceserver.jwt.public-key-location.
// Only a file: PEM of an RSA public key is implemented.
func loadRSAPublicKey(location string) (*rsa.PublicKey, error) {
	loc := strings.TrimSpace(location)
	path, ok := fileLocation(loc)
	if !ok {
		return nil, &NotImplementedError{Member: "the property spring.security.oauth2.resourceserver.jwt.public-key-location=" + location +
			" (only a file: RSA public key is implemented)"}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("security: spring.security.oauth2.resourceserver.jwt.public-key-location=%s: %w", location, err)
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, fmt.Errorf("security: spring.security.oauth2.resourceserver.jwt.public-key-location=%s: not a PEM public key", location)
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("security: spring.security.oauth2.resourceserver.jwt.public-key-location=%s: %w", location, err)
	}
	key, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, &NotImplementedError{Member: "the property spring.security.oauth2.resourceserver.jwt.public-key-location=" + location +
			" (the public key is not RSA; only RS256 is implemented)"}
	}
	return key, nil
}

func fileLocation(loc string) (string, bool) {
	switch {
	case strings.HasPrefix(loc, "file:"):
		return strings.TrimPrefix(loc, "file:"), true
	case strings.HasPrefix(loc, "/") || strings.HasPrefix(loc, "./"):
		return loc, true
	default:
		return "", false
	}
}

func rs256List(v string) bool {
	parts := splitCommas(v)
	if len(parts) == 0 {
		return true
	}
	for _, p := range parts {
		if !strings.EqualFold(p, "RS256") {
			return false
		}
	}
	return true
}

// applyRecordedShell stores the path-match strategy and the JWT key
// checkEnvironment has already allowed.
func (c *Configuration) applyRecordedShell(env Env) error {
	if env == nil {
		return nil
	}
	if v, ok := env.Get("spring.mvc.pathmatch.matching-strategy"); ok {
		norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), "-", "_"))
		c.antPath = norm == "ant_path_matcher"
	}
	v, ok := env.Get("spring.security.oauth2.resourceserver.jwt.public-key-location")
	if !ok || strings.TrimSpace(v) == "" {
		return nil
	}
	key, err := loadRSAPublicKey(v)
	if err != nil {
		return err
	}
	c.jwtKey = key
	return nil
}
