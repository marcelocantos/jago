// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// ObjectMapper is `new ObjectMapper()` as FACT's exception handler
// constructs it: a Jackson 2.21.4 mapper with its own defaults, not
// Spring Boot's MVC mapper. writeValueAsString was recorded for a
// HashMap of strings (one entry, empty, a null value, and the escapes
// below). Any other value is refused by name. registerModule is not
// modelled.

// ObjectMapper is com.fasterxml.jackson.databind.ObjectMapper.
type ObjectMapper struct{ java.Object }

// NewObjectMapper is `new ObjectMapper()`.
func NewObjectMapper() *ObjectMapper {
	m := &ObjectMapper{}
	m.SetSelf(m)
	return m
}

// WriteValueAsString is ObjectMapper.writeValueAsString. The recorded
// texts are {"message":"hello"}, {}, {"message":null} and the escapes
// \", \\, \n, \t, \r, \b, \f and \u0001, with characters at U+0020 and
// above written as themselves.
func (m *ObjectMapper) WriteValueAsString(v any) string {
	mp, ok := v.(java.Map)
	if !ok || v == nil {
		panic(&UnsupportedValue{What: fmt.Sprintf("%T", v)})
	}
	var b strings.Builder
	b.WriteByte('{')
	first := true
	it := mp.EntrySet().Iterator()
	for it.HasNext() {
		e, ok := it.Next().(java.MapEntry)
		if !ok {
			panic(&UnsupportedValue{What: "a map entry that is not Map.Entry"})
		}
		key, ok := e.GetKey().(string)
		if !ok {
			panic(&UnsupportedValue{What: fmt.Sprintf("a map key of %T", e.GetKey())})
		}
		if !first {
			b.WriteByte(',')
		}
		first = false
		b.WriteString(jacksonString(key))
		b.WriteByte(':')
		switch val := e.GetValue().(type) {
		case nil:
			b.WriteString("null")
		case string:
			b.WriteString(jacksonString(val))
		default:
			panic(&UnsupportedValue{What: fmt.Sprintf("a map value of %T", e.GetValue())})
		}
	}
	b.WriteByte('}')
	return b.String()
}

func jacksonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// JsonProcessingException is the checked exception writeValueAsString declares.
type JsonProcessingException struct{ java.Exception }

func (e *JsonProcessingException) Init(msg string) { e.InitM(msg) }

func (e *JsonProcessingException) InitCause(msg string, cause java.Throwable) {
	e.InitMC(msg, cause)
}

// UnsupportedValue is a writeValueAsString input this mapper does not implement.
type UnsupportedValue struct{ What string }

func (e *UnsupportedValue) Error() string {
	return "ObjectMapper.writeValueAsString of " + e.What + " is not implemented"
}
