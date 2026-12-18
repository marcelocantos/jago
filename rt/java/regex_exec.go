// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math"

// The backtracking machine for java.util.regex programs. It keeps its
// own stack of choice points and undo records, so a deep backtrack costs
// heap, not Go stack. Provenance is in regex_class.go.

const (
	eRestore  = iota // regs[a] = b
	eRestore2        // regs[a] = b and regs[a+1] = pos
	eAlt             // resume at pc with pos
	eRepG            // greedy atom repeat: give back one atom
	eRepL            // lazy atom repeat: take one more atom
	eLoopBody        // lazy loop: enter the body
	eDetG            // greedy opDetLoop: give back one iteration
	eDetL            // lazy opDetLoop: take one more iteration
)

type rxEntry struct {
	kind uint8
	pc   int32
	pos  int32
	a, b int32
}

type rxMachine struct {
	prog       *rxProg
	text       []uint16
	from, to   int
	regs       []int32
	stack      []rxEntry
	hitEnd     bool
	requireEnd bool
	oldLast    int
	acceptEnd  bool    // matches(): the match must end at 'to'
	aux        []int32 // iteration boundaries of the opDetLoops in flight
	seen       []uint32
	gen        uint32
}

// failedBefore reports whether this search already stood at loop slot at pos
// (and so already failed from there: a state is revisited only after the
// search below it was given up), and notes the visit if not.
func (m *rxMachine) failedBefore(slot, pos int) bool {
	n := len(m.text) + 1
	if len(m.seen) != m.prog.nmemo*n {
		m.seen = make([]uint32, m.prog.nmemo*n)
	}
	i := slot*n + pos
	if m.seen[i] == m.gen {
		return true
	}
	m.seen[i] = m.gen
	return false
}

func rxIsHigh(u uint16) bool { return u >= 0xD800 && u <= 0xDBFF }
func rxIsLow(u uint16) bool  { return u >= 0xDC00 && u <= 0xDFFF }

func (m *rxMachine) readCP(pos int) (rune, int) {
	u := m.text[pos]
	if rxIsHigh(u) && pos+1 < len(m.text) && rxIsLow(m.text[pos+1]) {
		return (rune(u)-0xD800)<<10 + (rune(m.text[pos+1]) - 0xDC00) + 0x10000, 2
	}
	return rune(u), 1
}

// cpBefore is the code point that ends at pos.
func (m *rxMachine) cpBefore(pos int) (rune, int) {
	u := m.text[pos-1]
	if rxIsLow(u) && pos-2 >= 0 && rxIsHigh(m.text[pos-2]) {
		return (rune(m.text[pos-2])-0xD800)<<10 + (rune(u) - 0xDC00) + 0x10000, 2
	}
	return rune(u), 1
}

// resetRegs unsets every capture: once per search, not per attempt (the
// JVM does not clear a group that an earlier attempt of the same search
// left set by one of the constructs that cut).
func (m *rxMachine) resetRegs() {
	p := m.prog
	if m.gen++; m.gen == 0 { // a wrap: forget every mark
		clear(m.seen)
		m.gen = 1
	}
	for i := 0; i < p.capEnd+p.ngroups+1; i++ {
		m.regs[i] = -1
	}
	for g := 0; g <= p.ngroups; g++ {
		m.regs[p.freezeBase+g] = 0
	}
	for k := 0; k < p.nloops; k++ {
		m.regs[p.loopBase+2*k] = 0
		m.regs[p.loopBase+2*k+1] = -1
	}
	m.stack = m.stack[:0]
}

// detCapture records the last iteration (start to end) of a counted loop
// over a capture group, count iterations in all. The JVM freezes such a
// group once a loop over it has taken more than its minimum: when an outer
// loop runs the inner one again, its later iterations no longer reach the
// group, which keeps what the first such run left (nested groups are not
// frozen). Backtracking unsets the freeze like any capture.
func (m *rxMachine) detCapture(in *rxInst, count, start, end int32) {
	g := int(in.n)
	fr := m.prog.freezeBase + g
	if m.regs[fr] != 0 {
		return
	}
	m.setReg(2*g, start)
	m.setReg(2*g+1, end)
	if count > in.min && in.mode != modeLazy {
		m.setReg(fr, 1)
	}
}

