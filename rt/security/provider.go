// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"github.com/marcelocantos/jago/rt/java"
)

// AuthenticationManager is org.springframework.security.authentication.AuthenticationManager.
type AuthenticationManager interface {
	Authenticate(th *java.Thread, authentication Authentication) Authentication
}

// AuthenticationManagerFunc adapts a function (a lambda) to AuthenticationManager.
type AuthenticationManagerFunc func(th *java.Thread, authentication Authentication) Authentication

func (f AuthenticationManagerFunc) Authenticate(th *java.Thread, a Authentication) Authentication {
	return f(th, a)
}

// AuthenticationProvider is org.springframework.security.authentication.AuthenticationProvider.
type AuthenticationProvider interface {
	Authenticate(th *java.Thread, authentication Authentication) Authentication
	// Supports is supports(Class<?>): the class of the token offered.
	Supports(authentication *java.Class) bool
}

// supportsToken lets this pack's providers test the token itself.
type supportsToken interface {
	supportsToken(a Authentication) bool
}

// ProviderManager is org.springframework.security.authentication.ProviderManager.
type ProviderManager struct {
	java.Object
	providers []AuthenticationProvider
	parent    AuthenticationManager
	// eraseCredentials is eraseCredentialsAfterAuthentication (true by default).
	eraseCredentials bool
	// publish is the AuthenticationEventPublisher Spring gives the
	// managers it builds (Boot's DefaultAuthenticationEventPublisher);
	// nil for one the application constructs itself.
	publish func(th *java.Thread, event any)
}

// publishFailure is prepareException: the failure event of the
// exception's class, if it has one.
func (m *ProviderManager) publishFailure(th *java.Thread, ex isAuthenticationException, a Authentication) {
	if m.publish == nil {
		return
	}
	if e := newFailureEvent(ex, a); e != nil {
		m.publish(th, e)
	}
}

var providerManagerClass = java.JDKClass("org.springframework.security.authentication.ProviderManager")

// NewProviderManager is ProviderManager(List<AuthenticationProvider>, AuthenticationManager parent);
// parent may be nil.
func NewProviderManager(providers []AuthenticationProvider, parent AuthenticationManager) *ProviderManager {
	if len(providers) == 0 && parent == nil {
		panic(illegalArgument("A parent AuthenticationManager or a list of AuthenticationProviders is required"))
	}
	for _, p := range providers {
		if p == nil {
			panic(illegalArgument("providers list cannot contain null values"))
		}
	}
	m := &ProviderManager{providers: providers, parent: parent, eraseCredentials: true}
	m.SetSelf(m)
	return m
}

func (m *ProviderManager) Class_() *java.Class { return providerManagerClass }

// SetEraseCredentialsAfterAuthentication is the setter.
func (m *ProviderManager) SetEraseCredentialsAfterAuthentication(v bool) { m.eraseCredentials = v }

// GetProviders is ProviderManager.getProviders.
func (m *ProviderManager) GetProviders() []AuthenticationProvider { return m.providers }

// attempt runs f and returns the AuthenticationException it threw, if any.
func attempt(f func()) (thrown isAuthenticationException) {
	defer func() {
		if r := recover(); r != nil {
			if t := java.Caught(r); t != nil {
				if ae, ok := t.Self().(isAuthenticationException); ok {
					thrown = ae
					return
				}
			}
			panic(r)
		}
	}()
	f()
	return nil
}

