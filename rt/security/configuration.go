// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"crypto/rsa"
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
	// line is "6.5", "7.0", "7.1" or "7.2".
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
	// validatingEncoders: every password encoder is an
	// AbstractValidatingPasswordEncoder (7.0 and later): null and empty
	// input never match, encode(null) is null.
	validatingEncoders bool
	// relativeRedirects: Spring Framework 7.1 (Boot 4.2) leaves a
	// redirect's Location relative.
	relativeRedirects bool
}

var behaviours = map[string]*behaviour{
	"6.5": {line: "6.5", major: 6, faviconNotSaved: true, userNotFoundNamesUser: true, authorizeRequests: true},
	"7.0": {line: "7.0", major: 7, factorAuthority: true, preflightWithoutConfigPasses: true, validatingEncoders: true},
	// 7.1 (Spring Boot 4.1) sits between: the Basic challenge of 7.2,
	// the absolute redirects and the filters of 7.0.
	"7.1": {line: "7.1", major: 7, factorAuthority: true, preflightWithoutConfigPasses: true, validatingEncoders: true, basicCharset: true},
	"7.2": {line: "7.2", major: 7, factorAuthority: true, preflightWithoutConfigPasses: true, validatingEncoders: true, basicCharset: true,
		cspNonceFilter: true, relativeRedirects: true},
}

var current atomic.Pointer[behaviour]