func (m *rxMachine) setReg(i int, v int32) {
	m.stack = append(m.stack, rxEntry{kind: eRestore, a: int32(i), b: m.regs[i]})
	m.regs[i] = v
}

// cut drops the choice points and the undo records above base: what a
// sub-match settled stays settled. In particular a group that a look-
// around, an atomic group or a possessive loop captured is not unset if
// the rest of the pattern later fails (the JVM leaves it set).
func (m *rxMachine) cut(base int) { m.stack = m.stack[:base] }

// cutScope is cut for a nested run (look-around, atomic group, possessive
// iteration): captures leak as with cut, but a freeze set inside the run
// is dropped, since the JVM does not carry it past the run.
func (m *rxMachine) cutScope(base int) {
	if fb, n := m.prog.freezeBase, m.prog.ngroups+1; m.prog.hasFreeze {
		for i := len(m.stack) - 1; i >= base; i-- {
			if e := m.stack[i]; e.kind == eRestore && int(e.a) >= fb && int(e.a) < fb+n {
				m.regs[e.a] = e.b
			}
		}
	}
	m.stack = m.stack[:base]
}

// unwind undoes everything above base.
func (m *rxMachine) unwind(base int) {
	for len(m.stack) > base {
		e := m.stack[len(m.stack)-1]
		m.stack = m.stack[:len(m.stack)-1]
		switch e.kind {
		case eRestore:
			m.regs[e.a] = e.b
		case eRestore2:
			m.regs[e.a], m.regs[e.a+1] = e.b, e.pos
		}
	}
}

func (m *rxMachine) isWordCP(cp rune, ucc bool) bool {
	if ucc {
		return rxWordU(cp)
	}
	return rxIsASCIIWord(cp)
}

var (
	rxLetterP = rxCategoryMust("L")
	rxDigitP  = rxCategoryMust("Nd")
	rxMarkNsP = rxCategoryMust("Mn")
)

// wordAt is whether the code point cp that starts at pos is a word
// character for \b: a word character, or a non-spacing mark that follows
// a letter or digit (possibly through other marks).
func (m *rxMachine) wordAt(cp rune, pos int, ucc bool) bool {
	if m.isWordCP(cp, ucc) {
		return true
	}
	if !rxMarkNsP(cp) {
		return false
	}
	// The scan back reads single UTF-16 units: a supplementary letter before
	// the mark is two surrogates, neither a letter, so it does not count.
	for p := pos; p > m.from; {
		p--
		c := rune(m.text[p])
		if rxLetterP(c) || rxDigitP(c) {
			return true
		}
		if !rxMarkNsP(c) {
			return false
		}
	}
	return false
}

func (m *rxMachine) boundary(pos int, ucc bool) bool {
	left, right := false, false
	if pos > m.from {
		cp, w := m.cpBefore(pos)
		left = m.wordAt(cp, pos-w, ucc)
	}
	if pos < m.to {
		cp, _ := m.readCP(pos)
		right = m.wordAt(cp, pos, ucc)
	} else {
		m.hitEnd = true
		m.requireEnd = true
	}
	return left != right
}

func (m *rxMachine) dollar(pos int, multiline, unix bool) bool {
	to := m.to
	t := m.text
	if unix {
		if pos < to {
			if t[pos] != '\n' || (!multiline && pos != to-1) {
				return false
			}
			if multiline {
				return true
			}
		}
		m.hitEnd = true
		m.requireEnd = true
		return true
	}
	if !multiline {
		if pos < to-2 {
			return false
		}
		if pos == to-2 && (t[pos] != '\r' || t[pos+1] != '\n') {
			return false
		}
	}
	if pos < to {
		ch := t[pos]
		switch {
		case ch == '\n':
			if pos > 0 && t[pos-1] == '\r' {
				return false
			}
			if multiline {
				return true
			}
		case ch == '\r' || ch == 0x85 || ch|1 == 0x2029:
			if multiline {
				return true
			}
		default:
			return false
		}
	}
	m.hitEnd = true
	m.requireEnd = true
	return true
}

