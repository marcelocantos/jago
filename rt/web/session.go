// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The container's session: how Tomcat issues the session cookie under
// server.servlet.session.* and the context path, and how long a session
// lives. Held to the recorder's session profiles (testdata/requests/
// session*.txt), recorded on each Boot line.

// SessionProperties is server.servlet.session.*.
type SessionProperties struct {
	// Timeout is server.servlet.session.timeout; zero is the default,
	// 30 minutes. Boot rounds it to whole minutes, at least one
	// (TomcatServletWebServerFactory.getSessionTimeoutInMinutes).
	Timeout time.Duration
	Cookie  SessionCookie
}

// SessionCookie is server.servlet.session.cookie.*; an unset property
// is nil or "".
type SessionCookie struct {
	// Name is the cookie's name ("JSESSIONID" when empty).
	Name string
	// Domain and Path: Path defaults to the context path, "/" for the
	// root context.
	Domain, Path string
	// Secure and HTTPOnly: HTTPOnly is true unless set; a secure request
	// gets Secure whatever the property says.
	Secure, HTTPOnly *bool
	// MaxAge is the cookie's lifetime (Max-Age and Expires).
	MaxAge *time.Duration
	// Partitioned is server.servlet.session.cookie.partitioned.
	Partitioned *bool
}

// defaultSessionTimeout is Tomcat's, and Boot's, 30 minutes.
const defaultSessionTimeout = 30 * time.Minute

// sessionName is the session cookie's name.
func (a *App) sessionName() string {
	if n := a.cfg.Session.Cookie.Name; n != "" {
		return n
	}
	return "JSESSIONID"
}

// maxInactive is the session timeout in seconds as Tomcat has it.
func (a *App) maxInactive() int32 {
	d := a.cfg.Session.Timeout
	if d == 0 {
		d = defaultSessionTimeout
	}
	minutes := int64(d / time.Minute)
	if minutes < 1 {
		minutes = 1
	}
	return int32(minutes * 60)
}

// sessionCookieHeader is the Set-Cookie value Tomcat's
// Rfc6265CookieProcessor writes for the session cookie of a request:
// Max-Age before Expires on Tomcat 10.1, after it on Tomcat 11; Partitioned
// is written by Tomcat 10.1 and by the Tomcat 11 of Boot 4.1 and 4.2, not
// by the one of Boot 4.0.
func (a *App) sessionCookieHeader(id string, secureRequest bool) string {
	c := &a.cfg.Session.Cookie
	var b strings.Builder
	b.WriteString(a.sessionName() + "=" + id)
	if c.MaxAge != nil {
		secs := int64(*c.MaxAge / time.Second)
		expires := "; Expires=" + a.cfg.Now().Add(*c.MaxAge).UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT")
		if a.boot4 {
			b.WriteString(expires + "; Max-Age=" + strconv.FormatInt(secs, 10))
		} else {
			b.WriteString("; Max-Age=" + strconv.FormatInt(secs, 10) + expires)
		}
	}
	if c.Domain != "" {
		b.WriteString("; Domain=" + c.Domain)
	}
	b.WriteString("; Path=" + a.sessionCookiePath())
	if secureRequest || (c.Secure != nil && *c.Secure) {
		b.WriteString("; Secure")
	}
	if c.HTTPOnly == nil || *c.HTTPOnly {
		b.WriteString("; HttpOnly")
	}
	if c.Partitioned != nil && *c.Partitioned && !(a.boot4 && a.bootMinor() == 0) {
		b.WriteString("; Partitioned")
	}
	return b.String()
}

// sessionCookiePath is SessionConfig.getSessionCookiePath: the
// configured path, else the context path, else "/".
func (a *App) sessionCookiePath() string {
	if p := a.cfg.Session.Cookie.Path; p != "" {
		return p
	}
	if a.cfg.ContextPath != "" {
		return a.cfg.ContextPath
	}
	return "/"
}

// sessionAccess finds the session a request's cookie names, if it is
// still valid, and counts the access.
func (a *App) sessionAccess(id string) *Session {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	s := a.sessions.byID[id]
	if s == nil || !s.valid {
		return nil
	}
	now := a.cfg.Now()
	if s.maxInactive > 0 && now.Sub(s.accessed) >= time.Duration(s.maxInactive)*time.Second {
		// StandardSession.isValid: idle for the whole interval, it expires.
		s.valid = false
		delete(a.sessions.byID, id)
		return nil
	}
	s.accessed, s.fresh = now, false
	return s
}

// ---- duration properties (Boot's Duration conversion)

