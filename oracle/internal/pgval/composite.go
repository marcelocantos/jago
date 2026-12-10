// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgval

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/netip"
	"strconv"
	"strings"
)

// --- arrays ----------------------------------------------------------

// arrayOut writes an array: "array:" + nested JSON lists of canonical
// element strings, prefixed by its bounds when any lower bound is not 1
// ("array[0:2]:…").
func arrayOut(lbounds, lens []int, items []string) string {
	var build func(dim, off int) (any, int)
	build = func(dim, off int) (any, int) {
		out := []any{}
		for i := 0; i < lens[dim]; i++ {
			if dim == len(lens)-1 {
				out = append(out, items[off])
				off++
				continue
			}
			var sub any
			sub, off = build(dim+1, off)
			out = append(out, sub)
		}
		return out, off
	}
	var v any = []any{}
	if len(lens) > 0 {
		v, _ = build(0, 0)
	}
	b, _ := json.Marshal(v)
	prefix := "array"
	nonDefault := false
	for _, lb := range lbounds {
		if lb != 1 {
			nonDefault = true
		}
	}
	if nonDefault {
		for i, lb := range lbounds {
			prefix += fmt.Sprintf("[%d:%d]", lb, lb+lens[i]-1)
		}
	}
	return prefix + ":" + string(b)
}

func (d *decoder) array(elem uint32, format int16, data []byte) (string, error) {
	if format == FormatBinary {
		return d.arrayBinary(elem, data)
	}
	return d.arrayText(elem, string(data))
}

func (d *decoder) arrayBinary(elem uint32, b []byte) (string, error) {
	m := &reader{b: b}
	ndim := int(m.int32())
	m.int32() // has-null flag
	sent := uint32(m.int32())
	if m.err != nil || ndim < 0 || ndim > 6 {
		return "", fmt.Errorf("bad array header")
	}
	if sent != elem && sent != 0 {
		elem = sent
	}
	lens := make([]int, ndim)
	lbs := make([]int, ndim)
	total := 1
	for i := 0; i < ndim; i++ {
		lens[i] = int(m.int32())
		lbs[i] = int(m.int32())
		total *= lens[i]
	}
	if ndim == 0 {
		total = 0
	}
	if m.err != nil || total < 0 {
		return "", fmt.Errorf("bad array dimensions")
	}
	items := make([]string, 0, total)
	for i := 0; i < total; i++ {
		n := int(m.int32())
		if m.err != nil {
			return "", fmt.Errorf("short array")
		}
		if n < 0 {
			items = append(items, Null)
			continue
		}
		v, err := d.value(elem, FormatBinary, m.bytes(n))
		if err != nil {
			return "", err
		}
		items = append(items, v)
	}
	if m.err != nil || len(m.b) != 0 {
		return "", fmt.Errorf("bad array body")
	}
	return arrayOut(lbs, lens, items), nil
}