func (m *rxMachine) caret(pos int, unix bool) bool {
	if pos == m.to {
		m.hitEnd = true
		return false
	}
	if pos > m.from {
		ch := m.text[pos-1]
		if unix {
			return ch == '\n'
		}
		if ch != '\n' && ch != '\r' && ch|1 != 0x2029 && ch != 0x85 {
			return false
		}
		if ch == '\r' && m.text[pos] == '\n' {
			return false
		}
	}
	return true
}

func (m *rxMachine) assert(in *rxInst, pos int) bool {
	unix := in.flags&PatternUnixLines != 0
	switch in.n {
	case asBol, asBeginInput:
		return pos == m.from
	case asBolMulti:
		return m.caret(pos, unix)
	case asEol, asEndInputZ:
		return m.dollar(pos, false, unix)
	case asEolMulti:
		return m.dollar(pos, true, unix)
	case asEndInput:
		if pos == m.to {
			m.hitEnd = true
			return true
		}
		return false
	case asLastMatch:
		return pos == m.oldLast
	case asWordB:
		return m.boundary(pos, in.flags&PatternUnicodeClass != 0)
	case asNonWordB:
		return !m.boundary(pos, in.flags&PatternUnicodeClass != 0)
	}
	return false
}

// atom matches one repetition atom at pos and returns the width taken,
// 0 for no match.
func (m *rxMachine) atom(in *rxInst, pos int) int {
	if pos < m.to && m.text[pos] < 128 {
		if in.asc[m.text[pos]] {
			return 1
		}
		return 0
	}
	if pos >= m.to {
		m.hitEnd = true
		return 0
	}
	cp, w := m.readCP(pos)
	if pos+w > m.to {
		return 0
	}
	ok := false
	switch in.atom {
	case opChar:
		ok = cp == in.cp
	case opCharFold:
		ok = rxLitMatch(int(in.fold), in.cp, cp)
	case opDot:
		ok = in.flags&PatternDotall != 0 || !rxIsLineTerm(cp, in.flags&PatternUnixLines != 0)
	case opSet:
		ok = in.pred(cp)
	}
	if !ok {
		return 0
	}
	return w
}

func (m *rxMachine) backref(in *rxInst, pos int) int {
	if int(in.n) > m.prog.ngroups {
		return -1
	}
	s, e := int(m.regs[2*in.n]), int(m.regs[2*in.n+1])
	if s < 0 {
		return -1
	}
	size := e - s
	if pos+size > m.to {
		m.hitEnd = true
		return -1
	}
	if in.fold == foldNone {
		for i := 0; i < size; i++ {
			if m.text[pos+i] != m.text[s+i] {
				return -1
			}
		}
		return pos + size
	}
	x, j := pos, s
	for j < e {
		c1, w1 := m.readCP(x)
		c2, w2 := m.readCP(j)
		if c1 != c2 {
			if in.fold == foldUnicode {
				u1, u2 := toUpperRune(c1), toUpperRune(c2)
				if u1 != u2 && toLowerRune(u1) != toLowerRune(u2) {
					return -1
				}
			} else if rxFoldASCII(c1) != rxFoldASCII(c2) {
				return -1
			}
		}
		x += w1
		j += w2
	}
	return x
}

