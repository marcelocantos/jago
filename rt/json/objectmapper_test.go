// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
)

// Recorded from Jackson 2.21.4 (the databind jar in the FACT fat jar)
// on 2026-12-17. A fresh ObjectMapper, not Boot's MVC mapper.

func TestObjectMapperRecordedMap(t *testing.T) {
	m := NewObjectMapper()
	one := java.NewHashMap()
	one.Put("message", "hello")
	if got := m.WriteValueAsString(one); got != `{"message":"hello"}` {
		t.Fatalf("one: %s", got)
	}
	empty := java.NewHashMap()
	if got := m.WriteValueAsString(empty); got != `{}` {
		t.Fatalf("empty: %s", got)
	}
	nullv := java.NewHashMap()
	nullv.Put("message", nil)
	if got := m.WriteValueAsString(nullv); got != `{"message":null}` {
		t.Fatalf("null: %s", got)
	}
	esc := java.NewHashMap()
	esc.Put("message", "a\"b\\c\n\t\r\b\f\x01é€")
	want := "{\"message\":\"a\\\"b\\\\c\\n\\t\\r\\b\\f\\u0001é€\"}"
	if got := m.WriteValueAsString(esc); got != want {
		t.Fatalf("esc:\n got %s\nwant %s", got, want)
	}
}

func TestObjectMapperRefusesOtherValues(t *testing.T) {
	m := NewObjectMapper()
	defer func() {
		r := recover()
		e, ok := r.(*UnsupportedValue)
		if !ok || !strings.Contains(e.Error(), "not implemented") {
			t.Fatalf("got %#v", r)
		}
	}()
	m.WriteValueAsString("hello")
}
