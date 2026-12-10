package main

import (
	"bytes"
	stdjson "encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/docs/reviews/rt-web/fixture"
)

// Header and body comparison follows rt/web/fixture_test.go: the fields
// the pack's README says vary between two runs of the same Spring
// application are masked, and only those.

var transfer = map[string]bool{"Content-Length": true, "Transfer-Encoding": true}
var unordered = map[string]bool{"Allow": true, "Accept": true, "Accept-Patch": true}

func tokens(values []string) string {
	var out []string
	for _, v := range values {
		for _, tok := range strings.Split(v, ",") {
			out = append(out, strings.TrimSpace(tok))
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func compareHeaders(want, got map[string][]string) []string {
	var diffs []string
	names := map[string]bool{}
	for k := range want {
		names[k] = true
	}
	for k := range got {
		names[k] = true
	}
	for _, k := range fixture.SortedKeys(names) {
		if transfer[k] {
			continue
		}
		w, g := want[k], got[k]
		if unordered[k] {
			if tokens(w) != tokens(g) || (w == nil) != (g == nil) {
				diffs = append(diffs, fmt.Sprintf("header %s: want %q, got %q", k, w, g))
			}
			continue
		}
		if !reflect.DeepEqual(w, g) {
			diffs = append(diffs, fmt.Sprintf("header %s: want %q, got %q", k, w, g))
		}
	}
	return diffs
}

var (
	whitelabelDate  = regexp.MustCompile(`<div id='created'>[^<]*</div>`)
	isoTimestamp    = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}(\+00:00|Z)$`)
	representations = regexp.MustCompile(`Acceptable representations: \[[^\]]*\]`)
	conditions      = regexp.MustCompile(`Parameter conditions (.*) not met for actual`)
	violations      = regexp.MustCompile(`\w+\.\w+: [^,"]+(?:, \w+\.\w+: [^,"]+)+`)
	arrayID         = regexp.MustCompile(`\[Ljava\.lang\.String;@[0-9a-f]+`)
)

func stable(text []byte) []byte {
	text = whitelabelDate.ReplaceAll(text, []byte("<created>"))
	text = representations.ReplaceAllFunc(text, sortList)
	text = arrayID.ReplaceAll(text, []byte("[Ljava.lang.String;@<identity>"))
	text = violations.ReplaceAllFunc(text, func(m []byte) []byte {
		items := strings.Split(string(m), ", ")
		sort.Strings(items)
		return []byte(strings.Join(items, ", "))
	})
	return conditions.ReplaceAllFunc(text, func(m []byte) []byte {
		list := strings.TrimSuffix(strings.TrimPrefix(string(m), "Parameter conditions "), " not met for actual")
		items := strings.Split(list, " OR ")
		sort.Strings(items)
		return []byte("Parameter conditions " + strings.Join(items, " OR ") + " not met for actual")
	})
}

func sortList(text []byte) []byte {
	open, shut := bytes.IndexByte(text, '['), bytes.LastIndexByte(text, ']')
	if open < 0 || shut < open {
		return text
	}
	items := strings.Split(string(text[open+1:shut]), ", ")
	sort.Strings(items)
	return []byte(string(text[:open+1]) + strings.Join(items, ", ") + "]")
}

type member struct {
	key   string
	value any
}

type object []member

func (o object) get(key string) (any, bool) {
	for _, m := range o {
		if m.key == key {
			return m.value, true
		}
	}
	return nil, false
}

func parseValue(dec *stdjson.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch d := tok.(type) {
	case stdjson.Delim:
		switch d {
		case '{':
			o := object{}
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				o = append(o, member{k.(string), v})
			}
			_, err := dec.Token()
			return o, err
		case '[':
			a := []any{}
			for dec.More() {
				v, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			_, err := dec.Token()
			return a, err
		}
	}
	return tok, nil
}

func parseJSON(body []byte) (any, bool) {
	dec := stdjson.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	v, err := parseValue(dec)
	if err != nil || dec.More() {
		return nil, false
	}
	return v, true
}

func render(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case object:
		b.WriteByte('{')
		for i, m := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			k, _ := stdjson.Marshal(m.key)
			b.Write(k)
			b.WriteByte(':')
			render(b, m.value)
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			render(b, e)
		}
		b.WriteByte(']')
	case stdjson.Number:
		b.WriteString(x.String())
	default:
		t, _ := stdjson.Marshal(x)
		b.Write(t)
	}
}

func jsonText(v any) string {
	var b bytes.Buffer
	render(&b, v)
	return b.String()
}

type normalizer struct {
	jackson3 bool
	changed  bool
}

func (n *normalizer) value(v any) any {
	switch x := v.(type) {
	case object:
		_, isError := x.get("status")
		for i := range x {
			m := &x[i]
			m.value = n.value(m.value)
			switch {
			case m.key == "timestamp" && isError:
				switch ts := m.value.(type) {
				case string:
					if isoTimestamp.MatchString(ts) || len(ts) == len("2026-01-02 03:04:05") {
						m.value, n.changed = "<timestamp>", true
					}
				case stdjson.Number:
					m.value, n.changed = "<timestamp>", true
				}
			case m.key == "errors" || m.key == "schemaValidationErrors":
				errs, ok := m.value.([]any)
				if !ok {
					break
				}
				if m.key == "errors" && !n.jackson3 {
					for i := range errs {
						errs[i] = sortMembers(errs[i])
					}
					n.changed = true
				}
				if len(errs) > 1 {
					sort.SliceStable(errs, func(i, j int) bool { return jsonText(errs[i]) < jsonText(errs[j]) })
					n.changed = true
				}
			case m.key == "specific" && n.jackson3:
				m.value, n.changed = "<the innermost cause's message>", true
			}
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = n.value(e)
		}
		return x
	case string:
		if n.jackson3 && strings.Contains(x, "JSON parse error: ") {
			n.changed = true
			return x[:strings.Index(x, "JSON parse error: ")] + "JSON parse error: <Jackson 3's wording>"
		}
	}
	return v
}

func sortMembers(v any) any {
	switch x := v.(type) {
	case object:
		for i := range x {
			x[i].value = sortMembers(x[i].value)
		}
		sort.SliceStable(x, func(i, j int) bool { return x[i].key < x[j].key })
	case []any:
		for i := range x {
			x[i] = sortMembers(x[i])
		}
	}
	return v
}

func isJSON(headers map[string][]string) bool {
	for _, ct := range headers["Content-Type"] {
		if strings.Contains(strings.ToLower(ct), "json") {
			return true
		}
	}
	return false
}

// bodiesEqual reports whether the two bodies match after the pack's
// own masking. wording is set when they match only because Jackson 3
// message text was masked.
func bodiesEqual(want, have []byte, wantHeaders map[string][]string, jackson3 bool) (equal, wording bool) {
	w := stable(want)
	h := stable(have)
	if bytes.Equal(w, h) {
		return true, false
	}
	if isJSON(wantHeaders) || isJSONContent(have) {
		pw, ok1 := parseJSON(w)
		ph, ok2 := parseJSON(h)
		if ok1 && ok2 {
			nw, ng := &normalizer{jackson3: jackson3}, &normalizer{jackson3: jackson3}
			if jsonText(nw.value(pw)) == jsonText(ng.value(ph)) && (nw.changed || ng.changed) {
				return true, jackson3 && (strings.Contains(string(w), "JSON parse error: ") || strings.Contains(string(h), "JSON parse error: "))
			}
		}
	}
	return false, false
}

func isJSONContent(body []byte) bool {
	s := bytes.TrimSpace(body)
	return len(s) > 0 && (s[0] == '{' || s[0] == '[')
}

func clip(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + fmt.Sprintf("…(%d bytes)", len(b))
}
