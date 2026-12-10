// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"
	"sync"

	"github.com/marcelocantos/jago/rt/java"
)

// UserDetails is org.springframework.security.core.userdetails.UserDetails.
// The four account-state methods are default methods in Java (they
// answer true); an application class that does not declare them is
// read through the UserIs... functions.
type UserDetails interface {
	GetAuthorities() java.Collection
	GetPassword() string
	GetUsername() string
}

// UserIsAccountNonExpired is userDetails.isAccountNonExpired().
func UserIsAccountNonExpired(u UserDetails) bool {
	if x, ok := u.(interface{ IsAccountNonExpired() bool }); ok {
		return x.IsAccountNonExpired()
	}
	return true
}

// UserIsAccountNonLocked is userDetails.isAccountNonLocked().
func UserIsAccountNonLocked(u UserDetails) bool {
	if x, ok := u.(interface{ IsAccountNonLocked() bool }); ok {
		return x.IsAccountNonLocked()
	}
	return true
}

// UserIsCredentialsNonExpired is userDetails.isCredentialsNonExpired().
func UserIsCredentialsNonExpired(u UserDetails) bool {
	if x, ok := u.(interface{ IsCredentialsNonExpired() bool }); ok {
		return x.IsCredentialsNonExpired()
	}
	return true
}

// UserIsEnabled is userDetails.isEnabled().
func UserIsEnabled(u UserDetails) bool {
	if x, ok := u.(interface{ IsEnabled() bool }); ok {
		return x.IsEnabled()
	}
	return true
}

// UserDetailsService is the interface an application implements to
// load its users.
type UserDetailsService interface {
	LoadUserByUsername(th *java.Thread, username string) UserDetails
}

// UserDetailsServiceFunc adapts a function (a lambda) to UserDetailsService.
type UserDetailsServiceFunc func(th *java.Thread, username string) UserDetails

func (f UserDetailsServiceFunc) LoadUserByUsername(th *java.Thread, username string) UserDetails {
	return f(th, username)
}

// User is org.springframework.security.core.userdetails.User.
type User struct {
	java.Object
	username              string
	password              string
	authorities           java.List
	accountNonExpired     bool
	accountNonLocked      bool
	credentialsNonExpired bool
	enabled               bool
}

var userClass = java.JDKClass("org.springframework.security.core.userdetails.User")

// Init3 is User(username, password, authorities).
func (u *User) Init3(username, password string, authorities java.Collection) {
	u.Init7(username, password, true, true, true, true, authorities)
}

// Init7 is User(username, password, enabled, accountNonExpired,
// credentialsNonExpired, accountNonLocked, authorities).
func (u *User) Init7(username, password string, enabled, accountNonExpired, credentialsNonExpired, accountNonLocked bool, authorities java.Collection) {
	if username == java.NullString || username == "" || password == java.NullString {
		panic(illegalArgument("Cannot pass null or empty values to constructor"))
	}
	if authorities == nil {
		panic(illegalArgument("Cannot pass a null GrantedAuthority collection"))
	}
	u.username, u.password = username, password
	u.enabled, u.accountNonExpired = enabled, accountNonExpired
	u.credentialsNonExpired, u.accountNonLocked = credentialsNonExpired, accountNonLocked
	var gs []GrantedAuthority
	for it := authorities.Iterator(); it.HasNext(); {
		g, ok := it.Next().(GrantedAuthority)
		if !ok {
			panic(illegalArgument("GrantedAuthority list cannot contain any null elements"))
		}
		gs = append(gs, g)
	}
	u.authorities = authorityCollection(sortedAuthorities(gs))
}

// NewUser is the three-argument constructor.
func NewUser(username, password string, authorities java.Collection) *User {
	return java.New3((*User).Init3, username, password, authorities)
}

// NewUserFull is the seven-argument constructor.
func NewUserFull(username, password string, enabled, accountNonExpired, credentialsNonExpired, accountNonLocked bool, authorities java.Collection) *User {
	u := &User{}
	u.SetSelf(u)
	u.Init7(username, password, enabled, accountNonExpired, credentialsNonExpired, accountNonLocked, authorities)
	return u
}

