// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

type eventID int

const (
	evAlias eventID = iota
	evDocumentEnd
	evDocumentStart
	evMappingEnd
	evMappingStart
	evScalar
	evSequenceEnd
	evSequenceStart
	evStreamEnd
	evStreamStart
)

type event struct {
	id         eventID
	start, end mark

	anchor string // "" means none
	tag    string // valid if hasTag
	hasTag bool

	implicit bool // scalar: plain-implicit; collection: implicit
	value    string
	style    byte // scalar style; 0 plain
	flow     bool
}

type parseState int

const (
	psStreamStart parseState = iota
	psImplicitDocumentStart
	psDocumentStart
	psDocumentEnd
	psDocumentContent
	psBlockNode
	psBlockSequenceFirstEntry
	psBlockSequenceEntryKey
	psBlockSequenceEntryValue
	psIndentlessSequenceEntryKey
	psIndentlessSequenceEntryValue
	psBlockMappingFirstKey
	psBlockMappingKey
	psBlockMappingValue
	psFlowSequenceFirstEntry
	psFlowSequenceEntry
	psFlowSequenceEntryMappingKey
	psFlowSequenceEntryMappingValue
	psFlowSequenceEntryMappingEnd
	psFlowMappingFirstKey
	psFlowMappingKey
	psFlowMappingValue
	psFlowMappingEmptyValue
	psNone // state = null: the stream is finished
)

// production is a parser state with the parameters SnakeYAML's Production
// objects carry.
type production struct {
	kind  parseState
	first bool // flow entries/keys: first
	mark  mark // block entry value productions: end mark of the BLOCK-ENTRY token
}

// parser is ParserImpl.
type parser struct {
	sc      *scanner
	current *event
	states  []production
	marks   []mark
	state   production

	// VersionTagsTuple. SnakeYAML copies the whole tag handle map for every
	// document, which is quadratic when handles accumulate (they persist
	// across documents). The same behaviour needs only: the handles other
	// than "!" and "!!" (which persist), and this document's "!" and "!!".
	hasVersion      bool // getVersion() != null
	extraHandles    map[string]string
	bangPrefix      string
	bangBangPrefix  string
	bangDefined     bool // "!" was defined by a %TAG directive of this document
	bangBangDefined bool
}

const defaultTagPrefix = "tag:yaml.org,2002:"

func newParser(sc *scanner) *parser {
	return &parser{
		sc:             sc,
		state:          production{kind: psStreamStart},
		extraHandles:   map[string]string{},
		bangPrefix:     "!",
		bangBangPrefix: defaultTagPrefix,
	}
}

func (p *parser) peekEvent() *event {
	if p.current == nil && p.state.kind != psNone {
		p.current = p.produce()
	}
	return p.current
}

func (p *parser) checkEvent(id eventID) bool {
	p.peekEvent()
	return p.current != nil && p.current.id == id
}

func (p *parser) getEvent() *event {
	p.peekEvent()
	e := p.current
	p.current = nil
	return e
}

func (p *parser) pushState(kind parseState) { p.states = append(p.states, production{kind: kind}) }

func (p *parser) pushStateFirst(kind parseState, first bool) {
	p.states = append(p.states, production{kind: kind, first: first})
}

func (p *parser) popState() production {
	s := p.states[len(p.states)-1]
	p.states = p.states[:len(p.states)-1]
	return s
}

func (p *parser) pushMark(m mark) { p.marks = append(p.marks, m) }

func (p *parser) popMark() mark {
	m := p.marks[len(p.marks)-1]
	p.marks = p.marks[:len(p.marks)-1]
	return m
}

func parserError(context string, ctx *mark, problem string, at mark) *Error {
	return markedError("ParserException", context, ctx, problem, at)
}

func (p *parser) tokenDesc(t *token) string { return tokenDescription[t.id] }

