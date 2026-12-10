// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/marcelocantos/jago/rt/java"
)

// behaviour is what differs between the Spring Security lines this
// pack reproduces. Each line was recorded from real Spring
// (testdata/fixtures); a line that was not recorded is refused.
type behaviour struct {
	// line is "6.5", "7.0" or "7.2".
	line  string
	major int
	// factorAuthority: a password login gains the FACTOR_PASSWORD
	// authority (7.0 and later).
	factorAuthority bool
	// basicCharset: the Basic challenge carries charset="UTF-8" (7.2).
	basicCharset bool
	// preflightWithoutConfigPasses: a CORS preflight request for a path
	// with no CORS configuration is answered 200 instead of 403 (7.0
	// and later, Spring Framework 7).
	preflightWithoutConfigPasses bool
	// faviconNotSaved: the request cache skips favicon requests (6.x).
	faviconNotSaved bool
	// userNotFoundNamesUser: InMemoryUserDetailsManager's message names
	// the user (6.x).
	userNotFoundNamesUser bool
	// authorizeRequests: the deprecated authorizeRequests() exists (6.x).
	authorizeRequests bool
	// cspNonceFilter: a chain with a Content-Security-Policy has the
	// ContentSecurityPolicyNonceGeneratingFilter (7.2).
	cspNonceFilter bool
}

var behaviours = map[string]*behaviour{
	"6.5": {line: "6.5", major: 6, faviconNotSaved: true, userNotFoundNamesUser: true, authorizeRequests: true},
	"7.0": {line: "7.0", major: 7, factorAuthority: true, preflightWithoutConfigPasses: true},
	"7.2": {line: "7.2", major: 7, factorAuthority: true, preflightWithoutConfigPasses: true, basicCharset: true, cspNonceFilter: true},
}

var current atomic.Pointer[behaviour]

// UseVersion selects the Spring Security line to reproduce, from the
// version of spring-security-core on the original application's class
// path (for example "7.0.2"). The generated main calls it once, before
// any bean is built: the line is a property of the library the
// application was written against, so it is process-wide. Only the
// lines that were recorded from real Spring are accepted: 6.5, 7.0 and
// 7.2 (any patch release of them); another is refused by name.
func UseVersion(springSecurityVersion string) error {
	parts := strings.Split(springSecurityVersion, ".")
	if len(parts) < 2 {
		return fmt.Errorf("security: %q is not a Spring Security version", springSecurityVersion)
	}
	b := behaviours[parts[0]+"."+parts[1]]
	if b == nil {
		return fmt.Errorf("security: Spring Security %s is not implemented: only the recorded lines are (6.5, 7.0, 7.2); "+
			"running %s.%s on another line's behaviour would be a guess", springSecurityVersion, parts[0], parts[1])
	}
	current.Store(b)
	return nil
}

// line returns the selected behaviour; using the pack without
// UseVersion is a startup error.
func line() *behaviour {
	b := current.Load()
	if b == nil {
		panic(illegalState("security: UseVersion was not called: the Spring Security line to reproduce is not selected"))
	}
	return b
}

// ConfigurationArgs are the beans Spring Security looks up by type in
// the application context, as the generator's wiring found them: nil
// where the application has no such bean (or, for the first two, more
// than one, in which case Spring does not use them either).
type ConfigurationArgs struct {
	// UserDetailsService is the single UserDetailsService bean.
	UserDetailsService UserDetailsService
	// PasswordEncoder is the single PasswordEncoder bean.
	PasswordEncoder PasswordEncoder
	// UserDetailsPasswordService is the single bean of that type; an
	// InMemoryUserDetailsManager bean is one.
	UserDetailsPasswordService UserDetailsPasswordService
	// AuthenticationProviders are the AuthenticationProvider beans.
	AuthenticationProviders []AuthenticationProvider
	// AuthenticationManager supplies the application's own
	// AuthenticationManager bean, if it declares one; it is asked for
	// only when nothing above configures authentication.
	AuthenticationManager func() AuthenticationManager
	// CorsConfigurationSource is the bean named corsConfigurationSource.
	CorsConfigurationSource CorsConfigurationSource
	// UrlBasedCorsConfigurationSource says such a bean exists (under any
	// name): Spring Security 6.5 then applies cors() to every chain.
	UrlBasedCorsConfigurationSource bool
	// MvcCorsConfigurationEmpty asserts that Spring MVC has no CORS
	// configuration of its own (no @CrossOrigin, no addCorsMappings):
	// what http.cors() falls back to when there is no
	// corsConfigurationSource bean. Without the assertion that fallback
	// is refused.
	MvcCorsConfigurationEmpty bool
}