func (u *User) As_User() *User                  { return u }
func (u *User) Class_() *java.Class             { return userClass }
func (u *User) GetAuthorities() java.Collection { return u.authorities }
func (u *User) GetPassword() string             { return u.password }
func (u *User) GetUsername() string             { return u.username }
func (u *User) IsEnabled() bool                 { return u.enabled }
func (u *User) IsAccountNonExpired() bool       { return u.accountNonExpired }
func (u *User) IsAccountNonLocked() bool        { return u.accountNonLocked }
func (u *User) IsCredentialsNonExpired() bool   { return u.credentialsNonExpired }
func (u *User) EraseCredentials()               { u.password = java.NullString }
func (u *User) HashCode() int32                 { return java.StringHashCode(u.username) }
func (u *User) Equals(o any) bool {
	other, ok := o.(interface{ As_User() *User })
	return ok && other.As_User().username == u.username
}
func (u *User) ToString() string {
	return userClass.GetName() + " [Username=" + u.username + ", Password=[PROTECTED], Enabled=" + java.BooleanToString(u.enabled) +
		", AccountNonExpired=" + java.BooleanToString(u.accountNonExpired) + ", CredentialsNonExpired=" + java.BooleanToString(u.credentialsNonExpired) +
		", AccountNonLocked=" + java.BooleanToString(u.accountNonLocked) + ", Granted Authorities=" + u.authorities.ToString() + "]"
}

// UserBuilder is User.UserBuilder.
type UserBuilder struct {
	java.Object
	username           string
	password           string
	authorities        []GrantedAuthority
	authoritiesSet     bool
	accountExpired     bool
	accountLocked      bool
	credentialsExpired bool
	disabled           bool
	encoder            func(string) string
}

// UserBuilderNew is User.builder().
func UserBuilderNew() *UserBuilder {
	b := &UserBuilder{username: java.NullString, password: java.NullString}
	b.SetSelf(b)
	return b
}

// UserWithUsername is User.withUsername(username).
func UserWithUsername(username string) *UserBuilder { return UserBuilderNew().Username(username) }

// UserWithUserDetails is User.withUserDetails(userDetails).
func UserWithUserDetails(u UserDetails) *UserBuilder {
	b := UserWithUsername(u.GetUsername()).Password(u.GetPassword())
	b.authorities, b.authoritiesSet = grantedAuthorities(u.GetAuthorities()), true
	b.accountExpired = !UserIsAccountNonExpired(u)
	b.accountLocked = !UserIsAccountNonLocked(u)
	b.credentialsExpired = !UserIsCredentialsNonExpired(u)
	b.disabled = !UserIsEnabled(u)
	return b
}

func (b *UserBuilder) Username(username string) *UserBuilder {
	if username == java.NullString {
		panic(illegalArgument("username cannot be null"))
	}
	b.username = username
	return b
}

func (b *UserBuilder) Password(password string) *UserBuilder {
	if password == java.NullString {
		panic(illegalArgument("password cannot be null"))
	}
	b.password = password
	return b
}

// PasswordEncoder is UserBuilder.passwordEncoder(Function<String,String>).
func (b *UserBuilder) PasswordEncoder(encoder func(string) string) *UserBuilder {
	if encoder == nil {
		panic(illegalArgument("encoder cannot be null"))
	}
	b.encoder = encoder
	return b
}

// Roles is UserBuilder.roles(String...): each gets the ROLE_ prefix.
func (b *UserBuilder) Roles(roles []string) *UserBuilder {
	var gs []GrantedAuthority
	for _, r := range roles {
		if strings.HasPrefix(r, "ROLE_") {
			panic(illegalArgument(r + " cannot start with ROLE_ (it is automatically added)"))
		}
		gs = append(gs, NewSimpleGrantedAuthority("ROLE_"+r))
	}
	b.authorities, b.authoritiesSet = gs, true
	return b
}

// Authorities is UserBuilder.authorities(String...).
func (b *UserBuilder) Authorities(authorities []string) *UserBuilder {
	b.authorities, b.authoritiesSet = grantedAuthorities(AuthorityList(authorities)), true
	return b
}

// AuthoritiesOf is UserBuilder.authorities(Collection) and
// authorities(GrantedAuthority...).
func (b *UserBuilder) AuthoritiesOf(authorities java.Iterable) *UserBuilder {
	if authorities == nil {
		panic(illegalArgument("authorities cannot be null"))
	}
	b.authorities, b.authoritiesSet = grantedAuthorities(authorities), true
	return b
}

