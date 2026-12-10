// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The node graph of a compiled java.util.regex.Pattern and how each node
// matches: Pattern.Node and its subclasses, ported from JDK 21 one for
// one (D80). The input is the UTF-16 code units of the CharSequence;
// positions are code-unit indexes; nodes read code points with
// Character.codePointAt as the JDK's do, so a match can start, end or
// be bounded inside a surrogate pair exactly where the JDK's can.

// rxTreeInfo is Pattern.TreeInfo. Its lengths are Java ints: the sums
// wrap as the JDK's do (a greedy class adds MAX_REPS to the maximum, and
// the overflow is how a repetition learns its maximum is invalid).
type rxTreeInfo struct {
	minLength, maxLength    int32
	maxValid, deterministic bool
}

func newTreeInfo() *rxTreeInfo { t := &rxTreeInfo{}; t.reset(); return t }

func (t *rxTreeInfo) reset() {
	t.minLength, t.maxLength, t.maxValid, t.deterministic = 0, 0, true, true
}

type rxNode interface {
	match(m *Matcher, i int, seq []uint16) bool
	study(info *rxTreeInfo) bool
	link() *rxLink
}

// rxLink is Node.next. A node made by the parser starts with next =
// Pattern.accept, as Node's constructor sets it.
type rxLink struct{ next rxNode }

func (l *rxLink) link() *rxLink { return l }

func newLink() rxLink { return rxLink{next: rxAcceptNode} }

// studyNext is Node.study.
func (l *rxLink) studyNext(info *rxTreeInfo) bool {
	if l.next != nil {
		return l.next.study(info)
	}
	return info.deterministic
}

const rxMaxReps = 0x7FFFFFFF

type rxQtype int

const (
	qGreedy rxQtype = iota
	qLazy
	qPossessive
	qIndependent
)

// rxAccept is Pattern.accept (a plain Node): it records the end of a
// match. Its own next is null, as Pattern's static initialiser leaves it.
type rxAccept struct{ rxLink }

var rxAcceptNode = &rxAccept{}

func acceptMatch(m *Matcher, i int) bool {
	m.last = i
	m.groups[0] = m.first
	m.groups[1] = m.last
	return true
}

func (n *rxAccept) match(m *Matcher, i int, seq []uint16) bool { return acceptMatch(m, i) }
func (n *rxAccept) study(info *rxTreeInfo) bool                { return n.studyNext(info) }

// rxLastNode is Pattern.lastAccept.
type rxLastNode struct{ rxLink }

var rxLastAccept = &rxLastNode{rxLink{next: rxAcceptNode}}

func (n *rxLastNode) match(m *Matcher, i int, seq []uint16) bool {
	if m.acceptMode == rxEndAnchor && i != m.to {
		return false
	}
	return acceptMatch(m, i)
}
func (n *rxLastNode) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxStart struct {
	rxLink
	minLength int
	s         bool // StartS
}

func newStart(node rxNode, s bool) *rxStart {
	n := &rxStart{rxLink: rxLink{next: node}, s: s}
	info := newTreeInfo()
	node.study(info)
	n.minLength = int(info.minLength)
	return n
}

func (n *rxStart) match(m *Matcher, i int, seq []uint16) bool {
	if i > m.to-n.minLength {
		m.hitEnd = true
		return false
	}
	guard := m.to - n.minLength
	if !n.s {
		for ; i <= guard; i++ {
			if n.next.match(m, i, seq) {
				m.first = i
				m.groups[0] = m.first
				m.groups[1] = m.last
				return true
			}
		}
		m.hitEnd = true
		return false
	}
	for i <= guard {
		if n.next.match(m, i, seq) {
			m.first = i
			m.groups[0] = m.first
			m.groups[1] = m.last
			return true
		}
		if i == guard {
			break
		}
		i++
		if isHighSurrogate(seq[i-1]) {
			if i < len(seq) && isLowSurrogate(seq[i]) {
				i++
			}
		}
	}
	m.hitEnd = true
	return false
}

func (n *rxStart) study(info *rxTreeInfo) bool {
	n.next.study(info)
	info.maxValid = false
	info.deterministic = false
	return false
}

type rxBegin struct{ rxLink }

func (n *rxBegin) match(m *Matcher, i int, seq []uint16) bool {
	fromIndex := 0
	if m.anchoringBounds {
		fromIndex = m.from
	}
	if i == fromIndex && n.next.match(m, i, seq) {
		m.first = i
		m.groups[0] = i
		m.groups[1] = m.last
		return true
	}
	return false
}
func (n *rxBegin) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxEnd struct{ rxLink }

