// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
)

// This file is the part of Spring Boot's Binder that the configuration
// machinery and Bind use: binding a name to a String, a Boolean, an
// enum, a List/Set/array of String, a Map<String,String>, a
// MultiValueMap<String,String> and the two value objects of config data
// (ConfigDataProperties and its Activate).

type tkind int

const (
	tString tkind = iota
	tBool
	tEnum
	tList // List<String> or String[]
	tSet  // Set<String> (LinkedHashSet)
	tMap  // Map<String,String>
	tMultiMap
	tConfigData
	tActivate
)

type target struct {
	kind  tkind
	enum  []string // enum constants, for tEnum
	label string   // the Java type, for messages
}

func (t target) aggregate() bool {
	return t.kind == tList || t.kind == tSet || t.kind == tMap || t.kind == tMultiMap
}

var (
	targetString   = target{kind: tString, label: "java.lang.String"}
	targetBool     = target{kind: tBool, label: "java.lang.Boolean"}
	targetList     = target{kind: tList, label: "java.util.List<java.lang.String>"}
	targetSet      = target{kind: tSet, label: "java.util.Set<java.lang.String>"}
	targetMap      = target{kind: tMap, label: "java.util.Map<java.lang.String, java.lang.String>"}
	targetMultiMap = target{kind: tMultiMap, label: "org.springframework.util.MultiValueMap<java.lang.String, java.lang.String>"}
)

// orderedMulti is a LinkedMultiValueMap<String,String>.
type orderedMulti struct {
	keys []string
	vals map[string][]string
}

// configDataProps is ConfigDataProperties.
type configDataProps struct {
	imports  []string // as written, with any "optional:" prefix; empty ones dropped
	activate *activation
}

// activation is ConfigDataProperties.Activate.
type activation struct {
	onCloudPlatform string   // "" when not set
	onProfile       []string // nil when not set
}

// bindHandler is a BindHandler's onSuccess.
type bindHandler func(name *cpName, result any) error

// binder is a Binder: sources, a placeholders resolver and a default
// handler.
type binder struct {
	sources []*cps
	resolve func(pval) (pval, error) // PlaceholdersResolver; nil resolves nothing
	handler bindHandler
}

type bindContext struct {
	b       *binder
	handler bindHandler
	depth   int
	pushed  *cps
}

// BindError is a BindException: a property that could not be bound.
type BindError struct {
	Name  string
	Cause error
}

func (e *BindError) Error() string {
	return fmt.Sprintf("config: Failed to bind properties under '%s': %v", e.Name, e.Cause)
}

func (e *BindError) Unwrap() error { return e.Cause }

// bind is Binder.bind(name, target, handler); a nil result is unbound.
func (b *binder) bind(name *cpName, t target, handler bindHandler) (any, error) {
	if handler == nil {
		handler = b.handler
	}
	c := &bindContext{b: b, handler: handler}
	r, err := c.bind(name, t)
	if err != nil {
		var ue *UnsupportedError
		var be *BindError
		var ie *InactiveAccessError
		var pe *PlaceholderError
		if asErr(err, &ue) || asErr(err, &be) || asErr(err, &ie) || asErr(err, &pe) {
			return nil, err
		}
		return nil, &BindError{Name: name.String(), Cause: err}
	}
	return r, nil
}

func (c *bindContext) sources() []*cps {
	if c.pushed != nil {
		return []*cps{c.pushed}
	}
	return c.b.sources
}

