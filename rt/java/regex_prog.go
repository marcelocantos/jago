// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// From the syntax tree to a program for the backtracking machine
// (regex_exec.go). Provenance is in regex_class.go.

type rxOp uint8

const (
	opMatch rxOp = iota
	opSubEnd
	opChar      // cp
	opCharFold  // cp, fold
	opDot       // flags
	opSet       // pred
	opLineBreak // \R
	opSplit     // try a, then b
	opJmp       // a
	opGOpen     // n
	opGClose    // n
	opAssert    // n = kind, flags
	opBackref   // n, fold
	opLoopInit  // k
	opLoopHead  // k, min, max, mode, a = exit pc
	opLoopTail  // k, a = head pc
	opRepAtom   // atom (kids), min, max, mode
	opLook      // behind, neg, min/max lengths, a = pc after
	opAtomic    // a = pc after
	opPossLoop  // min, max, a = pc after; the body follows, ending in opSubEnd
	opDetLoop   // n = own group (0: none), min, max, mode, a = pc after; body, opSubEnd
)

type rxInst struct {
	op     rxOp
	mode   int8
	fold   int8
	neg    bool
	behind bool
	cpMode bool // a look-behind that counts code points
	atom   rxOp // for opRepAtom: opChar, opCharFold, opDot or opSet
	n      int32
	a, b   int32
	min    int32
	max    int32
	cp     rune
	flags  int32
	pred   rxPred
	asc    *[128]bool // an atom: which ASCII units it matches
	noGive bool       // a greedy repeat that giving back cannot help: the next atom is a unit the repeat never takes
	need   *[128]bool // a greedy repeat: the ASCII units the next atom accepts (see rxNeeds)
}

type rxProg struct {
	insts      []rxInst
	ngroups    int
	nloops     int
	capEnd     int // regs[0:capEnd] are the capture positions
	tmpBase    int
	loopBase   int
	freezeBase int // one register per group: set once a loop over the group has frozen it
	nregs      int
	hasFreeze  bool  // some counted loop over a capture group can freeze it
	anchored   bool  // starts with ^ or \A: a search makes one attempt, at its start
	minLen     int32 // the least a match can take: a search stops that far from the end
	first      *rxFirst
	nmemo      int  // loops that remember the states they failed from
	cpBehind   bool // the pattern text holds a surrogate: look-behind counts code points
}

// rxInfo is what a subtree's study reports about its length.
type rxInfo struct {
	min, max int32
	// seg is the maximum accumulated since the last alternation: what
	// follows an alternation is measured afresh (and added after), so a
	// loop's overflow check compares against seg, not against max.
	seg      int32
	maxValid bool
	det      bool
}

func (in *rxInfo) reset() { *in = rxInfo{maxValid: true, det: true} }

