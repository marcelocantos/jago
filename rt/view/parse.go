// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The template reader. Thymeleaf's HTML mode keeps the bytes of every
// part of a template it does not process: tag text, the whitespace
// inside tags, quoting, comments and the DOCTYPE come out as written.
// So a node keeps its source text, and an attribute keeps the
// whitespace before it, its name, the text around "=", its quotes and
// its value as written.

type nodeKind int

const (
	nText  nodeKind = iota // a text event: written as is
	nOther                 // a comment or declaration: written as is
	nElem
)

type node struct {
	kind   nodeKind
	text   string       // nText, nOther: the source text
	inline []inlinePart // nText with [[...]] in it; nil otherwise

	unmatched bool // nOther: a close tag that closes nothing

	// nElem
	tpl       *template
	line      int
	name      string
	attrs     []attr
	trail     string // whitespace between the last attribute and the tag's end
	selfClose bool   // the tag ended "/>"
	void      bool   // an HTML void element: no body, no close tag
	rawOpen   string // the open tag's source text
	closeRaw  string // the close tag's source text; "" for a void or "/>" tag
	children  []*node

	// Filled by compile.
	procs    []*processor // in the order they apply
	block    bool         // th:block: the tag is not written
	fragment *fragSig
}

type attr struct {
	pre      string // whitespace before the attribute
	name     string // as written
	hasValue bool
	op       string // "=" with the whitespace around it
	quote    string // `"`, `'` or ""
	value    string // as written, between the quotes
}

func (a attr) String() string {
	if !a.hasValue {
		return a.name
	}
	return a.name + a.op + a.quote + a.value + a.quote
}

// voidElements are HTML's void elements, which AttoParser's HTML
// configuration closes without a close tag.
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

// rawTextElements hold text that is not markup.
var rawTextElements = map[string]bool{"script": true, "style": true}

type parser struct {
	tpl  *template
	src  string
	pos  int
	line int
}

func (p *parser) errorf(format string, a ...any) error {
	return fmt.Errorf("%s:%d: %s", p.tpl.name, p.line, fmt.Sprintf(format, a...))
}

func (p *parser) advance(n int) string {
	s := p.src[p.pos : p.pos+n]
	p.line += strings.Count(s, "\n")
	p.pos += n
	return s
}

// inlined reports whether s holds the start of an inlined expression,
// which Thymeleaf evaluates in text, comments and script bodies.
func inlined(s string) bool {
	return strings.Contains(s, "[[") || strings.Contains(s, "[(")
}

