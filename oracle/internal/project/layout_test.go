// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package project

import "testing"

func TestJSONLayout(t *testing.T) {
	const bs = "\\" // one backslash
	for raw, want := range map[string]string{
		`{"id":7,"name":"Rex","tags":["a","b"],"ok":true,"x":null}`: `{"id":0,"name":"?","tags":["?","?"],"ok":true,"x":null}`,
		"{\"id\":7}\n":                `{"id":0}` + "\n",
		`{ "b" : 1.50e3 , "a" : -2 }`: `{ "b" : 0 , "a" : 0 }`,
		// HTML-escaped or needlessly escaped: kept as sent.
		`{"html":"` + bs + `u003cb` + bs + `u003e","u":"` + bs + `/x"}`: `{"html":"` + bs + `u003cb` + bs + `u003e","u":"` + bs + `/x"}`,
		// Plain, including the escapes JSON requires.
		`{"html":"<b>","nl":"a` + bs + `nb","q":"` + bs + `""}`: `{"html":"?","nl":"?","q":"?"}`,
		`{"a":1,"a":2}`:      `{"a":0,"a":0}`,
		`[{"k":[]},{}]`:      `[{"k":[]},{}]`,
		`"just a string"`:    `"?"`,
		`{"k` + bs + `"":1}`: `{"k` + bs + `"":0}`,
	} {
		got, err := JSONLayout(raw)
		if err != nil || got != want {
			t.Errorf("JSONLayout(%s) = %s, %v; want %s", raw, got, err, want)
		}
	}
	for _, bad := range []string{`{"a":"x}`, `]`, `{"a":@}`} {
		if _, err := JSONLayout(bad); err == nil {
			t.Errorf("JSONLayout(%s) accepted", bad)
		}
	}
}
