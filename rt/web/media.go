// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// MediaType is org.springframework.http.MediaType.
type MediaType struct {
	Type, Subtype string
	// Params keeps the parameters in the order given; names are lower-cased.
	Params [][2]string
}

// Common media types.
var (
	MediaAll         = MediaType{Type: "*", Subtype: "*"}
	MediaJSON        = MediaType{Type: "application", Subtype: "json"}
	MediaJSONPlus    = MediaType{Type: "application", Subtype: "*+json"}
	MediaProblemJSON = MediaType{Type: "application", Subtype: "problem+json"}
	MediaOctet       = MediaType{Type: "application", Subtype: "octet-stream"}
	MediaTextPlain   = MediaType{Type: "text", Subtype: "plain"}
	MediaTextHTML    = MediaType{Type: "text", Subtype: "html"}
	MediaForm        = MediaType{Type: "application", Subtype: "x-www-form-urlencoded"}
)

func isToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c >= 0x7F || strings.IndexByte("()<>@,;:\\\"/[]?={}", c) >= 0 {
			return false
		}
	}
	return true
}

// ParseMediaType is MediaType.parseMediaType. The error is the
// InvalidMediaTypeException message.
func ParseMediaType(s string) (MediaType, error) {
	full := strings.TrimSpace(s)
	if full == "" {
		return MediaType{}, fmt.Errorf("Invalid mime type \"%s\": 'mimeType' must not be empty", s)
	}
	main, rest, _ := strings.Cut(full, ";")
	main = strings.TrimSpace(main)
	if main == "*" {
		main = "*/*"
	}
	typ, sub, ok := strings.Cut(main, "/")
	if !ok {
		return MediaType{}, fmt.Errorf("Invalid mime type \"%s\": does not contain '/'", s)
	}
	if sub == "" {
		return MediaType{}, fmt.Errorf("Invalid mime type \"%s\": does not contain subtype after '/'", s)
	}
	if typ == "*" && sub != "*" {
		return MediaType{}, fmt.Errorf("Invalid mime type \"%s\": wildcard type is legal only in '*/*' (all mime types)", s)
	}
	if !isToken(typ) || !isToken(sub) {
		return MediaType{}, fmt.Errorf("Invalid mime type \"%s\": Invalid token character", s)
	}
	m := MediaType{Type: strings.ToLower(typ), Subtype: strings.ToLower(sub)}
	for rest != "" {
		var p string
		// A parameter value may be quoted and contain ';'.
		inQuote := false
		i := 0
		for ; i < len(rest); i++ {
			if rest[i] == '"' {
				inQuote = !inQuote
			} else if rest[i] == ';' && !inQuote {
				break
			}
		}
		p = strings.TrimSpace(rest[:i])
		if i < len(rest) {
			rest = rest[i+1:]
		} else {
			rest = ""
		}
		if p == "" {
			continue
		}
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "q" {
			q, err := strconv.ParseFloat(strings.Trim(v, "\""), 64)
			if err != nil || q < 0 || q > 1 {
				return MediaType{}, fmt.Errorf("Invalid mime type \"%s\": Invalid quality value \"%s\": should be between 0.0 and 1.0", s, v)
			}
		}
		m.Params = append(m.Params, [2]string{k, v})
	}
	return m, nil
}

// ParseMediaTypes is MediaType.parseMediaTypes for one header value.
func ParseMediaTypes(s string) ([]MediaType, error) {
	var out []MediaType
	inQuote := false
	start := 0
	flush := func(end int) error {
		part := strings.TrimSpace(s[start:end])
		if part != "" {
			m, err := ParseMediaType(part)
			if err != nil {
				return err
			}
			out = append(out, m)
		}
		return nil
	}
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"':
			inQuote = !inQuote
		case s[i] == ',' && !inQuote:
			if err := flush(i); err != nil {
				return nil, err
			}
			start = i + 1
		}
	}
	if err := flush(len(s)); err != nil {
		return nil, err
	}
	return out, nil
}

// Param returns a parameter value.
func (m MediaType) Param(name string) (string, bool) {
	for _, p := range m.Params {
		if p[0] == name {
			return p[1], true
		}
	}
	return "", false
}

// Quality is the q parameter, 1 when absent.
func (m MediaType) Quality() float64 {
	if v, ok := m.Param("q"); ok {
		q, _ := strconv.ParseFloat(strings.Trim(v, "\""), 64)
		return q
	}
	return 1
}

