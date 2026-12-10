// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/base64"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// This file is what Boot does with a composed YAML document: SnakeYAML's
// SafeConstructor as Boot's OriginTrackingConstructor overrides it (values
// wrapped in OriginTrackedValue, keys not), merge keys and duplicate keys
// with SnakeYAML's rules, then YamlProcessor's asMap and flattening.
//
// The construction is modelled on Java objects because Boot's answers
// depend on Java equality: a key read from a merged mapping that was not
// itself constructed before is an OriginTrackedValue and does not equal
// the plain String key of the same text, so the merged value can win.

// Tags as SnakeYAML resolves them.
const (
	tagPrefix    = "tag:yaml.org,2002:"
	tagNull      = tagPrefix + "null"
	tagBool      = tagPrefix + "bool"
	tagInt       = tagPrefix + "int"
	tagFloat     = tagPrefix + "float"
	tagStr       = tagPrefix + "str"
	tagBinary    = tagPrefix + "binary"
	tagTimestamp = tagPrefix + "timestamp"
	tagSeq       = tagPrefix + "seq"
	tagMap       = tagPrefix + "map"
	tagSet       = tagPrefix + "set"
	tagOmap      = tagPrefix + "omap"
	tagPairs     = tagPrefix + "pairs"
	tagMerge     = tagPrefix + "merge"
	tagValue     = tagPrefix + "value"
)

type ynodeKind int

const (
	yScalar ynodeKind = iota
	ySequence
	yMapping
)

// ynode is a composed SnakeYAML node. An alias is the same *ynode as its
// anchor, so a recursive structure is a cycle.
type ynode struct {
	kind   ynodeKind
	tag    string
	value  string
	style  byte
	items  []*ynode
	pairs  []ypair
	merged bool
	line   int
}

type ypair struct{ key, value *ynode }

// jobj is a Java object as the constructor builds it.
type jobj struct {
	// kind: 's' String, 'i' Integer, 'l' Long, 'g' BigInteger, 'd' Double,
	// 'b' Boolean, 'z' null, 'y' byte[], 'L' List, 'M' Map.
	kind    byte
	text    string // toString of a scalar
	tracked bool   // wrapped in an OriginTrackedValue
	list    []*jobj
	m       *jmap
}

// jmap is a LinkedHashMap keyed by Java equality.
type jmap struct {
	keys  []*jobj
	vals  []*jobj
	index map[string]int
}

// identity is the key's Java equality as a string.
func (a *jobj) identity() string {
	t := "r"
	if a.tracked {
		t = "t"
	}
	return t + string(a.kind) + a.text
}

func (a *jobj) equals(b *jobj) bool { return a.identity() == b.identity() }

func (m *jmap) put(k, v *jobj) {
	if m.index == nil {
		m.index = map[string]int{}
	}
	id := k.identity()
	if i, ok := m.index[id]; ok {
		m.vals[i] = v
		return
	}
	m.index[id] = len(m.keys)
	m.keys = append(m.keys, k)
	m.vals = append(m.vals, v)
}

// pairList is a MappingNode's value list: an ArrayList whose iterators
// fail on concurrent modification, as SnakeYAML's merge relies on.
type pairList struct {
	items    []ypair
	modCount int
	// keyNode marks keys Boot replaced with a KeyScalarNode: a key that is
	// constructed raw (not tracked) and not cached.
	keyNode []bool
}

// constructor is one document's SafeConstructor state.
type constructor struct {
	constructed map[*ynode]*jobj
	lists       map[*ynode]*pairList
	building    map[*ynode]bool
}

func newConstructor() *constructor {
	return &constructor{constructed: map[*ynode]*jobj{}, lists: map[*ynode]*pairList{}, building: map[*ynode]bool{}}
}

func (c *constructor) pairsOf(n *ynode) *pairList {
	if l, ok := c.lists[n]; ok {
		return l
	}
	l := &pairList{items: append([]ypair(nil), n.pairs...), keyNode: make([]bool, len(n.pairs))}
	c.lists[n] = l
	return l
}

func constructError(n *ynode, format string, args ...any) error {
	return fmt.Errorf("config: YAML (line %d): %s", n.line+1, fmt.Sprintf(format, args...))
}

