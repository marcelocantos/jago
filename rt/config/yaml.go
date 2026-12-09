// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// parseYAML reads a .yml or .yaml file as Boot does: SnakeYAML's YAML
// 1.1 scalar rules, every document flattened to dotted names and
// [index]es, documents with no content dropped.
func parseYAML(data []byte) ([]*document, error) {
	// SnakeYAML reads every document with its YAML 1.1 rules whatever
	// version a directive names; yaml.v3 refuses the other versions.
	data = yamlVersionDirective.ReplaceAll(data, nil)
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var docs []*document
	for {
		var n yaml.Node
		err := dec.Decode(&n)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("config: reading YAML: %w", err)
		}
		root := &n
		if root.Kind == yaml.DocumentNode {
			if len(root.Content) == 0 {
				continue
			}
			root = root.Content[0]
		}
		if d := nestingDepth(root); d > yamlMaxNesting {
			return nil, fmt.Errorf("config: YAMLException: Nesting Depth exceeded max %d", yamlMaxNesting)
		}
		d := newDocument()
		root = resolveAlias(root)
		if root.Kind == yaml.ScalarNode && root.Style == 0 && yamlNull.MatchString(root.Value) {
			continue // an empty or comment-only document
		}
		if err := checkCollectionTag(root); err != nil {
			return nil, err
		}
		if root.Kind == yaml.MappingNode {
			if err := flattenMapping(d, root, ""); err != nil {
				return nil, err
			}
		} else {
			// Boot wraps a document that is not a map under "document".
			if err := flattenValue(d, "document", root); err != nil {
				return nil, err
			}
		}
		if len(d.keys) > 0 {
			docs = append(docs, d)
		}
	}
	return docs, nil
}

// yamlMaxNesting is SnakeYAML's default limit on nested collections.
const yamlMaxNesting = 50

var yamlVersionDirective = regexp.MustCompile(`(?m)^%YAML[ \t]+[0-9]+\.[0-9]+[ \t]*(?:#.*)?\r?\n`)

// nestingDepth is the depth of nested collections below n, counted on the
// document as written (an alias is not followed).
func nestingDepth(n *yaml.Node) int {
	deepest := 0
	for _, c := range n.Content {
		if d := nestingDepth(c); d > deepest {
			deepest = d
		}
	}
	if n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode {
		return deepest + 1
	}
	return deepest
}

// checkCollectionTag refuses a tag on a mapping or sequence other than
// the plain !!map and !!seq: Boot's loader builds sets, ordered maps and
// custom types from them, which this package does not.
func checkCollectionTag(n *yaml.Node) error {
	if (n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode) && n.Style&yaml.TaggedStyle != 0 && n.Tag != "!!map" && n.Tag != "!!seq" {
		return unsupported("YAML tags", "the tag "+n.Tag+" on a collection")
	}
	return nil
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

type pair struct{ key, value *yaml.Node }

// mappingPairs lists the key/value pairs of a mapping with merge keys
// ("<<") applied: explicit keys win over merged ones.
func mappingPairs(m *yaml.Node) ([]pair, error) {
	var explicit, merged []pair
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := resolveAlias(m.Content[i]), m.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
			v = resolveAlias(v)
			if err := checkCollectionTag(v); err != nil {
				return nil, err
			}
			switch v.Kind {
			case yaml.MappingNode:
				p, err := mappingPairs(v)
				if err != nil {
					return nil, err
				}
				merged = append(merged, p...)
			case yaml.SequenceNode:
				for _, item := range v.Content {
					item = resolveAlias(item)
					if err := checkCollectionTag(item); err != nil {
						return nil, err
					}
					if item.Kind != yaml.MappingNode {
						return nil, fmt.Errorf("config: YAML merge key needs a mapping")
					}
					p, err := mappingPairs(item)
					if err != nil {
						return nil, err
					}
					merged = append(merged, p...)
				}
			default:
				return nil, fmt.Errorf("config: YAML merge key needs a mapping")
			}
			continue
		}
		explicit = append(explicit, pair{k, v})
	}
	seen := map[string]bool{}
	out := make([]pair, 0, len(explicit)+len(merged))
	for _, p := range explicit {
		name, err := keyName(p.key)
		if err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, fmt.Errorf("config: duplicate key %q in a YAML mapping (DuplicateKeyException)", name)
		}
		seen[name] = true
		out = append(out, p)
	}
	for _, p := range merged {
		name, err := keyName(p.key)
		if err != nil {
			return nil, err
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, p)
		}
	}
	return out, nil
}