// parseDuration reads a Duration property as Boot's converter does: an
// ISO-8601 duration (PT1H30M), a number with a unit (ns, us, ms, s, m,
// h, d), or a bare number in defaultUnit.
func parseDuration(v string, defaultUnit time.Duration) (time.Duration, error) {
	v = strings.TrimSpace(v)
	bad := fmt.Errorf("%q is not a duration", v)
	if v == "" {
		return 0, bad
	}
	if v[0] == 'P' || v[0] == 'p' || ((v[0] == '-' || v[0] == '+') && len(v) > 1 && (v[1] == 'P' || v[1] == 'p')) {
		return parseISODuration(v)
	}
	i := 0
	if v[0] == '-' || v[0] == '+' {
		i++
	}
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		i++
	}
	n, err := strconv.ParseInt(v[:i], 10, 64)
	if err != nil {
		return 0, bad
	}
	unit := defaultUnit
	switch strings.ToLower(v[i:]) {
	case "":
	case "ns":
		unit = time.Nanosecond
	case "us":
		unit = time.Microsecond
	case "ms":
		unit = time.Millisecond
	case "s":
		unit = time.Second
	case "m":
		unit = time.Minute
	case "h":
		unit = time.Hour
	case "d":
		unit = 24 * time.Hour
	default:
		return 0, bad
	}
	return time.Duration(n) * unit, nil
}

func parseISODuration(v string) (time.Duration, error) {
	s := strings.ToUpper(v)
	sign := time.Duration(1)
	if s[0] == '-' {
		sign, s = -1, s[1:]
	} else if s[0] == '+' {
		s = s[1:]
	}
	s = strings.TrimPrefix(s, "P")
	var total time.Duration
	inTime := false
	for s != "" {
		if s[0] == 'T' {
			inTime, s = true, s[1:]
			continue
		}
		i := 0
		for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
			i++
		}
		if i == 0 || i == len(s) {
			return 0, fmt.Errorf("%q is not a duration", v)
		}
		f, err := strconv.ParseFloat(s[:i], 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a duration", v)
		}
		var unit time.Duration
		switch {
		case s[i] == 'D' && !inTime:
			unit = 24 * time.Hour
		case s[i] == 'H' && inTime:
			unit = time.Hour
		case s[i] == 'M' && inTime:
			unit = time.Minute
		case s[i] == 'S' && inTime:
			unit = time.Second
		default:
			return 0, fmt.Errorf("%q is not a duration", v)
		}
		total += time.Duration(f * float64(unit))
		s = s[i+1:]
	}
	return sign * total, nil
}

// ---- sendRedirect

// toAbsolute is org.apache.catalina.connector.Response.toAbsolute: a
// location without a scheme becomes an absolute URL on the request's
// scheme, host and port, relative to the directory of the request URI
// unless it starts with a slash, and its dot segments are removed. A
// location that climbs out of the host is an error (sendRedirect then
// answers 400).
func toAbsolute(location, scheme, name string, port int32, requestURI string) (string, bool) {
	if strings.HasPrefix(location, "//") {
		return scheme + ":" + location, true
	}
	leadingSlash := strings.HasPrefix(location, "/")
	if !leadingSlash && hasScheme(location) {
		return location, true
	}
	var b strings.Builder
	b.WriteString(scheme + "://" + name)
	if (scheme == "http" && port != 80) || (scheme == "https" && port != 443) {
		b.WriteString(":" + strconv.Itoa(int(port)))
	}
	if !leadingSlash {
		pos := strings.LastIndexByte(requestURI, '/')
		b.WriteString(encodeURL(requestURI[:max(pos, 0)]))
		b.WriteByte('/')
	}
	b.WriteString(location)
	return normalizeRedirect(b.String())
}

// hasScheme is UriUtil.hasScheme: letters, digits, '+', '-' and '.'
// up to a colon, the first a letter.
func hasScheme(uri string) bool {
	for i := 0; i < len(uri); i++ {
		c := uri[i]
		switch {
		case c == ':':
			return i > 0
		case i == 0 && !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'):
			return false
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '+', c == '-', c == '.':
		default:
			return false
		}
	}
	return false
}

// encodeURL is UEncoder.encodeURL with the safe characters a path has:
// letters and digits, "$-_.+!*'()," and '/'; everything else as UTF-8
// percent escapes.
func encodeURL(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("$-_.+!*'(),/", r):
			b.WriteRune(r)
		default:
			var buf [4]byte
			n := utf8.EncodeRune(buf[:], r)
			for _, c := range buf[:n] {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}
	}
	return b.String()
}

// normalizeRedirect is Response.normalize: "/./" and "/../" segments of
// the path are removed (the query or fragment is kept aside); climbing
// above the first slash after the host is an error.
func normalizeRedirect(url string) (string, bool) {
	tail := ""
	if i := strings.IndexByte(url, '?'); i >= 0 {
		url, tail = url[:i], url[i:]
	} else if i := strings.IndexByte(url, '#'); i >= 0 {
		url, tail = url[:i], url[i:]
	}
	if strings.HasSuffix(url, "/.") || strings.HasSuffix(url, "/..") {
		url += "/"
	}
	start := 0
	for i := 0; i < 3; i++ {
		j := strings.IndexByte(url[min(start+1, len(url)):], '/')
		if j < 0 {
			start = -1
			break
		}
		start = min(start+1, len(url)) + j
	}
	if start < 0 {
		return url + tail, true
	}
	for {
		i := strings.Index(url[start:], "/./")
		if i < 0 {
			break
		}
		i += start
		url = url[:i] + url[i+2:]
	}
	for {
		i := strings.Index(url[start:], "/../")
		if i < 0 {
			break
		}
		i += start
		if i == start {
			return "", false
		}
		j := strings.LastIndexByte(url[:i], '/')
		url = url[:j] + url[i+3:]
	}
	return url + tail, true
}