// object is OriginTrackingConstructor.constructObject for a node that is
// not a replaced key.
func (c *constructor) object(n *ynode) (*jobj, error) {
	if o, ok := c.constructed[n]; ok {
		return o, nil
	}
	if c.building[n] && n.kind == yScalar {
		return nil, constructError(n, "found unconstructable recursive node")
	}
	switch n.kind {
	case yScalar:
		o, err := c.scalar(n)
		if err != nil {
			return nil, err
		}
		if o.kind == 'z' {
			// constructTrackedObject: a null value is tracked as "".
			o = &jobj{kind: 's'}
		}
		o.tracked = true
		c.constructed[n] = o
		return o, nil
	case ySequence:
		if len(n.items) == 0 {
			o := &jobj{kind: 's', text: "", tracked: true}
			c.constructed[n] = o
			return o, nil
		}
		switch n.tag {
		case tagSeq:
		case tagOmap, tagPairs:
			return nil, unsupported("YAML tags", "the tag "+n.tag+" on a sequence")
		default:
			return nil, constructError(n, "could not construct a %s from a sequence", n.tag)
		}
		o := &jobj{kind: 'L'}
		c.constructed[n] = o
		c.building[n] = true
		for _, it := range n.items {
			v, err := c.object(it)
			if err != nil {
				return nil, err
			}
			o.list = append(o.list, v)
		}
		delete(c.building, n)
		return o, nil
	}
	switch n.tag {
	case tagMap:
	case tagSet:
		return nil, unsupported("YAML tags", "the tag "+n.tag+" on a mapping")
	default:
		return nil, constructError(n, "could not construct a %s from a mapping", n.tag)
	}
	l := c.pairsOf(n)
	// replaceMappingNodeKeys: scalar keys become KeyScalarNodes.
	l.keyNode = make([]bool, len(l.items))
	for i, p := range l.items {
		l.keyNode[i] = p.key.kind == yScalar
	}
	l.modCount++
	o := &jobj{kind: 'M', m: &jmap{}}
	c.constructed[n] = o
	c.building[n] = true
	if err := c.flattenMapping(n); err != nil {
		return nil, err
	}
	l = c.pairsOf(n)
	for i, p := range l.items {
		k, err := c.key(p.key, l.keyNode[i])
		if err != nil {
			return nil, err
		}
		v, err := c.object(p.value)
		if err != nil {
			return nil, err
		}
		o.m.put(k, v)
	}
	delete(c.building, n)
	return o, nil
}

// key constructs a mapping key: raw when Boot replaced it with a
// KeyScalarNode, otherwise as any node (tracked, cached).
func (c *constructor) key(n *ynode, raw bool) (*jobj, error) {
	if n.kind != yScalar {
		return nil, unsupported("YAML mapping keys", "a collection used as a mapping key")
	}
	if !raw {
		o, err := c.object(n)
		if err != nil {
			return nil, err
		}
		if o.kind == 'y' {
			return nil, unsupported("YAML mapping keys", "a !!binary key (Boot names it by the array's identity hash)")
		}
		return o, nil
	}
	o, err := c.scalar(n)
	if err != nil {
		return nil, err
	}
	if o.kind == 'y' {
		return nil, unsupported("YAML mapping keys", "a !!binary key (Boot names it by the array's identity hash)")
	}
	return o, nil
}

// flattenMapping is SafeConstructor.flattenMapping: duplicate keys are an
// error; merge keys are applied.
func (c *constructor) flattenMapping(n *ynode) error {
	l := c.pairsOf(n)
	seen := map[string]bool{}
	for i, p := range l.items {
		if p.key.tag == tagMerge {
			continue
		}
		k, err := c.key(p.key, l.keyNode[i])
		if err != nil {
			return err
		}
		if seen[k.identity()] {
			return constructError(n, "found duplicate key %s", k.text)
		}
		seen[k.identity()] = true
	}
	if !n.merged {
		return nil
	}
	values := &mergeValues{}
	if err := c.mergeNode(n, true, values); err != nil {
		return err
	}
	c.lists[n] = &pairList{items: values.items, keyNode: values.keyNode}
	return nil
}

type mergeValues struct {
	items   []ypair
	keyNode []bool
	index   map[string]int
}