// keyName is how Boot names a map key: strings as they are, any other
// scalar in brackets.
func keyName(k *yaml.Node) (string, error) {
	if k.Kind != yaml.ScalarNode {
		return "", unsupported("YAML mapping keys", "a collection used as a mapping key")
	}
	s, isString, err := scalarString(k)
	if err != nil {
		return "", err
	}
	if isString {
		return s, nil
	}
	if k.Style&(yaml.TaggedStyle|yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) == 0 && yamlNull.MatchString(k.Value) {
		s = "null"
	}
	return "[" + s + "]", nil
}

func flattenMapping(d *document, m *yaml.Node, path string) error {
	pairs, err := mappingPairs(m)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		key, err := keyName(p.key)
		if err != nil {
			return err
		}
		switch {
		case path == "":
		case strings.HasPrefix(key, "["):
			key = path + key
		default:
			key = path + "." + key
		}
		if err := flattenValue(d, key, p.value); err != nil {
			return err
		}
	}
	return nil
}

func flattenValue(d *document, key string, v *yaml.Node) error {
	v = resolveAlias(v)
	if err := checkCollectionTag(v); err != nil {
		return err
	}
	switch v.Kind {
	case yaml.MappingNode:
		if len(v.Content) == 0 {
			d.put(key, "")
			return nil
		}
		pairs, err := mappingPairs(v)
		if err != nil {
			return err
		}
		if len(pairs) == 0 {
			d.put(key, "")
			return nil
		}
		return flattenMapping(d, v, key)
	case yaml.SequenceNode:
		if len(v.Content) == 0 {
			d.put(key, "")
			return nil
		}
		for i, item := range v.Content {
			if err := flattenValue(d, key+"["+strconv.Itoa(i)+"]", item); err != nil {
				return err
			}
		}
		return nil
	case yaml.ScalarNode:
		s, _, err := scalarString(v)
		if err != nil {
			return err
		}
		d.put(key, s)
		return nil
	}
	return fmt.Errorf("config: unsupported YAML node")
}

// The implicit scalar patterns of SnakeYAML (YAML 1.1), with the
// underscore rules its constructors apply: digits may be separated by
// underscores but a number needs a digit, and a float needs a "." or an
// exponent.
var (
	yamlBool = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	yamlInt  = regexp.MustCompile(`^(?:[-+]?0b_*[01][01_]*|[-+]?0_*[0-7][0-7_]*|[-+]?(?:0|[1-9][0-9_]*)|[-+]?0x_*[0-9a-fA-F][0-9a-fA-F_]*|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	yamlFlt  = regexp.MustCompile(`^(?:[-+]?[0-9][0-9_]*\.[0-9_]*(?:[eE][-+]?[0-9]+)?|[-+]?[0-9][0-9_]*[eE][-+]?[0-9]+|[-+]?\.[0-9_]+(?:[eE][-+]?[0-9]+)?|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	yamlNull = regexp.MustCompile(`^(?:~|null|Null|NULL)?$`)
)

// scalarString converts a YAML scalar to the string Environment.getProperty
// returns for it. isString reports whether the scalar is a string
// rather than a number, boolean or null (it matters for keys).
func scalarString(n *yaml.Node) (s string, isString bool, err error) {
	if n.Style&yaml.TaggedStyle != 0 {
		switch n.Tag {
		case "!!str":
			return n.Value, true, nil
		case "!!binary":
			raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(n.Value), ""))
			if err != nil {
				return "", false, fmt.Errorf("config: bad !!binary value: %w", err)
			}
			parts := make([]string, len(raw))
			for i, b := range raw {
				parts[i] = strconv.Itoa(int(int8(b)))
			}
			// Boot hands the property over as a byte[]; its text is the numbers.
			return strings.Join(parts, ","), false, nil
		case "!!int", "!!float", "!!bool", "!!null":
			return scalarResolved(n.Value, n.Tag)
		}
		return "", false, unsupported("YAML tags", "the tag "+n.Tag)
	}
	if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return n.Value, true, nil
	}
	return scalarResolved(n.Value, "")
}

