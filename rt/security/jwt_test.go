// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// The strings below are what the FACT JVM (Spring Security 6.5.11,
// bound to 127.0.0.1:18081) put on the wire. A change to a status, a
// WWW-Authenticate value or a body fails the test: that is the seeded
// fault for a skipped expiry check, a 403 where the chain sends 401,
// and a decoder that accepts a bad signature.

func TestBearerRecordedShapes(t *testing.T) {
	key := mustRSA(t)
	pubPath := writePublicPEM(t, key)
	if err := security.UseVersion("6.5.11"); err != nil {
		t.Fatal(err)
	}
	config, err := security.NewConfiguration(&security.ConfigurationArgs{Env: keysEnv{
		"spring.security.oauth2.resourceserver.jwt.public-key-location": "file:" + pubPath,
		"spring.security.oauth2.resourceserver.jwt.jws-algorithms":      "RS256",
		"spring.mvc.pathmatch.matching-strategy":                        "ant_path_matcher",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !security.ConfigUsesAntPath(config) || !security.ConfigHasJWTKey(config) {
		t.Fatalf("antPath=%v jwtKey=%v", security.ConfigUsesAntPath(config), security.ConfigHasJWTKey(config))
	}
	httpSecurity := config.HttpSecurity()
	httpSecurity.AuthorizeHttpRequests(func(authz *security.AuthorizeHttpRequestsConfigurer) {
		authz.RequestMatchersMethod("GET", []string{"/admin/**"}).Authenticated()
		authz.AnyRequest().PermitAll()
	}).OAuth2ResourceServer(func(o *security.OAuth2ResourceServerConfigurer) {
		o.Jwt(func(*security.JwtConfigurer) {})
	})
	chain := httpSecurity.Build()
	names := chain.FilterClassNames()
	joined := strings.Join(names, " ")
	if !strings.Contains(joined, security.BearerFilterClassName()) {
		t.Fatalf("chain missing %s: %s", security.BearerFilterClassName(), joined)
	}
	if strings.Contains(joined, "www.BasicAuthenticationFilter") {
		t.Fatalf("oauth2 chain gained Basic: %s", joined)
	}
	// The bearer filter sits before Basic in the standard order, and
	// its class is not prefixed with org.springframework.security.web.
	if strings.Contains(joined, "org.springframework.security.web.oauth2") {
		t.Fatalf("bearer class was prefixed with the web package: %s", joined)
	}

	base := time.Date(2026, 12, 17, 3, 14, 18, 0, time.UTC)
	security.SetBearerClock(chain, base)
	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []security.SecurityFilterChain{chain}, Unwitnessed: true})
	if err != nil {
		t.Fatal(err)
	}
	container := &sectest.Container{Filter: proxy, Handler: func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse) {
		response.SetStatus(200)
		response.GetWriter().Write("Welcome to fact-api")
	}}

	valid := mintRS256(key, map[string]any{"sub": "a", "roles": []any{"fact-admin"}, "exp": base.Add(time.Hour).Unix()})
	expired61 := mintRS256(key, map[string]any{"sub": "a", "roles": []any{"fact-admin"}, "exp": base.Add(-61 * time.Second).Unix()})
	expired59 := mintRS256(key, map[string]any{"sub": "a", "roles": []any{"fact-admin"}, "exp": base.Add(-59 * time.Second).Unix()})
	nbf30 := mintRS256(key, map[string]any{"sub": "a", "exp": base.Add(time.Hour).Unix(), "nbf": base.Add(30 * time.Second).Unix()})
	nbf70 := mintRS256(key, map[string]any{"sub": "a", "exp": base.Add(time.Hour).Unix(), "nbf": base.Add(70 * time.Second).Unix()})
	badSig := valid[:strings.LastIndex(valid, ".")+1] + flipSig(valid[strings.LastIndex(valid, ".")+1:])

	const (
		malformed = `Bearer error="invalid_token", error_description="An error occurred while attempting to decode the Jwt: Malformed token", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
		badSigHdr = `Bearer error="invalid_token", error_description="An error occurred while attempting to decode the Jwt: Signed JWT rejected: Invalid signature", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
		expired   = `Bearer error="invalid_token", error_description="An error occurred while attempting to decode the Jwt: Jwt expired at 2026-12-17T03:13:17Z", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
		tooEarly  = `Bearer error="invalid_token", error_description="An error occurred while attempting to decode the Jwt: Jwt used before 2026-12-17T03:15:28Z", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
		emptyBear = `Bearer error="invalid_token", error_description="Bearer token is malformed", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
		algNone   = `Bearer error="invalid_token", error_description="Unsupported algorithm of none", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
		algHS     = `Bearer error="invalid_token", error_description="An error occurred while attempting to decode the Jwt: Signed JWT rejected: Another algorithm expected, or no matching key(s) found", error_uri="https://tools.ietf.org/html/rfc6750#section-3.1"`
	)
	cases := []struct {
		name, path, auth, accept string
		status                   int
		www                      string
		body                     string
	}{
		{"permitAll anonymous", "/", "", "*/*", 200, "", "Welcome to fact-api"},
		{"permitAll garbage", "/", "Bearer not-a-jwt", "*/*", 401, malformed, ""},
		{"permitAll empty bearer", "/", "Bearer ", "*/*", 401, emptyBear, ""},
		{"bad signature", "/admin/regions", "Bearer " + badSig, "*/*", 401, badSigHdr, ""},
		{"expired 61s", "/admin/regions", "Bearer " + expired61, "*/*", 401, expired, ""},
		{"expired 59s still valid", "/admin/regions", "Bearer " + expired59, "*/*", 200, "", "Welcome to fact-api"},
		{"nbf 30s inside skew", "/", "Bearer " + nbf30, "*/*", 200, "", "Welcome to fact-api"},
		{"nbf 70s", "/admin/regions", "Bearer " + nbf70, "*/*", 401, tooEarly, ""},
		{"missing token authenticated", "/admin/regions", "", "*/*", 401, "Bearer", ""},
		{"missing token html", "/admin/regions", "", "text/html", 401, "Bearer", ""},
		{"valid admin", "/admin/regions", "Bearer " + valid, "application/json", 200, "", "Welcome to fact-api"},
		{"alg none", "/", "Bearer " + mintAlg("none", nil), "*/*", 401, algNone, ""},
		{"alg HS256", "/", "Bearer " + mintHS256(map[string]any{"sub": "a", "exp": base.Add(time.Hour).Unix()}), "*/*", 401, algHS, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, www, body := serve(container, c.path, c.auth, c.accept)
			if status != c.status || www != c.www || body != c.body {
				t.Fatalf("status %d want %d\nwww %q\nwant %q\nbody %q want %q", status, c.status, www, c.www, body, c.body)
			}
		})
	}
}

