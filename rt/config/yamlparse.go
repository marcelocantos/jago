// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"math"

	"github.com/marcelocantos/jago/rt/config/internal/snakeyaml"
)

// parseYAML is YamlPropertySourceLoader: SnakeYAML composes the documents
// with the options Boot's OriginTrackedYamlLoader sets (no limit on
// aliases or input size, recursive keys allowed, no implicit
// timestamps), then they are constructed and flattened as Boot does.
func parseYAML(data []byte) ([]*document, error) {
	nodes, err := snakeyaml.ComposeAll(data, &snakeyaml.Options{
		MaxAliasesForCollections: math.MaxInt,
		CodePointLimit:           math.MaxInt,
	})
	if err != nil {
		return nil, err
	}
	conv := map[*snakeyaml.Node]*ynode{}
	var convert func(n *snakeyaml.Node) *ynode
	convert = func(n *snakeyaml.Node) *ynode {
		if y, ok := conv[n]; ok {
			return y
		}
		y := &ynode{tag: n.Tag, value: n.Value, style: n.Style, merged: n.Merged, line: n.Line}
		conv[n] = y
		switch n.Kind {
		case snakeyaml.SequenceNode:
			y.kind = ySequence
			for _, it := range n.Items {
				y.items = append(y.items, convert(it))
			}
		case snakeyaml.MappingNode:
			y.kind = yMapping
			for _, p := range n.Pairs {
				y.pairs = append(y.pairs, ypair{convert(p.Key), convert(p.Value)})
			}
		default:
			y.kind = yScalar
		}
		return y
	}
	roots := make([]*ynode, len(nodes))
	for i, n := range nodes {
		roots[i] = convert(n)
	}
	return yamlDocuments(roots)
}
