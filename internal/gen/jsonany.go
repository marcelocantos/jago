// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/json/witness"
)

// Jackson writes a @JsonAnyGetter bean as a BeanSerializer whose last
// property is an AnyGetterWriter. The witness dump only describes types
// that are handler returns or @RequestBody parameters, so a bean that
// an advice method constructs and stores in a ProblemDetail property is
// absent. Writing that value where Object is declared then fails.
// anyGetterExtras synthesises the witness entry for an application
// class of that recorded shape, from its class file, when the dump
// does not already describe it. A class that is not that shape is
// skipped: the build is not failed, and nothing is guessed.
const (
	beanSerializer = "com.fasterxml.jackson.databind.ser.BeanSerializer"
	beanWriter     = "com.fasterxml.jackson.databind.ser.BeanPropertyWriter"
	anyWriter      = "com.fasterxml.jackson.databind.ser.AnyGetterWriter"
)

// classRefuse is a class-level Jackson annotation this synthesis does
// not reproduce. JsonTypeName alone is not in the set.
var classRefuse = map[string]bool{
	"JsonTypeInfo": true, "JsonInclude": true, "JsonFormat": true,
	"JsonValue": true, "JsonUnwrapped": true, "JsonFilter": true,
	"JsonIdentityInfo": true, "JsonIgnoreProperties": true, "JsonView": true,
	"JsonTypeIdResolver": true, "JsonSubTypes": true,
}

// propRefuse is a property annotation this synthesis does not reproduce.
var propRefuse = map[string]bool{
	"JsonFormat": true, "JsonUnwrapped": true, "JsonTypeInfo": true,
	"JsonValue": true, "JsonView": true, "JsonInclude": true,
}

const (
	propSkip = iota
	propRegular
	propAny
)

type jsonProp struct {
	name, method, typ string
	ser               *string
}

