// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"strconv"
	"strings"
)

// UriComponentsBuilder is the part of
// org.springframework.web.util.UriComponentsBuilder (and its servlet
// subclass) that builds a URI from the current request: scheme, host,
// port and path, with {name} variables expanded in order. Query
// parameters, fragments and encoding are not implemented.
type UriComponentsBuilder struct {
	scheme, host string
	port         int
	path         string
}

// UriComponents is org.springframework.web.util.UriComponents.
type UriComponents struct {
	scheme, host string
	port         int
	path         string
}

func currentRequest(th any) *ServletRequest {
	c := Current(th)
	if c == nil {
		panic(newJava("java.lang.IllegalStateException", "No current ServletRequestAttributes"))
	}
	return c.req
}

func fromRequest(req *ServletRequest) *UriComponentsBuilder {
	b := &UriComponentsBuilder{scheme: req.GetScheme(), host: req.GetServerName()}
	if port := int(req.GetServerPort()); port != portOf(b.scheme, 0) {
		b.port = port
	}
	return b
}

// FromCurrentContextPath is
// ServletUriComponentsBuilder.fromCurrentContextPath(): the current
// request's scheme, host and port, and the context path.
func FromCurrentContextPath(th any) *UriComponentsBuilder {
	req := currentRequest(th)
	b := fromRequest(req)
	b.path = req.GetContextPath()
	return b
}

// FromCurrentRequestUri is ServletUriComponentsBuilder.fromCurrentRequestUri():
// as FromCurrentContextPath, with the request's whole path.
func FromCurrentRequestUri(th any) *UriComponentsBuilder {
	req := currentRequest(th)
	b := fromRequest(req)
	b.path = req.GetRequestURI()
	return b
}

// Path is path(String): it appends to the path.
func (b *UriComponentsBuilder) Path(path string) *UriComponentsBuilder {
	b.path += path
	return b
}

// ReplacePath is replacePath(String).
func (b *UriComponentsBuilder) ReplacePath(path string) *UriComponentsBuilder {
	b.path = ""
	if path != NullString {
		b.path = path
	}
	return b
}

// Build is build().
func (b *UriComponentsBuilder) Build() *UriComponents {
	return &UriComponents{scheme: b.scheme, host: b.host, port: b.port, path: b.path}
}

// BuildAndExpand is buildAndExpand(Object...): each {name} takes the
// next value, a repeated name the value it took first. Values are not
// encoded, as in Java without encode().
func (b *UriComponentsBuilder) BuildAndExpand(values ...any) *UriComponents {
	u := b.Build()
	u.path = expand(u.path, values)
	return u
}

func expand(template string, values []any) string {
	var out strings.Builder
	seen := map[string]string{}
	next := 0
	for i := 0; i < len(template); i++ {
		if template[i] != '{' {
			out.WriteByte(template[i])
			continue
		}
		end := strings.IndexByte(template[i:], '}')
		if end < 0 {
			out.WriteString(template[i:])
			break
		}
		name := template[i+1 : i+end]
		if j := strings.IndexByte(name, ':'); j >= 0 {
			name = name[:j]
		}
		value, ok := seen[name]
		if !ok {
			if next >= len(values) {
				panic(newJava("java.lang.IllegalArgumentException", "Not enough variable values available to expand '"+name+"'"))
			}
			value = javaToString(values[next])
			next++
			seen[name] = value
		}
		out.WriteString(value)
		i += end
	}
	return out.String()
}

// GetPath is getPath().
func (u *UriComponents) GetPath() string { return u.path }

// ToUriString is toUriString() (and toUri().toString()).
func (u *UriComponents) ToUriString() string {
	var b strings.Builder
	if u.scheme != "" {
		b.WriteString(u.scheme + "://")
	}
	b.WriteString(u.host)
	if u.port != 0 {
		b.WriteString(":" + strconv.Itoa(u.port))
	}
	b.WriteString(u.path)
	return b.String()
}