// TestNoBearerFilterWithoutOAuth2: a chain that never calls
// oauth2ResourceServer does not gain the bearer filter (S32).
func TestNoBearerFilterWithoutOAuth2(t *testing.T) {
	if err := security.UseVersion("6.5.11"); err != nil {
		t.Fatal(err)
	}
	config, err := security.NewConfiguration(&security.ConfigurationArgs{})
	if err != nil {
		t.Fatal(err)
	}
	chain := config.HttpSecurity().AuthorizeHttpRequests(func(a *security.AuthorizeHttpRequestsConfigurer) {
		a.AnyRequest().PermitAll()
	}).Build()
	if strings.Contains(strings.Join(chain.FilterClassNames(), " "), "BearerTokenAuthenticationFilter") {
		t.Fatalf("basic-free chain has a bearer filter: %v", chain.FilterClassNames())
	}
}

// TestOAuth2WithoutJwtRefused is Spring's own startup failure when
// oauth2ResourceServer() is applied and neither jwt() nor opaqueToken()
// is. opaqueToken stays unmodelled, so the message names both.
func TestOAuth2WithoutJwtRefused(t *testing.T) {
	if err := security.UseVersion("6.5.11"); err != nil {
		t.Fatal(err)
	}
	config, err := security.NewConfiguration(&security.ConfigurationArgs{})
	if err != nil {
		t.Fatal(err)
	}
	got := thrown(func() {
		config.HttpSecurity().OAuth2ResourceServer(func(*security.OAuth2ResourceServerConfigurer) {}).Build()
	})
	if !strings.Contains(got, "neither was found") {
		t.Fatalf("oauth2 without jwt: %s", got)
	}
}