// mergeNode is SafeConstructor.mergeNode, including its iterator over a
// list that a nested merge of the same mapping changes.
func (c *constructor) mergeNode(n *ynode, preferred bool, values *mergeValues) error {
	l := c.pairsOf(n)
	cursor, expected := 0, l.modCount
	for cursor != len(l.items) {
		if l.modCount != expected {
			return constructError(n, "ConcurrentModificationException while merging")
		}
		p := l.items[cursor]
		keyNode := l.keyNode[cursor]
		cursor++
		if p.key.tag == tagMerge {
			// iter.remove()
			l.items = append(l.items[:cursor-1:cursor-1], l.items[cursor:]...)
			l.keyNode = append(l.keyNode[:cursor-1:cursor-1], l.keyNode[cursor:]...)
			cursor--
			l.modCount++
			expected = l.modCount
			switch p.value.kind {
			case yMapping:
				if err := c.mergeNode(p.value, false, values); err != nil {
					return err
				}
			case ySequence:
				for _, sub := range p.value.items {
					if sub.kind != yMapping {
						return constructError(n, "expected a mapping for merging")
					}
					if err := c.mergeNode(sub, false, values); err != nil {
						return err
					}
				}
			default:
				return constructError(n, "expected a mapping or list of mappings for merging")
			}
			continue
		}
		k, err := c.key(p.key, keyNode)
		if err != nil {
			return err
		}
		if values.index == nil {
			values.index = map[string]int{}
		}
		idx, found := values.index[k.identity()]
		switch {
		case !found:
			values.index[k.identity()] = len(values.items)
			values.items = append(values.items, p)
			values.keyNode = append(values.keyNode, keyNode)
		case preferred:
			values.items[idx] = p
			values.keyNode[idx] = keyNode
		}
	}
	return nil
}

// scalar constructs a scalar by its tag, untracked.
func (c *constructor) scalar(n *ynode) (*jobj, error) {
	v := n.value
	switch n.tag {
	case tagNull:
		return &jobj{kind: 'z'}, nil
	case tagStr, tagValue:
		return &jobj{kind: 's', text: v}, nil
	case tagBool:
		switch strings.ToLower(v) {
		case "yes", "true", "on":
			return &jobj{kind: 'b', text: "true"}, nil
		case "no", "false", "off":
			return &jobj{kind: 'b', text: "false"}, nil
		}
		return &jobj{kind: 'z'}, nil
	case tagInt:
		return constructInt(n)
	case tagFloat:
		return constructFloat(n)
	case tagBinary:
		b, err := javaBase64(v)
		if err != nil {
			return nil, constructError(n, "%v", err)
		}
		parts := make([]string, len(b))
		for i, x := range b {
			parts[i] = strconv.Itoa(int(int8(x)))
		}
		return &jobj{kind: 'y', text: strings.Join(parts, ",")}, nil
	case tagTimestamp:
		return nil, unsupported("YAML tags", "the tag !!timestamp (Boot's java.util.Date prints in the JVM's time zone)")
	case tagSeq, tagMap, tagSet, tagOmap, tagPairs:
		return nil, constructError(n, "could not construct a %s from a scalar", n.tag)
	}
	return nil, constructError(n, "could not determine a constructor for the tag %s", n.tag)
}

// javaBase64 is Base64.getDecoder().decode after white space is removed:
// padding may be left out, but must be right when present.
func javaBase64(v string) ([]byte, error) {
	s := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\v', '\f', '\r':
			return -1
		}
		return r
	}, v)
	body := strings.TrimRight(s, "=")
	pad := len(s) - len(body)
	if pad > 2 || (pad > 0 && len(s)%4 != 0) || len(body)%4 == 1 {
		return nil, fmt.Errorf("IllegalArgumentException: bad Base64 input")
	}
	return base64.RawStdEncoding.DecodeString(body)
}

var (
	intMaxLen  = map[int]int{2: 31, 8: 11, 10: 10, 16: 8}
	longMaxLen = map[int]int{2: 63, 8: 21, 10: 19, 16: 16}
)

// constructInt is ConstructYamlInt.
func constructInt(n *ynode) (*jobj, error) {
	value := strings.ReplaceAll(n.value, "_", "")
	if value == "" {
		return nil, constructError(n, "found empty value while constructing an int")
	}
	sign := 1
	switch value[0] {
	case '-':
		sign = -1
		value = value[1:]
	case '+':
		value = value[1:]
	}
	base := 10
	switch {
	case value == "0":
		return &jobj{kind: 'i', text: "0"}, nil
	case strings.HasPrefix(value, "0b"):
		value, base = value[2:], 2
	case strings.HasPrefix(value, "0x"):
		value, base = value[2:], 16
	case strings.HasPrefix(value, "0"):
		value, base = value[1:], 8
	case strings.Contains(value, ":"):
		digits := strings.Split(value, ":")
		for len(digits) > 0 && digits[len(digits)-1] == "" {
			digits = digits[:len(digits)-1]
		}
		var bes, val int32 = 1, 0
		for i := len(digits) - 1; i >= 0; i-- {
			d, ok := javaParseInteger(digits[i], 10, 64)
			if !ok {
				return nil, constructError(n, "NumberFormatException: %s", digits[i])
			}
			val = int32(int64(val) + d.Int64()*int64(bes))
			bes *= 60
		}
		value = strconv.Itoa(int(val))
	}
	return createNumber(n, sign, value, base)
}

