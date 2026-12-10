// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package snakeyaml is a port of SnakeYAML 2.7's reader, scanner, parser,
// composer and resolver (the part that turns a YAML stream into a tree of
// nodes). SnakeYAML is licensed under the Apache License 2.0
// (https://bitbucket.org/snakeyaml/snakeyaml); this port is a translation
// of its Java sources and is held to a recorded differential oracle: see
// README.md and testdata/.
//
// The package stops where SnakeYAML's constructor begins. It performs no
// value conversion: integers, floats, booleans, merge keys, duplicate keys
// and flattening are the caller's concern. What it reproduces exactly is
// the character-level behaviour (BOMs, encodings, code point rules, marks),
// the scanner and parser grammar (including SnakeYAML's deviations from the
// YAML specification), anchor handling, nesting limits, and implicit tag
// resolution.
//
// Errors are reported with the class name and text SnakeYAML raises.
package snakeyaml

// Kind is the kind of a node.
type Kind int

const (
	ScalarNode Kind = iota
	SequenceNode
	MappingNode
)

// Node is a composed YAML node. An alias is the same *Node as its anchor, so
// recursive structures are cycles.
type Node struct {
	Kind     Kind
	Tag      string // Node.getTag().getValue(): URI-encoded, e.g. "tag:yaml.org,2002:int"
	Value    string // scalar value; lone UTF-16 surrogates from \u escapes become U+FFFD
	Style    byte   // scalar style: 0 plain, '\'' single, '"' double, '|' literal, '>' folded
	Items    []*Node
	Pairs    []Pair // mapping pairs in document order (duplicates kept)
	Merged   bool   // MappingNode.isMerged(): some key resolved to tag:yaml.org,2002:merge
	TwoSteps bool   // Node.isTwoStepsConstruction()
	Flow     bool   // collection written in flow style
	Anchor   string
	Line     int // start mark, 0-based
	Column   int
}

// Pair is one key/value pair of a mapping node.
type Pair struct{ Key, Value *Node }

// Options are SnakeYAML's LoaderOptions that influence composition, plus the
// resolver variant. The zero value is SnakeYAML's defaults with Spring
// Boot's NoTimestampResolver.
type Options struct {
	NestingDepthLimit        int  // 0 means SnakeYAML's default (50)
	MaxAliasesForCollections int  // 0 means default (50); Boot passes math.MaxInt
	CodePointLimit           int  // 0 means default (3 MB); Boot passes math.MaxInt
	ImplicitTimestamps       bool // false: Boot's NoTimestampResolver
}

// Defaults of org.yaml.snakeyaml.LoaderOptions.
const (
	defaultNestingDepthLimit = 50
	defaultMaxAliases        = 50
	defaultCodePointLimit    = 3 * 1024 * 1024
)

// Error carries the exception SnakeYAML raises: its class (simple name) and
// text, and the marks of a MarkedYAMLException.
type Error struct {
	Class   string // e.g. "ScannerException", "ParserException", "ComposerException", "YAMLException", "ReaderException"
	Context string // context text of a marked exception; empty if none
	Problem string // problem text, or the message of an unmarked exception

	HasContextMark             bool
	ContextLine, ContextColumn int

	HasProblemMark bool
	Line, Column   int // problem mark

	// ReaderException only.
	CodePoint int
	Position  int
}

func (e *Error) Error() string {
	s := e.Class + ": "
	if e.Context != "" {
		s += e.Context + "; "
	}
	return s + e.Problem
}

// maxComposeDepth bounds the composer's recursion no matter what
// NestingDepthLimit asks for; SnakeYAML itself would overflow the Java stack.
const maxComposeDepth = 100000