// rxStudy accumulates the lengths of n onto in with 32-bit arithmetic
// (a loop bound that overflows makes the maximum invalid), so that a
// look-behind knows how far back to look and which bodies are refused.
func rxStudy(n *rxNode, in *rxInfo) {
	switch n.kind {
	case rxEmptyK, rxAssertK:
	case rxLitK, rxDotK, rxSetK:
		in.min++
		in.max++
		in.seg++
	case rxLineBrK:
		in.min++
		in.max += 2
		in.seg += 2
	case rxCatK:
		for _, k := range n.kids {
			rxStudy(k, in)
		}
	case rxGroupK:
		rxStudy(n.kids[0], in)
	case rxAtomicK:
		// An independent group is its own chain: an alternation inside it
		// does not reset the measure of what follows.
		sub := rxInfo{seg: in.seg, maxValid: true, det: true}
		rxStudy(n.kids[0], &sub)
		in.min += sub.min
		in.max += sub.max
		in.seg += sub.max
		in.maxValid = in.maxValid && sub.maxValid
		in.det = in.det && sub.det
	case rxLookK:
		// zero width: the body's own lengths do not count
		var tmp rxInfo
		tmp.reset()
		rxStudy(n.kids[0], &tmp)
	case rxBackrefK:
		in.maxValid = false
		in.det = false
	case rxAltK:
		minL, maxL, maxV := in.min, in.max, in.maxValid
		minL2 := int32(0x7FFFFFFF)
		maxL2 := int32(-1)
		for _, k := range n.kids {
			in.reset()
			rxStudy(k, in)
			if in.min < minL2 {
				minL2 = in.min
			}
			if in.max > maxL2 {
				maxL2 = in.max
			}
			maxV = maxV && in.maxValid
		}
		in.reset()
		in.min = minL + minL2
		in.max = maxL + maxL2
		in.seg = 0
		in.maxValid = maxV
		in.det = false
	case rxRepeatK:
		body := n.kids[0]
		switch {
		case n.min == 0 && n.max == 1 && n.mode != modePossessive && body.kind != rxAtomicK:
			// The body is measured on its own: its loops are not checked
			// against what precedes it.
			var tmp rxInfo
			tmp.reset()
			rxStudy(body, &tmp)
			if tmp.max > 0 { // a branch of the body or of nothing: the longer
				in.max += tmp.max
			}
			if rxCurlyBody(body) {
				in.seg += tmp.max
			} else {
				in.seg = 0 // a group's branch: what follows is measured afresh
			}
			in.maxValid = in.maxValid && tmp.maxValid
			in.det = false
		case n.min == 0 && n.max == 1:
			// Measured in place: the body's loops are checked against what
			// precedes it, but an alternation inside it does not reset the
			// measure of what follows the loop.
			sub := rxInfo{seg: in.seg, maxValid: true, det: true}
			rxStudy(body, &sub)
			in.max += sub.max
			in.seg += sub.max
			in.maxValid = in.maxValid && sub.maxValid
			in.det = false
		case rxCurlyBody(body) || n.mode == modePossessive:
			// Only a greedy unbounded loop of one character escapes the
			// overflow check.
			exempt := n.single && n.mode == modeGreedy && n.max == rxMaxReps
			rxStudyCurly(n, in, !exempt)
		default:
			var tmp rxInfo
			tmp.reset()
			rxStudy(body, &tmp)
			if tmp.det {
				rxStudyCurly(n, in, true)
			} else {
				in.maxValid = false
				in.det = false
			}
		}
	}
}

// rxCurlyBody is whether a repeat of n is a plain counted loop of one
// element (a character, an escape, an assertion), as opposed to a loop
// over a group.
func rxCurlyBody(n *rxNode) bool {
	switch n.kind {
	case rxLitK, rxDotK, rxSetK, rxLineBrK, rxAssertK, rxLookK, rxBackrefK, rxAtomicK:
		return true
	}
	return false
}

// rxStudyCurly adds a counted repeat of fixed-length body. Only the
// group form (check) refuses a bound whose product overflows; a single
// atom's maximum just wraps, which is why a look-behind of "xa*" is
// accepted and still looks back as far as it must.
func rxStudyCurly(n *rxNode, in *rxInfo, check bool) {
	minL, maxL, segL, maxV, det := in.min, in.max, in.seg, in.maxValid, in.det
	in.reset()
	rxStudy(n.kids[0], in)
	bodyDet := in.det
	t := in.min*n.min + minL
	if t < minL {
		t = 0xFFFFFFF
	}
	in.min = t
	if maxV && in.maxValid {
		add := in.max * n.max
		in.max = add + maxL
		in.seg = add + segL
		if check && in.seg < segL {
			in.maxValid = false
		}
	} else {
		in.maxValid = false
		in.seg = segL
	}
	in.det = det && bodyDet && n.min == n.max
}

type rxCompiler struct {
	insts  []rxInst
	nloops int
	freeze bool
	nest   int  // how many look-arounds, atomic groups and loops enclose what is generated
	memo   bool // loops at nest 0 may remember the states they failed from
	nmemo  int
}

func (c *rxCompiler) emit(i rxInst) int {
	c.insts = append(c.insts, i)
	return len(c.insts) - 1
}

func (c *rxCompiler) pc() int32 { return int32(len(c.insts)) }

