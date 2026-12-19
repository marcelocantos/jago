// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"strings"
)

// The template reader. Thymeleaf's HTML mode keeps the bytes of every
// part of a template it does not process: tag text, the whitespace
// inside tags, quoting, comments and the DOCTYPE come out as written.
// So a node keeps its source text, and an attribute keeps the
// whitespace before it and its own text.

type nodeKind int

const (
	nText nodeKind = iota // text, comment or DOCTYPE: written as is
	nElem
)

type node struct {
	kind nodeKind
	text string // nText: the source text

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
	proc *processing
}

type attr struct {
	pre   string // whitespace before the attribute
	name  string
	raw   string // the attribute's source text, name included
	value string // unescaped; "" when the attribute has no value
	quote byte   // '"', '\'' or 0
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

// parseTemplate reads a whole template into a tree. Markup that is not
// balanced is an error: what Thymeleaf does with it is not modelled.
func parseTemplate(tpl *template, src string) ([]*node, error) {
	p := &parser{tpl: tpl, src: src, line: 1}
	root := &node{}
	stack := []*node{root}
	top := func() *node { return stack[len(stack)-1] }
	addText := func(s string) {
		if s == "" {
			return
		}
		kids := top().children
		if n := len(kids); n > 0 && kids[n-1].kind == nText {
			kids[n-1].text += s
			return
		}
		top().children = append(top().children, &node{kind: nText, text: s})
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
			if strings.HasPrefix(c, "<!--/*") {
				return nil, p.errorf("Thymeleaf parser-level or prototype-only comment is not supported")
			}
			addText(p.advance(len(c)))
		case strings.HasPrefix(rest, "<![CDATA["):
			return nil, p.errorf("CDATA section is not supported")
		case strings.HasPrefix(rest, "<!"), strings.HasPrefix(rest, "<?"):
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				return nil, p.errorf("unterminated declaration")
			}
			addText(p.advance(end + 1))
		case strings.HasPrefix(rest, "</") && len(rest) > 2 && isNameStart(rest[2]):
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				return nil, p.errorf("unterminated close tag")
			}
			name := strings.TrimSpace(rest[2:end])
			if len(stack) == 1 || top().name != name {
				return nil, p.errorf("close tag </%s> does not match the open element: unbalanced markup is not supported", name)
			}
			top().closeRaw = p.advance(end + 1)
			stack = stack[:len(stack)-1]
		case rest[0] == '<' && len(rest) > 1 && isNameStart(rest[1]):
			n, err := p.openTag()
			if err != nil {
				return nil, err
			}
			top().children = append(top().children, n)
			if n.void || n.selfClose {
				break
			}
			if rawTextElements[n.name] {
				end := strings.Index(p.src[p.pos:], "</"+n.name)
				if end < 0 {
					return nil, p.errorf("unterminated <%s>", n.name)
				}
				if body := p.advance(end); body != "" {
					if strings.Contains(body, "[[") || strings.Contains(body, "[(") {
						return nil, p.errorf("inlined expression in <%s> is not supported", n.name)
					}
					n.children = append(n.children, &node{kind: nText, text: body})
				}
			}
			stack = append(stack, n)
		default:
			end := strings.IndexByte(rest[1:], '<')
			if end < 0 {
				end = len(rest) - 1
			}
			text := p.advance(end + 1)
			if strings.Contains(text, "[[") || strings.Contains(text, "[(") {
				return nil, p.errorf("inlined expression [[...]] is not supported")
			}
			addText(text)
		}
	}
	if len(stack) != 1 {
		return nil, p.errorf("<%s> opened on line %d is never closed: unbalanced markup is not supported", top().name, top().line)
	}
	return root.children, nil
}

func isNameStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func (p *parser) openTag() (*node, error) {
	start := p.pos
	n := &node{kind: nElem, tpl: p.tpl, line: p.line}
	p.advance(1)
	i := p.pos
	for i < len(p.src) && !isSpace(p.src[i]) && p.src[i] != '>' && p.src[i] != '/' {
		i++
	}
	n.name = p.advance(i - p.pos)
	for {
		i = p.pos
		for i < len(p.src) && isSpace(p.src[i]) {
			i++
		}
		ws := p.advance(i - p.pos)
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
		if ws == "" && len(n.attrs) > 0 {
			return nil, p.errorf("attributes of <%s> are not separated by whitespace", n.name)
		}
		a := attr{pre: ws}
		astart := p.pos
		i = p.pos
		for i < len(p.src) && !isSpace(p.src[i]) && p.src[i] != '=' && p.src[i] != '>' && !strings.HasPrefix(p.src[i:], "/>") {
			i++
		}
		a.name = p.advance(i - p.pos)
		if a.name == "" {
			return nil, p.errorf("malformed <%s> tag", n.name)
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
			p.advance(j - p.pos)
			if q := p.src[p.pos]; q == '"' || q == '\'' {
				end := strings.IndexByte(p.src[p.pos+1:], q)
				if end < 0 {
					return nil, p.errorf("unterminated value of %s", a.name)
				}
				a.quote = q
				a.value = unescapeAttr(p.src[p.pos+1 : p.pos+1+end])
				p.advance(end + 2)
			} else {
				k := p.pos
				for k < len(p.src) && !isSpace(p.src[k]) && p.src[k] != '>' {
					k++
				}
				a.value = unescapeAttr(p.advance(k - p.pos))
			}
		}
		a.raw = p.src[astart:p.pos]
		n.attrs = append(n.attrs, a)
	}
	n.rawOpen = p.src[start:p.pos]
	n.void = voidElements[strings.ToLower(n.name)]
	return n, nil
}

var attrUnescaper = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&apos;", "'", "&amp;", "&")

func unescapeAttr(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	return attrUnescaper.Replace(s)
}

// escapeHTML is Thymeleaf's escaping of text and attribute values
// (unbescape's HTML4 level 1): only the five markup-significant
// characters.
var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func escapeHTML(s string) string { return htmlEscaper.Replace(s) }