func (n *rxEnd) match(m *Matcher, i int, seq []uint16) bool {
	endIndex := len(m.text)
	if m.anchoringBounds {
		endIndex = m.to
	}
	if i == endIndex {
		m.hitEnd = true
		return n.next.match(m, i, seq)
	}
	return false
}
func (n *rxEnd) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxCaret struct {
	rxLink
	unix bool
}

func (n *rxCaret) match(m *Matcher, i int, seq []uint16) bool {
	startIndex, endIndex := m.from, m.to
	if !m.anchoringBounds {
		startIndex, endIndex = 0, len(m.text)
	}
	if i == endIndex {
		m.hitEnd = true
		return false
	}
	if i > startIndex {
		ch := seq[i-1]
		if n.unix {
			if ch != '\n' {
				return false
			}
		} else {
			if ch != '\n' && ch != '\r' && ch|1 != 0x2029 && ch != 0x85 {
				return false
			}
			if ch == '\r' && seq[i] == '\n' {
				return false
			}
		}
	}
	return n.next.match(m, i, seq)
}
func (n *rxCaret) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxLastMatch struct{ rxLink }

func (n *rxLastMatch) match(m *Matcher, i int, seq []uint16) bool {
	if i != m.oldLast {
		return false
	}
	return n.next.match(m, i, seq)
}
func (n *rxLastMatch) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxDollar struct {
	rxLink
	multiline bool
}

func (n *rxDollar) match(m *Matcher, i int, seq []uint16) bool {
	endIndex := len(m.text)
	if m.anchoringBounds {
		endIndex = m.to
	}
	if !n.multiline {
		if i < endIndex-2 {
			return false
		}
		if i == endIndex-2 {
			if seq[i] != '\r' {
				return false
			}
			if seq[i+1] != '\n' {
				return false
			}
		}
	}
	if i < endIndex {
		ch := seq[i]
		if ch == '\n' {
			if i > 0 && seq[i-1] == '\r' {
				return false
			}
			if n.multiline {
				return n.next.match(m, i, seq)
			}
		} else if ch == '\r' || ch == 0x85 || ch|1 == 0x2029 {
			if n.multiline {
				return n.next.match(m, i, seq)
			}
		} else {
			return false
		}
	}
	m.hitEnd = true
	m.requireEnd = true
	return n.next.match(m, i, seq)
}

func (n *rxDollar) study(info *rxTreeInfo) bool {
	n.next.study(info)
	return info.deterministic
}

type rxUnixDollar struct {
	rxLink
	multiline bool
}

func (n *rxUnixDollar) match(m *Matcher, i int, seq []uint16) bool {
	endIndex := len(m.text)
	if m.anchoringBounds {
		endIndex = m.to
	}
	if i < endIndex {
		ch := seq[i]
		if ch == '\n' {
			if !n.multiline && i != endIndex-1 {
				return false
			}
			if n.multiline {
				return n.next.match(m, i, seq)
			}
		} else {
			return false
		}
	}
	m.hitEnd = true
	m.requireEnd = true
	return n.next.match(m, i, seq)
}

func (n *rxUnixDollar) study(info *rxTreeInfo) bool {
	n.next.study(info)
	return info.deterministic
}

type rxLineEnding struct{ rxLink }

func (n *rxLineEnding) match(m *Matcher, i int, seq []uint16) bool {
	if i < m.to {
		ch := seq[i]
		if ch == 0x0A || ch == 0x0B || ch == 0x0C || ch == 0x85 || ch == 0x2028 || ch == 0x2029 {
			return n.next.match(m, i+1, seq)
		}
		if ch == 0x0D {
			i++
			if i < m.to {
				if seq[i] == 0x0A && n.next.match(m, i+1, seq) {
					return true
				}
			} else {
				m.hitEnd = true
			}
			return n.next.match(m, i, seq)
		}
	} else {
		m.hitEnd = true
	}
	return false
}

func (n *rxLineEnding) study(info *rxTreeInfo) bool {
	info.minLength++
	info.maxLength += 2
	return n.next.study(info)
}

// rxCharProperty is CharProperty; bmp makes it BmpCharProperty.
type rxCharProperty struct {
	rxLink
	pred *rxPred
	bmp  bool
}

