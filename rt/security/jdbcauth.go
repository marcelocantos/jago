// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
)

// AuthenticationManagerBuilder is the global builder an application
// configures in an @Autowired configuration method
// (configureGlobal(AuthenticationManagerBuilder auth)). What it is
// given replaces the bean lookups: once it is configured, Spring does
// not look for UserDetailsService or AuthenticationProvider beans.
type AuthenticationManagerBuilder struct {
	java.Object
	config    *Configuration
	providers []func() AuthenticationProvider
}

// AuthenticationManagerBuilder returns the global builder: the bean
// the application's configuration methods receive. They must have run
// before the first chain is built, as Spring runs them when it creates
// the configuration class.
func (c *Configuration) AuthenticationManagerBuilder() *AuthenticationManagerBuilder {
	if c.builder == nil {
		c.builder = &AuthenticationManagerBuilder{config: c}
		c.builder.SetSelf(c.builder)
	}
	return c.builder
}

func (b *AuthenticationManagerBuilder) mutable() {
	if b.config.built {
		panic(illegalState("security: the global AuthenticationManager has already been built; " +
			"AuthenticationManagerBuilder must be configured before the first SecurityFilterChain is built"))
	}
}

// AuthenticationProvider is auth.authenticationProvider(provider).
func (b *AuthenticationManagerBuilder) AuthenticationProvider(provider AuthenticationProvider) *AuthenticationManagerBuilder {
	b.mutable()
	b.providers = append(b.providers, func() AuthenticationProvider { return provider })
	return b
}

// DaoAuthenticationConfigurer is the result of auth.userDetailsService(service).
type DaoAuthenticationConfigurer struct {
	builder  *AuthenticationManagerBuilder
	provider *DaoAuthenticationProvider
}

// UserDetailsService is auth.userDetailsService(service): a
// DaoAuthenticationProvider over it, with the PasswordEncoder bean (or
// the delegating encoder) unless passwordEncoder is called.
func (b *AuthenticationManagerBuilder) UserDetailsService(users UserDetailsService) *DaoAuthenticationConfigurer {
	b.mutable()
	provider := NewDaoAuthenticationProvider(users)
	provider.SetPasswordEncoder(b.config.lazyPasswordEncoder())
	b.providers = append(b.providers, func() AuthenticationProvider { return provider })
	return &DaoAuthenticationConfigurer{builder: b, provider: provider}
}

// PasswordEncoder is the configurer's passwordEncoder(encoder).
func (c *DaoAuthenticationConfigurer) PasswordEncoder(encoder PasswordEncoder) *DaoAuthenticationConfigurer {
	c.provider.SetPasswordEncoder(encoder)
	return c
}

// And is the configurer's and().
func (c *DaoAuthenticationConfigurer) And() *AuthenticationManagerBuilder { return c.builder }

// JdbcUserDetailsManagerConfigurer is the result of auth.jdbcAuthentication().
type JdbcUserDetailsManagerConfigurer struct {
	builder  *AuthenticationManagerBuilder
	manager  *JdbcUserDetailsManager
	provider *DaoAuthenticationProvider
	refused  string
}

// JdbcAuthentication is auth.jdbcAuthentication(): users and their
// authorities are read from a database through a
// JdbcUserDetailsManager.
func (b *AuthenticationManagerBuilder) JdbcAuthentication() *JdbcUserDetailsManagerConfigurer {
	b.mutable()
	manager := NewJdbcUserDetailsManager(nil)
	provider := NewDaoAuthenticationProvider(manager)
	provider.SetPasswordEncoder(b.config.lazyPasswordEncoder())
	c := &JdbcUserDetailsManagerConfigurer{builder: b, manager: manager, provider: provider}
	b.providers = append(b.providers, func() AuthenticationProvider {
		if c.refused != "" {
			refuse("jdbcAuthentication()." + c.refused)
		}
		if manager.template == nil {
			panic(illegalArgument("'dataSource' or 'jdbcTemplate' is required"))
		}
		return provider
	})
	return c
}