// run executes the program from pc at pos until a match or subend
// instruction. mustEnd >= 0 requires the sub-match to end there. It
// returns the end position and true on success, leaving the choice
// points above the entry height; on failure everything is undone.
func (m *rxMachine) run(pc int, pos int, mustEnd int) (int, bool) {
	base := len(m.stack)
	insts := m.prog.insts
	lb := m.prog.loopBase
	for {
		in := &insts[pc]
		fail := false
		switch in.op {
		case opMatch:
			if m.acceptEnd && pos != m.to {
				fail = true
				break
			}
			return pos, true
		case opSubEnd:
			if mustEnd >= 0 && pos != mustEnd {
				fail = true
				break
			}
			return pos, true
		case opChar, opCharFold, opDot, opSet:
			if pos < m.to && m.text[pos] < 128 {
				if !in.asc[m.text[pos]] {
					fail = true
					break
				}
				pos++
				pc++
				break
			}
			if pos >= m.to {
				m.hitEnd = true
				fail = true
				break
			}
			cp, w := m.readCP(pos)
			if pos+w > m.to {
				fail = true
				break
			}
			ok := false
			switch in.op {
			case opChar:
				ok = cp == in.cp
			case opCharFold:
				ok = rxLitMatch(int(in.fold), in.cp, cp)
			case opDot:
				ok = in.flags&PatternDotall != 0 || !rxIsLineTerm(cp, in.flags&PatternUnixLines != 0)
			case opSet:
				ok = in.pred(cp)
			}
			if !ok {
				fail = true
				break
			}
			pos += w
			pc++
		case opLineBreak:
			if pos >= m.to {
				m.hitEnd = true
				fail = true
				break
			}
			ch := m.text[pos]
			switch {
			case ch == '\r':
				if pos+1 < m.to {
					if m.text[pos+1] == '\n' {
						m.stack = append(m.stack, rxEntry{kind: eAlt, pc: int32(pc + 1), pos: int32(pos + 1)})
						pos += 2
						pc++
						break
					}
				} else {
					m.hitEnd = true
				}
				pos++
				pc++
			case ch == '\n' || ch == 0x0B || ch == 0x0C || ch == 0x85 || ch == 0x2028 || ch == 0x2029:
				pos++
				pc++
			default:
				fail = true
			}
		case opSplit:
			m.stack = append(m.stack, rxEntry{kind: eAlt, pc: in.b, pos: int32(pos)})
			pc = int(in.a)
		case opJmp:
			pc = int(in.a)
		case opGOpen:
			m.setReg(m.prog.tmpBase+int(in.n), int32(pos))
			pc++
		case opGClose:
			g := 2 * int(in.n)
			m.stack = append(m.stack, rxEntry{kind: eRestore2, a: int32(g), b: m.regs[g], pos: m.regs[g+1]})
			m.regs[g], m.regs[g+1] = m.regs[m.prog.tmpBase+int(in.n)], int32(pos)
			pc++
		case opAssert:
			if !m.assert(in, pos) {
				fail = true
				break
			}
			pc++
		case opBackref:
			np := m.backref(in, pos)
			if np < 0 {
				fail = true
				break
			}
			pos = np
			pc++
		case opLoopInit:
			cb := lb + 2*int(in.n)
			m.setReg(cb, 0)
			m.setReg(cb+1, -1)
			pc++
		case opLoopHead:
			cb := lb + 2*int(in.n)
			cnt, last := m.regs[cb], m.regs[cb+1]
			switch {
			case last == int32(pos):
				// The iteration that just ended consumed nothing: leave the
				// loop for what follows, whatever the count so far.
				pc = int(in.a)
			case cnt < in.min:
				m.setReg(cb+1, int32(pos))
				pc++
			case cnt >= in.max:
				pc = int(in.a)
			case in.b != 0 && m.failedBefore(int(in.b)-1, pos):
				fail = true
			case in.mode == modeGreedy:
				m.stack = append(m.stack, rxEntry{kind: eAlt, pc: in.a, pos: int32(pos)})
				m.setReg(cb+1, int32(pos))
				pc++
			default:
				m.stack = append(m.stack, rxEntry{kind: eLoopBody, pc: int32(pc + 1), pos: int32(pos), a: int32(cb + 1)})
				pc = int(in.a)
			}
		case opLoopTail:
			cb := lb + 2*int(in.n)
			m.setReg(cb, m.regs[cb]+1)
			pc = int(in.a)
		case opRepAtom:
			start := pos
			count := int32(0)
			p := pos
			for count < in.min {
				w := m.atom(in, p)
				if w == 0 {
					fail = true
					break
				}
				p += w
				count++
			}
			if fail {
				break
			}
			minPos := p
			switch in.mode {
			case modeLazy:
				if count < in.max {
					m.stack = append(m.stack, rxEntry{kind: eRepL, pc: int32(pc), pos: int32(p), a: count})
				}
			default:
				for count < in.max {
					w := m.atom(in, p)
					if w == 0 {
						break
					}
					p += w
					count++
				}
				if in.mode == modeGreedy && p > minPos {
					m.stack = append(m.stack, rxEntry{kind: eRepG, pc: int32(pc + 1), pos: int32(p), a: int32(minPos), b: int32(start)})
				}
			}
			pos = p
			pc++
		case opLook:
			startPos := pos
			b0 := len(m.stack)
			matched := false
			if !in.behind {
				if in.neg && pos >= m.to {
					// More input could still make a negative lookahead fail.
					m.requireEnd = true
				}
				_, matched = m.run(pc+1, pos, -1)
			} else {
				if in.cpMode {
					matched = m.lookBehindCP(in, pc, pos)
				} else {
					lo := int(int32(pos) - in.max) // 32-bit, as the study counted it
					if lo < m.from {
						lo = m.from
					}
					for j := int(int32(pos) - in.min); !matched && j >= lo; j-- {
						_, matched = m.run(pc+1, j, startPos)
					}
				}
			}
			if in.neg {
				if matched {
					m.cutScope(b0)
					fail = true
					break
				}
			} else {
				if !matched {
					fail = true
					break
				}
				m.cutScope(b0)
			}
			pos = startPos
			pc = int(in.a)
		case opDetLoop:
			count := int32(0)
			auxBase := len(m.aux)
			m.aux = append(m.aux, int32(pos))
			p := pos
			limit := in.max
			if in.mode == modeLazy {
				limit = in.min
			}
			for count < limit {
				b0 := len(m.stack)
				end, ok := m.run(pc+1, p, -1)
				if !ok {
					break
				}
				m.cut(b0)
				count++
				m.aux = append(m.aux, int32(end))
				if end == p { // an empty iteration: the rest would repeat it
					for count < in.min {
						count++
						m.aux = append(m.aux, int32(p))
					}
					break
				}
				p = end
			}
			if count < in.min {
				m.aux = m.aux[:auxBase]
				fail = true
				break
			}
			if in.mode == modeLazy {
				if count < in.max {
					m.stack = append(m.stack, rxEntry{kind: eDetL, pc: int32(pc), pos: int32(p), a: count})
				}
			} else if count > in.min {
				m.stack = append(m.stack, rxEntry{kind: eDetG, pc: int32(pc), pos: int32(p), a: count, b: int32(auxBase)})
			}
			if in.n > 0 && count > 0 {
				m.detCapture(in, count, m.aux[auxBase+int(count)-1], int32(p))
			}
			pos = p
			pc = int(in.a)
		case opPossLoop:
			count := int32(0)
			p := pos
			for count < in.max {
				b0 := len(m.stack)
				end, ok := m.run(pc+1, p, -1)
				if !ok {
					break
				}
				m.cutScope(b0)
				count++
				if end == p { // an empty iteration: the rest would repeat it
					if count < in.min {
						count = in.min
					}
					break
				}
				p = end
			}
			if count < in.min {
				fail = true
				break
			}
			pos = p
			pc = int(in.a)
		case opAtomic:
			b0 := len(m.stack)
			end, ok := m.run(pc+1, pos, -1)
			if !ok {
				if in.neg { // an optional atomic body: carry on without it
					pc = int(in.a)
					break
				}
				fail = true
				break
			}
			m.cutScope(b0)
			pos = end
			pc = int(in.a)
		}
		if !fail {
			continue
		}
		// Backtrack.
		resumed := false
		for !resumed {
			if len(m.stack) == base {
				return 0, false
			}
			e := m.stack[len(m.stack)-1]
			m.stack = m.stack[:len(m.stack)-1]
			switch e.kind {
			case eRestore:
				m.regs[e.a] = e.b
			case eRestore2:
				m.regs[e.a], m.regs[e.a+1] = e.b, e.pos
			case eAlt:
				pc, pos = int(e.pc), int(e.pos)
				resumed = true
			case eLoopBody:
				m.setReg(int(e.a), e.pos)
				pc, pos = int(e.pc), int(e.pos)
				resumed = true
			case eRepG:
				p := int(e.pos)
				// The instruction after the repeat: where it needs one of a few
				// ASCII units, the positions that hold another cannot succeed.
				var need *[128]bool
				if nx := &insts[e.pc]; nx.op >= opChar && nx.op <= opSet {
					need = nx.asc
				}
				for {
					w := 1
					if rxIsLow(m.text[p-1]) && p-2 >= int(e.b) && rxIsHigh(m.text[p-2]) {
						w = 2
					}
					p -= w
					if need != nil && p > int(e.a) && m.text[p] < 128 && !need[m.text[p]] {
						continue
					}
					break
				}
				if p > int(e.a) {
					m.stack = append(m.stack, rxEntry{kind: eRepG, pc: e.pc, pos: int32(p), a: e.a, b: e.b})
				}
				pc, pos = int(e.pc), p
				resumed = true
			case eDetG:
				ri := &insts[e.pc]
				c := e.a - 1
				p := m.aux[int(e.b)+int(c)]
				if c > ri.min {
					m.stack = append(m.stack, rxEntry{kind: eDetG, pc: e.pc, pos: p, a: c, b: e.b})
				}
				if ri.n > 0 && c > 0 {
					m.detCapture(ri, c, m.aux[int(e.b)+int(c)-1], p)
				}
				pc, pos = int(ri.a), int(p)
				resumed = true
			case eDetL:
				ri := &insts[e.pc]
				b0 := len(m.stack)
				end, ok := m.run(int(e.pc)+1, int(e.pos), -1)
				if !ok {
					continue
				}
				m.cut(b0)
				if end == int(e.pos) { // no progress: nothing more to try
					pc, pos = int(ri.a), end
					resumed = true
					break
				}
				if e.a+1 < ri.max {
					m.stack = append(m.stack, rxEntry{kind: eDetL, pc: e.pc, pos: int32(end), a: e.a + 1})
				}
				if ri.n > 0 {
					m.detCapture(ri, e.a+1, e.pos, int32(end))
				}
				pc, pos = int(ri.a), end
				resumed = true
			case eRepL:
				ri := &insts[e.pc]
				w := m.atom(ri, int(e.pos))
				if w == 0 {
					continue
				}
				p := int(e.pos) + w
				if e.a+1 < ri.max {
					m.stack = append(m.stack, rxEntry{kind: eRepL, pc: e.pc, pos: int32(p), a: e.a + 1})
				}
				pc, pos = int(e.pc)+1, p
				resumed = true
			}
		}
	}
}