func (n *rxCharProperty) match(m *Matcher, i int, seq []uint16) bool {
	if n.bmp {
		if i < m.to {
			return n.pred.is(int(seq[i])) && n.next.match(m, i+1, seq)
		}
		m.hitEnd = true
		return false
	}
	if i < m.to {
		ch := cpAt(seq, i)
		i += charCount(ch)
		if i <= m.to {
			return n.pred.is(ch) && n.next.match(m, i, seq)
		}
	}
	m.hitEnd = true
	return false
}

func (n *rxCharProperty) study(info *rxTreeInfo) bool {
	info.minLength++
	info.maxLength++
	return n.next.study(info)
}

// Slices: kind is 'p' (Slice), 'i' (SliceI), 'u' (SliceU), and the
// supplementary forms 'P' (SliceS), 'I' (SliceIS), 'U' (SliceUS).
type rxSlice struct {
	rxLink
	buffer []int
	kind   byte
}

func (n *rxSlice) isSlice() bool { return n.kind == 'p' || n.kind == 'P' }

func (n *rxSlice) match(m *Matcher, i int, seq []uint16) bool {
	buf := n.buffer
	switch n.kind {
	case 'p', 'i', 'u':
		for j := 0; j < len(buf); j++ {
			if i+j >= m.to {
				m.hitEnd = true
				return false
			}
			c := int(seq[i+j])
			switch n.kind {
			case 'p':
				if buf[j] != c {
					return false
				}
			case 'i':
				if buf[j] != c && buf[j] != asciiToLower(c) {
					return false
				}
			default:
				if buf[j] != c && buf[j] != jToLower(jToUpper(c)) {
					return false
				}
			}
		}
		return n.next.match(m, i+len(buf), seq)
	}
	x := i
	for j := 0; j < len(buf); j++ {
		if x >= m.to {
			m.hitEnd = true
			return false
		}
		c := cpAt(seq, x)
		switch n.kind {
		case 'P':
			if buf[j] != c {
				return false
			}
		case 'I':
			if buf[j] != c && buf[j] != asciiToLower(c) {
				return false
			}
		default:
			if buf[j] != c && buf[j] != jToLower(jToUpper(c)) {
				return false
			}
		}
		x += charCount(c)
		if x > m.to {
			m.hitEnd = true
			return false
		}
	}
	return n.next.match(m, x, seq)
}

func (n *rxSlice) study(info *rxTreeInfo) bool {
	info.minLength += int32(len(n.buffer))
	info.maxLength += int32(len(n.buffer))
	return n.next.study(info)
}

type rxQues struct {
	rxLink
	atom rxNode
	typ  rxQtype
}

func (n *rxQues) match(m *Matcher, i int, seq []uint16) bool {
	switch n.typ {
	case qGreedy:
		return (n.atom.match(m, i, seq) && n.next.match(m, m.last, seq)) || n.next.match(m, i, seq)
	case qLazy:
		return n.next.match(m, i, seq) || (n.atom.match(m, i, seq) && n.next.match(m, m.last, seq))
	case qPossessive:
		if n.atom.match(m, i, seq) {
			i = m.last
		}
		return n.next.match(m, i, seq)
	}
	return n.atom.match(m, i, seq) && n.next.match(m, m.last, seq)
}

func (n *rxQues) study(info *rxTreeInfo) bool {
	if n.typ != qIndependent {
		minL := info.minLength
		n.atom.study(info)
		info.minLength = minL
		info.deterministic = false
		return n.next.study(info)
	}
	n.atom.study(info)
	return n.next.study(info)
}

// rxCharPropertyGreedy is CharPropertyGreedy; bmp makes it
// BmpCharPropertyGreedy.
type rxCharPropertyGreedy struct {
	rxLink
	pred *rxPred
	cmin int
	bmp  bool
}

func (n *rxCharPropertyGreedy) match(m *Matcher, i int, seq []uint16) bool {
	to := m.to
	if n.bmp {
		k := 0
		for i < to && n.pred.is(int(seq[i])) {
			i++
			k++
		}
		if i >= to {
			m.hitEnd = true
		}
		for k >= n.cmin {
			if n.next.match(m, i, seq) {
				return true
			}
			i--
			k--
		}
		return false
	}
	starti := i
	k := 0
	for i < to {
		ch := cpAt(seq, i)
		l := charCount(ch)
		if i+l > to {
			m.hitEnd = true
			ch = int(seq[i])
			l = 1
		}
		if !n.pred.is(ch) {
			break
		}
		i += l
		k++
	}
	if i >= to {
		m.hitEnd = true
	}
	for k >= n.cmin {
		if n.next.match(m, i, seq) {
			return true
		}
		if k == n.cmin {
			return false
		}
		ch := cpBefore(seq, i)
		i = max(starti, i-charCount(ch))
		k--
	}
	return false
}

