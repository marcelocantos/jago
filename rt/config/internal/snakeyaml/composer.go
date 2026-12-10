// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"fmt"
	"strconv"
)

// standardTags is Tag.standardTags; any other tag in the yaml.org namespace
// is a "custom global" tag, which the default (untrusted) tag inspector
// rejects.
var standardTags = map[string]bool{
	tagYAML: true, tagMerge: true, tagSet: true, tagPairs: true, tagOmap: true,
	tagBinary: true, tagInt: true, tagFloat: true, tagTimestamp: true, tagBool: true,
	tagNull: true, tagStr: true, tagSeq: true, tagMap: true,
}

// composer is Composer. Comment collection is dropped (comments are never
// produced as events).
type composer struct {
	p              *parser
	res            *resolver
	anchors        map[string]*Node
	recursive      map[*Node]struct{}
	nonScalarCount int
	maxAliases     int
	nestingDepth   int
	nestingLimit   int
}

// ComposeAll is Yaml.composeAll / loadAll's composition: one root node per
// document, in order. An alias is the same *Node as its anchor (shared
// pointers; recursive structures are cycles). Any error SnakeYAML raises
// anywhere in the stream is returned together with the documents composed
// before it (the caller treats the whole load as failed).
//
// It never panics: an internal failure is reported as an *Error of class
// "InternalError".
func ComposeAll(data []byte, opts *Options) (docs []*Node, err error) {
	var o Options
	if opts != nil {
		o = *opts
	}
	if o.NestingDepthLimit == 0 {
		o.NestingDepthLimit = defaultNestingDepthLimit
	}
	if o.MaxAliasesForCollections == 0 {
		o.MaxAliasesForCollections = defaultMaxAliases
	}
	if o.CodePointLimit == 0 {
		o.CodePointLimit = defaultCodePointLimit
	}
	defer func() {
		if r := recover(); r != nil {
			if rr, ok := r.(raise); ok {
				err = rr.err
				return
			}
			err = &Error{Class: "InternalError", Problem: fmt.Sprint(r)}
		}
	}()

	sc := newScanner(newReader(data), o.CodePointLimit)
	c := &composer{
		p:            newParser(sc),
		res:          newResolver(o.ImplicitTimestamps),
		anchors:      map[string]*Node{},
		recursive:    map[*Node]struct{}{},
		maxAliases:   o.MaxAliasesForCollections,
		nestingLimit: o.NestingDepthLimit,
	}
	// checkNode drops the stream start; getNode composes a document.
	if c.p.checkEvent(evStreamStart) {
		c.p.getEvent()
	}
	for !c.p.checkEvent(evStreamEnd) {
		c.p.getEvent() // DOCUMENT-START
		node := c.composeNode(nil)
		docs = append(docs, node)
		c.p.getEvent() // DOCUMENT-END
		c.anchors = map[string]*Node{}
		c.recursive = map[*Node]struct{}{}
	}
	return docs, nil
}

func (c *composer) composeNode(parent *Node) *Node {
	if parent != nil {
		c.recursive[parent] = struct{}{}
	}
	var node *Node
	p := c.p
	if p.checkEvent(evAlias) {
		ev := p.getEvent()
		n, ok := c.anchors[ev.anchor]
		if !ok {
			throw(markedError("ComposerException", "", nil, "found undefined alias "+ev.anchor, ev.start))
		}
		node = n
		if node.Kind != ScalarNode {
			c.nonScalarCount++
			if c.nonScalarCount > c.maxAliases {
				throw(yamlException("Number of aliases for non-scalar nodes exceeds the specified max=" + strconv.Itoa(c.maxAliases)))
			}
		}
		if _, ok := c.recursive[node]; ok {
			delete(c.recursive, node)
			node.TwoSteps = true
		}
		// SnakeYAML collects (and drops) comments here, which peeks the next event.
		p.peekEvent()
	} else {
		ev := p.peekEvent()
		anchor := ev.anchor
		c.increaseNestingDepth()
		switch {
		case p.checkEvent(evScalar):
			node = c.composeScalarNode(anchor)
		case p.checkEvent(evSequenceStart):
			node = c.composeSequenceNode(anchor)
		default:
			node = c.composeMappingNode(anchor)
		}
		c.decreaseNestingDepth()
	}
	if parent != nil {
		delete(c.recursive, parent)
	}
	return node
}