// TestJwtWithoutKeyRefused: jwt() with no public-key-location is
// refused by name. A remote jwk-set-uri is refused by name even when
// blank is not.
func TestJwtWithoutKeyRefused(t *testing.T) {
	if err := security.UseVersion("6.5.11"); err != nil {
		t.Fatal(err)
	}
	config, err := security.NewConfiguration(&security.ConfigurationArgs{})
	if err != nil {
		t.Fatal(err)
	}
	got := thrown(func() {
		config.HttpSecurity().OAuth2ResourceServer(func(o *security.OAuth2ResourceServerConfigurer) {
			o.Jwt(func(*security.JwtConfigurer) {})
		}).Build()
	})
	if !strings.Contains(got, "public-key-location") {
		t.Fatalf("jwt without a key: %s", got)
	}
	for _, env := range []keysEnv{
		{"spring.security.oauth2.resourceserver.jwt.jwk-set-uri": "https://idam.example/jwks"},
		{"spring.security.oauth2.resourceserver.jwt.jwk-set-uri": "http://127.0.0.1/jwks"},
		{"spring.security.oauth2.resourceserver.jwt.issuer-uri": "https://idam.example"},
		{"spring.security.oauth2.resourceserver.jwt.jws-algorithms": "HS256"},
		{"spring.mvc.pathmatch.matching-strategy": "regex"},
	} {
		_, err := security.NewConfiguration(&security.ConfigurationArgs{Env: env})
		var refusal *security.NotImplementedError
		if !errorsAs(err, &refusal) {
			t.Errorf("%v: want a refusal by name, got %v", env, err)
		}
	}
	// A blank jwk-set-uri is unset, and ant_path_matcher is honoured.
	if _, err := security.NewConfiguration(&security.ConfigurationArgs{Env: keysEnv{
		"spring.security.oauth2.resourceserver.jwt.jwk-set-uri": "  ",
		"spring.mvc.pathmatch.matching-strategy":                "ANT-PATH-MATCHER",
	}}); err != nil {
		t.Errorf("blank jwk and ant matcher: %v", err)
	}
}

// TestDPoPAuthenticationFilter is OAuth2ResourceServerConfigurer in
// Spring Security 6.5.11. Its static initialiser sets
// dPoPAuthenticationAvailable from ClassUtils.isPresent of
// org.springframework.security.oauth2.jwt.DPoPProofJwtDecoderFactory.
// configure then adds AuthenticationFilter after the bearer filter.
// FACT's class path has that class (spring-security-oauth2-jose
// 6.5.11), and the witness chain is BearerTokenAuthenticationFilter,
// AuthenticationFilter, RequestCacheAwareFilter. The matcher is
// DPoPRequestMatcher: Authorization has text and starts with "DPoP",
// ignoring case. Any other request continues. A request that matches
// is refused by name: DPoP proof verification is not modelled.
func TestDPoPAuthenticationFilter(t *testing.T) {
	if err := security.UseVersion("6.5.11"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { security.SetDPoPAuthenticationAvailable(false) })
	pub := writePublicPEM(t, mustRSA(t))
	env := keysEnv{
		"spring.security.oauth2.resourceserver.jwt.public-key-location": "file:" + pub,
		"spring.security.oauth2.resourceserver.jwt.jws-algorithms":      "RS256",
		"spring.mvc.pathmatch.matching-strategy":                        "ant_path_matcher",
	}
	build := func() *security.DefaultSecurityFilterChain {
		t.Helper()
		config, err := security.NewConfiguration(&security.ConfigurationArgs{Env: env})
		if err != nil {
			t.Fatal(err)
		}
		return config.HttpSecurity().AuthorizeHttpRequests(func(a *security.AuthorizeHttpRequestsConfigurer) {
			a.AnyRequest().PermitAll()
		}).OAuth2ResourceServer(func(o *security.OAuth2ResourceServerConfigurer) {
			o.Jwt(func(*security.JwtConfigurer) {})
		}).Build()
	}

	security.SetDPoPAuthenticationAvailable(false)
	without := build().FilterClassNames()
	if strings.Contains(strings.Join(without, " "), "web.authentication.AuthenticationFilter") {
		t.Fatalf("flag off still added AuthenticationFilter: %v", without)
	}

	security.SetDPoPAuthenticationAvailable(true)
	names := build().FilterClassNames()
	bearer := indexOf(names, security.BearerFilterClassName())
	authn := indexOf(names, "org.springframework.security.web.authentication.AuthenticationFilter")
	cache := indexOf(names, "org.springframework.security.web.savedrequest.RequestCacheAwareFilter")
	if bearer < 0 || authn != bearer+1 || cache != authn+1 {
		t.Fatalf("want Bearer, AuthenticationFilter, RequestCache in that order, got %v", names)
	}

	// The witness recorded that order. Building without the filter
	// against it is the seeded fault S32 catches.
	seeded := append([]string{}, without...)
	seeded = insertAt(seeded, bearer+1, "org.springframework.security.web.authentication.AuthenticationFilter")
	security.SetDPoPAuthenticationAvailable(false)
	if _, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{
		Chains:       []security.SecurityFilterChain{build()},
		SpringChains: [][]string{seeded},
	}); err == nil || !strings.Contains(err.Error(), "AuthenticationFilter") {
		t.Fatalf("omitted AuthenticationFilter was not caught: %v", err)
	}

	security.SetDPoPAuthenticationAvailable(true)
	chain := build()
	if _, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{
		Chains:       []security.SecurityFilterChain{chain},
		SpringChains: [][]string{names},
	}); err != nil {
		t.Fatal(err)
	}
	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{
		Chains: []security.SecurityFilterChain{chain}, Unwitnessed: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	container := &sectest.Container{Filter: proxy, Handler: func(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse) {
		response.SetStatus(200)
		response.GetWriter().Write("Welcome to fact-api")
	}}
	status, _, body := serve(container, "/", "", "*/*")
	if status != 200 || body != "Welcome to fact-api" {
		t.Fatalf("no Authorization: %d %q", status, body)
	}
	status, _, body = serve(container, "/", " DPoP proof", "*/*")
	if status != 200 || body != "Welcome to fact-api" {
		t.Fatalf("leading space is not DPoP: %d %q", status, body)
	}
	t.Run("dpop header", func(t *testing.T) {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("Authorization: DPoP was served")
			}
			if !strings.Contains(fmt.Sprint(r), "DPoPProofJwtDecoderFactory") {
				t.Fatalf("DPoP refusal: %v", r)
			}
		}()
		serve(container, "/", "dpop proof", "*/*")
	})
}