// Configuration stands for the security configuration Spring keeps in
// the application context: AuthenticationConfiguration (the global
// AuthenticationManager) and the source of HttpSecurity instances.
type Configuration struct {
	java.Object
	args         ConfigurationArgs
	once         sync.Once
	global       AuthenticationManager
	anonymousKey string
	// builder is the global AuthenticationManagerBuilder, when the
	// application configured it; built is set once the global manager
	// has been built from it.
	builder *AuthenticationManagerBuilder
	built   bool
}

// NewConfiguration builds the configuration.
func NewConfiguration(args *ConfigurationArgs) (*Configuration, error) {
	if current.Load() == nil {
		return nil, fmt.Errorf("security: UseVersion was not called: the Spring Security line to reproduce is not selected")
	}
	c := &Configuration{args: *args, anonymousKey: randomUUID()}
	c.SetSelf(c)
	return c, nil
}

// GetAuthenticationManager is AuthenticationConfiguration.getAuthenticationManager():
// the manager the application's AuthenticationManagerBuilder
// configuration describes, else the one built from the AuthenticationProvider beans, else from
// the UserDetailsService bean, else the application's own
// AuthenticationManager bean; nil when there is none.
func (c *Configuration) GetAuthenticationManager() AuthenticationManager {
	c.once.Do(func() {
		c.built = true
		switch {
		case c.builder != nil && len(c.builder.providers) > 0:
			// The application configured the global builder: the bean
			// lookups below back off.
			providers := make([]AuthenticationProvider, len(c.builder.providers))
			for i, p := range c.builder.providers {
				providers[i] = p()
			}
			c.global = NewProviderManager(providers, nil)
		case len(c.args.AuthenticationProviders) > 0:
			c.global = NewProviderManager(c.args.AuthenticationProviders, nil)
		case c.args.UserDetailsService != nil:
			provider := NewDaoAuthenticationProvider(c.args.UserDetailsService)
			if c.args.PasswordEncoder != nil {
				provider.SetPasswordEncoder(c.args.PasswordEncoder)
			}
			if c.args.UserDetailsPasswordService != nil {
				provider.SetUserDetailsPasswordService(c.args.UserDetailsPasswordService)
			}
			c.global = NewProviderManager([]AuthenticationProvider{provider}, nil)
		case c.args.AuthenticationManager != nil:
			c.global = c.args.AuthenticationManager()
		}
	})
	return c.global
}

// lazyPasswordEncoder is the encoder of a DaoAuthenticationProvider
// that http.userDetailsService builds: the PasswordEncoder bean, else
// the delegating encoder.
func (c *Configuration) lazyPasswordEncoder() PasswordEncoder {
	if c.args.PasswordEncoder != nil {
		return c.args.PasswordEncoder
	}
	return CreateDelegatingPasswordEncoder()
}

// Env is the configuration a pack reads properties from (rt/config's
// Environment).
type Env interface {
	Get(key string) (string, bool)
}

var passwordAlgorithmPattern = regexp.MustCompile(`^\{.+}.*$`)

// DefaultUserDetailsManager is the bean of Spring Boot's
// UserDetailsServiceAutoConfiguration: one user from
// spring.security.user.name, .password and .roles. Without a password
// property Boot generates one and logs it; so does this.
func DefaultUserDetailsManager(env Env, encoder PasswordEncoder) *InMemoryUserDetailsManager {
	name, ok := env.Get("spring.security.user.name")
	if !ok {
		name = "user"
	}
	password, ok := env.Get("spring.security.user.password")
	if !ok {
		password = randomUUID()
		fmt.Fprintf(os.Stderr, "\nUsing generated security password: %s\n\nThis generated password is for development use only. "+
			"Your security configuration must be updated before running your application in production.\n\n", password)
	}
	if encoder == nil && !passwordAlgorithmPattern.MatchString(password) {
		password = "{noop}" + password
	}
	var roles []string
	if v, ok := env.Get("spring.security.user.roles"); ok {
		roles = splitCommas(v)
	} else {
		for i := 0; ; i++ {
			v, ok := env.Get(fmt.Sprintf("spring.security.user.roles[%d]", i))
			if !ok {
				break
			}
			roles = append(roles, strings.TrimSpace(v))
		}
	}
	return NewInMemoryUserDetailsManager([]UserDetails{
		UserWithUsername(name).Password(password).Roles(roles).Build(),
	})
}

// Providers returns the AuthenticationProvider beans.
func (c *Configuration) Providers() []AuthenticationProvider { return c.args.AuthenticationProviders }