// parseTemplate reads a whole template into a tree. Markup that is not
// balanced is an error: what Thymeleaf does with it is not modelled.
func parseTemplate(tpl *template, src string) ([]*node, error) {
	p := &parser{tpl: tpl, src: src, line: 1}
	root := &node{}
	stack := []*node{root}
	top := func() *node { return stack[len(stack)-1] }
	add := func(kind nodeKind, s string) {
		if s == "" {
			return
		}
		top().children = append(top().children, &node{kind: kind, text: s})
	}
	for p.pos < len(p.src) {
		rest := p.src[p.pos:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			end := strings.Index(rest, "-->")
			if end < 0 {
				return nil, p.errorf("unterminated comment")
			}
			c := rest[:end+3]
			switch {
			case strings.HasPrefix(c, "<!--/*"):
				return nil, p.errorf("Thymeleaf parser-level or prototype-only comment is not supported")
			case inlined(c):
				return nil, p.errorf("inlined expression in a comment is not supported")
			case strings.HasPrefix(c, "<!--[") && strings.Contains(strings.ToLower(c), "th:"):
				return nil, p.errorf("processed conditional comment is not supported")
			}
			add(nOther, p.advance(len(c)))
		case strings.HasPrefix(rest, "<![CDATA["):
			return nil, p.errorf("CDATA section is not supported")
		case strings.HasPrefix(rest, "<!"), strings.HasPrefix(rest, "<?"):
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				return nil, p.errorf("unterminated declaration")
			}
			if strings.Contains(strings.ToLower(rest[:end]), "thymeleaf") {
				return nil, p.errorf("a Thymeleaf DOCTYPE, which is translated, is not supported")
			}
			add(nOther, p.advance(end+1))
		case strings.HasPrefix(rest, "</") && len(rest) > 2 && isNameStart(rest[2]):
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				return nil, p.errorf("unterminated close tag")
			}
			name := strings.TrimSpace(rest[2:end])
			switch {
			case len(stack) > 1 && top().name == name:
				top().closeRaw = p.advance(end + 1)
				stack = stack[:len(stack)-1]
			case slices.ContainsFunc(stack[1:], func(n *node) bool { return strings.EqualFold(n.name, name) }):
				return nil, p.errorf("close tag </%s> does not match the open element: unbalanced markup is not supported", name)
			default:
				// A close tag that closes nothing is written as it
				// stands.
				add(nOther, p.advance(end+1))
				top().children[len(top().children)-1].unmatched = true
			}
		case rest[0] == '<' && len(rest) > 1 && isNameStart(rest[1]):
			n, err := p.openTag()
			if err != nil {
				return nil, err
			}
			top().children = append(top().children, n)
			if n.void || n.selfClose {
				break
			}
			if lower := strings.ToLower(n.name); rawTextElements[lower] {
				end := strings.Index(strings.ToLower(p.src[p.pos:]), "</"+lower)
				if end < 0 {
					return nil, p.errorf("unterminated <%s>", n.name)
				}
				if body := p.advance(end); body != "" {
					if inlined(body) {
						return nil, p.errorf("inlined expression in <%s> is not supported", n.name)
					}
					n.children = append(n.children, &node{kind: nText, text: body})
				}
			}
			stack = append(stack, n)
		default:
			// Text runs to the next thing that is markup: a "<" that
			// starts no tag is part of the text.
			end := 1
			for end < len(rest) && !markupAt(rest[end:]) {
				end++
			}
			line := p.line
			add(nText, p.advance(end))
			t := top().children[len(top().children)-1]
			t.tpl, t.line = tpl, line
		}
	}
	if len(stack) != 1 {
		return nil, p.errorf("<%s> opened on line %d is never closed: unbalanced markup is not supported", top().name, top().line)
	}
	return root.children, nil
}

func markupAt(s string) bool {
	if len(s) < 2 || s[0] != '<' {
		return false
	}
	return isNameStart(s[1]) || s[1] == '!' || s[1] == '?' || s[1] == '/' && len(s) > 2 && isNameStart(s[2])
}

func isNameStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func (p *parser) spaces() string {
	i := p.pos
	for i < len(p.src) && isSpace(p.src[i]) {
		i++
	}
	return p.advance(i - p.pos)
}