func (n *rxCharPropertyGreedy) study(info *rxTreeInfo) bool {
	info.minLength += int32(n.cmin)
	if info.maxValid {
		info.maxLength += rxMaxReps
	}
	info.deterministic = false
	return n.next.study(info)
}

type rxCurly struct {
	rxLink
	atom       rxNode
	typ        rxQtype
	cmin, cmax int
}

func (n *rxCurly) match(m *Matcher, i int, seq []uint16) bool {
	j := 0
	for ; j < n.cmin; j++ {
		if n.atom.match(m, i, seq) {
			i = m.last
			continue
		}
		return false
	}
	switch n.typ {
	case qGreedy:
		return n.match0(m, i, j, seq)
	case qLazy:
		return n.match1(m, i, j, seq)
	}
	return n.match2(m, i, j, seq)
}

func (n *rxCurly) match0(m *Matcher, i, j int, seq []uint16) bool {
	if j >= n.cmax {
		return n.next.match(m, i, seq)
	}
	backLimit := j
	for n.atom.match(m, i, seq) {
		k := m.last - i
		if k == 0 {
			break
		}
		i = m.last
		j++
		for j < n.cmax {
			if !n.atom.match(m, i, seq) {
				break
			}
			if i+k != m.last {
				if n.match0(m, m.last, j+1, seq) {
					return true
				}
				break
			}
			i += k
			j++
		}
		for j >= backLimit {
			if n.next.match(m, i, seq) {
				return true
			}
			i -= k
			j--
		}
		return false
	}
	return n.next.match(m, i, seq)
}

func (n *rxCurly) match1(m *Matcher, i, j int, seq []uint16) bool {
	for {
		if n.next.match(m, i, seq) {
			return true
		}
		if j >= n.cmax {
			return false
		}
		if !n.atom.match(m, i, seq) {
			return false
		}
		if i == m.last {
			return false
		}
		i = m.last
		j++
	}
}

func (n *rxCurly) match2(m *Matcher, i, j int, seq []uint16) bool {
	for ; j < n.cmax; j++ {
		if !n.atom.match(m, i, seq) {
			break
		}
		if i == m.last {
			break
		}
		i = m.last
	}
	return n.next.match(m, i, seq)
}

// studyRepeat is Curly.study and GroupCurly.study. Java's int
// arithmetic wraps; so does int32 here.
func studyRepeat(info *rxTreeInfo, atom rxNode, cmin, cmax int) {
	minL := info.minLength
	maxL := info.maxLength
	maxV := info.maxValid
	detm := info.deterministic
	info.reset()
	atom.study(info)
	temp := info.minLength*int32(cmin) + minL
	if temp < minL {
		temp = 0xFFFFFFF
	}
	info.minLength = temp
	if maxV && info.maxValid {
		temp = info.maxLength*int32(cmax) + maxL
		info.maxLength = temp
		if temp < maxL {
			info.maxValid = false
		}
	} else {
		info.maxValid = false
	}
	if info.deterministic && cmin == cmax {
		info.deterministic = detm
	} else {
		info.deterministic = false
	}
}

func (n *rxCurly) study(info *rxTreeInfo) bool {
	studyRepeat(info, n.atom, n.cmin, n.cmax)
	return n.next.study(info)
}

type rxGroupCurly struct {
	rxLink
	atom                   rxNode
	typ                    rxQtype
	cmin, cmax             int
	localIndex, groupIndex int
	capture                bool
}

func (n *rxGroupCurly) match(m *Matcher, i int, seq []uint16) bool {
	groups, locals := m.groups, m.locals
	save0 := locals[n.localIndex]
	save1, save2 := 0, 0
	if n.capture {
		save1 = groups[n.groupIndex]
		save2 = groups[n.groupIndex+1]
	}
	locals[n.localIndex] = -1
	ret := true
	for j := 0; j < n.cmin; j++ {
		if n.atom.match(m, i, seq) {
			if n.capture {
				groups[n.groupIndex] = i
				groups[n.groupIndex+1] = m.last
			}
			i = m.last
		} else {
			ret = false
			break
		}
	}
	if ret {
		switch n.typ {
		case qGreedy:
			ret = n.match0(m, i, n.cmin, seq)
		case qLazy:
			ret = n.match1(m, i, n.cmin, seq)
		default:
			ret = n.match2(m, i, n.cmin, seq)
		}
	}
	if !ret {
		locals[n.localIndex] = save0
		if n.capture {
			groups[n.groupIndex] = save1
			groups[n.groupIndex+1] = save2
		}
	}
	return ret
}

