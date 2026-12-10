// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/marcelocantos/jago/rt/java"
)

// StrictHttpFirewall with its defaults: the requests Spring Security
// refuses before any chain is chosen.

var firewallEncodedBlocklist = []string{
	";", "%3b", "%3B", // semicolon
	"%2f", "%2F", // forward slash
	"//", "%2f%2f", "%2f%2F", "%2F%2f", "%2F%2F", // double forward slash
	"\\", "%5c", "%5C", // backslash
	"\x00", "%00", // null
	"\n", "%0a", "%0A", // line feed
	"\r", "%0d", "%0D", // carriage return
	"%2e", "%2E", // encoded period
	"%25", // encoded percent
}

var firewallDecodedBlocklist = []string{
	";", "%3b", "%3B",
	"%2f", "%2F",
	"//", "%2f%2f", "%2f%2F", "%2F%2f", "%2F%2F",
	"\\", "%5c", "%5C",
	"\x00", "%00",
	"\n", "%0a", "%0A",
	"\r", "%0d", "%0D",
	"%",
	" ", " ",
}

var firewallAllowedMethods = map[string]bool{
	"DELETE": true, "GET": true, "HEAD": true, "OPTIONS": true, "PATCH": true, "POST": true, "PUT": true,
}

// firewallCheck is StrictHttpFirewall.getFirewalledRequest: it panics
// with the RequestRejectedException Spring throws.
func firewallCheck(request HttpServletRequest) {
	method := request.GetMethod()
	if !firewallAllowedMethods[method] {
		// The message prints a HashSet: the order is the JVM's bucket order.
		panic(newRequestRejected("The request was rejected because the HTTP method \"" + method +
			"\" was not included within the list of allowed HTTP methods [PATCH, DELETE, POST, GET, HEAD, OPTIONS, PUT]"))
	}
	uri := request.GetRequestURI()
	contextPath := orEmpty(request.GetContextPath())
	// Spring iterates HashSets here, so which forbidden string a message
	// names when several apply is the JVM's order; the status is the same.
	for _, forbidden := range sortedCopy(firewallEncodedBlocklist) {
		if strings.Contains(contextPath, forbidden) || strings.Contains(uri, forbidden) {
			panic(newRequestRejected("The request was rejected because the URL contained a potentially malicious String \"" + forbidden + "\""))
		}
	}
	servletPath := orEmpty(request.GetServletPath())
	pathInfo := orEmpty(request.GetPathInfo())
	for _, forbidden := range sortedCopy(firewallDecodedBlocklist) {
		if strings.Contains(servletPath, forbidden) || strings.Contains(pathInfo, forbidden) {
			panic(newRequestRejected("The request was rejected because the URL contained a potentially malicious String \"" + forbidden + "\""))
		}
	}
	for _, p := range []string{uri, contextPath, servletPath, pathInfo} {
		if !firewallNormalized(p) {
			panic(newRequestRejected("The request was rejected because the URL was not normalized."))
		}
	}
	for i := 0; i < len(uri); i++ {
		if uri[i] < 0x20 || uri[i] > 0x7e {
			panic(newRequestRejected("The requestURI was rejected because it can only contain printable ASCII characters."))
		}
	}
}

func sortedCopy(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}

// firewallNormalized is StrictHttpFirewall.isNormalized(String): no
// path segment is "." or "..".
func firewallNormalized(path string) bool {
	for i := len(path); i > 0; {
		slash := strings.LastIndexByte(path[:i], '/')
		gap := i - slash
		if gap == 2 && path[slash+1] == '.' {
			return false
		}
		if gap == 3 && path[slash+1] == '.' && path[slash+2] == '.' {
			return false
		}
		i = slash
	}
	return true
}

// firewalledRequest is StrictFirewalledRequest: header and parameter
// names and values are checked when they are read.
type firewalledRequest struct {
	HttpServletRequest
}

// assignedNotControl is StrictHttpFirewall's
// [\p{IsAssigned}&&[^\p{IsControl}]]* (with a tab allowed in a header
// value): every code point is defined on the JVM (jvmDefined, generated
// from Character.isDefined, so a character a newer Unicode assigns is
// refused as the JVM refuses it) and is not a control character.
func assignedNotControl(s string, allowTab bool) bool {
	units := java.StringToCharArray(s)
	for i := 0; i < len(units); i++ {
		cp := rune(units[i])
		if utf16.IsSurrogate(cp) && cp < 0xDC00 && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
			cp = utf16.DecodeRune(cp, rune(units[i+1]))
			i++
		}
		if cp == '\t' && allowTab {
			continue
		}
		if cp <= 0x1F || (cp >= 0x7F && cp <= 0x9F) || !jvmIsDefined(cp) {
			return false
		}
	}
	return true
}

func jvmIsDefined(cp rune) bool {
	lo, hi := 0, len(jvmDefined)
	for lo < hi {
		m := (lo + hi) / 2
		switch {
		case cp < jvmDefined[m][0]:
			hi = m
		case cp > jvmDefined[m][1]:
			lo = m + 1
		default:
			return true
		}
	}
	return false
}

func (f *firewalledRequest) GetHeader(name string) string {
	if name != java.NullString && !assignedNotControl(name, false) {
		panic(newRequestRejected("The request was rejected because the header name \"" + name + "\" is not allowed."))
	}
	value := f.HttpServletRequest.GetHeader(name)
	if value != java.NullString && !assignedNotControl(value, true) {
		panic(newRequestRejected("The request was rejected because the header: \"" + name + "\" has a value \"" + value + "\" that is not allowed."))
	}
	return value
}

func (f *firewalledRequest) GetParameter(name string) string {
	if name != java.NullString && !assignedNotControl(name, false) {
		panic(newRequestRejected("The request was rejected because the parameter name \"" + name + "\" is not allowed."))
	}
	return f.HttpServletRequest.GetParameter(name)
}