func rxCompile(root *rxNode, ngroups int) *rxProg {
	c := &rxCompiler{memo: !rxHasBackref(root)}
	c.gen(root)
	c.emit(rxInst{op: opMatch})
	for i := range c.insts {
		rxAtomTable(&c.insts[i])
	}
	rxNeeds(c.insts)
	p := &rxProg{insts: c.insts, ngroups: ngroups, nloops: c.nloops, nmemo: c.nmemo, hasFreeze: c.freeze}
	p.anchored = rxStartsAnchored(root)
	var study rxInfo
	study.reset()
	rxStudy(root, &study)
	p.minLen = study.min
	p.first = rxFirstOf(p)
	p.capEnd = 2 * (ngroups + 1)
	p.tmpBase = p.capEnd
	p.loopBase = p.tmpBase + ngroups + 1
	p.freezeBase = p.loopBase + 2*c.nloops
	p.nregs = p.freezeBase + ngroups + 1
	return p
}

func (c *rxCompiler) gen(n *rxNode) {
	switch n.kind {
	case rxEmptyK:
	case rxLitK:
		if n.fold == foldNone {
			c.emit(rxInst{op: opChar, cp: n.cp})
		} else {
			c.emit(rxInst{op: opCharFold, cp: n.cp, fold: int8(n.fold)})
		}
	case rxDotK:
		c.emit(rxInst{op: opDot, flags: n.flags})
	case rxSetK:
		c.emit(rxInst{op: opSet, pred: n.pred})
	case rxLineBrK:
		c.emit(rxInst{op: opLineBreak})
	case rxCatK:
		for _, k := range n.kids {
			c.gen(k)
		}
	case rxAltK:
		var jumps []int
		for i, k := range n.kids {
			if i < len(n.kids)-1 {
				sp := c.emit(rxInst{op: opSplit})
				c.insts[sp].a = c.pc()
				c.gen(k)
				jumps = append(jumps, c.emit(rxInst{op: opJmp}))
				c.insts[sp].b = c.pc()
			} else {
				c.gen(k)
			}
		}
		for _, j := range jumps {
			c.insts[j].a = c.pc()
		}
	case rxGroupK:
		c.emit(rxInst{op: opGOpen, n: int32(n.n)})
		c.gen(n.kids[0])
		c.emit(rxInst{op: opGClose, n: int32(n.n)})
	case rxAssertK:
		c.emit(rxInst{op: opAssert, n: int32(n.n), flags: n.flags})
	case rxBackrefK:
		c.emit(rxInst{op: opBackref, n: int32(n.n), fold: int8(n.fold)})
	case rxLookK:
		var in rxInfo
		in.reset()
		if n.behind {
			rxStudy(n.kids[0], &in)
		}
		at := c.emit(rxInst{op: opLook, neg: n.neg, behind: n.behind, cpMode: n.cpMode, min: in.min, max: in.max})
		c.nest++
		c.gen(n.kids[0])
		c.nest--
		c.emit(rxInst{op: opSubEnd})
		c.insts[at].a = c.pc()
	case rxAtomicK:
		at := c.emit(rxInst{op: opAtomic})
		c.nest++
		c.gen(n.kids[0])
		c.nest--
		c.emit(rxInst{op: opSubEnd})
		c.insts[at].a = c.pc()
	case rxRepeatK:
		c.genRepeat(n)
	}
}