// arrayText parses PostgreSQL's array literal: optional "[lb:ub]…="
// bounds, braces, elements separated by commas, double-quoted elements
// with backslash escapes, and unquoted NULL.
func (d *decoder) arrayText(elem uint32, s string) (string, error) {
	s = strings.TrimSpace(s)
	var lbs []int
	if strings.HasPrefix(s, "[") {
		eq := strings.Index(s, "=")
		if eq < 0 {
			return "", fmt.Errorf("bad array bounds %q", s)
		}
		for _, part := range strings.Split(strings.Trim(s[:eq], "[]"), "][") {
			lo, _, ok := strings.Cut(part, ":")
			n, err := strconv.Atoi(lo)
			if !ok || err != nil {
				return "", fmt.Errorf("bad array bounds %q", s)
			}
			lbs = append(lbs, n)
		}
		s = s[eq+1:]
	}
	p := &arrayParser{s: s}
	tree, err := p.parse()
	if err != nil {
		return "", fmt.Errorf("array %q: %v", s, err)
	}
	// Flatten and find dimensions.
	var lens []int
	var items []string
	var walk func(n arrayNode, depth int) error
	walk = func(n arrayNode, depth int) error {
		if n.list == nil {
			if n.null {
				items = append(items, Null)
				return nil
			}
			v, err := d.value(elem, FormatText, []byte(n.text))
			if err != nil {
				return err
			}
			items = append(items, v)
			return nil
		}
		if depth == len(lens) {
			lens = append(lens, len(n.list))
		} else if lens[depth] != len(n.list) {
			return fmt.Errorf("ragged array")
		}
		for _, c := range n.list {
			if err := walk(c, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(tree, 0); err != nil {
		return "", err
	}
	if len(tree.list) == 0 {
		return arrayOut(nil, nil, nil), nil
	}
	if lbs == nil {
		lbs = make([]int, len(lens))
		for i := range lbs {
			lbs[i] = 1
		}
	}
	return arrayOut(lbs, lens, items), nil
}

type arrayNode struct {
	list []arrayNode // nil for a scalar
	text string
	null bool
}

type arrayParser struct {
	s   string
	pos int
}

func (p *arrayParser) parse() (arrayNode, error) {
	n, err := p.list()
	if err != nil {
		return n, err
	}
	if strings.TrimSpace(p.s[p.pos:]) != "" {
		return n, fmt.Errorf("trailing text")
	}
	return n, nil
}

func (p *arrayParser) skip() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\n') {
		p.pos++
	}
}

func (p *arrayParser) list() (arrayNode, error) {
	p.skip()
	if p.pos >= len(p.s) || p.s[p.pos] != '{' {
		return arrayNode{}, fmt.Errorf("expected {")
	}
	p.pos++
	out := arrayNode{list: []arrayNode{}}
	p.skip()
	if p.pos < len(p.s) && p.s[p.pos] == '}' {
		p.pos++
		return out, nil
	}
	for {
		p.skip()
		var n arrayNode
		var err error
		switch {
		case p.pos >= len(p.s):
			return out, fmt.Errorf("unterminated")
		case p.s[p.pos] == '{':
			n, err = p.list()
		case p.s[p.pos] == '"':
			n, err = p.quoted()
		default:
			n = p.bare()
		}
		if err != nil {
			return out, err
		}
		out.list = append(out.list, n)
		p.skip()
		if p.pos >= len(p.s) {
			return out, fmt.Errorf("unterminated")
		}
		switch p.s[p.pos] {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return out, nil
		default:
			return out, fmt.Errorf("unexpected %q", p.s[p.pos])
		}
	}
}

func (p *arrayParser) quoted() (arrayNode, error) {
	p.pos++
	var b strings.Builder
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		switch c {
		case '\\':
			if p.pos+1 < len(p.s) {
				b.WriteByte(p.s[p.pos+1])
				p.pos += 2
				continue
			}
			return arrayNode{}, fmt.Errorf("bad escape")
		case '"':
			p.pos++
			return arrayNode{text: b.String()}, nil
		}
		b.WriteByte(c)
		p.pos++
	}
	return arrayNode{}, fmt.Errorf("unterminated quote")
}

func (p *arrayParser) bare() arrayNode {
	start := p.pos
	for p.pos < len(p.s) && p.s[p.pos] != ',' && p.s[p.pos] != '}' {
		p.pos++
	}
	t := strings.TrimSpace(p.s[start:p.pos])
	if strings.EqualFold(t, "NULL") {
		return arrayNode{null: true}
	}
	return arrayNode{text: t}
}

// --- ranges ----------------------------------------------------------

const (
	rangeEmpty = 0x01
	rangeLBInc = 0x02
	rangeUBInc = 0x04
	rangeLBInf = 0x08
	rangeUBInf = 0x10
)

// discrete subtypes have a canonical [lo,hi) form.
var discrete = map[uint32]bool{OIDInt4: true, OIDInt8: true, OIDDate: true}

