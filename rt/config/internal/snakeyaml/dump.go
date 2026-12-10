// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"errors"
	"fmt"
	"strings"
)

// Dump renders composed documents (and the error that ended the stream, if
// any) in the canonical text format of the differential oracle. Dump.java
// in testdata/dumper produces the same format from SnakeYAML itself; the
// two must agree byte for byte.
//
// Format, per document: a "document N" line, then the node tree, one node
// per line, children indented by two spaces. A node already printed in the
// document is printed as "ref #ID", which makes sharing and cycles exact.
// Strings are quoted with \" \\ \n \r \t and \u{HEX} for controls, U+0085,
// U+2028/9, U+FEFF and U+FFFD; everything else is literal UTF-8. The dump
// ends with an "error:" line if the load failed, then "end".
func Dump(docs []*Node, err error) string {
	var sb strings.Builder
	for i, d := range docs {
		fmt.Fprintf(&sb, "document %d\n", i)
		ids := map[*Node]int{}
		dumpNode(&sb, d, 1, ids)
	}
	if err != nil {
		var e *Error
		if !errors.As(err, &e) {
			e = &Error{Class: "NotAnError", Problem: err.Error()}
		}
		sb.WriteString("error: " + e.Class)
		sb.WriteString(" | context=" + optQuote(e.Context))
		sb.WriteString(" | problem=" + quote(e.Problem))
		sb.WriteString(" | contextMark=" + optMark(e.HasContextMark, e.ContextLine, e.ContextColumn))
		sb.WriteString(" | problemMark=" + optMark(e.HasProblemMark, e.Line, e.Column))
		if e.Class == "ReaderException" {
			fmt.Fprintf(&sb, " | codePoint=0x%X position=%d", e.CodePoint, e.Position)
		}
		sb.WriteString("\n")
	}
	sb.WriteString("end\n")
	return sb.String()
}

func optQuote(s string) string {
	if s == "" {
		return "-"
	}
	return quote(s)
}

func optMark(has bool, line, col int) string {
	if !has {
		return "-"
	}
	return fmt.Sprintf("%d:%d", line, col)
}

func dumpNode(sb *strings.Builder, n *Node, depth int, ids map[*Node]int) {
	pad := strings.Repeat("  ", depth)
	if id, seen := ids[n]; seen {
		fmt.Fprintf(sb, "%sref #%d\n", pad, id)
		return
	}
	id := len(ids)
	ids[n] = id
	anchor := "-"
	if n.Anchor != "" {
		anchor = quote(n.Anchor)
	}
	switch n.Kind {
	case ScalarNode:
		style := "plain"
		switch n.Style {
		case '\'':
			style = "single"
		case '"':
			style = "double"
		case '|':
			style = "literal"
		case '>':
			style = "folded"
		}
		fmt.Fprintf(sb, "%s#%d scalar tag=%s style=%s twoSteps=%t at=%d:%d anchor=%s value=%s\n",
			pad, id, quote(n.Tag), style, n.TwoSteps, n.Line, n.Column, anchor, quote(n.Value))
	case SequenceNode:
		fmt.Fprintf(sb, "%s#%d sequence tag=%s flow=%t twoSteps=%t at=%d:%d anchor=%s items=%d\n",
			pad, id, quote(n.Tag), n.Flow, n.TwoSteps, n.Line, n.Column, anchor, len(n.Items))
		for _, it := range n.Items {
			dumpNode(sb, it, depth+1, ids)
		}
	case MappingNode:
		fmt.Fprintf(sb, "%s#%d mapping tag=%s flow=%t merged=%t twoSteps=%t at=%d:%d anchor=%s pairs=%d\n",
			pad, id, quote(n.Tag), n.Flow, n.Merged, n.TwoSteps, n.Line, n.Column, anchor, len(n.Pairs))
		for _, p := range n.Pairs {
			sb.WriteString(pad + "  key:\n")
			dumpNode(sb, p.Key, depth+2, ids)
			sb.WriteString(pad + "  value:\n")
			dumpNode(sb, p.Value, depth+2, ids)
		}
	}
}

func quote(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			sb.WriteString(`\"`)
		case r == '\\':
			sb.WriteString(`\\`)
		case r == '\n':
			sb.WriteString(`\n`)
		case r == '\r':
			sb.WriteString(`\r`)
		case r == '\t':
			sb.WriteString(`\t`)
		case r < 0x20, r >= 0x7F && r <= 0x9F, r == 0x2028, r == 0x2029, r == 0xFEFF, r == 0xFFFD:
			fmt.Fprintf(&sb, `\u{%X}`, r)
		default:
			sb.WriteRune(r)
		}
	}
	sb.WriteByte('"')
	return sb.String()
}