func (c *rxCompiler) genRepeat(n *rxNode) {
	body := n.kids[0]
	if n.max == 0 {
		return
	}
	if n.single {
		in := rxInst{op: opRepAtom, min: n.min, max: n.max, mode: int8(n.mode)}
		switch body.kind {
		case rxLitK:
			if body.fold == foldNone {
				in.atom = opChar
			} else {
				in.atom = opCharFold
				in.fold = int8(body.fold)
			}
			in.cp = body.cp
		case rxDotK:
			in.atom = opDot
			in.flags = body.flags
		case rxSetK:
			in.atom = opSet
			in.pred = body.pred
		}
		c.emit(in)
		return
	}
	if n.mode != modePossessive && !(n.min == 0 && n.max == 1) {
		var in rxInfo
		in.reset()
		rxStudy(body, &in)
		if in.det && in.maxValid && in.min == 0 && in.max == 0 && n.min == 0 {
			// A group loop whose body has fixed length 0 never captures:
			// the body is tried once, for what it leaks, and the loop is done.
			// A lazy one tries the rest first and the body only when
			// that fails, again for what it leaks, then the rest again.
			inner := body
			if inner.kind == rxGroupK {
				inner = inner.kids[0]
			}
			sp := -1
			if n.mode == modeLazy {
				sp = c.emit(rxInst{op: opSplit})
			}
			bodyAt := c.pc()
			at := c.emit(rxInst{op: opAtomic, neg: true})
			c.nest++
			c.gen(inner)
			c.nest--
			c.emit(rxInst{op: opSubEnd})
			c.insts[at].a = c.pc()
			if sp >= 0 {
				c.insts[sp].a, c.insts[sp].b = c.pc(), bodyAt
			}
			return
		}
	}
	if n.mode != modePossessive && !(n.min == 0 && n.max == 1) && !rxCurlyBody(body) {
		var in rxInfo
		in.reset()
		rxStudy(body, &in)
		if in.det {
			// A loop over a body that cannot match two ways: each iteration
			// is final once it has matched (what its nested groups captured
			// is not undone), and only the number of iterations backtracks.
			inner, own := body, int32(0)
			if body.kind == rxGroupK {
				inner, own = body.kids[0], int32(body.n)
			}
			if own > 0 && n.min != n.max {
				c.freeze = true
			}
			at := c.emit(rxInst{op: opDetLoop, n: own, min: n.min, max: n.max, mode: int8(n.mode)})
			c.nest++
			c.gen(inner)
			c.nest--
			c.emit(rxInst{op: opSubEnd})
			c.insts[at].a = c.pc()
			return
		}
	}
	if n.mode == modePossessive {
		// Each iteration is matched once and kept: what its groups captured
		// stays, even if the loop then falls short of its minimum or the
		// rest of the pattern fails.
		at := c.emit(rxInst{op: opPossLoop, min: n.min, max: n.max})
		c.nest++
		c.gen(body)
		c.nest--
		c.emit(rxInst{op: opSubEnd})
		c.insts[at].a = c.pc()
		return
	}
	c.genLoop(n, n.mode)
}

func (c *rxCompiler) genLoop(n *rxNode, mode int) {
	body := n.kids[0]
	if n.min == 0 && n.max == 1 {
		sp := c.emit(rxInst{op: opSplit})
		bodyAt := c.pc()
		c.gen(body)
		end := c.pc()
		if mode == modeLazy {
			c.insts[sp].a, c.insts[sp].b = end, bodyAt
		} else {
			c.insts[sp].a, c.insts[sp].b = bodyAt, end
		}
		return
	}
	k := int32(c.nloops)
	c.nloops++
	c.emit(rxInst{op: opLoopInit, n: k})
	head := c.emit(rxInst{op: opLoopHead, n: k, min: n.min, max: n.max, mode: int8(mode)})
	if c.memo && c.nest == 0 && n.max == rxMaxReps {
		// Once past its minimum, where this loop stands is decided by the
		// position alone (nothing outside it counts, and no reference reads
		// a capture): a position it failed from once it fails from again.
		c.nmemo++
		c.insts[head].b = int32(c.nmemo)
	}
	c.nest++
	c.gen(body)
	c.nest--
	c.emit(rxInst{op: opLoopTail, n: k, a: int32(head)})
	c.insts[head].a = c.pc()
}

// rxStartsAnchored is whether the pattern's first element is ^ (without
// MULTILINE) or \A.
func rxStartsAnchored(n *rxNode) bool {
	for n != nil {
		switch n.kind {
		case rxAssertK:
			return n.n == asBol || n.n == asBeginInput
		case rxCatK:
			if len(n.kids) == 0 || n.n == 1 { // n == 1: a (?:...) group
				return false
			}
			n = n.kids[0]
		default:
			return false
		}
	}
	return false
}