func (p *parser) openTag() (*node, error) {
	start := p.pos
	n := &node{kind: nElem, tpl: p.tpl, line: p.line}
	p.advance(1)
	i := p.pos
	for i < len(p.src) && !isSpace(p.src[i]) && p.src[i] != '>' && p.src[i] != '/' {
		i++
	}
	n.name = p.advance(i - p.pos)
	seen := map[string]bool{}
	for {
		ws := p.spaces()
		if p.pos >= len(p.src) {
			return nil, p.errorf("unterminated <%s> tag", n.name)
		}
		if p.src[p.pos] == '>' {
			n.trail = ws
			p.advance(1)
			break
		}
		if strings.HasPrefix(p.src[p.pos:], "/>") {
			n.trail = ws
			n.selfClose = true
			p.advance(2)
			break
		}
		if ws == "" {
			return nil, p.errorf("attributes of <%s> are not separated by whitespace", n.name)
		}
		a := attr{pre: ws}
		i = p.pos
		for i < len(p.src) && !isSpace(p.src[i]) && p.src[i] != '=' && p.src[i] != '>' && !strings.HasPrefix(p.src[i:], "/>") {
			i++
		}
		a.name = p.advance(i - p.pos)
		if a.name == "" || strings.ContainsAny(a.name, "\"'<") {
			return nil, p.errorf("malformed <%s> tag", n.name)
		}
		if lower := strings.ToLower(a.name); seen[lower] {
			return nil, p.errorf("<%s> has the attribute %s twice", n.name, a.name)
		} else {
			seen[lower] = true
		}
		// A value follows "=", with optional whitespace around it.
		j := p.pos
		for j < len(p.src) && isSpace(p.src[j]) {
			j++
		}
		if j < len(p.src) && p.src[j] == '=' {
			j++
			for j < len(p.src) && isSpace(p.src[j]) {
				j++
			}
			if j >= len(p.src) {
				return nil, p.errorf("unterminated <%s> tag", n.name)
			}
			a.hasValue = true
			a.op = p.advance(j - p.pos)
			if q := p.src[p.pos]; q == '"' || q == '\'' {
				end := strings.IndexByte(p.src[p.pos+1:], q)
				if end < 0 {
					return nil, p.errorf("unterminated value of %s", a.name)
				}
				a.quote = string(q)
				p.advance(1)
				a.value = p.advance(end)
				p.advance(1)
			} else {
				k := p.pos
				for k < len(p.src) && !isSpace(p.src[k]) && p.src[k] != '>' {
					k++
				}
				a.value = p.advance(k - p.pos)
				if a.value == "" || strings.ContainsAny(a.value, "\"'<=`") || strings.HasSuffix(a.value, "/") {
					return nil, p.errorf("unquoted value of %s is not supported", a.name)
				}
			}
		}
		n.attrs = append(n.attrs, a)
	}
	n.rawOpen = p.src[start:p.pos]
	n.void = voidElements[strings.ToLower(n.name)]
	return n, nil
}

var entityName = regexp.MustCompile(`^(#[0-9]+|#[xX][0-9a-fA-F]+|[A-Za-z][A-Za-z0-9]*)`)

// decodeAttr is the text of a processed attribute's value: its
// character references decoded. Only references that end in ";" are
// decoded; one that a lenient HTML reader might or might not decode is
// refused.
func decodeAttr(s string) (string, error) {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '&')
		if i < 0 {
			b.WriteString(s)
			return b.String(), nil
		}
		b.WriteString(s[:i])
		s = s[i+1:]
		name := entityName.FindString(s)
		if name == "" {
			if strings.HasPrefix(s, "#") {
				return "", unsupported("character reference &%s", s)
			}
			b.WriteByte('&')
			continue
		}
		semi := strings.HasPrefix(s[len(name):], ";")
		ref := "&" + name + ";"
		switch {
		case !semi:
			if name[0] == '#' || html.UnescapeString("&"+name) != "&"+name {
				return "", unsupported("character reference &%s without \";\"", name)
			}
			b.WriteByte('&')
			continue
		case name[0] == '#':
			digits, base := name[1:], 10
			if digits[0] == 'x' || digits[0] == 'X' {
				digits, base = digits[1:], 16
			}
			c, err := strconv.ParseInt(digits, base, 32)
			if err != nil || c > 0x10FFFF || c < 0x20 && c != '\t' && c != '\n' && c != '\r' ||
				c >= 0x7F && c <= 0x9F || c >= 0xD800 && c <= 0xDFFF {
				return "", unsupported("character reference %s", ref)
			}
			b.WriteRune(rune(c))
		default:
			v := html.UnescapeString(ref)
			// A name the table does not hold may still decode by a
			// prefix that needs no ";" ("&ampx;").
			if v == ref || strings.HasSuffix(v, ";") && name != "semi" {
				return "", unsupported("character reference %s", ref)
			}
			b.WriteString(v)
		}
		s = s[len(name)+1:]
	}
}

// escapeHTML is Thymeleaf's escaping of text and attribute values
// (unbescape's HTML4 level 1): only the five markup-significant
// characters.
var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func escapeHTML(s string) string { return htmlEscaper.Replace(s) }