func (n *rxGroupCurly) match0(m *Matcher, i, j int, seq []uint16) bool {
	min := j
	groups := m.groups
	save0, save1 := 0, 0
	if n.capture {
		save0 = groups[n.groupIndex]
		save1 = groups[n.groupIndex+1]
	}
	for {
		if j >= n.cmax {
			break
		}
		if !n.atom.match(m, i, seq) {
			break
		}
		k := m.last - i
		if k <= 0 {
			if n.capture {
				groups[n.groupIndex] = i
				groups[n.groupIndex+1] = i + k
			}
			i = i + k
			break
		}
		for {
			if n.capture {
				groups[n.groupIndex] = i
				groups[n.groupIndex+1] = i + k
			}
			i = i + k
			j++
			if j >= n.cmax {
				break
			}
			if !n.atom.match(m, i, seq) {
				break
			}
			if i+k != m.last {
				if n.match0(m, i, j, seq) {
					return true
				}
				break
			}
		}
		for j > min {
			if n.next.match(m, i, seq) {
				if n.capture {
					groups[n.groupIndex+1] = i
					groups[n.groupIndex] = i - k
				}
				return true
			}
			i = i - k
			if n.capture {
				groups[n.groupIndex+1] = i
				groups[n.groupIndex] = i - k
			}
			j--
		}
		break
	}
	if n.capture {
		groups[n.groupIndex] = save0
		groups[n.groupIndex+1] = save1
	}
	return n.next.match(m, i, seq)
}

func (n *rxGroupCurly) match1(m *Matcher, i, j int, seq []uint16) bool {
	for {
		if n.next.match(m, i, seq) {
			return true
		}
		if j >= n.cmax {
			return false
		}
		if !n.atom.match(m, i, seq) {
			return false
		}
		if i == m.last {
			return false
		}
		if n.capture {
			m.groups[n.groupIndex] = i
			m.groups[n.groupIndex+1] = m.last
		}
		i = m.last
		j++
	}
}

func (n *rxGroupCurly) match2(m *Matcher, i, j int, seq []uint16) bool {
	for ; j < n.cmax; j++ {
		if !n.atom.match(m, i, seq) {
			break
		}
		if n.capture {
			m.groups[n.groupIndex] = i
			m.groups[n.groupIndex+1] = m.last
		}
		if i == m.last {
			break
		}
		i = m.last
	}
	return n.next.match(m, i, seq)
}

func (n *rxGroupCurly) study(info *rxTreeInfo) bool {
	studyRepeat(info, n.atom, n.cmin, n.cmax)
	return n.next.study(info)
}

type rxBranchConn struct{ rxLink }

func (n *rxBranchConn) match(m *Matcher, i int, seq []uint16) bool { return n.next.match(m, i, seq) }
func (n *rxBranchConn) study(info *rxTreeInfo) bool                { return info.deterministic }

type rxBranch struct {
	rxLink
	atoms []rxNode
	conn  rxNode
}

func newBranch(first, second, conn rxNode) *rxBranch {
	return &rxBranch{rxLink: newLink(), atoms: []rxNode{first, second}, conn: conn}
}

func (n *rxBranch) match(m *Matcher, i int, seq []uint16) bool {
	for _, a := range n.atoms {
		if a == nil {
			if n.conn.link().next.match(m, i, seq) {
				return true
			}
		} else if a.match(m, i, seq) {
			return true
		}
	}
	return false
}

func (n *rxBranch) study(info *rxTreeInfo) bool {
	minL := info.minLength
	maxL := info.maxLength
	maxV := info.maxValid
	minL2 := int32(0x7FFFFFFF)
	maxL2 := int32(-1)
	for _, a := range n.atoms {
		info.reset()
		if a != nil {
			a.study(info)
		}
		minL2 = min(minL2, info.minLength)
		maxL2 = max(maxL2, info.maxLength)
		maxV = maxV && info.maxValid
	}
	minL += minL2
	maxL += maxL2
	info.reset()
	n.conn.link().next.study(info)
	info.minLength += minL
	info.maxLength += maxL
	info.maxValid = info.maxValid && maxV
	info.deterministic = false
	return false
}