func (b *UserBuilder) AccountExpired(v bool) *UserBuilder     { b.accountExpired = v; return b }
func (b *UserBuilder) AccountLocked(v bool) *UserBuilder      { b.accountLocked = v; return b }
func (b *UserBuilder) CredentialsExpired(v bool) *UserBuilder { b.credentialsExpired = v; return b }
func (b *UserBuilder) Disabled(v bool) *UserBuilder           { b.disabled = v; return b }

// Build is UserBuilder.build().
func (b *UserBuilder) Build() UserDetails {
	password := b.password
	if b.encoder != nil {
		password = b.encoder(password)
	}
	if !b.authoritiesSet {
		panic(illegalArgument("Cannot pass a null GrantedAuthority collection"))
	}
	return NewUserFull(b.username, password, !b.disabled, !b.accountExpired, !b.credentialsExpired, !b.accountLocked, authorityCollection(b.authorities))
}

// InMemoryUserDetailsManager is the in-memory UserDetailsService. User
// names are compared without regard to case, as Spring's are.
type InMemoryUserDetailsManager struct {
	java.Object
	mu    sync.Mutex
	users map[string]*memoryUser
}

type memoryUser struct {
	details  UserDetails
	password string
}

var inMemoryUserDetailsManagerClass = java.JDKClass("org.springframework.security.provisioning.InMemoryUserDetailsManager")

// NewInMemoryUserDetailsManager is InMemoryUserDetailsManager(UserDetails...).
func NewInMemoryUserDetailsManager(users []UserDetails) *InMemoryUserDetailsManager {
	m := &InMemoryUserDetailsManager{users: map[string]*memoryUser{}}
	m.SetSelf(m)
	for _, u := range users {
		m.CreateUser(u)
	}
	return m
}

func (m *InMemoryUserDetailsManager) Class_() *java.Class { return inMemoryUserDetailsManagerClass }

func memoryKey(username string) string { return java.StringToLowerCase(username) }

// CreateUser is InMemoryUserDetailsManager.createUser.
func (m *InMemoryUserDetailsManager) CreateUser(u UserDetails) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, dup := m.users[memoryKey(u.GetUsername())]; dup {
		panic(illegalArgument("user should not exist"))
	}
	m.users[memoryKey(u.GetUsername())] = &memoryUser{details: u, password: u.GetPassword()}
}

// UpdateUser is InMemoryUserDetailsManager.updateUser.
func (m *InMemoryUserDetailsManager) UpdateUser(u UserDetails) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[memoryKey(u.GetUsername())]; !ok {
		panic(illegalArgument("user should exist"))
	}
	m.users[memoryKey(u.GetUsername())] = &memoryUser{details: u, password: u.GetPassword()}
}

// DeleteUser is InMemoryUserDetailsManager.deleteUser.
func (m *InMemoryUserDetailsManager) DeleteUser(username string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.users, memoryKey(username))
}

// UserExists is InMemoryUserDetailsManager.userExists.
func (m *InMemoryUserDetailsManager) UserExists(username string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.users[memoryKey(username)]
	return ok
}

// UpdatePassword is UserDetailsPasswordService.updatePassword.
func (m *InMemoryUserDetailsManager) UpdatePassword(u UserDetails, newPassword string) UserDetails {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mu := m.users[memoryKey(u.GetUsername())]; mu != nil {
		mu.password = newPassword
	}
	return u
}

// LoadUserByUsername returns a copy of the stored user, so erasing the
// credentials of an authenticated principal does not erase the store's.
func (m *InMemoryUserDetailsManager) LoadUserByUsername(th *java.Thread, username string) UserDetails {
	m.mu.Lock()
	mu := m.users[memoryKey(username)]
	m.mu.Unlock()
	if mu == nil {
		message := "user not found"
		if line().userNotFoundNamesUser {
			message = "user '" + username + "' not found"
		}
		panic(java.New1((*UsernameNotFoundException).InitM, message))
	}
	u := mu.details
	return NewUserFull(u.GetUsername(), mu.password, UserIsEnabled(u), UserIsAccountNonExpired(u),
		UserIsCredentialsNonExpired(u), UserIsAccountNonLocked(u), u.GetAuthorities())
}
