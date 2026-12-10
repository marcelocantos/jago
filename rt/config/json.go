// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"strconv"
	"strings"
)

// This file is the JSON Boot reads: SPRING_APPLICATION_JSON (or
// spring.application.json) and Cloud Foundry's VCAP_APPLICATION and
// VCAP_SERVICES, parsed as Jackson's JsonParser.parseMap does.

// jvalue is a parsed JSON value as Jackson's Map<String,Object> holds it.
type jvalue struct {
	kind byte // 'o' object, 'a' array, 's' string, 'i' integer, 'd' double, 'b' boolean, 'n' null
	text string
	obj  *jobject
	arr  []*jvalue
}

// jobject is a LinkedHashMap: a repeated member keeps its first position
// and takes the last value.
type jobject struct {
	keys []string
	vals map[string]*jvalue
}

// maxJSONDepth bounds nesting so that no input exhausts the stack (Jackson
// stops at 1000 nested levels by default).
const maxJSONDepth = 1000

// parseJSONMap is JacksonJsonParser.parseMap.
func parseJSONMap(text string) (*jobject, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	v, err := jsonValueOf(dec, 0)
	if err != nil {
		return nil, errorf("Cannot parse JSON: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errorf("Cannot parse JSON: trailing token")
	}
	if v.kind != 'o' {
		return nil, errorf("Cannot parse JSON: not an object")
	}
	return v.obj, nil
}

func jsonValueOf(dec *json.Decoder, depth int) (*jvalue, error) {
	if depth > maxJSONDepth {
		return nil, errors.New("nesting depth exceeds 1000")
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := tok.(type) {
	case json.Delim:
		if v == '{' {
			o := &jobject{vals: map[string]*jvalue{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, ok := kt.(string)
				if !ok {
					return nil, errors.New("object key is not a string")
				}
				val, err := jsonValueOf(dec, depth+1)
				if err != nil {
					return nil, err
				}
				if _, seen := o.vals[k]; !seen {
					o.keys = append(o.keys, k)
				}
				o.vals[k] = val
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return &jvalue{kind: 'o', obj: o}, nil
		}
		a := &jvalue{kind: 'a'}
		for dec.More() {
			val, err := jsonValueOf(dec, depth+1)
			if err != nil {
				return nil, err
			}
			a.arr = append(a.arr, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return a, nil
	case nil:
		return &jvalue{kind: 'n'}, nil
	case bool:
		return &jvalue{kind: 'b', text: strconv.FormatBool(v)}, nil
	case string:
		return &jvalue{kind: 's', text: v}, nil
	case json.Number:
		return jsonNumber(string(v)), nil
	}
	return nil, errors.New("unexpected token")
}

// jsonNumber is the number Jackson makes: Integer, Long or BigInteger for
// an integer, Double otherwise; text is its Java toString.
func jsonNumber(s string) *jvalue {
	if !strings.ContainsAny(s, ".eE") {
		if i, ok := new(big.Int).SetString(s, 10); ok {
			return &jvalue{kind: 'i', text: i.String()}
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return &jvalue{kind: 'd', text: s}
	}
	return &jvalue{kind: 'd', text: javaDouble(f)}
}

// pvalOf is the property value Boot stores for a JSON scalar.
func (v *jvalue) pval() pval {
	switch v.kind {
	case 'n':
		return str("")
	case 'b':
		return pval{s: v.text, typ: 'B'}
	case 'i', 'd':
		return pval{s: v.text, typ: 'N'}
	}
	return str(v.text)
}

// javaString is the value's toString, as Java prints a Map or List of
// these values.
func (v *jvalue) javaString() string {
	switch v.kind {
	case 'n':
		return "null"
	case 'o':
		parts := make([]string, len(v.obj.keys))
		for i, k := range v.obj.keys {
			parts[i] = k + "=" + v.obj.vals[k].javaString()
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case 'a':
		parts := make([]string, len(v.arr))
		for i, x := range v.arr {
			parts[i] = x.javaString()
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return v.text
}

// addApplicationJSON is SpringApplicationJsonEnvironmentPostProcessor: the
// first source with a non-empty spring.application.json or
// SPRING_APPLICATION_JSON string, flattened, before systemProperties.
func addApplicationJSON(ps *propertySources) error {
	var text string
	found := false
	for _, s := range ps.list {
		for _, k := range []string{"spring.application.json", "SPRING_APPLICATION_JSON"} {
			v, ok := s.get(k)
			if ok && v.typ == 0 && v.random == "" && v.s != "" {
				text, found = v.s, true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return nil
	}
	m, err := parseJSONMap(text)
	if err != nil {
		return err
	}
	if len(m.keys) == 0 {
		return nil
	}
	d := newDocument()
	flattenJSON(d, "", m)
	src := newMapSource("spring.application.json", d.keys, d.vals, false)
	if ps.find("systemProperties") >= 0 {
		ps.addBefore("systemProperties", src)
	} else {
		ps.addFirst(src)
	}
	return nil
}

func flattenJSON(d *document, prefix string, m *jobject) {
	for _, k := range m.keys {
		extractJSON(d, prefix+k, m.vals[k])
	}
}

func extractJSON(d *document, name string, v *jvalue) {
	switch v.kind {
	case 'o':
		if len(v.obj.keys) == 0 {
			d.put(name, str(""))
			return
		}
		flattenJSON(d, name+".", v.obj)
	case 'a':
		if len(v.arr) == 0 {
			d.put(name, str(""))
			return
		}
		for i, x := range v.arr {
			extractJSON(d, name+"["+strconv.Itoa(i)+"]", x)
		}
	default:
		d.put(name, v.pval())
	}
}

// addVcap is CloudFoundryVcapEnvironmentPostProcessor: when Cloud Foundry
// is the active platform, VCAP_APPLICATION and VCAP_SERVICES as the
// "vcap" source after the command line. A variable that does not parse
// contributes what was read before the failure, as Boot's does.
func addVcap(ps *propertySources) error {
	active, err := cloudPlatformActive(ps, "CLOUD_FOUNDRY")
	if err != nil || !active {
		return err
	}
	d := newDocument()
	app := newDocument()
	if text, ok := vcapJSON(ps, "VCAP_APPLICATION"); ok {
		if m, err := parseJSONMap(text); err == nil {
			flattenVcap(app, m, "")
		}
	}
	for _, k := range app.keys {
		d.put("vcap.application."+k, app.vals[k])
	}
	services := newDocument()
	if text, ok := vcapJSON(ps, "VCAP_SERVICES"); ok {
		if m, err := parseJSONMap(text); err == nil {
			vcapServices(services, m)
		}
	}
	for _, k := range services.keys {
		d.put("vcap.services."+k, services.vals[k])
	}
	src := newMapSource("vcap", hashOrder(d.keys, 16), d.vals, false)
	if ps.find("commandLineArgs") >= 0 {
		ps.addAfter("commandLineArgs", src)
	} else {
		ps.addFirst(src)
	}
	return nil
}

func vcapJSON(ps *propertySources, name string) (string, bool) {
	v, found, err := ps.getProperty(name, true)
	if err != nil {
		return "", false
	}
	if !found {
		return "{}", true
	}
	return v, true
}

func vcapServices(d *document, m *jobject) {
	for _, k := range m.keys {
		list := m.vals[k]
		if list.kind != 'a' {
			return // ClassCastException: what was read so far stays
		}
		for _, item := range list.arr {
			if item.kind != 'o' {
				return
			}
			key := ""
			hasKey := false
			for _, field := range []string{"name", "label"} {
				if v, ok := item.obj.vals[field]; ok && v.kind != 'n' {
					if v.kind != 's' {
						return
					}
					key, hasKey = v.text, true
					break
				}
			}
			_ = hasKey
			flattenVcap(d, item.obj, key)
		}
	}
}

func vcapName(path, key string) string {
	if !hasText(path) {
		return key
	}
	if strings.HasPrefix(key, "[") {
		return path + key
	}
	return path + "." + key
}

func flattenVcap(d *document, m *jobject, path string) {
	for _, k := range m.keys {
		flattenVcapValue(d, vcapName(path, k), m.vals[k])
	}
}

func flattenVcapValue(d *document, name string, v *jvalue) {
	switch v.kind {
	case 'o':
		flattenVcap(d, v.obj, name)
	case 'a':
		parts := make([]string, len(v.arr))
		for i, x := range v.arr {
			parts[i] = x.javaString()
		}
		d.put(name, str(strings.Join(parts, ",")))
		for i, x := range v.arr {
			flattenVcapValue(d, vcapName(name, "["+strconv.Itoa(i)+"]"), x)
		}
	case 'n':
		d.put(name, str(""))
	default:
		d.put(name, str(v.text))
	}
}