// rxFirst is what a match can start with: which ASCII units, and whether a
// non-ASCII one. A search skips starts that cannot match, without running
// the machine at them. nil: the pattern can start with anything (it can
// match empty, or begins with an assertion, a look-around or a reference).
type rxFirst struct {
	ascii    [128]bool
	nonASCII bool
}

func rxFirstOf(p *rxProg) *rxFirst {
	f := &rxFirst{}
	seen := make([]bool, len(p.insts))
	var walk func(pc int) bool // false: the walk cannot bound the start
	atom := func(in *rxInst) {
		for c := 0; c < 128; c++ {
			if in.asc[c] {
				f.ascii[c] = true
			}
		}
		a := in.atom
		if in.op != opRepAtom {
			a = in.op
		}
		if !(a == opChar && in.cp < 128) {
			f.nonASCII = true
		}
	}
	walk = func(pc int) bool {
		for {
			if seen[pc] {
				return true
			}
			seen[pc] = true
			in := &p.insts[pc]
			switch in.op {
			case opChar, opCharFold, opDot, opSet:
				atom(in)
				return true
			case opRepAtom:
				atom(in)
				if in.min > 0 {
					return true
				}
				pc++
			case opGOpen, opGClose, opLoopInit:
				pc++
			case opJmp:
				pc = int(in.a)
			case opSplit:
				if !walk(int(in.a)) {
					return false
				}
				pc = int(in.b)
			case opLoopHead:
				if in.min == 0 && !walk(int(in.a)) {
					return false
				}
				pc++
			case opDetLoop, opPossLoop:
				if in.min == 0 && !walk(int(in.a)) {
					return false
				}
				pc++
			case opAtomic:
				pc++
			case opAssert:
				// \b and \B read the unit at the position when one is there
				// (the scan stops at the end, where they would set hitEnd),
				// so a start they let through is judged by what follows.
				if in.n != asWordB && in.n != asNonWordB {
					return false
				}
				pc++
			default: // match, sub-match end, tail, assertion, look-around, reference, \R
				return false
			}
		}
	}
	if !walk(0) {
		return nil
	}
	return f
}

// rxAtomTable fills the ASCII table of an atom instruction, so the machine
// tests an ASCII unit by lookup instead of through the class's predicate.
func rxAtomTable(in *rxInst) {
	a := in.op
	if a == opRepAtom {
		a = in.atom
	}
	switch a {
	case opChar, opCharFold, opDot, opSet:
	default:
		return
	}
	t := new([128]bool)
	for c := rune(0); c < 128; c++ {
		switch a {
		case opChar:
			t[c] = c == in.cp
		case opCharFold:
			t[c] = rxLitMatch(int(in.fold), in.cp, c)
		case opDot:
			t[c] = in.flags&PatternDotall != 0 || !rxIsLineTerm(c, in.flags&PatternUnixLines != 0)
		case opSet:
			t[c] = in.pred(c)
		}
	}
	in.asc = t
}

func rxHasBackref(n *rxNode) bool {
	if n.kind == rxBackrefK {
		return true
	}
	for _, k := range n.kids {
		if rxHasBackref(k) {
			return true
		}
	}
	return false
}

// rxNeeds finds, for each greedy repeat of an atom, the atom that must
// follow it (past any group markers, which neither consume nor fail), so
// that giving back can skip the positions that atom cannot accept.
func rxNeeds(insts []rxInst) {
	for i := range insts {
		if in := &insts[i]; in.op == opRepAtom && in.mode == modeGreedy {
			k := i + 1
			for k < len(insts) && (insts[k].op == opGOpen || insts[k].op == opGClose) {
				k++
			}
			if k < len(insts) && insts[k].op >= opChar && insts[k].op <= opSet {
				in.need = insts[k].asc
				if nx := &insts[k]; nx.op == opChar && nx.cp < 128 && in.asc != nil && !in.asc[nx.cp] {
					in.noGive = true
				}
			}
		}
	}
}