// UseVersion selects the Spring Security line to reproduce, from the
// version of spring-security-core on the original application's class
// path (for example "7.0.2"). The generated main calls it once, before
// any bean is built: the line is a property of the library the
// application was written against, so it is process-wide. Only the
// lines that were recorded from real Spring are accepted: 6.5, 7.0,
// 7.1 and 7.2 (any patch release of them); another is refused by name.
func UseVersion(springSecurityVersion string) error {
	parts := strings.Split(springSecurityVersion, ".")
	if len(parts) < 2 {
		return fmt.Errorf("security: %q is not a Spring Security version", springSecurityVersion)
	}
	b := behaviours[parts[0]+"."+parts[1]]
	if b == nil {
		return fmt.Errorf("security: Spring Security %s is not implemented: only the recorded lines are (6.5, 7.0, 7.1, 7.2); "+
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
	// CorsConfigurationSource is the bean named corsConfigurationSource
	// (a bean of that type under another name is not what http.cors()
	// uses); nil when there is none.
	CorsConfigurationSource CorsConfigurationSource
	// UrlBasedCorsConfigurationSource says that bean's instance is an
	// UrlBasedCorsConfigurationSource although no bean is declared as
	// one. Spring's HttpSecurityConfiguration applies cors() to an
	// HttpSecurity when getBeanNamesForType(UrlBasedCorsConfigurationSource.class)
	// finds a bean as it creates it; a bean declared as a supertype is
	// found only once it has been instantiated, so which chains get the
	// CorsFilter follows the creation order of the application's beans
	// (S32) and is taken from FilterChainProxyArgs.SpringChains.
	UrlBasedCorsConfigurationSource bool
	// UrlBasedCorsConfigurationSourceDeclared says a bean, under any
	// name, is declared as UrlBasedCorsConfigurationSource or a
	// subclass (its @Bean method's return type, or its class): the
	// lookup finds it from the start, and every HttpSecurity gets cors().
	UrlBasedCorsConfigurationSourceDeclared bool
	// CorsFilterBean says the application has a bean named corsFilter.
	// Spring uses that bean as the CorsFilter of a chain with cors()
	// and no source of its own, before it looks for the source bean;
	// such a chain is refused by name.
	CorsFilterBean bool
	// MvcCorsConfigurationEmpty asserts that Spring MVC has no CORS
	// configuration of its own (no @CrossOrigin, no addCorsMappings):
	// what http.cors() falls back to when there is no
	// corsConfigurationSource bean. Without the assertion that fallback
	// is refused.
	MvcCorsConfigurationEmpty bool
	// EventPublisher is the application context's event publisher:
	// Spring Boot's DefaultAuthenticationEventPublisher publishes the
	// authentication events to it. Nil publishes nothing.
	EventPublisher ApplicationEventPublisher
	// Env is the application's environment (rt/config). Every property
	// that changes what Spring Security does is either honoured or
	// refused by name when the configuration is built, which needs the
	// environment to list its keys (Keys() []string, as rt/config's
	// does); one that cannot is refused. Nil checks nothing (tests).
	Env Env
	// FilterRegistrationApplied says the web hook the wiring installs
	// runs the proxy only for FilterRegistration().DispatcherTypes.
	// Without it, spring.security.filter.dispatcher-types naming fewer
	// than Boot's default (all five) is refused by name: the hook runs
	// the proxy on every dispatch, so the narrower set would be lost.
	FilterRegistrationApplied bool
	// AuthenticationEventListeners names the application's listeners
	// that receive Spring Security's authentication events (an
	// @EventListener method or an ApplicationListener whose event type
	// is one of them or a supertype). With no EventPublisher to deliver
	// the events they are refused by name.
	AuthenticationEventListeners []string
}

// FilterRegistration is how Spring Boot registers the
// springSecurityFilterChain servlet filter (SecurityFilterAutoConfiguration
// from spring.security.filter.*): the web pack runs the proxy for these
// dispatcher types only, at this order.
type FilterRegistration struct {
	// Order is spring.security.filter.order: always -100 here (another
	// value is refused).
	Order int32
	// DispatcherTypes is spring.security.filter.dispatcher-types, in
	// DispatcherType order: by default all five.
	DispatcherTypes []string
}

// Includes reports whether the proxy runs for a dispatcher type
// ("REQUEST", "ERROR", "ASYNC", "FORWARD", "INCLUDE").
func (r *FilterRegistration) Includes(dispatcherType string) bool {
	for _, t := range r.DispatcherTypes {
		if t == dispatcherType {
			return true
		}
	}
	return false
}

var dispatcherTypes = []string{"FORWARD", "INCLUDE", "REQUEST", "ASYNC", "ERROR"}

// enumerable is rt/config's Environment: it can list its keys.
type enumerable interface {
	Keys() []string
}

// checkEnvironment honours or refuses, by name, every property that
// changes what Spring Security does, and returns the filter
// registration.
func checkEnvironment(env Env) (*FilterRegistration, error) {
	reg := &FilterRegistration{Order: -100, DispatcherTypes: dispatcherTypes}
	if env == nil {
		return reg, nil
	}
	refused := func(key, why string) error {
		return &NotImplementedError{Member: "the property " + key + " (" + why + ")"}
	}
	if v, ok := env.Get("spring.security.filter.order"); ok && strings.TrimSpace(v) != "-100" {
		return nil, refused("spring.security.filter.order="+v, "the web pack runs the security filter at Boot's default order, -100")
	}
	var types []string
	if v, ok := env.Get("spring.security.filter.dispatcher-types"); ok {
		types = splitCommas(v)
	} else {
		for i := 0; ; i++ {
			v, ok := env.Get(fmt.Sprintf("spring.security.filter.dispatcher-types[%d]", i))
			if !ok {
				break
			}
			types = append(types, strings.TrimSpace(v))
		}
	}
	if types != nil {
		set := map[string]bool{}
		for _, t := range types {
			// Boot binds enums leniently: case and '-' / '_' do not matter.
			name := strings.ToUpper(strings.ReplaceAll(t, "-", "_"))
			known := false
			for _, d := range dispatcherTypes {
				known = known || d == name
			}
			if !known {
				return nil, fmt.Errorf("security: spring.security.filter.dispatcher-types: %q is not a DispatcherType", t)
			}
			set[name] = true
		}
		reg.DispatcherTypes = nil
		for _, d := range dispatcherTypes {
			if set[d] {
				reg.DispatcherTypes = append(reg.DispatcherTypes, d)
			}
		}
	}
	if v, ok := env.Get("server.max-http-request-header-size"); ok {
		// The longest path segment a request can carry: what the
		// regex-bound refusal (S28) measures against.
		if err := setMaxRequestLine(v); err != nil {
			return nil, err
		}
	}
	if v, ok := env.Get("spring.mvc.pathmatch.matching-strategy"); ok {
		norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), "-", "_"))
		switch norm {
		case "path_pattern_parser", "ant_path_matcher":
		default:
			return nil, refused("spring.mvc.pathmatch.matching-strategy="+v, "only path_pattern_parser and ant_path_matcher are implemented")
		}
	}
	if v, ok := env.Get("spring.mvc.servlet.path"); ok && strings.TrimSpace(v) != "" && strings.TrimSpace(v) != "/" {
		return nil, refused("spring.mvc.servlet.path="+v, "request matchers under a dispatcher servlet mapped to a path are not implemented")
	}
	if v, ok := env.Get("server.servlet.session.tracking-modes"); ok && strings.Contains(strings.ToLower(v), "url") {
		return nil, refused("server.servlet.session.tracking-modes="+v, "session ids in URLs are not implemented")
	}
	e, ok := env.(enumerable)
	if !ok {
		// Without the keys, a property this pack does not implement
		// would pass unseen (third review).
		return nil, &NotImplementedError{Member: "an environment that cannot list its keys: the properties under spring.security.* cannot be checked (rt/config's Environment lists them)"}
	}
	for _, key := range e.Keys() {
		if !strings.HasPrefix(key, "spring.security.") {
			continue
		}
		switch {
		case key == "spring.security.user.name", key == "spring.security.user.password", key == "spring.security.user.roles",
			strings.HasPrefix(key, "spring.security.user.roles["),
			key == "spring.security.filter.order", key == "spring.security.filter.dispatcher-types",
			strings.HasPrefix(key, "spring.security.filter.dispatcher-types["):
		case key == "spring.security.oauth2.resourceserver.jwt.public-key-location":
		case key == "spring.security.oauth2.resourceserver.jwt.jws-algorithms",
			strings.HasPrefix(key, "spring.security.oauth2.resourceserver.jwt.jws-algorithms["):
			if v, _ := env.Get(key); strings.TrimSpace(v) != "" && !rs256List(v) {
				return nil, refused(key+"="+v, "only RS256 is implemented")
			}
		case key == "spring.security.oauth2.resourceserver.jwt.jwk-set-uri":
			// A blank value is unset. Anything else would fetch a key
			// set; that stays refused by name, including a loopback URI
			// this pack does not decode.
			if v, _ := env.Get(key); strings.TrimSpace(v) != "" {
				return nil, refused(key, "a remote jwk-set-uri is not implemented; JWT verification uses a file: public-key-location")
			}
		default:
			return nil, refused(key, "not implemented by rt/security")
		}
	}
	return reg, nil
}