// attempt matches the program at start. On success regs holds the
// captures and the end position is returned.
func (m *rxMachine) attempt(start int) (int, bool) {
	m.stack = m.stack[:0]
	m.aux = m.aux[:0]
	end, ok := m.run(0, start, -1)
	if ok {
		m.regs[0] = int32(start)
		m.regs[1] = int32(end)
	}
	return end, ok
}

// lookBehindCP is a look-behind in a pattern whose text holds a surrogate. The
// study's lengths count code points there, and a maximum that wrapped
// negative reaches forward instead: the JVM measures it over the text after
// pos, so a wrapped maximum of -n reaches back as far as n code points span
// ahead (and the wrap to the minimum int reaches nowhere, except from the region's start).
func (m *rxMachine) lookBehindCP(in *rxInst, pc, pos int) bool {
	back := func(p int, n int64) int { // p moved back n code points, not past from
		for ; n > 0 && p > m.from; n-- {
			p--
			if p > m.from && rxIsLow(m.text[p]) && rxIsHigh(m.text[p-1]) {
				p--
			}
		}
		return p
	}
	lo := m.from
	switch mx := in.max; {
	case mx > 0:
		if q := back(pos, int64(mx)); q > lo {
			lo = q
		}
	case mx == 0:
		lo = pos
	case mx == math.MinInt32:
		// The count it reaches back by is the text behind, negated: only at
		// the start of the region is there nothing to overshoot.
		if pos > m.from {
			return false
		}
		lo = pos
	default:
		q, n := pos, int64(-mx)
		for ; n > 0 && q < len(m.text); n-- {
			if rxIsHigh(m.text[q]) && q+1 < len(m.text) && rxIsLow(m.text[q+1]) {
				q++
			}
			q++
		}
		if r := pos - (q - pos); r > lo {
			lo = r
		}
	}
	j := pos
	for n := in.min; n > 0 && j > m.from; n-- {
		j = back(j, 1) // with fewer than min code points behind, it starts at the region's start
	}
	for j >= lo {
		if _, ok := m.run(pc+1, j, pos); ok {
			return true
		}
		if j == m.from {
			break
		}
		j = back(j, 1)
	}
	return false
}