type rxGroupHead struct {
	rxLink
	localIndex int
	tail       *rxGroupTail
}

func (n *rxGroupHead) match(m *Matcher, i int, seq []uint16) bool {
	save := m.locals[n.localIndex]
	m.locals[n.localIndex] = i
	ret := n.next.match(m, i, seq)
	m.locals[n.localIndex] = save
	return ret
}
func (n *rxGroupHead) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxGroupTail struct {
	rxLink
	localIndex, groupIndex int
}

func (n *rxGroupTail) match(m *Matcher, i int, seq []uint16) bool {
	tmp := m.locals[n.localIndex]
	if tmp >= 0 {
		groupStart := m.groups[n.groupIndex]
		groupEnd := m.groups[n.groupIndex+1]
		m.groups[n.groupIndex] = tmp
		m.groups[n.groupIndex+1] = i
		if n.next.match(m, i, seq) {
			return true
		}
		m.groups[n.groupIndex] = groupStart
		m.groups[n.groupIndex+1] = groupEnd
		return false
	}
	m.last = i
	return true
}
func (n *rxGroupTail) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxProlog struct {
	rxLink
	loop *rxLoop
}

func (n *rxProlog) match(m *Matcher, i int, seq []uint16) bool { return n.loop.matchInit(m, i, seq) }
func (n *rxProlog) study(info *rxTreeInfo) bool                { return n.loop.study(info) }

// rxLoop is Loop; lazy makes it LazyLoop.
type rxLoop struct {
	rxLink
	body                   rxNode
	countIndex, beginIndex int
	cmin, cmax             int
	posIndex               int
	lazy                   bool
}

func (n *rxLoop) match(m *Matcher, i int, seq []uint16) bool {
	if i > m.locals[n.beginIndex] {
		count := m.locals[n.countIndex]
		if count < n.cmin {
			m.locals[n.countIndex] = count + 1
			b := n.body.match(m, i, seq)
			if !b {
				m.locals[n.countIndex] = count
			}
			return b
		}
		if n.lazy {
			if n.next.match(m, i, seq) {
				return true
			}
			if count < n.cmax {
				m.locals[n.countIndex] = count + 1
				b := n.body.match(m, i, seq)
				if !b {
					m.locals[n.countIndex] = count
				}
				return b
			}
			return false
		}
		if count < n.cmax {
			if n.posIndex != -1 && m.localsPos[n.posIndex].contains(i) {
				return n.next.match(m, i, seq)
			}
			m.locals[n.countIndex] = count + 1
			if n.body.match(m, i, seq) {
				return true
			}
			m.locals[n.countIndex] = count
			if n.posIndex != -1 {
				m.localsPos[n.posIndex].add(i)
			}
		}
	}
	return n.next.match(m, i, seq)
}

func (n *rxLoop) matchInit(m *Matcher, i int, seq []uint16) bool {
	save := m.locals[n.countIndex]
	ret := false
	if n.lazy {
		if 0 < n.cmin {
			m.locals[n.countIndex] = 1
			ret = n.body.match(m, i, seq)
		} else if n.next.match(m, i, seq) {
			ret = true
		} else if 0 < n.cmax {
			m.locals[n.countIndex] = 1
			ret = n.body.match(m, i, seq)
		}
		m.locals[n.countIndex] = save
		return ret
	}
	if n.posIndex != -1 && m.localsPos[n.posIndex] == nil {
		m.localsPos[n.posIndex] = &intHashSet{}
	}
	if 0 < n.cmin {
		m.locals[n.countIndex] = 1
		ret = n.body.match(m, i, seq)
	} else if 0 < n.cmax {
		m.locals[n.countIndex] = 1
		ret = n.body.match(m, i, seq)
		if !ret {
			ret = n.next.match(m, i, seq)
		}
	} else {
		ret = n.next.match(m, i, seq)
	}
	m.locals[n.countIndex] = save
	return ret
}

func (n *rxLoop) study(info *rxTreeInfo) bool {
	info.maxValid = false
	info.deterministic = false
	return false
}

// intHashSet is java.util.regex.IntHashSet: the positions a Loop has
// failed at.
type intHashSet struct{ m map[int]bool }

func (s *intHashSet) contains(i int) bool { return s.m[i] }
func (s *intHashSet) add(i int) {
	if s.m == nil {
		s.m = map[int]bool{}
	}
	s.m[i] = true
}
func (s *intHashSet) clear() { s.m = nil }