// anyGetterExtras returns the synthesised types, keyed by raw class
// name, and records their accessors on a.JSONBeans. Calling it again
// returns the same types and does not duplicate the accessors.
func (e *emitter) anyGetterExtras() map[string]*witness.TypeInfo {
	if e == nil || e.a == nil || e.sym == nil || e.a.Ix == nil || e.a.Ix.App == nil || len(e.a.JSON) == 0 {
		return nil
	}
	dump := &witness.Dump{}
	if err := json.Unmarshal(e.a.JSON, dump); err != nil || dump.Format == 0 || len(dump.Types) == 0 {
		return nil
	}
	out := map[string]*witness.TypeInfo{}
	for _, internal := range sortedKeys(e.sym.Classes) {
		cs := e.sym.Classes[internal]
		if cs.Shell || cs.Interface || cs.GoType == "" {
			continue
		}
		ent := e.a.Ix.App.Classes[internal]
		if ent == nil || ent.Origin != appjar.OriginApp || ent.Class == nil {
			continue
		}
		info, jb := e.anyGetterType(internal, ent.Class, dump)
		if info == nil {
			continue
		}
		out[info.Raw] = info
		if e.a.JSONBeans[info.Raw] != nil {
			continue
		}
		if e.a.JSONBeans == nil {
			e.a.JSONBeans = map[string]*JSONBean{}
		}
		e.a.JSONBeans[info.Raw] = jb
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (e *emitter) anyGetterType(internal string, cf *classfile.Class, dump *witness.Dump) (*witness.TypeInfo, *JSONBean) {
	for _, a := range cf.Annotations {
		if classRefuse[annSimple(a)] {
			return nil, nil
		}
	}
	dotted := strings.ReplaceAll(internal, "/", ".")
	if dumpDescribes(dump.Types, dotted) {
		return nil, nil
	}
	var regular, ag []jsonProp
	for _, m := range cf.Methods {
		p, kind, ok := jsonProperty(m, dump)
		if !ok {
			return nil, nil
		}
		switch kind {
		case propRegular:
			regular = append(regular, p)
		case propAny:
			ag = append(ag, p)
		}
	}
	if len(ag) != 1 {
		return nil, nil
	}
	seen := map[string]bool{}
	for _, p := range append(append([]jsonProp{}, regular...), ag...) {
		if seen[p.name] {
			return nil, nil
		}
		seen[p.name] = true
	}
	if dump.Mapper.MapperFeatures["SORT_PROPERTIES_ALPHABETICALLY"] {
		sort.SliceStable(regular, func(i, j int) bool { return regular[i].name < regular[j].name })
	}
	props := append(regular, ag[0])
	for _, p := range props {
		_, sym, found := e.methodByJava(internal, p.method, nil)
		if !found || sym.Stub {
			return nil, nil
		}
	}
	serProps := make([]witness.SerProperty, len(props))
	jb := &JSONBean{Class: dotted, Getters: map[string]JSONMember{}}
	for i, p := range props {
		writer := beanWriter
		var ser *string
		if i == len(props)-1 {
			writer = anyWriter
		} else {
			ser = p.ser
		}
		serProps[i] = witness.SerProperty{
			Name: p.name, Writer: writer, Type: p.typ, Serializer: ser,
			SuppressNulls: false, Suppress: "none",
			Member: &witness.Member{Kind: "method", Class: dotted, Name: p.method, Params: []string{}},
		}
		jb.Getters["method:"+p.method] = JSONMember{Kind: "method", Class: dotted, Name: p.method, Params: []string{}}
	}
	shape := "ANY"
	return &witness.TypeInfo{
		Java: "`" + dotted + "`", Raw: dotted, Kind: "bean", Serializer: beanSerializer,
		Ser: &witness.BeanSer{Properties: serProps, Shape: &shape},
	}, jb
}

// jsonProperty classifies one method. ok is false when the method is a
// property of this shape but its type or name cannot be taken from the
// dump and the class file without guessing.
func jsonProperty(m *classfile.Member, dump *witness.Dump) (jsonProp, int, bool) {
	if m == nil || m.Name == "<init>" || m.Name == "<clinit>" {
		return jsonProp{}, propSkip, true
	}
	if m.Access&(classfile.AccStatic|classfile.AccBridge|classfile.AccSynthetic) != 0 {
		return jsonProp{}, propSkip, true
	}
	if hasAnn(m.Annotations, "JsonIgnore") {
		return jsonProp{}, propSkip, true
	}
	if (m.Signature != "" && !strings.HasPrefix(m.Signature, "()")) || (m.Descriptor != "" && !strings.HasPrefix(m.Descriptor, "()")) {
		return jsonProp{}, propSkip, true
	}
	if m.Descriptor == "" && m.Signature == "" {
		return jsonProp{}, propSkip, true
	}
	anyG := hasAnn(m.Annotations, "JsonAnyGetter")
	hasProp := hasAnn(m.Annotations, "JsonProperty")
	getter := m.Access&classfile.AccPublic != 0 && isGetterName(m.Name)
	if !anyG && !hasProp && !getter {
		return jsonProp{}, propSkip, true
	}
	for _, a := range m.Annotations {
		if propRefuse[annSimple(a)] {
			return jsonProp{}, 0, false
		}
	}
	canon, ok := javaReturn(m.Signature, m.Descriptor)
	if !ok {
		return jsonProp{}, 0, false
	}
	if !anyG && !hasProp && strings.HasPrefix(m.Name, "is") && canon != "boolean" && canon != "java.lang.Boolean" {
		return jsonProp{}, propSkip, true
	}
	key, info := dumpType(dump.Types, canon)
	if info == nil || (anyG && info.Kind != "map") {
		return jsonProp{}, 0, false
	}
	name, ok := jsonName(m.Name, annString(m.Annotations, "JsonProperty", "value"))
	if !ok {
		return jsonProp{}, 0, false
	}
	p := jsonProp{name: name, method: m.Name, typ: key}
	if anyG {
		return p, propAny, true
	}
	p.ser = serializerOf(info)
	return p, propRegular, true
}

func annSimple(a *classfile.Annotation) string {
	if a == nil {
		return ""
	}
	n := a.TypeName()
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	if i := strings.LastIndex(n, "$"); i >= 0 {
		n = n[i+1:]
	}
	return n
}

func hasAnn(anns []*classfile.Annotation, simple string) bool {
	for _, a := range anns {
		if annSimple(a) == simple {
			return true
		}
	}
	return false
}

func annString(anns []*classfile.Annotation, simple, elem string) string {
	for _, a := range anns {
		if annSimple(a) != simple {
			continue
		}
		for _, el := range a.Elements {
			if el.Name == elem {
				s, _ := el.Value.Const.(string)
				return s
			}
		}
	}
	return ""
}

func isGetterName(name string) bool {
	_, get := beanSuffix(name, "get")
	_, is := beanSuffix(name, "is")
	return get || is
}

func beanSuffix(name, prefix string) (string, bool) {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok || rest == "" {
		return "", false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	if !unicode.IsUpper(r) {
		return "", false
	}
	return rest, true
}

func jsonName(method, explicit string) (string, bool) {
	if explicit != "" {
		return explicit, true
	}
	rest := method
	if s, ok := beanSuffix(method, "get"); ok {
		rest = s
	} else if s, ok := beanSuffix(method, "is"); ok {
		rest = s
	}
	if rest == "" {
		return "", false
	}
	return decapitalize(rest), true
}

// decapitalize is java.beans.Introspector.decapitalize.
func decapitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	if len(r) >= 2 && unicode.IsUpper(r[0]) && unicode.IsUpper(r[1]) {
		return s
	}
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

func serializerOf(t *witness.TypeInfo) *string {
	if t == nil || t.Serializer == "" {
		return nil
	}
	s := t.Serializer
	return &s
}

func dumpDescribes(types map[string]*witness.TypeInfo, dotted string) bool {
	if types[dotted] != nil {
		return true
	}
	for _, t := range types {
		if t != nil && t.Raw == dotted {
			return true
		}
	}
	return false
}

func dumpType(types map[string]*witness.TypeInfo, canon string) (string, *witness.TypeInfo) {
	if t := types[canon]; t != nil {
		return canon, t
	}
	want := strings.ReplaceAll(canon, " ", "")
	var key string
	var found *witness.TypeInfo
	for k, t := range types {
		if t == nil || strings.ReplaceAll(k, " ", "") != want {
			continue
		}
		if found != nil {
			return "", nil
		}
		key, found = k, t
	}
	return key, found
}

// javaReturn is the canonical name of a method's return type. A
// wildcard, or a signature that does not parse whole, is not ok.
func javaReturn(sig, desc string) (string, bool) {
	src := sig
	if src == "" {
		src = desc
	}
	i := strings.IndexByte(src, ')')
	if i < 0 {
		return "", false
	}
	typ, n, ok := parseJavaType(src[i+1:])
	if !ok || n != len(src[i+1:]) {
		return "", false
	}
	return typ, true
}

func parseJavaType(s string) (string, int, bool) {
	if s == "" {
		return "", 0, false
	}
	switch s[0] {
	case '*', '+', '-':
		return "", 0, false
	case 'B', 'C', 'D', 'F', 'I', 'J', 'S', 'Z', 'V':
		names := map[byte]string{
			'B': "byte", 'C': "char", 'D': "double", 'F': "float", 'I': "int",
			'J': "long", 'S': "short", 'Z': "boolean", 'V': "void",
		}
		return names[s[0]], 1, true
	case '[':
		elem, n, ok := parseJavaType(s[1:])
		if !ok {
			return "", 0, false
		}
		return elem + "[]", 1 + n, true
	case 'L':
		depth := 0
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '<':
				depth++
			case '>':
				if depth == 0 {
					return "", 0, false
				}
				depth--
			case ';':
				if depth == 0 {
					canon, ok := canonicalObject(s[1:i])
					if !ok {
						return "", 0, false
					}
					return canon, i + 1, true
				}
			}
		}
		return "", 0, false
	default:
		return "", 0, false
	}
}

func canonicalObject(body string) (string, bool) {
	name := body
	var args []string
	if i := strings.IndexByte(body, '<'); i >= 0 {
		if !strings.HasSuffix(body, ">") {
			return "", false
		}
		name = body[:i]
		rest := body[i+1 : len(body)-1]
		for len(rest) > 0 {
			if rest[0] == '*' || rest[0] == '+' || rest[0] == '-' {
				return "", false
			}
			a, n, ok := parseJavaType(rest)
			if !ok {
				return "", false
			}
			args = append(args, a)
			rest = rest[n:]
		}
	}
	name = strings.ReplaceAll(name, "/", ".")
	if strings.Contains(name, "<") || strings.Contains(name, ";") || name == "" {
		return "", false
	}
	if len(args) == 0 {
		return name, true
	}
	return name + "<" + strings.Join(args, ",") + ">", true
}