// produce runs the current Production.
func (p *parser) produce() *event {
	sc := p.sc
	st := p.state
	switch st.kind {
	case psStreamStart:
		t := sc.getToken()
		p.state = production{kind: psImplicitDocumentStart}
		return &event{id: evStreamStart, start: t.start, end: t.end}

	case psImplicitDocumentStart:
		if !sc.checkToken(tokDirective, tokDocumentStart, tokStreamEnd) {
			t := sc.peekToken()
			e := &event{id: evDocumentStart, start: t.start, end: t.start}
			p.pushState(psDocumentEnd)
			p.state = production{kind: psBlockNode}
			return e
		}
		return p.parseDocumentStart()

	case psDocumentStart:
		return p.parseDocumentStart()

	case psDocumentEnd:
		t := sc.peekToken()
		startMark := t.start
		endMark := startMark
		if sc.checkToken(tokDocumentEnd) {
			t = sc.getToken()
			endMark = t.end
		}
		p.state = production{kind: psDocumentStart}
		return &event{id: evDocumentEnd, start: startMark, end: endMark}

	case psDocumentContent:
		if sc.checkToken(tokDirective, tokDocumentStart, tokDocumentEnd, tokStreamEnd) {
			e := p.processEmptyScalar(sc.peekToken().start)
			p.state = p.popState()
			return e
		}
		return p.parseNode(true, false)

	case psBlockNode:
		return p.parseNode(true, false)

	case psBlockSequenceFirstEntry:
		t := sc.getToken()
		p.pushMark(t.start)
		return p.produceState(production{kind: psBlockSequenceEntryKey})

	case psBlockSequenceEntryKey:
		if sc.checkToken(tokBlockEntry) {
			t := sc.getToken()
			return p.produceState(production{kind: psBlockSequenceEntryValue, mark: t.end})
		}
		if !sc.checkToken(tokBlockEnd) {
			t := sc.peekToken()
			ctx := p.popMark()
			throw(parserError("while parsing a block collection", &ctx,
				"expected <block end>, but found '"+p.tokenDesc(t)+"'", t.start))
		}
		t := sc.getToken()
		e := &event{id: evSequenceEnd, start: t.start, end: t.end}
		p.state = p.popState()
		p.popMark()
		return e

	case psBlockSequenceEntryValue:
		if !sc.checkToken(tokBlockEntry, tokBlockEnd) {
			p.pushState(psBlockSequenceEntryKey)
			return p.parseNode(true, false)
		}
		p.state = production{kind: psBlockSequenceEntryKey}
		return p.processEmptyScalar(st.mark)

	case psIndentlessSequenceEntryKey:
		if sc.checkToken(tokBlockEntry) {
			t := sc.getToken()
			return p.produceState(production{kind: psIndentlessSequenceEntryValue, mark: t.end})
		}
		t := sc.peekToken()
		e := &event{id: evSequenceEnd, start: t.start, end: t.end}
		p.state = p.popState()
		return e

	case psIndentlessSequenceEntryValue:
		if !sc.checkToken(tokBlockEntry, tokKey, tokValue, tokBlockEnd) {
			p.pushState(psIndentlessSequenceEntryKey)
			return p.parseNode(true, false)
		}
		p.state = production{kind: psIndentlessSequenceEntryKey}
		return p.processEmptyScalar(st.mark)

	case psBlockMappingFirstKey:
		t := sc.getToken()
		p.pushMark(t.start)
		return p.produceState(production{kind: psBlockMappingKey})

	case psBlockMappingKey:
		if sc.checkToken(tokKey) {
			t := sc.getToken()
			if !sc.checkToken(tokKey, tokValue, tokBlockEnd) {
				p.pushState(psBlockMappingValue)
				return p.parseNode(true, true)
			}
			p.state = production{kind: psBlockMappingValue}
			return p.processEmptyScalar(t.end)
		}
		if !sc.checkToken(tokBlockEnd) {
			t := sc.peekToken()
			ctx := p.popMark()
			throw(parserError("while parsing a block mapping", &ctx,
				"expected <block end>, but found '"+p.tokenDesc(t)+"'", t.start))
		}
		t := sc.getToken()
		e := &event{id: evMappingEnd, start: t.start, end: t.end}
		p.state = p.popState()
		p.popMark()
		return e

	case psBlockMappingValue:
		if sc.checkToken(tokValue) {
			t := sc.getToken()
			if !sc.checkToken(tokKey, tokValue, tokBlockEnd) {
				p.pushState(psBlockMappingKey)
				return p.parseNode(true, true)
			}
			p.state = production{kind: psBlockMappingKey}
			return p.processEmptyScalar(t.end)
		} else if sc.checkToken(tokScalar) {
			p.pushState(psBlockMappingKey)
			return p.parseNode(true, true)
		}
		p.state = production{kind: psBlockMappingKey}
		t := sc.peekToken()
		return p.processEmptyScalar(t.start)

	case psFlowSequenceFirstEntry:
		t := sc.getToken()
		p.pushMark(t.start)
		return p.produceState(production{kind: psFlowSequenceEntry, first: true})

	case psFlowSequenceEntry:
		if !sc.checkToken(tokFlowSequenceEnd) {
			if !st.first {
				if sc.checkToken(tokFlowEntry) {
					sc.getToken()
				} else {
					t := sc.peekToken()
					ctx := p.popMark()
					throw(parserError("while parsing a flow sequence", &ctx,
						"expected ',' or ']', but got "+p.tokenDesc(t), t.start))
				}
			}
			if sc.checkToken(tokKey) {
				t := sc.peekToken()
				e := &event{id: evMappingStart, implicit: true, start: t.start, end: t.end, flow: true}
				p.state = production{kind: psFlowSequenceEntryMappingKey}
				return e
			} else if !sc.checkToken(tokFlowSequenceEnd) {
				p.pushStateFirst(psFlowSequenceEntry, false)
				return p.parseNode(false, false)
			}
		}
		t := sc.getToken()
		e := &event{id: evSequenceEnd, start: t.start, end: t.end}
		p.state = p.popState()
		p.popMark()
		return e

	case psFlowSequenceEntryMappingKey:
		t := sc.getToken()
		if !sc.checkToken(tokValue, tokFlowEntry, tokFlowSequenceEnd) {
			p.pushState(psFlowSequenceEntryMappingValue)
			return p.parseNode(false, false)
		}
		p.state = production{kind: psFlowSequenceEntryMappingValue}
		return p.processEmptyScalar(t.end)

	case psFlowSequenceEntryMappingValue:
		if sc.checkToken(tokValue) {
			t := sc.getToken()
			if !sc.checkToken(tokFlowEntry, tokFlowSequenceEnd) {
				p.pushState(psFlowSequenceEntryMappingEnd)
				return p.parseNode(false, false)
			}
			p.state = production{kind: psFlowSequenceEntryMappingEnd}
			return p.processEmptyScalar(t.end)
		}
		p.state = production{kind: psFlowSequenceEntryMappingEnd}
		t := sc.peekToken()
		return p.processEmptyScalar(t.start)

	case psFlowSequenceEntryMappingEnd:
		p.state = production{kind: psFlowSequenceEntry, first: false}
		t := sc.peekToken()
		return &event{id: evMappingEnd, start: t.start, end: t.end}

	case psFlowMappingFirstKey:
		t := sc.getToken()
		p.pushMark(t.start)
		return p.produceState(production{kind: psFlowMappingKey, first: true})

	case psFlowMappingKey:
		if !sc.checkToken(tokFlowMappingEnd) {
			if !st.first {
				if sc.checkToken(tokFlowEntry) {
					sc.getToken()
				} else {
					t := sc.peekToken()
					ctx := p.popMark()
					throw(parserError("while parsing a flow mapping", &ctx,
						"expected ',' or '}', but got "+p.tokenDesc(t), t.start))
				}
			}
			if sc.checkToken(tokKey) {
				t := sc.getToken()
				if !sc.checkToken(tokValue, tokFlowEntry, tokFlowMappingEnd) {
					p.pushState(psFlowMappingValue)
					return p.parseNode(false, false)
				}
				p.state = production{kind: psFlowMappingValue}
				return p.processEmptyScalar(t.end)
			} else if !sc.checkToken(tokFlowMappingEnd) {
				p.pushState(psFlowMappingEmptyValue)
				return p.parseNode(false, false)
			}
		}
		t := sc.getToken()
		e := &event{id: evMappingEnd, start: t.start, end: t.end}
		p.popMark()
		p.state = p.popState()
		return e

	case psFlowMappingValue:
		if sc.checkToken(tokValue) {
			t := sc.getToken()
			if !sc.checkToken(tokFlowEntry, tokFlowMappingEnd) {
				p.pushStateFirst(psFlowMappingKey, false)
				return p.parseNode(false, false)
			}
			p.state = production{kind: psFlowMappingKey, first: false}
			return p.processEmptyScalar(t.end)
		}
		p.state = production{kind: psFlowMappingKey, first: false}
		t := sc.peekToken()
		return p.processEmptyScalar(t.start)

	case psFlowMappingEmptyValue:
		p.state = production{kind: psFlowMappingKey, first: false}
		return p.processEmptyScalar(sc.peekToken().start)
	}
	panic("snakeyaml: parser in an impossible state")
}