// nodeTag is `new Tag(tag)` plus the custom-global check. It returns the
// Tag value (URI-encoded).
func (c *composer) nodeTag(tag string, at mark) string {
	if tag == "" {
		throw(&Error{Class: "IllegalArgumentException", Problem: "Tag must not be empty."})
	}
	if javaTrimChanges(tag) {
		throw(&Error{Class: "IllegalArgumentException", Problem: "Tag must not contain leading or trailing spaces."})
	}
	value := uriEncode(tag)
	secondary := !hasPrefix(tag, tagPrefix)
	if !secondary && !standardTags[value] {
		// The default tag inspector (UnTrustedTagInspector) allows no global tag.
		throw(markedError("ComposerException", "", nil, "Global tag is not allowed: "+tag, at))
	}
	return value
}

func hasPrefix(s, prefix string) bool { return len(s) >= len(prefix) && s[:len(prefix)] == prefix }

func (c *composer) composeScalarNode(anchor string) *Node {
	ev := c.p.getEvent()
	var tag string
	if !ev.hasTag || ev.tag == "!" {
		tag = c.res.resolveScalar(ev.value, ev.implicit)
	} else {
		tag = c.nodeTag(ev.tag, ev.start)
	}
	node := &Node{Kind: ScalarNode, Tag: tag, Value: ev.value, Style: ev.style, Line: ev.start.line, Column: ev.start.column}
	if anchor != "" {
		node.Anchor = anchor
		c.anchors[anchor] = node
	}
	// SnakeYAML collects inline comments here, which peeks the next event.
	c.p.peekEvent()
	return node
}

func (c *composer) composeSequenceNode(anchor string) *Node {
	p := c.p
	start := p.getEvent()
	var tag string
	if !start.hasTag || start.tag == "!" {
		tag = tagSeq
	} else {
		tag = c.nodeTag(start.tag, start.start)
	}
	node := &Node{Kind: SequenceNode, Tag: tag, Flow: start.flow, Line: start.start.line, Column: start.start.column}
	if anchor != "" {
		node.Anchor = anchor
		c.anchors[anchor] = node
	}
	for !p.checkEvent(evSequenceEnd) {
		node.Items = append(node.Items, c.composeNode(node))
	}
	p.getEvent()
	p.peekEvent()
	return node
}

func (c *composer) composeMappingNode(anchor string) *Node {
	p := c.p
	start := p.getEvent()
	var tag string
	if !start.hasTag || start.tag == "!" {
		tag = tagMap
	} else {
		tag = c.nodeTag(start.tag, start.start)
	}
	node := &Node{Kind: MappingNode, Tag: tag, Flow: start.flow, Line: start.start.line, Column: start.start.column}
	if anchor != "" {
		node.Anchor = anchor
		c.anchors[anchor] = node
	}
	for !p.checkEvent(evMappingEnd) {
		key := c.composeNode(node)
		if key.Tag == tagMerge {
			node.Merged = true
		}
		value := c.composeNode(node)
		node.Pairs = append(node.Pairs, Pair{key, value})
	}
	p.getEvent()
	p.peekEvent()
	return node
}

func (c *composer) increaseNestingDepth() {
	if c.nestingDepth > c.nestingLimit {
		throw(yamlException("Nesting Depth exceeded max " + strconv.Itoa(c.nestingLimit)))
	}
	if c.nestingDepth >= maxComposeDepth {
		// SnakeYAML would overflow the Java stack here.
		throw(&Error{Class: "StackOverflowError"})
	}
	c.nestingDepth++
}

func (c *composer) decreaseNestingDepth() {
	if c.nestingDepth > 0 {
		c.nestingDepth--
	} else {
		throw(yamlException("Nesting Depth cannot be negative"))
	}
}