func (d *decoder) rangeOut(sub uint32, lo, hi *string, loInc, hiInc bool) (string, error) {
	if discrete[sub] {
		var err error
		if lo != nil && !loInc {
			if lo, err = step(sub, *lo); err != nil {
				return "", err
			}
			loInc = true
		}
		if hi != nil && hiInc {
			if hi, err = step(sub, *hi); err != nil {
				return "", err
			}
			hiInc = false
		}
		if lo != nil && hi != nil && !less(sub, *lo, *hi) {
			return "range:empty", nil
		}
	}
	var b strings.Builder
	b.WriteString("range:")
	if lo == nil {
		b.WriteString("(-infinity")
	} else {
		if loInc {
			b.WriteByte('[')
		} else {
			b.WriteByte('(')
		}
		b.WriteString(strconv.Quote(*lo))
	}
	b.WriteByte(',')
	if hi == nil {
		b.WriteString("infinity)")
	} else {
		b.WriteString(strconv.Quote(*hi))
		if hiInc {
			b.WriteByte(']')
		} else {
			b.WriteByte(')')
		}
	}
	return b.String(), nil
}

// step returns the next value of a discrete subtype.
func step(sub uint32, v string) (*string, error) {
	switch sub {
	case OIDInt4, OIDInt8:
		n, ok := new(big.Int).SetString(strings.TrimPrefix(v, "int:"), 10)
		if !ok {
			return nil, fmt.Errorf("bad range bound %q", v)
		}
		s := "int:" + n.Add(n, big.NewInt(1)).String()
		return &s, nil
	case OIDDate:
		t, err := timeParseDate(strings.TrimPrefix(v, "date:"))
		if err != nil {
			return nil, err
		}
		s := "date:" + t
		return &s, nil
	}
	return nil, fmt.Errorf("not discrete")
}

func less(sub uint32, a, b string) bool {
	switch sub {
	case OIDInt4, OIDInt8:
		x, _ := new(big.Int).SetString(strings.TrimPrefix(a, "int:"), 10)
		y, _ := new(big.Int).SetString(strings.TrimPrefix(b, "int:"), 10)
		if x == nil || y == nil {
			return true
		}
		return x.Cmp(y) < 0
	case OIDDate:
		return a < b // ISO dates order as text
	}
	return true
}

func (d *decoder) rangeValue(sub uint32, format int16, data []byte) (string, error) {
	if format == FormatBinary {
		if len(data) < 1 {
			return "", fmt.Errorf("empty range")
		}
		flags := data[0]
		if flags&rangeEmpty != 0 {
			return "range:empty", nil
		}
		m := &reader{b: data[1:]}
		var lo, hi *string
		if flags&rangeLBInf == 0 {
			v, err := d.value(sub, FormatBinary, m.bytes(int(m.int32())))
			if err != nil {
				return "", err
			}
			lo = &v
		}
		if flags&rangeUBInf == 0 {
			v, err := d.value(sub, FormatBinary, m.bytes(int(m.int32())))
			if err != nil {
				return "", err
			}
			hi = &v
		}
		if m.err != nil {
			return "", fmt.Errorf("short range")
		}
		return d.rangeOut(sub, lo, hi, flags&rangeLBInc != 0, flags&rangeUBInc != 0)
	}
	s := strings.TrimSpace(string(data))
	if strings.EqualFold(s, "empty") {
		return "range:empty", nil
	}
	if len(s) < 3 || (s[0] != '[' && s[0] != '(') || (s[len(s)-1] != ']' && s[len(s)-1] != ')') {
		return "", fmt.Errorf("bad range %q", s)
	}
	loInc, hiInc := s[0] == '[', s[len(s)-1] == ']'
	parts, err := splitRecord(s[1:len(s)-1], ',')
	if err != nil || len(parts) != 2 {
		return "", fmt.Errorf("bad range %q", s)
	}
	var bounds [2]*string
	for i, p := range parts {
		if p == nil {
			continue
		}
		v, err := d.value(sub, FormatText, []byte(*p))
		if err != nil {
			return "", err
		}
		bounds[i] = &v
	}
	return d.rangeOut(sub, bounds[0], bounds[1], loInc, hiInc)
}