// produceState is `return new Production(...).produce()`: it runs another
// production without making it the parser's state first.
func (p *parser) produceState(next production) *event {
	p.state = next
	return p.produce()
}

// parseDocumentStart is ParseDocumentStart.produce().
func (p *parser) parseDocumentStart() *event {
	sc := p.sc
	for sc.checkToken(tokDocumentEnd) {
		sc.getToken()
	}
	if !sc.checkToken(tokStreamEnd) {
		sc.r.documentIndex = 0
		t := sc.peekToken()
		startMark := t.start
		p.processDirectives()
		if !sc.checkToken(tokStreamEnd) {
			if !sc.checkToken(tokDocumentStart) {
				t := sc.peekToken()
				throw(parserError("", nil, "expected '<document start>', but found '"+p.tokenDesc(t)+"'", t.start))
			}
			t = sc.getToken()
			e := &event{id: evDocumentStart, start: startMark, end: t.end, implicit: false}
			p.pushState(psDocumentEnd)
			p.state = production{kind: psDocumentContent}
			return e
		}
	}
	t := sc.getToken()
	e := &event{id: evStreamEnd, start: t.start, end: t.end}
	if len(p.states) > 0 {
		throw(yamlException("Unexpected end of stream. States left"))
	}
	if len(p.marks) > 0 {
		throw(yamlException("Unexpected end of stream. Marks left"))
	}
	p.state = production{kind: psNone}
	return e
}

