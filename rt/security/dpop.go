// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import "github.com/marcelocantos/jago/rt/java"

// authenticationFilterClass is AuthenticationFilter. Spring Security
// 6.5.11's OAuth2ResourceServerConfigurer.configure adds one when its
// static dPoPAuthenticationAvailable is true. That field is set in
// <clinit> by ClassUtils.isPresent(
// "org.springframework.security.oauth2.jwt.DPoPProofJwtDecoderFactory",
// the configurer's class loader). FilterOrderRegistration places the
// filter after BasicAuthenticationFilter and before
// RequestCacheAwareFilter. The request matcher is
// DPoPAuthenticationConfigurer.DPoPRequestMatcher: the Authorization
// header has text and starts with OAuth2AccessToken.TokenType.DPOP's
// value, "DPoP", ignoring case. A request that does not match is
// passed on (AuthenticationFilter.doFilterInternal). A request that
// matches would be authenticated as a DPoP proof; that decoder is not
// modelled, so the request is refused by name.
const authenticationFilterClass = "org.springframework.security.web.authentication.AuthenticationFilter"

const dpopProofDecoderClass = "org.springframework.security.oauth2.jwt.DPoPProofJwtDecoderFactory"

// dpopAuthenticationAvailable is that static field. The generator sets
// it from the application class path before any bean is built. Tests
// set it directly. The default is false, which is what <clinit> stores
// when the class is absent.
var dpopAuthenticationAvailable bool

// SetDPoPAuthenticationAvailable records whether
// DPoPProofJwtDecoderFactory is on the application class path.
func SetDPoPAuthenticationAvailable(on bool) { dpopAuthenticationAvailable = on }

// dpopAuthenticationFilter is the AuthenticationFilter
// DPoPAuthenticationConfigurer.configure builds. It does not verify a
// proof. It only decides, as DPoPRequestMatcher does, whether this
// request is a DPoP request.
type dpopAuthenticationFilter struct{}

func (dpopAuthenticationFilter) DoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	oncePerRequest(th, request, response, chain, &onceArgs{
		name:   authenticationFilterClass,
		filter: dpopDoFilter,
	})
}

func dpopDoFilter(th *java.Thread, request HttpServletRequest, response HttpServletResponse, chain FilterChain) {
	h, ok := header(request, "Authorization")
	if !ok || !hasText(h) || !startsWithIgnoreCase(h, "DPoP") {
		chain.DoFilter(th, request, response)
		return
	}
	panic(&NotImplementedError{Member: "DPoP authentication (" + dpopProofDecoderClass + "): a request whose Authorization header starts with DPoP is not implemented"})
}