// createNumber is SafeConstructor.createNumber: Integer if it fits, then
// Long, then BigInteger.
func createNumber(n *ynode, sign int, number string, radix int) (*jobj, error) {
	length := len([]rune(number))
	if sign < 0 {
		number = "-" + number
	}
	tryInt := length <= intMaxLen[radix]
	tryLong := length <= longMaxLen[radix]
	if tryInt {
		if v, ok := javaParseInteger(number, radix, 32); ok {
			return &jobj{kind: 'i', text: v.String()}, nil
		}
	}
	if tryInt || tryLong {
		if v, ok := javaParseInteger(number, radix, 64); ok {
			return &jobj{kind: 'l', text: v.String()}, nil
		}
	}
	if v, ok := javaParseInteger(number, radix, 0); ok {
		return &jobj{kind: 'g', text: v.String()}, nil
	}
	return nil, constructError(n, "NumberFormatException: For input string: %q", number)
}

// constructFloat is ConstructYamlFloat.
func constructFloat(n *ynode) (*jobj, error) {
	value := strings.ReplaceAll(n.value, "_", "")
	if value == "" {
		return nil, constructError(n, "found empty value while constructing a float")
	}
	sign := 1.0
	switch value[0] {
	case '-':
		sign = -1
		value = value[1:]
	case '+':
		value = value[1:]
	}
	var f float64
	switch lower := strings.ToLower(value); {
	case lower == ".inf":
		f = math.Inf(int(sign))
	case lower == ".nan":
		f = math.NaN()
	case strings.Contains(value, ":"):
		digits := strings.Split(value, ":")
		for len(digits) > 0 && digits[len(digits)-1] == "" {
			digits = digits[:len(digits)-1]
		}
		var bes int32 = 1
		val := 0.0
		for i := len(digits) - 1; i >= 0; i-- {
			d, err := javaParseDouble(digits[i])
			if err != nil {
				return nil, constructError(n, "%v", err)
			}
			val += d * float64(bes)
			bes *= 60
		}
		f = sign * val
	default:
		d, err := javaParseDouble(value)
		if err != nil {
			return nil, constructError(n, "%v", err)
		}
		f = d * sign
	}
	return &jobj{kind: 'd', text: javaDouble(f)}, nil
}

// maxFlattened bounds the properties one document may produce: aliases
// can make a document exponentially large (Boot runs out of memory).
const maxFlattened = 1 << 20

// yamlDocuments turns composed documents into Boot's flattened maps.
// OriginTrackingConstructor.getData drops a document whose value is an
// empty string (an empty document, "", ~ or an empty sequence); any other
// document is a map, a scalar or a sequence being wrapped as "document".
func yamlDocuments(roots []*ynode) ([]*document, error) {
	var docs []*document
	for _, root := range roots {
		c := newConstructor()
		o, err := c.object(root)
		if err != nil {
			return nil, err
		}
		if o.kind == 'z' || (o.kind == 's' && o.text == "") {
			continue
		}
		m := o.m
		if o.kind != 'M' {
			m = &jmap{keys: []*jobj{{kind: 's', text: "document"}}, vals: []*jobj{o}}
		}
		f := &flattener{d: newDocument(), active: map[*jmap]bool{}, activeList: map[*jobj]bool{}}
		sm, err := f.asMap(m)
		if err != nil {
			return nil, err
		}
		if err := f.flatten(sm, "", false); err != nil {
			return nil, err
		}
		docs = append(docs, f.d)
	}
	return docs, nil
}

// smap is YamlProcessor.asMap's result: a LinkedHashMap<String,Object>
// whose values are jobj, or *smap for a nested map.
type smap struct {
	keys  []string
	vals  []any
	index map[string]int
}

func (m *smap) put(k string, v any) {
	if m.index == nil {
		m.index = map[string]int{}
	}
	if i, ok := m.index[k]; ok {
		m.vals[i] = v
		return
	}
	m.index[k] = len(m.keys)
	m.keys = append(m.keys, k)
	m.vals = append(m.vals, v)
}