type rxBackRef struct {
	rxLink
	groupIndex    int
	ci            bool
	doUnicodeCase bool
}

func (n *rxBackRef) match(m *Matcher, i int, seq []uint16) bool {
	j := m.groups[n.groupIndex]
	k := m.groups[n.groupIndex+1]
	groupSize := k - j
	if j < 0 {
		return false
	}
	if i+groupSize > m.to {
		m.hitEnd = true
		return false
	}
	if !n.ci {
		for index := 0; index < groupSize; index++ {
			if seq[i+index] != seq[j+index] {
				return false
			}
		}
		return n.next.match(m, i+groupSize, seq)
	}
	x := i
	groupCodepoints := groupSize
	for index := 0; index < groupCodepoints; index++ {
		c1 := cpAt(seq, x)
		c2 := cpAt(seq, j)
		if c1 != c2 {
			if n.doUnicodeCase {
				cc1 := jToUpper(c1)
				cc2 := jToUpper(c2)
				if cc1 != cc2 && jToLower(cc1) != jToLower(cc2) {
					return false
				}
			} else if asciiToLower(c1) != asciiToLower(c2) {
				return false
			}
		}
		x += charCount(c1)
		j += charCount(c2)
		if c1 >= 0x10000 {
			groupCodepoints--
		}
	}
	return n.next.match(m, i+groupSize, seq)
}

func (n *rxBackRef) study(info *rxTreeInfo) bool {
	info.maxValid = false
	return n.next.study(info)
}

type rxPos struct {
	rxLink
	cond rxNode
	neg  bool
}

func (n *rxPos) match(m *Matcher, i int, seq []uint16) bool {
	savedTo := m.to
	if m.transparentBounds {
		m.to = len(m.text)
	}
	var conditionMatched bool
	func() {
		defer func() { m.to = savedTo }()
		if !n.neg {
			conditionMatched = n.cond.match(m, i, seq)
		} else {
			if i >= m.to {
				m.requireEnd = true
			}
			conditionMatched = !n.cond.match(m, i, seq)
		}
	}()
	return conditionMatched && n.next.match(m, i, seq)
}
func (n *rxPos) study(info *rxTreeInfo) bool { return n.studyNext(info) }

type rxLookBehindEnd struct{ rxLink }

var rxLookBehindEndNode = &rxLookBehindEnd{rxLink{next: rxAcceptNode}}

func (n *rxLookBehindEnd) match(m *Matcher, i int, seq []uint16) bool { return i == m.lookbehindTo }
func (n *rxLookBehindEnd) study(info *rxTreeInfo) bool                { return n.studyNext(info) }

// rxBehind is Behind, BehindS, NotBehind and NotBehindS. The bounds
// are Java ints: a maximum that wrapped in TreeInfo stays wrapped, and
// i - rmax wraps with it, as on the JVM.
type rxBehind struct {
	rxLink
	cond       rxNode
	rmax, rmin int32
	s, not     bool
}

func (n *rxBehind) match(m *Matcher, i int, seq []uint16) bool {
	rmaxChars, rminChars := n.rmax, n.rmin
	if n.s {
		rmaxChars = int32(countChars32(seq, i, -n.rmax))
		rminChars = int32(countChars32(seq, i, -n.rmin))
	}
	savedFrom := m.from
	savedLBT := m.lookbehindTo
	conditionMatched := false
	startIndex := int32(0)
	if !m.transparentBounds {
		startIndex = int32(m.from)
	}
	from := max(int32(i)-rmaxChars, startIndex)
	m.lookbehindTo = i
	if m.transparentBounds {
		m.from = 0
	}
	for j := int32(i) - rminChars; !conditionMatched && j >= from; {
		conditionMatched = n.cond.match(m, int(j), seq)
		if n.s && j > from {
			j -= int32(countChars(seq, int(j), -1))
		} else {
			j--
		}
	}
	m.from = savedFrom
	m.lookbehindTo = savedLBT
	if n.not {
		return !conditionMatched && n.next.match(m, i, seq)
	}
	return conditionMatched && n.next.match(m, i, seq)
}

func (n *rxBehind) study(info *rxTreeInfo) bool { return n.studyNext(info) }

const (
	boundLeft  = 0x1
	boundRight = 0x2
	boundBoth  = 0x3
	boundNone  = 0x4
)

type rxBound struct {
	rxLink
	typ      int
	useUWORD bool
}