func (p *parser) processDirectives() {
	sc := p.sc
	// Handles added by earlier documents are kept; "!" and "!!" start afresh.
	p.bangPrefix, p.bangBangPrefix = "!", defaultTagPrefix
	p.bangDefined, p.bangBangDefined = false, false
	p.hasVersion = false
	for sc.checkToken(tokDirective) {
		t := sc.getToken()
		switch t.value {
		case "YAML":
			if p.hasVersion {
				throw(parserError("", nil, "found duplicate YAML directive", t.start))
			}
			if t.major != 1 {
				throw(parserError("", nil, "found incompatible YAML document (version 1.* is required)", t.start))
			}
			p.hasVersion = true
		case "TAG":
			dup := false
			switch t.tagHandle {
			case "!":
				dup = p.bangDefined
			case "!!":
				dup = p.bangBangDefined
			default:
				_, dup = p.extraHandles[t.tagHandle]
			}
			if dup {
				throw(parserError("", nil, "duplicate tag handle "+t.tagHandle, t.start))
			}
			switch t.tagHandle {
			case "!":
				p.bangDefined, p.bangPrefix = true, t.tagPrefix
			case "!!":
				p.bangBangDefined, p.bangBangPrefix = true, t.tagPrefix
			default:
				p.extraHandles[t.tagHandle] = t.tagPrefix
			}
		}
	}
}

// tagHandlePrefix looks a handle up in VersionTagsTuple.getTags().
func (p *parser) tagHandlePrefix(handle string) (string, bool) {
	switch handle {
	case "!":
		return p.bangPrefix, true
	case "!!":
		return p.bangBangPrefix, true
	}
	prefix, ok := p.extraHandles[handle]
	return prefix, ok
}

