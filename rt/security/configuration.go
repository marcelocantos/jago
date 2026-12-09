// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/rt/java"
)

// Generations of Spring Security whose behaviour differs.
const (
	// Generation5 is Spring Security 5.x (Spring Boot 2): not recorded,
	// not implemented.
	Generation5 = 5
	// Generation6 is Spring Security 6.x (Spring Boot 3): implemented
	// and held to the boot-3.5 fixtures.
	Generation6 = 6
	// Generation7 is Spring Security 7.x (Spring Boot 4): recorded
	// (boot-4.2 fixtures) and measurably different from 6; not yet
	// implemented, so refused.
	Generation7 = 7
)

// ConfigurationArgs are the beans Spring Security looks up by type in
// the application context, as the generator's wiring found them: nil
// where the application has no such bean (or, for the first two, more
// than one, in which case Spring does not use them either).
type ConfigurationArgs struct {
	// Generation is the Spring Security generation of the original
	// application; only Generation6 is accepted.
	Generation int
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
}

// NewConfiguration builds the configuration.
func NewConfiguration(args *ConfigurationArgs) (*Configuration, error) {
	switch args.Generation {
	case Generation6:
	case Generation7:
		return nil, fmt.Errorf("security: Spring Security 7 (Spring Boot 4) is not implemented: its recorded behaviour " +
			"differs from Spring Security 6 (the Basic challenge, factor authorities, CORS preflight) and running it " +
			"on the 6 behaviour would be a guess")
	case Generation5:
		return nil, fmt.Errorf("security: Spring Security 5 (Spring Boot 2) is not implemented: nothing is recorded for it")
	default:
		return nil, fmt.Errorf("security: unknown Spring Security generation %d", args.Generation)
	}
	c := &Configuration{args: *args, anonymousKey: randomUUID()}
	c.SetSelf(c)
	return c, nil
}

// GetAuthenticationManager is AuthenticationConfiguration.getAuthenticationManager():
// the manager built from the AuthenticationProvider beans, else from
// the UserDetailsService bean, else the application's own
// AuthenticationManager bean; nil when there is none.
func (c *Configuration) GetAuthenticationManager() AuthenticationManager {
	c.once.Do(func() {
		switch {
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