// DataSource is the configurer's dataSource(dataSource).
func (c *JdbcUserDetailsManagerConfigurer) DataSource(ds *jdbc.DataSource) *JdbcUserDetailsManagerConfigurer {
	c.manager.SetDataSource(ds)
	return c
}

// UsersByUsernameQuery is the configurer's usersByUsernameQuery(query).
func (c *JdbcUserDetailsManagerConfigurer) UsersByUsernameQuery(query string) *JdbcUserDetailsManagerConfigurer {
	c.manager.SetUsersByUsernameQuery(query)
	return c
}

// AuthoritiesByUsernameQuery is the configurer's authoritiesByUsernameQuery(query).
func (c *JdbcUserDetailsManagerConfigurer) AuthoritiesByUsernameQuery(query string) *JdbcUserDetailsManagerConfigurer {
	c.manager.SetAuthoritiesByUsernameQuery(query)
	return c
}

// GroupAuthoritiesByUsername is the configurer's
// groupAuthoritiesByUsername(query): it also turns group authorities on.
func (c *JdbcUserDetailsManagerConfigurer) GroupAuthoritiesByUsername(query string) *JdbcUserDetailsManagerConfigurer {
	c.manager.SetEnableGroups(true)
	c.manager.SetGroupAuthoritiesByUsernameQuery(query)
	return c
}

// RolePrefix is the configurer's rolePrefix(prefix).
func (c *JdbcUserDetailsManagerConfigurer) RolePrefix(prefix string) *JdbcUserDetailsManagerConfigurer {
	c.manager.SetRolePrefix(prefix)
	return c
}

// PasswordEncoder is the configurer's passwordEncoder(encoder).
func (c *JdbcUserDetailsManagerConfigurer) PasswordEncoder(encoder PasswordEncoder) *JdbcUserDetailsManagerConfigurer {
	c.provider.SetPasswordEncoder(encoder)
	return c
}

// And is the configurer's and().
func (c *JdbcUserDetailsManagerConfigurer) And() *AuthenticationManagerBuilder { return c.builder }

// Refuse records an option of jdbcAuthentication() this pack does not
// implement (withDefaultSchema, withUser): the manager will not build.
func (c *JdbcUserDetailsManagerConfigurer) Refuse(option string) *JdbcUserDetailsManagerConfigurer {
	c.refused = option
	return c
}

// JdbcUserDetailsManager is the read side of
// org.springframework.security.provisioning.JdbcUserDetailsManager
// (JdbcDaoImpl.loadUserByUsername): one query for the user, one for
// its authorities, one more for group authorities when they are on,
// each through a JdbcTemplate, so each takes a connection of its own
// from the pool unless a transaction is bound to the thread.
type JdbcUserDetailsManager struct {
	java.Object
	template          *jdbc.Template
	usersQuery        string
	authoritiesQuery  string
	groupsQuery       string
	rolePrefix        string
	enableAuthorities bool
	enableGroups      bool
	usernameBasedPK   bool
}

var jdbcUserDetailsManagerClass = java.JDKClass("org.springframework.security.provisioning.JdbcUserDetailsManager")

// Spring's default queries.
const (
	defaultUsersByUsernameQuery       = "select username,password,enabled from users where username = ?"
	defaultAuthoritiesByUsernameQuery = "select username,authority from authorities where username = ?"
	defaultGroupAuthoritiesQuery      = "select g.id, g.group_name, ga.authority from groups g, group_members gm, group_authorities ga where gm.username = ? and g.id = ga.group_id and g.id = gm.group_id"
)

// NewJdbcUserDetailsManager is `new JdbcUserDetailsManager()` (ds nil)
// and `new JdbcUserDetailsManager(dataSource)`.
func NewJdbcUserDetailsManager(ds *jdbc.DataSource) *JdbcUserDetailsManager {
	m := &JdbcUserDetailsManager{
		usersQuery: defaultUsersByUsernameQuery, authoritiesQuery: defaultAuthoritiesByUsernameQuery,
		groupsQuery: defaultGroupAuthoritiesQuery, enableAuthorities: true, usernameBasedPK: true,
	}
	m.SetSelf(m)
	if ds != nil {
		m.SetDataSource(ds)
	}
	return m
}