// scalarResolved applies SnakeYAML's implicit resolution to a plain
// scalar (or the explicit tag: "!!int" and so on).
func scalarResolved(v, tag string) (string, bool, error) {
	switch {
	case tag == "!!null" || (tag == "" && yamlNull.MatchString(v)):
		return "", false, nil
	case tag == "!!bool" || (tag == "" && yamlBool.MatchString(v)):
		if !yamlBool.MatchString(v) {
			return "", false, fmt.Errorf("config: %q is not a YAML boolean", v)
		}
		switch v[0] {
		case 't', 'T', 'y', 'Y':
			return "true", false, nil
		case 'o', 'O':
			if len(v) > 1 && (v[1] == 'n' || v[1] == 'N') {
				return "true", false, nil
			}
		}
		return "false", false, nil
	case tag == "!!int" || (tag == "" && yamlInt.MatchString(v)):
		if !yamlInt.MatchString(v) {
			return "", false, fmt.Errorf("config: %q is not a YAML integer", v)
		}
		return yamlIntString(v), false, nil
	case tag == "!!float" || (tag == "" && yamlFlt.MatchString(v)):
		if !yamlFlt.MatchString(v) && !yamlInt.MatchString(v) {
			return "", false, fmt.Errorf("config: %q is not a YAML float", v)
		}
		f, err := yamlFloat(v)
		if err != nil {
			return "", false, err
		}
		return javaDouble(f), false, nil
	}
	// Timestamps, "=" and everything else stay text.
	return v, true, nil
}

func yamlIntString(v string) string {
	v = strings.ReplaceAll(v, "_", "")
	sign := ""
	if v[0] == '-' || v[0] == '+' {
		if v[0] == '-' {
			sign = "-"
		}
		v = v[1:]
	}
	n := new(big.Int)
	switch {
	case strings.HasPrefix(v, "0b"):
		n.SetString(v[2:], 2)
	case strings.HasPrefix(v, "0x"):
		n.SetString(v[2:], 16)
	case strings.Contains(v, ":"):
		for _, part := range strings.Split(v, ":") {
			p, _ := new(big.Int).SetString(part, 10)
			n.Mul(n, big.NewInt(60)).Add(n, p)
		}
	case len(v) > 1 && v[0] == '0':
		n.SetString(v[1:], 8)
	default:
		n.SetString(v, 10)
	}
	if sign == "-" {
		n.Neg(n)
	}
	return n.String()
}

func yamlFloat(v string) (float64, error) {
	v = strings.ReplaceAll(v, "_", "")
	sign := 1.0
	if v[0] == '-' || v[0] == '+' {
		if v[0] == '-' {
			sign = -1
		}
		v = v[1:]
	}
	switch strings.ToLower(v) {
	case ".inf":
		return sign * math.Inf(1), nil
	case ".nan":
		return math.NaN(), nil
	}
	if strings.Contains(v, ":") {
		parts := strings.Split(v, ":")
		total := 0.0
		for i, p := range parts {
			f, err := strconv.ParseFloat(p, 64)
			if err != nil {
				return 0, err
			}
			if i == 0 {
				total = f
			} else {
				total = total*60 + f
			}
		}
		return sign * total, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, err
	}
	return sign * f, nil
}

// javaDouble formats f as Java's Double.toString does.
func javaDouble(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	// Shortest digits that round-trip, as Java 19 and later print them.
	e := strconv.FormatFloat(math.Abs(f), 'e', -1, 64)
	if !strings.Contains(e, ".") {
		// One shortest digit: Java picks the closest two-digit decimal
		// (4.9E-324, not 5.0E-324), which is the same digit when it ends in 0.
		e = strconv.FormatFloat(math.Abs(f), 'e', 1, 64)
	}
	mant, expStr, _ := strings.Cut(e, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	if len(digits) == 2 && digits[1] == '0' {
		digits = digits[:1]
	}
	sign := ""
	if f < 0 {
		sign = "-"
	}
	abs := math.Abs(f)
	if abs >= 1e-3 && abs < 1e7 {
		switch {
		case exp >= 0:
			intLen := exp + 1
			for len(digits) < intLen {
				digits += "0"
			}
			frac := digits[intLen:]
			if frac == "" {
				frac = "0"
			}
			return sign + digits[:intLen] + "." + frac
		default:
			return sign + "0." + strings.Repeat("0", -exp-1) + digits
		}
	}
	frac := digits[1:]
	if frac == "" {
		frac = "0"
	}
	return sign + digits[:1] + "." + frac + "E" + strconv.Itoa(exp)
}