func (c *bindContext) bind(name *cpName, t target) (any, error) {
	r, err := c.bindObject(name, t)
	if err != nil {
		return nil, err
	}
	if r != nil && c.handler != nil {
		if err := c.handler(name, r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// bindIn binds with only one source (AggregateElementBinder with a source).
func (c *bindContext) bindIn(name *cpName, t target, src *cps) (any, error) {
	prev := c.pushed
	if src != nil {
		c.pushed = src
	}
	defer func() { c.pushed = prev }()
	return c.bind(name, t)
}

func (c *bindContext) findProperty(name *cpName) (pval, bool) {
	if name.isEmpty() {
		return pval{}, false
	}
	for _, s := range c.sources() {
		if v, ok := s.property(name); ok {
			return v, true
		}
	}
	return pval{}, false
}

func (c *bindContext) containsNoDescendantOf(name *cpName) bool {
	for _, s := range c.sources() {
		if s.containsDescendantOf(name) != stateAbsent {
			return false
		}
	}
	return true
}

func (c *bindContext) anyDescendantPresent(name *cpName) bool {
	for _, s := range c.sources() {
		if s.containsDescendantOf(name) == statePresent {
			return true
		}
	}
	return false
}

func (c *bindContext) resolve(v pval) (pval, error) {
	if c.b.resolve == nil || v.typ != 0 || v.refused() {
		return v, nil
	}
	return c.b.resolve(v)
}

func (c *bindContext) bindObject(name *cpName, t target) (any, error) {
	prop, found := c.findProperty(name)
	if !found && c.depth != 0 && c.containsNoDescendantOf(name) {
		return nil, nil
	}
	if t.aggregate() {
		c.depth++
		defer func() { c.depth-- }()
		switch t.kind {
		case tMap:
			return c.bindMap(name)
		case tMultiMap:
			return c.bindMultiMap(name)
		}
		return c.bindIndexed(name, t)
	}
	if found {
		v, err := c.resolve(prop)
		if err != nil {
			return nil, err
		}
		r, err := convertScalar(v, t)
		if err == errNoConverter {
			// ConverterNotFoundException: a data object may still bind from
			// the names below, or take its defaults for an empty value.
			fallback := prop.isEmptyString()
			obj, err := c.bindDataObject(name, t, fallback)
			if err != nil || obj != nil {
				return obj, err
			}
			return nil, fmt.Errorf("No converter found capable of converting from type [java.lang.String] to type [%s]", t.label)
		}
		return r, err
	}
	return c.bindDataObject(name, t, false)
}

var errNoConverter = fmt.Errorf("no converter")

// convertScalar is the BindConverter for a single value.
func convertScalar(v pval, t target) (any, error) {
	text, err := v.use()
	if err != nil {
		return nil, err
	}
	switch t.kind {
	case tString:
		return text, nil
	case tBool:
		switch v.typ {
		case 0, 'T':
			s := strings.ToLower(javaTrim(text))
			switch s {
			case "":
				return nil, nil
			case "true", "on", "yes", "1":
				return true, nil
			case "false", "off", "no", "0":
				return false, nil
			}
			return nil, fmt.Errorf("Invalid boolean value '%s'", text)
		case 'B':
			return text == "true", nil
		}
		return nil, errNoConverter
	case tEnum:
		if v.typ != 0 && v.typ != 'T' && v.typ != 'B' {
			return nil, errNoConverter
		}
		return lenientEnum(text, t)
	}
	return nil, errNoConverter
}

// lenientEnum is LenientObjectToEnumConverterFactory: exact name, then
// letters and digits compared lower case, "true" also matching "on" and
// "false" "off". An empty value is no value.
func lenientEnum(text string, t target) (any, error) {
	value := javaTrim(text)
	if value == "" {
		return nil, nil
	}
	for _, e := range t.enum {
		if e == value {
			return e, nil
		}
	}
	canonical := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if javaLetterOrDigit(r) {
				b.WriteRune(javaLowerChar(r))
			}
		}
		return b.String()
	}
	name := canonical(value)
	var aliases []string
	switch name {
	case "true":
		aliases = []string{"on"}
	case "false":
		aliases = []string{"off"}
	}
	for _, e := range t.enum {
		c := canonical(e)
		if c == name {
			return e, nil
		}
		for _, a := range aliases {
			if a == c {
				return e, nil
			}
		}
	}
	return nil, fmt.Errorf("No enum constant %s.%s", t.label, value)
}

// bindIndexed is IndexedElementsBinder for a collection or array of
// String: the first source that has the name, as one value or as
// [0], [1], ... decides.
func (c *bindContext) bindIndexed(name *cpName, t target) (any, error) {
	var out []string
	supplied := false
	add := func(s string) {
		if t.kind == tSet {
			for _, o := range out {
				if o == s {
					return
				}
			}
		}
		out = append(out, s)
	}
	for _, src := range c.sources() {
		if v, ok := src.property(name); ok {
			supplied = true
			if !v.isEmptyString() {
				r, err := c.resolve(v)
				if err != nil {
					return nil, err
				}
				text, err := r.use()
				if err != nil {
					return nil, err
				}
				if r.typ == 0 || r.typ == 'T' || r.typ == 'Y' {
					for _, e := range delimitedList(text, ",") {
						add(javaTrim(e))
					}
				} else {
					add(text)
				}
			}
		} else {
			known := map[string]bool{}
			if src.iterable() {
				for _, n := range src.iter() {
					if name.isAncestorOf(n) {
						chopped := n.chop(name.size() + 1)
						if chopped.lastIndexed() {
							known[chopped.element(chopped.size()-1, formUniform)] = true
						}
					}
				}
			}
			for i := 0; ; i++ {
				item := name.appendIndex(i)
				v, err := c.bindIn(item, targetString, src)
				if err != nil {
					return nil, err
				}
				if v == nil {
					break
				}
				delete(known, item.element(item.size()-1, formUniform))
				supplied = true
				add(v.(string))
			}
			if len(known) > 0 {
				return nil, fmt.Errorf("The elements [%s] were left unbound", unboundNames(src, name, known))
			}
		}
		if supplied {
			if out == nil {
				out = []string{}
			}
			return out, nil
		}
	}
	return nil, nil
}

func unboundNames(src *cps, root *cpName, known map[string]bool) string {
	var names []string
	for _, n := range src.iter() {
		if root.isAncestorOf(n) {
			chopped := n.chop(root.size() + 1)
			if chopped.lastIndexed() && known[chopped.element(chopped.size()-1, formUniform)] {
				names = append(names, n.String())
			}
		}
	}
	return strings.Join(names, ",")
}

// bindMap is MapBinder for Map<String,String>.
func (c *bindContext) bindMap(name *cpName) (any, error) {
	if !name.isEmpty() && !c.anyDescendantPresent(name) {
		for _, src := range c.sources() {
			v, ok := src.property(name)
			if !ok {
				continue
			}
			r, err := c.resolve(v)
			if err != nil {
				return nil, err
			}
			if r.isEmptyString() {
				return map[string]string{}, nil
			}
			return nil, fmt.Errorf("No converter found capable of converting from type [java.lang.String] to type [%s]", targetMap.label)
		}
	}
	out := map[string]string{}
	for _, src := range c.sources() {
		if !src.iterable() {
			continue
		}
		for _, n := range src.iter() {
			if !name.isEmpty() && !name.isAncestorOf(n) {
				continue
			}
			key := keyName(name, n)
			if _, done := out[key]; done {
				continue
			}
			v, err := c.bindIn(n, targetString, nil)
			if err != nil {
				return nil, err
			}
			if v != nil {
				out[key] = v.(string)
			}
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// bindMultiMap is MapBinder for MultiValueMap<String,String> (the profile
// groups): each entry's name is cut at its first list index, and the
// whole list is bound from every source.
func (c *bindContext) bindMultiMap(name *cpName) (any, error) {
	if !name.isEmpty() && !c.anyDescendantPresent(name) {
		for _, src := range c.sources() {
			v, ok := src.property(name)
			if !ok {
				continue
			}
			r, err := c.resolve(v)
			if err != nil {
				return nil, err
			}
			if r.isEmptyString() {
				return &orderedMulti{vals: map[string][]string{}}, nil
			}
			return nil, fmt.Errorf("No converter found capable of converting from type [java.lang.String] to type [%s]", targetMultiMap.label)
		}
	}
	out := &orderedMulti{vals: map[string][]string{}}
	for _, src := range c.sources() {
		if !src.iterable() {
			continue
		}
		for _, n := range src.iter() {
			if !name.isEmpty() && !name.isAncestorOf(n) {
				continue
			}
			entry := n
			for i := name.size() + 1; i < n.size(); i++ {
				if n.elems[i].typ == typeNumericallyIndexed {
					entry = n.chop(i)
					break
				}
			}
			key := keyName(name, entry)
			if _, done := out.vals[key]; done {
				continue
			}
			v, err := c.bindIn(entry, targetList, nil)
			if err != nil {
				return nil, err
			}
			if v != nil {
				out.keys = append(out.keys, key)
				out.vals[key] = v.([]string)
			}
		}
	}
	if len(out.keys) == 0 {
		return nil, nil
	}
	return out, nil
}

// keyName is MapBinder's getKeyName: the elements after the root, in
// their original form, joined by dots.
func keyName(root, n *cpName) string {
	parts := make([]string, 0, n.size()-root.size())
	for i := root.size(); i < n.size(); i++ {
		parts = append(parts, n.element(i, formOriginal))
	}
	return strings.Join(parts, ".")
}

// bindDataObject is bindDataObject for the targets here: scalars are
// never data objects; ConfigDataProperties and Activate are value objects
// bound from their constructor parameters.
func (c *bindContext) bindDataObject(name *cpName, t target, fallback bool) (any, error) {
	switch t.kind {
	case tConfigData, tActivate:
	default:
		return nil, nil
	}
	c.depth++
	defer func() { c.depth-- }()
	bound := false
	switch t.kind {
	case tConfigData:
		p := &configDataProps{}
		imports, err := c.bind(mustAppend(name, "import"), targetList)
		if err != nil {
			return nil, err
		}
		if imports != nil {
			bound = true
			for _, s := range imports.([]string) {
				if isNotEmptyLocation(s) {
					p.imports = append(p.imports, s)
				}
			}
		}
		act, err := c.bind(mustAppend(name, "activate"), target{kind: tActivate, label: "org.springframework.boot.context.config.ConfigDataProperties$Activate"})
		if err != nil {
			return nil, err
		}
		if act != nil {
			bound = true
			p.activate = act.(*activation)
		}
		if bound || fallback {
			return p, nil
		}
	case tActivate:
		a := &activation{}
		platform, err := c.bind(mustAppend(name, "on-cloud-platform"), targetCloudPlatform)
		if err != nil {
			return nil, err
		}
		if platform != nil {
			bound = true
			a.onCloudPlatform = platform.(string)
		}
		profiles, err := c.bind(mustAppend(name, "on-profile"), targetList)
		if err != nil {
			return nil, err
		}
		if profiles != nil {
			bound = true
			a.onProfile = profiles.([]string)
		}
		if bound || fallback {
			return a, nil
		}
	}
	return nil, nil
}

func mustAppend(n *cpName, s string) *cpName {
	r, err := n.appendString(s)
	if err != nil {
		panic(err)
	}
	return r
}

// cloudPlatforms are the CloudPlatform constants.
var cloudPlatforms = []string{"NONE", "CLOUD_FOUNDRY", "HEROKU", "SAP", "NOMAD", "KUBERNETES", "AZURE_APP_SERVICE", "AWS_ECS"}

var targetCloudPlatform = target{kind: tEnum, enum: cloudPlatforms, label: "org.springframework.boot.cloud.CloudPlatform"}