// FilterRegistration is the registration of the springSecurityFilterChain
// filter that the application's properties describe.
func (c *Configuration) FilterRegistration() *FilterRegistration { return c.registration }

// Configuration stands for the security configuration Spring keeps in
// the application context: AuthenticationConfiguration (the global
// AuthenticationManager) and the source of HttpSecurity instances.
type Configuration struct {
	java.Object
	args         ConfigurationArgs
	once         sync.Once
	global       AuthenticationManager
	anonymousKey string
	// antPath is spring.mvc.pathmatch.matching-strategy=ant_path_matcher.
	// Unset and path_pattern_parser keep PathPattern matchers.
	antPath bool
	// jwtKey is the RSA public key of public-key-location. Nil when the
	// application does not set one; oauth2ResourceServer().jwt() then
	// refuses by name at Build.
	jwtKey *rsa.PublicKey
	// builder is the global AuthenticationManagerBuilder, when the
	// application configured it; built is set once the global manager
	// has been built from it.
	builder *AuthenticationManagerBuilder
	built   bool
	// registration is the springSecurityFilterChain registration.
	registration *FilterRegistration
}

// NewConfiguration builds the configuration.
func NewConfiguration(args *ConfigurationArgs) (*Configuration, error) {
	if current.Load() == nil {
		return nil, fmt.Errorf("security: UseVersion was not called: the Spring Security line to reproduce is not selected")
	}
	reg, err := checkEnvironment(args.Env)
	if err != nil {
		return nil, err
	}
	if !args.FilterRegistrationApplied && len(reg.DispatcherTypes) != len(dispatcherTypes) {
		return nil, &NotImplementedError{Member: "the property spring.security.filter.dispatcher-types=" + strings.Join(reg.DispatcherTypes, ",") +
			" (the web hook runs the security filter on every dispatch; the wiring does not apply a narrower set: ConfigurationArgs.FilterRegistrationApplied)"}
	}
	if len(args.AuthenticationEventListeners) > 0 && args.EventPublisher == nil {
		return nil, &NotImplementedError{Member: "the application's listeners for authentication events " + strings.Join(args.AuthenticationEventListeners, ", ") +
			" (the wiring gives the security configuration no event publisher to deliver them: ConfigurationArgs.EventPublisher)"}
	}
	c := &Configuration{args: *args, anonymousKey: randomUUID(), registration: reg}
	c.SetSelf(c)
	if err := c.applyRecordedShell(args.Env); err != nil {
		return nil, err
	}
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
			c.global = c.publishing(NewProviderManager(providers, nil))
		case len(c.args.AuthenticationProviders) > 0:
			c.global = c.publishing(NewProviderManager(c.args.AuthenticationProviders, nil))
		case c.args.UserDetailsService != nil:
			provider := NewDaoAuthenticationProvider(c.args.UserDetailsService)
			if c.args.PasswordEncoder != nil {
				provider.SetPasswordEncoder(c.args.PasswordEncoder)
			}
			if c.args.UserDetailsPasswordService != nil {
				provider.SetUserDetailsPasswordService(c.args.UserDetailsPasswordService)
			}
			c.global = c.publishing(NewProviderManager([]AuthenticationProvider{provider}, nil))
		case c.args.AuthenticationManager != nil:
			c.global = c.args.AuthenticationManager()
		}
	})
	return c.global
}

// publishing gives a manager Spring builds the event publisher.
func (c *Configuration) publishing(m *ProviderManager) *ProviderManager {
	if c.args.EventPublisher != nil {
		m.publish = c.publishEvent
	}
	return m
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