func (m *JdbcUserDetailsManager) Class_() *java.Class { return jdbcUserDetailsManagerClass }

func (m *JdbcUserDetailsManager) SetDataSource(ds *jdbc.DataSource) {
	if ds == nil {
		panic(illegalArgument("'dataSource' or 'jdbcTemplate' is required"))
	}
	m.template = jdbc.NewTemplate(ds)
}
func (m *JdbcUserDetailsManager) SetJdbcTemplate(t *jdbc.Template)       { m.template = t }
func (m *JdbcUserDetailsManager) SetUsersByUsernameQuery(q string)       { m.usersQuery = q }
func (m *JdbcUserDetailsManager) SetAuthoritiesByUsernameQuery(q string) { m.authoritiesQuery = q }
func (m *JdbcUserDetailsManager) SetGroupAuthoritiesByUsernameQuery(q string) {
	m.groupsQuery = q
}
func (m *JdbcUserDetailsManager) SetRolePrefix(p string)            { m.rolePrefix = orEmpty(p) }
func (m *JdbcUserDetailsManager) SetEnableAuthorities(v bool)       { m.enableAuthorities = v }
func (m *JdbcUserDetailsManager) SetEnableGroups(v bool)            { m.enableGroups = v }
func (m *JdbcUserDetailsManager) SetUsernameBasedPrimaryKey(v bool) { m.usernameBasedPK = v }

// LoadUserByUsername is JdbcDaoImpl.loadUserByUsername.
func (m *JdbcUserDetailsManager) LoadUserByUsername(th *java.Thread, username string) UserDetails {
	if m.template == nil {
		panic(illegalArgument("'dataSource' or 'jdbcTemplate' is required"))
	}
	users := m.template.QueryArgs(th, m.usersQuery, jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
		name, password, enabled := rs.GetString(1), rs.GetString(2), rs.GetBoolean(3)
		locked, expired, credentialsExpired := false, false, false
		if rs.GetMetaData().GetColumnCount() > 3 {
			locked, expired, credentialsExpired = rs.GetBoolean(4), rs.GetBoolean(5), rs.GetBoolean(6)
		}
		return NewUserFull(name, password, enabled, !expired, !credentialsExpired, !locked, authorityCollection(nil))
	}), []any{java.SAny(username)})
	if users.Size() == 0 {
		panic(java.New1((*UsernameNotFoundException).InitM, "Username "+username+" not found"))
	}
	user := users.Get(0).(*User)
	seen := map[string]bool{}
	var authorities []GrantedAuthority
	add := func(list java.List) {
		for it := list.Iterator(); it.HasNext(); {
			g := it.Next().(GrantedAuthority)
			if !seen[g.GetAuthority()] {
				seen[g.GetAuthority()] = true
				authorities = append(authorities, g)
			}
		}
	}
	if m.enableAuthorities {
		add(m.template.QueryArgs(th, m.authoritiesQuery, jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
			return NewSimpleGrantedAuthority(m.rolePrefix + rs.GetString(2))
		}), []any{java.SAny(user.GetUsername())}))
	}
	if m.enableGroups {
		add(m.template.QueryArgs(th, m.groupsQuery, jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
			return NewSimpleGrantedAuthority(m.rolePrefix + rs.GetString(3))
		}), []any{java.SAny(user.GetUsername())}))
	}
	if len(authorities) == 0 {
		panic(java.New1((*UsernameNotFoundException).InitM, "User "+username+" has no GrantedAuthority"))
	}
	name := user.GetUsername()
	if !m.usernameBasedPK {
		name = username
	}
	return NewUserFull(name, user.GetPassword(), user.IsEnabled(), user.IsAccountNonExpired(),
		user.IsCredentialsNonExpired(), user.IsAccountNonLocked(), authorityCollection(authorities))
}