func indexOf(names []string, want string) int {
	for i, n := range names {
		if n == want {
			return i
		}
	}
	return -1
}

func insertAt(names []string, at int, name string) []string {
	out := make([]string, 0, len(names)+1)
	out = append(out, names[:at]...)
	out = append(out, name)
	out = append(out, names[at:]...)
	return out
}

func TestClaimAsStringList(t *testing.T) {
	j := security.NewTestJwt(map[string]any{
		"roles":  []any{"fact-admin", nil, "fact-viewer"},
		"one":    "fact-admin",
		"absent": nil,
	})
	if got := j.GetClaimAsStringList("missing"); got != nil {
		t.Fatalf("missing claim: %#v", got)
	}
	if got := j.GetClaimAsStringList("absent"); got != nil {
		t.Fatalf("null claim: %#v", got)
	}
	one := j.GetClaimAsStringList("one")
	if one == nil || one.Size() != 1 || one.Get(0) != "fact-admin" {
		t.Fatalf("string claim: size %v %v", one, one)
	}
	roles := j.GetClaimAsStringList("roles")
	if roles.Size() != 2 || roles.Get(0) != "fact-admin" || roles.Get(1) != "fact-viewer" {
		t.Fatalf("list claim skipped nulls: %d %v %v", roles.Size(), roles.Get(0), roles.Get(1))
	}
}

func serve(c *sectest.Container, path, auth, accept string) (int, string, string) {
	// The target is the request path. An absolute URL is a request-line
	// in absolute form, which StrictHttpFirewall rejects (it contains
	// "//"). Nothing here listens.
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "127.0.0.1"
	req.Header.Set("Accept", accept)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, req)
	return rec.Code, rec.Header().Get("WWW-Authenticate"), rec.Body.String()
}

func mustRSA(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func writePublicPEM(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "pub.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mintRS256(key *rsa.PrivateKey, claims map[string]any) string {
	h := b64url([]byte(`{"alg":"RS256","typ":"JWT"}`))
	body, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	p := b64url(body)
	sum := sha256.Sum256([]byte(h + "." + p))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return h + "." + p + "." + b64url(sig)
}

func mintAlg(alg string, claims map[string]any) string {
	if claims == nil {
		claims = map[string]any{"sub": "a"}
	}
	h := b64url([]byte(`{"alg":"` + alg + `","typ":"JWT"}`))
	body, _ := json.Marshal(claims)
	return h + "." + b64url(body) + "."
}

func mintHS256(claims map[string]any) string {
	h := b64url([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, _ := json.Marshal(claims)
	p := b64url(body)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write([]byte(h + "." + p))
	return h + "." + p + "." + b64url(mac.Sum(nil))
}

func flipSig(sig string) string {
	if sig == "" {
		return sig
	}
	b := []byte(sig)
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	return string(b)
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func errorsAs(err error, target **security.NotImplementedError) bool {
	if err == nil {
		return false
	}
	e, ok := err.(*security.NotImplementedError)
	if !ok {
		return false
	}
	*target = e
	return true
}