type flattener struct {
	d          *document
	active     map[*jmap]bool
	activeList map[*jobj]bool
	work       int // entries visited; aliases can make it exponential
}

func (f *flattener) step() error {
	f.work++
	if f.work > maxFlattened {
		return errorf("YAML: a document expands to more than %d entries (aliases expanding exponentially)", maxFlattened)
	}
	return nil
}

func errRecursive() error {
	return errorf("YAML: a recursive structure cannot be flattened (Boot: java.lang.StackOverflowError)")
}

// asMap is YamlProcessor.asMap: nested maps converted, keys named.
func (f *flattener) asMap(m *jmap) (*smap, error) {
	if f.active[m] {
		return nil, errRecursive()
	}
	f.active[m] = true
	defer delete(f.active, m)
	out := &smap{}
	for i, k := range m.keys {
		if err := f.step(); err != nil {
			return nil, err
		}
		var v any = m.vals[i]
		if m.vals[i].kind == 'M' {
			sub, err := f.asMap(m.vals[i].m)
			if err != nil {
				return nil, err
			}
			v = sub
		}
		if k.kind == 's' {
			out.put(k.text, v)
		} else {
			out.put("["+javaKeyText(k)+"]", v)
		}
	}
	return out, nil
}

func javaKeyText(k *jobj) string {
	if k.kind == 'z' {
		return "null"
	}
	return k.text
}

// flatten is YamlProcessor.buildFlattenedMap with includeEmpty and "" as
// the empty value. raw is true for a map reached through a collection,
// which asMap did not convert: its keys must be Strings.
func (f *flattener) flatten(m *smap, path string, hasPath bool) error {
	if len(m.keys) == 0 && hasPath {
		return f.put(path, str(""))
	}
	for i, key := range m.keys {
		if err := f.step(); err != nil {
			return err
		}
		if hasText(path) {
			if strings.HasPrefix(key, "[") {
				key = path + key
			} else {
				key = path + "." + key
			}
		}
		if err := f.value(key, m.vals[i]); err != nil {
			return err
		}
	}
	return nil
}

func (f *flattener) value(key string, v any) error {
	switch x := v.(type) {
	case *smap:
		return f.flatten(x, key, true)
	case *jobj:
		switch x.kind {
		case 'M':
			// A map inside a collection: asMap never named its keys, and
			// buildFlattenedMap casts each to String.
			if f.active[x.m] {
				return errRecursive()
			}
			f.active[x.m] = true
			defer delete(f.active, x.m)
			raw := &smap{}
			for i, k := range x.m.keys {
				if k.kind != 's' || k.tracked {
					return errorf("YAML: ClassCastException: a %s key in a mapping inside a sequence cannot be cast to java.lang.String", javaClass(k))
				}
				var val any = x.m.vals[i]
				raw.put(k.text, val)
			}
			return f.flatten(raw, key, true)
		case 'L':
			if f.activeList[x] {
				return errRecursive()
			}
			f.activeList[x] = true
			defer delete(f.activeList, x)
			for i, it := range x.list {
				single := &smap{keys: []string{"[" + strconv.Itoa(i) + "]"}, vals: []any{it}}
				if err := f.flatten(single, key, true); err != nil {
					return err
				}
			}
			return nil
		}
		return f.put(key, x.pval())
	}
	return nil
}

func javaClass(k *jobj) string {
	if k.tracked {
		return "OriginTrackedValue"
	}
	switch k.kind {
	case 'i':
		return "java.lang.Integer"
	case 'l':
		return "java.lang.Long"
	case 'g':
		return "java.math.BigInteger"
	case 'd':
		return "java.lang.Double"
	case 'b':
		return "java.lang.Boolean"
	}
	return "null"
}

func (f *flattener) put(k string, v pval) error {
	if len(f.d.keys) >= maxFlattened {
		return errorf("YAML: a document flattens to more than %d properties (aliases expanding exponentially)", maxFlattened)
	}
	f.d.put(k, v)
	return nil
}

// pval is the property value of a constructed scalar.
func (o *jobj) pval() pval {
	switch o.kind {
	case 's':
		return str(o.text)
	case 'z':
		return str("")
	case 'b':
		return pval{s: o.text, typ: 'B'}
	case 'y':
		return pval{s: o.text, typ: 'Y'}
	}
	return pval{s: o.text, typ: 'N'}
}