func (d *decoder) multirange(sub uint32, format int16, data []byte) (string, error) {
	var out []string
	if format == FormatBinary {
		m := &reader{b: data}
		n := int(m.int32())
		for i := 0; i < n && m.err == nil; i++ {
			v, err := d.rangeValue(sub, FormatBinary, m.bytes(int(m.int32())))
			if err != nil {
				return "", err
			}
			out = append(out, strings.TrimPrefix(v, "range:"))
		}
		if m.err != nil {
			return "", fmt.Errorf("short multirange")
		}
	} else {
		s := strings.TrimSpace(string(data))
		if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
			return "", fmt.Errorf("bad multirange %q", s)
		}
		body := s[1 : len(s)-1]
		start, depth := 0, 0
		var quote bool
		for i := 0; i <= len(body); i++ {
			if i < len(body) {
				c := body[i]
				switch {
				case c == '"':
					quote = !quote
				case quote:
				case c == '[' || c == '(':
					depth++
				case c == ']' || c == ')':
					depth--
				}
				if !(c == ',' && depth == 0 && !quote) {
					continue
				}
			}
			part := strings.TrimSpace(body[start:i])
			start = i + 1
			if part == "" {
				continue
			}
			v, err := d.rangeValue(sub, FormatText, []byte(part))
			if err != nil {
				return "", err
			}
			out = append(out, strings.TrimPrefix(v, "range:"))
		}
	}
	b, _ := json.Marshal(out)
	return "multirange:" + string(b), nil
}

// --- composites ------------------------------------------------------

func (d *decoder) composite(ti *TypeInfo, format int16, data []byte) (string, error) {
	var items []string
	if format == FormatBinary {
		m := &reader{b: data}
		n := int(m.int32())
		for i := 0; i < n && m.err == nil; i++ {
			oid := uint32(m.int32())
			l := int(m.int32())
			if l < 0 {
				items = append(items, Null)
				continue
			}
			v, err := d.value(oid, FormatBinary, m.bytes(l))
			if err != nil {
				return "", err
			}
			items = append(items, v)
		}
		if m.err != nil {
			return "", fmt.Errorf("short record")
		}
	} else {
		s := strings.TrimSpace(string(data))
		if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
			return "", fmt.Errorf("bad record %q", s)
		}
		parts, err := splitRecord(s[1:len(s)-1], ',')
		if err != nil {
			return "", err
		}
		if len(parts) != len(ti.Fields) {
			return "", fmt.Errorf("record has %d fields, type %s has %d", len(parts), ti.Name, len(ti.Fields))
		}
		for i, p := range parts {
			if p == nil {
				items = append(items, Null)
				continue
			}
			v, err := d.value(ti.Fields[i], FormatText, []byte(*p))
			if err != nil {
				return "", err
			}
			items = append(items, v)
		}
	}
	b, _ := json.Marshal(items)
	return "record:" + string(b), nil
}

// splitRecord splits a record or range body on sep, honouring double
// quotes ("" and \ escape a quote). An empty unquoted field is nil.
func splitRecord(s string, sep byte) ([]*string, error) {
	var out []*string
	var cur strings.Builder
	quoted, inQuote, any := false, false, false
	flush := func() {
		if !any && !quoted {
			out = append(out, nil)
		} else {
			v := cur.String()
			out = append(out, &v)
		}
		cur.Reset()
		quoted, any = false, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote && c == '\\' && i+1 < len(s):
			cur.WriteByte(s[i+1])
			i++
		case inQuote && c == '"' && i+1 < len(s) && s[i+1] == '"':
			cur.WriteByte('"')
			i++
		case c == '"':
			inQuote = !inQuote
			quoted = true
		case !inQuote && c == sep:
			flush()
		default:
			cur.WriteByte(c)
			any = true
		}
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated quote in %q", s)
	}
	flush()
	return out, nil
}