// Authenticate is ProviderManager.authenticate.
func (m *ProviderManager) Authenticate(th *java.Thread, authentication Authentication) Authentication {
	var last, parentException isAuthenticationException
	var result, parentResult Authentication
	for _, p := range m.providers {
		supports := false
		if st, ok := p.(supportsToken); ok {
			supports = st.supportsToken(authentication)
		} else {
			supports = p.Supports(java.GetClass(authentication))
		}
		if !supports {
			continue
		}
		thrown := attempt(func() { result = p.Authenticate(th, authentication) })
		if thrown != nil {
			result = nil
			_, status := thrown.(interface {
				As_AccountStatusException() *AccountStatusException
			})
			_, internal := thrown.(interface {
				As_InternalAuthenticationServiceException() *InternalAuthenticationServiceException
			})
			if status || internal {
				// Spring stops here: these are not tried against other providers.
				m.publishFailure(th, thrown, authentication)
				panic(thrown.Self())
			}
			last = thrown
			continue
		}
		if result != nil {
			copyDetails(authentication, result)
			break
		}
	}
	if result == nil && m.parent != nil {
		thrown := attempt(func() { parentResult = m.parent.Authenticate(th, authentication) })
		if thrown != nil {
			if _, notFound := thrown.(interface {
				As_ProviderNotFoundException() *ProviderNotFoundException
			}); !notFound {
				parentException, last = thrown, thrown
			}
		} else {
			result = parentResult
		}
	}
	if result != nil {
		if m.eraseCredentials {
			if c, ok := result.(interface{ EraseCredentials() }); ok {
				c.EraseCredentials()
			}
		}
		if parentResult == nil && m.publish != nil {
			m.publish(th, newAuthenticationSuccessEvent(result))
		}
		return result
	}
	if last == nil {
		last = java.New1((*ProviderNotFoundException).InitM,
			"No AuthenticationProvider found for "+java.GetClass(authentication).GetName())
	}
	if parentException == nil {
		m.publishFailure(th, last, authentication)
	}
	panic(last.Self())
}

func copyDetails(source, dest Authentication) {
	d, ok := dest.(interface {
		GetDetails() any
		SetDetails(any)
	})
	if ok && d.GetDetails() == nil {
		if _, isToken := dest.(interface {
			As_AbstractAuthenticationToken() *AbstractAuthenticationToken
		}); isToken {
			d.SetDetails(source.GetDetails())
		}
	}
}

// UserDetailsPasswordService is the interface through which an upgraded
// password hash is stored.
type UserDetailsPasswordService interface {
	UpdatePassword(user UserDetails, newPassword string) UserDetails
}

// DaoAuthenticationProvider authenticates a username and password
// against a UserDetailsService and a PasswordEncoder.
type DaoAuthenticationProvider struct {
	java.Object
	users    UserDetailsService
	encoder  PasswordEncoder
	password UserDetailsPasswordService
	// hideUserNotFound is hideUserNotFoundExceptions (true by default).
	hideUserNotFound bool
}

var daoAuthenticationProviderClass = java.JDKClass("org.springframework.security.authentication.dao.DaoAuthenticationProvider")

// NewDaoAuthenticationProvider is `new DaoAuthenticationProvider()`
// (users nil) and `new DaoAuthenticationProvider(userDetailsService)`.
// The encoder starts as the delegating encoder, as Spring's does.
func NewDaoAuthenticationProvider(users UserDetailsService) *DaoAuthenticationProvider {
	p := &DaoAuthenticationProvider{users: users, hideUserNotFound: true}
	p.SetSelf(p)
	return p
}

func (p *DaoAuthenticationProvider) Class_() *java.Class { return daoAuthenticationProviderClass }

func (p *DaoAuthenticationProvider) SetUserDetailsService(users UserDetailsService) { p.users = users }
func (p *DaoAuthenticationProvider) SetPasswordEncoder(encoder PasswordEncoder) {
	if encoder == nil {
		panic(illegalArgument("passwordEncoder cannot be null"))
	}
	p.encoder = encoder
}
func (p *DaoAuthenticationProvider) SetUserDetailsPasswordService(s UserDetailsPasswordService) {
	p.password = s
}
func (p *DaoAuthenticationProvider) SetHideUserNotFoundExceptions(v bool) { p.hideUserNotFound = v }

func (p *DaoAuthenticationProvider) passwordEncoder() PasswordEncoder {
	if p.encoder == nil {
		p.encoder = CreateDelegatingPasswordEncoder()
	}
	return p.encoder
}