// parseNode is ParserImpl.parseNode.
func (p *parser) parseNode(block, indentlessSequence bool) *event {
	sc := p.sc
	if sc.checkToken(tokAlias) {
		t := sc.getToken()
		p.state = p.popState()
		return &event{id: evAlias, anchor: t.value, start: t.start, end: t.end}
	}
	var anchor string
	var startMark, endMark, tagMark mark
	haveStart := false
	var tagTok *token
	if sc.checkToken(tokAnchor) {
		t := sc.getToken()
		startMark, endMark, haveStart = t.start, t.end, true
		anchor = t.value
		if sc.checkToken(tokTag) {
			tt := sc.getToken()
			tagMark = tt.start
			endMark = tt.end
			tagTok = tt
		}
	} else if sc.checkToken(tokTag) {
		tt := sc.getToken()
		startMark, haveStart = tt.start, true
		tagMark = startMark
		endMark = tt.end
		tagTok = tt
		if sc.checkToken(tokAnchor) {
			t := sc.getToken()
			endMark = t.end
			anchor = t.value
		}
	}
	tag := ""
	hasTag := false
	if tagTok != nil {
		hasTag = true
		if tagTok.hasHandle {
			prefix, ok := p.tagHandlePrefix(tagTok.handle)
			if !ok {
				throw(parserError("while parsing a node", &startMark, "found undefined tag handle "+tagTok.handle, tagMark))
			}
			tag = prefix + tagTok.suffix
		} else {
			tag = tagTok.suffix
		}
	}
	if !haveStart {
		startMark = sc.peekToken().start
		endMark = startMark
	}
	implicit := !hasTag || tag == "!"
	if indentlessSequence && sc.checkToken(tokBlockEntry) {
		endMark = sc.peekToken().end
		p.state = production{kind: psIndentlessSequenceEntryKey}
		return &event{id: evSequenceStart, anchor: anchor, tag: tag, hasTag: hasTag, implicit: implicit, start: startMark, end: endMark}
	}
	switch {
	case sc.checkToken(tokScalar):
		t := sc.getToken()
		endMark = t.end
		// ImplicitTuple: (plain, non-plain). Only the first part is read.
		plainImplicit := t.plain && !hasTag || hasTag && tag == "!"
		e := &event{id: evScalar, anchor: anchor, tag: tag, hasTag: hasTag, implicit: plainImplicit, value: t.value, style: t.style, start: startMark, end: endMark}
		p.state = p.popState()
		return e
	case sc.checkToken(tokFlowSequenceStart):
		endMark = sc.peekToken().end
		p.state = production{kind: psFlowSequenceFirstEntry}
		return &event{id: evSequenceStart, anchor: anchor, tag: tag, hasTag: hasTag, implicit: implicit, start: startMark, end: endMark, flow: true}
	case sc.checkToken(tokFlowMappingStart):
		endMark = sc.peekToken().end
		p.state = production{kind: psFlowMappingFirstKey}
		return &event{id: evMappingStart, anchor: anchor, tag: tag, hasTag: hasTag, implicit: implicit, start: startMark, end: endMark, flow: true}
	case block && sc.checkToken(tokBlockSequenceStart):
		endMark = sc.peekToken().start
		p.state = production{kind: psBlockSequenceFirstEntry}
		return &event{id: evSequenceStart, anchor: anchor, tag: tag, hasTag: hasTag, implicit: implicit, start: startMark, end: endMark}
	case block && sc.checkToken(tokBlockMappingStart):
		endMark = sc.peekToken().start
		p.state = production{kind: psBlockMappingFirstKey}
		return &event{id: evMappingStart, anchor: anchor, tag: tag, hasTag: hasTag, implicit: implicit, start: startMark, end: endMark}
	case anchor != "" || hasTag:
		// Empty scalars are allowed even if a tag or an anchor is specified.
		e := &event{id: evScalar, anchor: anchor, tag: tag, hasTag: hasTag, implicit: implicit, value: "", style: 0, start: startMark, end: endMark}
		p.state = p.popState()
		return e
	}
	t := sc.peekToken()
	kind := "flow"
	if block {
		kind = "block"
	}
	throw(parserError("while parsing a "+kind+" node", &startMark,
		"expected the node content, but found '"+p.tokenDesc(t)+"'", t.start))
	return nil
}

func (p *parser) processEmptyScalar(m mark) *event {
	return &event{id: evScalar, implicit: true, value: "", style: 0, start: m, end: m}
}
