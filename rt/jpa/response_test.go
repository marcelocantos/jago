// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"net/http/httptest"
	"testing"
)

// jackson3 is the table PetClinic's Jackson 3 mapper writes: ASCII control
// characters escaped with upper-case hex, everything else raw. Its byte
// count for the sample below matches the JVM's Content-Length (814 for the
// whole /vets body recorded with this value).
func jackson3() map[string]string {
	table := map[string]string{`"`: `\"`, `\`: `\\`, "\b": `\b`, "\t": `\t`, "\n": `\n`, "\f": `\f`, "\r": `\r`}
	for c := rune(0); c < 0x20; c++ {
		if _, ok := table[string(c)]; !ok {
			table[string(c)] = `\u00` + string(hexUpper[c>>4]) + string(hexUpper[c&0xF])
		}
	}
	return table
}

func TestJSONWireText(t *testing.T) {
	js, err := newJSONStrings(jackson3())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	respond(w, 200, object{"b": "a\u2028b\x01c\x7f\"\\/\U0001F600 Rock & <Roll>", "a": []object{{"n": int32(1), "x": nil, "t": true}}}, js)
	want := `{"a":[{"n":1,"t":true,"x":null}],"b":"a` + "\u2028" + `b\u0001c` + "\x7f" + `\"\\/` + "\U0001F600" + ` Rock & <Roll>"}`
	if got := w.Body.String(); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	table := jackson3()
	// Jackson 2.21 as measured on the FACT app: astral characters as
	// upper-case surrogate escapes. Spelled out, not taken from the code.
	table["\U0001F600"] = `\uD83D\uDE00`
	js, err = newJSONStrings(table)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(js.appendString(nil, "\U0001F600\U00010000\uFFFD")); got != `"\uD83D\uDE00\uD800\uDC00`+"\uFFFD"+`"` {
		t.Fatalf("%q", got)
	}
}

func TestJSONEscapeRefusals(t *testing.T) {
	for name, edit := range map[string]func(map[string]string){
		"unmeasured": func(m map[string]string) { delete(m, `"`) },
		"two runes":  func(m map[string]string) { m["ab"] = `a` },
		"wrong code": func(m map[string]string) { m["a"] = `b` },
		"not escape": func(m map[string]string) { m["a"] = "&a;" },
		"astral":     func(m map[string]string) { m["\U00010000"] = `\uD800\uDC00` },
	} {
		table := jackson3()
		edit(table)
		if CheckJSONEscapes(table) == nil {
			t.Error(name)
		}
	}
}