// WithoutQuality is removeQualityValue.
func (m MediaType) WithoutQuality() MediaType {
	out := MediaType{Type: m.Type, Subtype: m.Subtype}
	for _, p := range m.Params {
		if p[0] != "q" {
			out.Params = append(out.Params, p)
		}
	}
	return out
}

// WithCharset returns the type with a charset parameter appended.
func (m MediaType) WithCharset(cs string) MediaType {
	out := MediaType{Type: m.Type, Subtype: m.Subtype, Params: append([][2]string{}, m.Params...)}
	out.Params = append(out.Params, [2]string{"charset", cs})
	return out
}

// String is MimeType.toString: type/subtype;name=value.
func (m MediaType) String() string {
	var b strings.Builder
	b.WriteString(m.Type)
	b.WriteByte('/')
	b.WriteString(m.Subtype)
	for _, p := range m.Params {
		b.WriteByte(';')
		b.WriteString(p[0])
		b.WriteByte('=')
		b.WriteString(p[1])
	}
	return b.String()
}

func (m MediaType) wildcardType() bool { return m.Type == "*" }

func (m MediaType) wildcardSubtype() bool {
	return m.Subtype == "*" || strings.HasPrefix(m.Subtype, "*+")
}

// Concrete reports whether the type has no wildcard.
func (m MediaType) Concrete() bool { return !m.wildcardType() && !m.wildcardSubtype() }

func suffix(subtype string) string {
	if i := strings.LastIndexByte(subtype, '+'); i >= 0 && i+1 < len(subtype) {
		return subtype[i+1:]
	}
	return ""
}

// Includes is MimeType.includes.
func (m MediaType) Includes(o MediaType) bool {
	if m.wildcardType() {
		return true
	}
	if m.Type != o.Type {
		return false
	}
	if m.Subtype == o.Subtype {
		return true
	}
	if m.wildcardSubtype() {
		plus := strings.LastIndexByte(m.Subtype, '+')
		if plus == -1 {
			return true
		}
		if oplus := strings.LastIndexByte(o.Subtype, '+'); oplus != -1 {
			return m.Subtype[:plus] == "*" && m.Subtype[plus+1:] == o.Subtype[oplus+1:]
		}
	}
	return false
}

// CompatibleWith is MimeType.isCompatibleWith.
func (m MediaType) CompatibleWith(o MediaType) bool {
	if m.wildcardType() || o.wildcardType() {
		return true
	}
	if m.Type != o.Type {
		return false
	}
	if m.Subtype == o.Subtype {
		return true
	}
	if m.wildcardSubtype() || o.wildcardSubtype() {
		ms, os := suffix(m.Subtype), suffix(o.Subtype)
		if m.Subtype == "*" || o.Subtype == "*" {
			return true
		}
		if m.wildcardSubtype() && ms != "" {
			return ms == o.Subtype || ms == os
		}
		if o.wildcardSubtype() && os != "" {
			return m.Subtype == os || os == ms
		}
	}
	return false
}

// EqualsTypeAndSubtype is MimeType.equalsTypeAndSubtype.
func (m MediaType) EqualsTypeAndSubtype(o MediaType) bool {
	return m.Type == o.Type && m.Subtype == o.Subtype
}

// moreSpecific is MediaType.isMoreSpecific.
func (m MediaType) moreSpecific(o MediaType) bool {
	q1, q2 := m.Quality(), o.Quality()
	if q1 > q2 {
		return true
	}
	if q1 < q2 {
		return false
	}
	switch {
	case m.wildcardType() && !o.wildcardType():
		return false
	case !m.wildcardType() && o.wildcardType():
		return true
	case m.wildcardSubtype() && !o.wildcardSubtype():
		return false
	case !m.wildcardSubtype() && o.wildcardSubtype():
		return true
	case m.Type == o.Type && m.Subtype == o.Subtype:
		return len(m.Params) > len(o.Params)
	}
	return false
}

// sortBySpecificity is MimeTypeUtils.sortBySpecificity: a stable bubble
// sort, most specific and highest quality first.
func sortBySpecificity(types []MediaType) {
	for i := 0; i < len(types); i++ {
		for j := 1; j < len(types)-i; j++ {
			if types[j].moreSpecific(types[j-1]) {
				types[j-1], types[j] = types[j], types[j-1]
			}
		}
	}
}

func joinMedia(types []MediaType) string {
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = t.String()
	}
	return strings.Join(parts, ", ")
}

func sortedMediaStrings(types []MediaType) []string {
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = t.String()
	}
	sort.Strings(parts)
	return parts
}
