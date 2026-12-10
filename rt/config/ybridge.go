// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// TEMPORARY: composes YAML with yaml.v3 until the SnakeYAML port lands.

var (
	reBool  = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	reFloat = regexp.MustCompile(`^([-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+]?[0-9]+)?|[-+]?(?:[0-9][0-9_]*)(?:[eE][-+]?[0-9]+)|[-+]?\.[0-9_]+(?:[eE][-+]?[0-9]+)?|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	reInt   = regexp.MustCompile(`^(?:[-+]?0b_*[0-1][0-1_]*|[-+]?0_*[0-7][0-7_]*|[-+]?(?:0|[1-9][0-9_]*)|[-+]?0x_*[0-9a-fA-F][0-9a-fA-F_]*|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	reNull  = regexp.MustCompile(`^(?:~|null|Null|NULL| )$`)
)

func resolveImplicit(v string) string {
	first := byte(0)
	if v != "" {
		first = v[0]
	}
	type rt struct {
		tag   string
		re    *regexp.Regexp
		first string
		limit int
	}
	list := []rt{
		{tagBool, reBool, "yYnNtTfFoO", 10},
		{tagInt, reInt, "-+0123456789", 1024},
		{tagFloat, reFloat, "-+0123456789.", 1024},
		{tagMerge, regexp.MustCompile(`^(?:<<)$`), "<", 10},
		{tagNull, reNull, "~nN\x00", 10},
		{tagValue, regexp.MustCompile(`^(?:=)$`), "=", 10},
	}
	if v == "" {
		return tagNull
	}
	for _, r := range list {
		if strings.IndexByte(r.first, first) >= 0 && len(v) <= r.limit && r.re.MatchString(v) {
			return r.tag
		}
	}
	return tagStr
}

func parseYAML(data []byte) ([]*document, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var roots []*ynode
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
				roots = append(roots, &ynode{kind: yScalar, tag: tagNull})
				continue
			}
			root = root.Content[0]
		}
		conv := map[*yaml.Node]*ynode{}
		y, err := bridgeNode(root, conv, 0)
		if err != nil {
			return nil, err
		}
		roots = append(roots, y)
	}
	return yamlDocuments(roots)
}

func bridgeNode(n *yaml.Node, conv map[*yaml.Node]*ynode, depth int) (*ynode, error) {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if y, ok := conv[n]; ok {
		return y, nil
	}
	if depth > 50 {
		return nil, fmt.Errorf("config: YAML nesting depth exceeded max 50")
	}
	y := &ynode{line: n.Line - 1}
	conv[n] = y
	tag := ""
	if n.Style&yaml.TaggedStyle != 0 {
		tag = n.Tag
		if strings.HasPrefix(tag, "!!") {
			tag = tagPrefix + tag[2:]
		}
	}
	switch n.Kind {
	case yaml.ScalarNode:
		y.kind = yScalar
		y.value = n.Value
		switch {
		case tag != "":
			y.tag = tag
		case n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0:
			y.tag = tagStr
		default:
			y.tag = resolveImplicit(n.Value)
		}
	case yaml.SequenceNode:
		y.kind = ySequence
		y.tag = tagSeq
		if tag != "" {
			y.tag = tag
		}
		for _, c := range n.Content {
			cy, err := bridgeNode(c, conv, depth+1)
			if err != nil {
				return nil, err
			}
			y.items = append(y.items, cy)
		}
	case yaml.MappingNode:
		y.kind = yMapping
		y.tag = tagMap
		if tag != "" {
			y.tag = tag
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, err := bridgeNode(n.Content[i], conv, depth+1)
			if err != nil {
				return nil, err
			}
			v, err := bridgeNode(n.Content[i+1], conv, depth+1)
			if err != nil {
				return nil, err
			}
			if k.tag == tagMerge {
				y.merged = true
			}
			y.pairs = append(y.pairs, ypair{k, v})
		}
	}
	return y, nil
}