func (p *DaoAuthenticationProvider) supportsToken(a Authentication) bool {
	_, ok := a.(isUsernamePasswordToken)
	return ok
}

// Supports is supports(Class): UsernamePasswordAuthenticationToken and
// its subclasses. The class alone cannot say whether an application
// class extends the token, so only the exact class answers true here;
// ProviderManager asks supportsToken instead.
func (p *DaoAuthenticationProvider) Supports(c *java.Class) bool {
	return c == usernamePasswordAuthenticationTokenClass
}

// Authenticate is AbstractUserDetailsAuthenticationProvider.authenticate
// with DaoAuthenticationProvider's retrieveUser and
// additionalAuthenticationChecks.
func (p *DaoAuthenticationProvider) Authenticate(th *java.Thread, authentication Authentication) Authentication {
	if !p.supportsToken(authentication) {
		panic(illegalArgument("Only UsernamePasswordAuthenticationToken is supported"))
	}
	if p.users == nil {
		panic(illegalArgument("A UserDetailsService must be set"))
	}
	username := "NONE_PROVIDED"
	if authentication.GetPrincipal() != nil {
		username = authentication.GetName()
	}
	user := p.retrieveUser(th, username)

	// Pre-authentication checks.
	switch {
	case !UserIsAccountNonLocked(user):
		panic(java.New1((*LockedException).InitM, "User account is locked"))
	case !UserIsEnabled(user):
		panic(java.New1((*DisabledException).InitM, "User is disabled"))
	case !UserIsAccountNonExpired(user):
		panic(java.New1((*AccountExpiredException).InitM, "User account has expired"))
	}
	// additionalAuthenticationChecks.
	if authentication.GetCredentials() == nil {
		panic(newBadCredentials("Bad credentials"))
	}
	presented := java.ToString(authentication.GetCredentials())
	if !p.passwordEncoder().Matches(presented, user.GetPassword()) {
		panic(newBadCredentials("Bad credentials"))
	}
	// Post-authentication checks.
	if !UserIsCredentialsNonExpired(user) {
		panic(java.New1((*CredentialsExpiredException).InitM, "User credentials have expired"))
	}
	// createSuccessAuthentication, with the password upgrade.
	if p.password != nil && p.passwordEncoder().UpgradeEncoding(user.GetPassword()) {
		user = p.password.UpdatePassword(user, p.passwordEncoder().Encode(presented))
	}
	authorities := user.GetAuthorities()
	if line().factorAuthority {
		// Spring Security 7 records how the user authenticated.
		with := java.NewArrayList()
		with.AddAll(authorities)
		with.Add(NewFactorGrantedAuthority("FACTOR_PASSWORD"))
		authorities = with
	}
	result := NewAuthenticatedToken(user, authentication.GetCredentials(), authorities)
	result.SetDetails(authentication.GetDetails())
	return result
}

func (p *DaoAuthenticationProvider) retrieveUser(th *java.Thread, username string) (user UserDetails) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		t := java.Caught(r)
		if t == nil {
			panic(r)
		}
		self := t.Self()
		if _, ok := self.(interface {
			As_UsernameNotFoundException() *UsernameNotFoundException
		}); ok {
			if p.hideUserNotFound {
				// Spring also spends a password check here, against timing attacks.
				panic(newBadCredentials("Bad credentials"))
			}
			panic(r)
		}
		if _, ok := self.(interface {
			As_InternalAuthenticationServiceException() *InternalAuthenticationServiceException
		}); ok {
			panic(r)
		}
		panic(java.New2((*InternalAuthenticationServiceException).InitMC, t.GetMessage(), t))
	}()
	user = p.users.LoadUserByUsername(th, username)
	if user == nil {
		panic(java.New1((*InternalAuthenticationServiceException).InitM,
			"UserDetailsService returned null, which is an interface contract violation"))
	}
	return user
}