func (n *rxBound) isWord(ch int) bool {
	if n.useUWORD {
		return rxWORD().is(ch)
	}
	return ch < 128 && asciiIsWord(ch)
}

func (n *rxBound) check(m *Matcher, i int, seq []uint16) int {
	left := false
	startIndex, endIndex := m.from, m.to
	if m.transparentBounds {
		startIndex, endIndex = 0, len(m.text)
	}
	if i > startIndex {
		ch := cpBefore(seq, i)
		left = n.isWord(ch) || (jType(ch) == cNonSpacingMark && hasBaseCharacter(m, i-1, seq))
	}
	right := false
	if i < endIndex {
		ch := cpAt(seq, i)
		right = n.isWord(ch) || (jType(ch) == cNonSpacingMark && hasBaseCharacter(m, i, seq))
	} else {
		m.hitEnd = true
		m.requireEnd = true
	}
	if left != right {
		if right {
			return boundLeft
		}
		return boundRight
	}
	return boundNone
}

func (n *rxBound) match(m *Matcher, i int, seq []uint16) bool {
	return n.check(m, i, seq)&n.typ > 0 && n.next.match(m, i, seq)
}
func (n *rxBound) study(info *rxTreeInfo) bool { return n.studyNext(info) }

func hasBaseCharacter(m *Matcher, i int, seq []uint16) bool {
	start := 0
	if !m.transparentBounds {
		start = m.from
	}
	for x := i; x >= start; x-- {
		ch := cpAt(seq, x)
		if jIsLetterOrDigit(ch) {
			return true
		}
		if jType(ch) == cNonSpacingMark {
			continue
		}
		return false
	}
	return false
}

// rxBnM is BnM (Boyer-Moore) and BnMS.
type rxBnM struct {
	rxLink
	buffer        []int
	lastOcc       []int
	optoSft       []int
	s             bool
	lengthInChars int
}

func bnmOptimize(node rxNode) rxNode {
	sl, ok := node.(*rxSlice)
	if !ok || !sl.isSlice() {
		return node
	}
	src := sl.buffer
	patternLength := len(src)
	if patternLength < 4 {
		return node
	}
	lastOcc := make([]int, 128)
	optoSft := make([]int, patternLength)
	for i := 0; i < patternLength; i++ {
		lastOcc[src[i]&0x7F] = i + 1
	}
next:
	for i := patternLength; i > 0; i-- {
		j := patternLength - 1
		for ; j >= i; j-- {
			if src[j] == src[j-i] {
				optoSft[j-1] = i
			} else {
				continue next
			}
		}
		for j > 0 {
			j--
			optoSft[j] = i
		}
	}
	optoSft[patternLength-1] = 1
	b := &rxBnM{rxLink: rxLink{next: sl.next}, buffer: src, lastOcc: lastOcc, optoSft: optoSft, s: sl.kind == 'P'}
	if b.s {
		for _, cp := range src {
			b.lengthInChars += charCount(cp)
		}
	}
	return b
}

func (n *rxBnM) match(m *Matcher, i int, seq []uint16) bool {
	src := n.buffer
	patternLength := len(src)
	if !n.s {
		last := m.to - patternLength
	next:
		for i <= last {
			for j := patternLength - 1; j >= 0; j-- {
				ch := int(seq[i+j])
				if ch != src[j] {
					i += max(j+1-n.lastOcc[ch&0x7F], n.optoSft[j])
					continue next
				}
			}
			m.first = i
			if n.next.match(m, i+patternLength, seq) {
				m.first = i
				m.groups[0] = m.first
				m.groups[1] = m.last
				return true
			}
			i++
		}
		m.hitEnd = true
		return false
	}
	last := m.to - n.lengthInChars
nextS:
	for i <= last {
		var ch int
		for j, x := countChars(seq, i, patternLength), patternLength-1; j > 0; j, x = j-charCount(ch), x-1 {
			ch = cpBefore(seq, i+j)
			if ch != src[x] {
				k := max(x+1-n.lastOcc[ch&0x7F], n.optoSft[x])
				i += countChars(seq, i, k)
				continue nextS
			}
		}
		m.first = i
		if n.next.match(m, i+n.lengthInChars, seq) {
			m.first = i
			m.groups[0] = m.first
			m.groups[1] = m.last
			return true
		}
		i += countChars(seq, i, 1)
	}
	m.hitEnd = true
	return false
}

func (n *rxBnM) study(info *rxTreeInfo) bool {
	info.minLength += int32(len(n.buffer))
	info.maxValid = false
	return n.next.study(info)
}