// --- network types ---------------------------------------------------

func inetCanonical(oid uint32, p netip.Prefix) string {
	kind := "inet:"
	if oid == OIDCIDR {
		kind = "cidr:"
	}
	return kind + p.Addr().Unmap().String() + "/" + strconv.Itoa(p.Bits())
}

func inetText(oid uint32, s string) (string, error) {
	t := strings.TrimSpace(s)
	if !strings.Contains(t, "/") {
		a, err := netip.ParseAddr(t)
		if err != nil {
			return "", err
		}
		return inetCanonical(oid, netip.PrefixFrom(a, a.BitLen())), nil
	}
	addr, bits, _ := strings.Cut(t, "/")
	a, err := netip.ParseAddr(addr)
	if err != nil {
		// cidr accepts abbreviated networks such as "10/8".
		if oid == OIDCIDR {
			if p, err2 := netip.ParsePrefix(expandCIDR(addr) + "/" + bits); err2 == nil {
				return inetCanonical(oid, p), nil
			}
		}
		return "", err
	}
	n, err := strconv.Atoi(bits)
	if err != nil {
		return "", err
	}
	return inetCanonical(oid, netip.PrefixFrom(a, n)), nil
}

func expandCIDR(a string) string {
	parts := strings.Split(a, ".")
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	return strings.Join(parts, ".")
}

func inetBinary(oid uint32, b []byte) (string, error) {
	if len(b) < 4 {
		return "", fmt.Errorf("short inet")
	}
	family, bits, n := b[0], int(b[1]), int(b[3])
	if len(b) != 4+n {
		return "", fmt.Errorf("inet length")
	}
	var a netip.Addr
	switch {
	case family == 2 && n == 4:
		a = netip.AddrFrom4([4]byte(b[4:8]))
	case family == 3 && n == 16:
		a = netip.AddrFrom16([16]byte(b[4:20]))
	default:
		return "", fmt.Errorf("inet family %d", family)
	}
	return inetCanonical(oid, netip.PrefixFrom(a, bits)), nil
}

func macCanonical(oid uint32, b []byte) string {
	kind := "mac:"
	if oid == OIDMACAddr8 {
		kind = "mac8:"
	}
	parts := make([]string, len(b))
	for i, x := range b {
		parts[i] = hex.EncodeToString([]byte{x})
	}
	return kind + strings.Join(parts, ":")
}

func macText(oid uint32, s string) (string, error) {
	h := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
			return r
		}
		return -1
	}, s)
	b, err := hex.DecodeString(h)
	if err != nil {
		return "", err
	}
	want := 6
	if oid == OIDMACAddr8 {
		want = 8
		if len(b) == 6 { // macaddr8 accepts a 6-byte form, FF:FE inserted
			b = []byte{b[0], b[1], b[2], 0xff, 0xfe, b[3], b[4], b[5]}
		}
	}
	if len(b) != want {
		return "", fmt.Errorf("bad mac address %q", s)
	}
	return macCanonical(oid, b), nil
}

// --- helpers ---------------------------------------------------------

// reader reads binary fields; any read past the end sets err.
type reader struct {
	b   []byte
	err error
}

func (r *reader) int32() int32 {
	if r.err != nil || len(r.b) < 4 {
		r.err = fmt.Errorf("short")
		return 0
	}
	v := int32(binary.BigEndian.Uint32(r.b))
	r.b = r.b[4:]
	return v
}

func (r *reader) bytes(n int) []byte {
	if r.err != nil || n < 0 || len(r.b) < n {
		r.err = fmt.Errorf("short")
		return nil
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}
