// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// HashMap's tree bins (HashMap.TreeNode, JDK 21), ported for their
// effect on iteration order: a bin is a red-black tree whose nodes are
// also linked by next, the root first (moveRootToFront), a new node
// linked after its parent; a node is replaced by a new object when its
// bin is treeified or untreeified, so an entry obtained before no longer
// writes through, as on the JVM (D63).

const (
	untreeifyThreshold = 6
)

// comparableClassFor is HashMap.comparableClassFor: the class of x if it
// is "class C implements Comparable<C>" (String, the boxes, an
// application class whose class object says so), else nil.
func comparableClassFor(x any) *Class {
	switch x.(type) {
	case string:
		return stringClass
	case *int32, *int64, *int16, *int8, *uint16, *float64, *float32, *bool:
		return GetClass(x)
	case nil:
		return nil
	}
	c := GetClass(x)
	if c.comparableSelf {
		return c
	}
	return nil
}

// compareComparables is HashMap.compareComparables.
func compareComparables(kc *Class, k, x any) int32 {
	if x == nil || GetClass(x) != kc {
		return 0
	}
	return CompareTo(k, x)
}

// tieBreakOrder is HashMap.tieBreakOrder: class names, then identity
// hash codes (which no two runs of the JVM need agree on).
func tieBreakOrder(a, b any) int32 {
	var d int32
	if a == nil || b == nil {
		d = 0
	} else {
		d = StringCompareTo(GetClass(a).GetName(), GetClass(b).GetName())
	}
	if d == 0 {
		if IdentityHashCode(a) <= IdentityHashCode(b) {
			return -1
		}
		return 1
	}
	return d
}

func (p *hashNode) root() *hashNode {
	r := p
	for r.parent != nil {
		r = r.parent
	}
	return r
}

func moveRootToFront(tab []*hashNode, root *hashNode) {
	n := len(tab)
	if root == nil || n == 0 {
		return
	}
	index := (n - 1) & int(root.hash)
	first := tab[index]
	if root != first {
		tab[index] = root
		rp := root.prev
		if rn := root.next; rn != nil {
			rn.prev = rp
		}
		if rp != nil {
			rp.next = root.next
		}
		if first != nil {
			first.prev = root
		}
		root.next = first
		root.prev = nil
	}
}

// find is TreeNode.find.
func (p *hashNode) find(h int32, k any, kc *Class) *hashNode {
	for p != nil {
		pl, pr := p.left, p.right
		ph := p.hash
		switch {
		case ph > h:
			p = pl
		case ph < h:
			p = pr
		case Same(p.key, k) || k != nil && keyEquals(k, p.key):
			return p
		case pl == nil:
			p = pr
		case pr == nil:
			p = pl
		default:
			if kc == nil {
				kc = comparableClassFor(k)
			}
			if kc != nil {
				if dir := compareComparables(kc, k, p.key); dir != 0 {
					if dir < 0 {
						p = pl
					} else {
						p = pr
					}
					continue
				}
			}
			if q := pr.find(h, k, kc); q != nil {
				return q
			}
			p = pl
		}
	}
	return nil
}

func (p *hashNode) getTreeNode(h int32, k any) *hashNode {
	r := p
	if p.parent != nil {
		r = p.root()
	}
	return r.find(h, k, nil)
}

// treeify is TreeNode.treeify on the bin whose first node is b.
func treeify(tab []*hashNode, b *hashNode) {
	var root *hashNode
	for x := b; x != nil; {
		next := x.next
		x.left, x.right = nil, nil
		if root == nil {
			x.parent = nil
			x.red = false
			root = x
		} else {
			k, h := x.key, x.hash
			var kc *Class
			kcDone := false
			for p := root; ; {
				var dir int32
				ph := p.hash
				switch {
				case ph > h:
					dir = -1
				case ph < h:
					dir = 1
				default:
					if !kcDone {
						kc, kcDone = comparableClassFor(k), true
					}
					if kc == nil {
						dir = tieBreakOrder(k, p.key)
					} else if dir = compareComparables(kc, k, p.key); dir == 0 {
						dir = tieBreakOrder(k, p.key)
					}
				}
				xp := p
				if dir <= 0 {
					p = p.left
				} else {
					p = p.right
				}
				if p == nil {
					x.parent = xp
					if dir <= 0 {
						xp.left = x
					} else {
						xp.right = x
					}
					root = balanceInsertion(root, x)
					break
				}
			}
		}
		x = next
	}
	moveRootToFront(tab, root)
}

// replacementNode is HashMap.replacementNode and
// LinkedHashMap.replacementNode / replacementTreeNode: a new node object
// in the old one's place, in the linked order too.
func (m *hashMapBase) replacementNode(p *hashNode, next *hashNode, tree bool) *hashNode {
	q := &hashNode{hash: p.hash, key: p.key, value: p.value, next: next, tree: tree, linked: m.linked}
	if m.linked {
		b, a := p.before, p.after
		q.before, q.after = b, a
		if b == nil {
			m.head = q
		} else {
			b.after = q
		}
		if a == nil {
			m.tail = q
		} else {
			a.before = q
		}
	}
	return q
}

// untreeify is TreeNode.untreeify: plain nodes in the bin's next order.
func (m *hashMapBase) untreeify(b *hashNode) *hashNode {
	var hd, tl *hashNode
	for q := b; q != nil; q = q.next {
		p := m.replacementNode(q, nil, false)
		if tl == nil {
			hd = p
		} else {
			tl.next = p
		}
		tl = p
	}
	return hd
}

// treeifyBinAt is HashMap.treeifyBin.
func (m *hashMapBase) treeifyBinAt(h int32) {
	tab := m.table
	n := len(tab)
	if n < minTreeifyCapacity {
		m.resize()
		return
	}
	index := (n - 1) & int(h)
	e := tab[index]
	if e == nil {
		return
	}
	var hd, tl *hashNode
	for ; e != nil; e = e.next {
		p := m.replacementNode(e, nil, true)
		if tl == nil {
			hd = p
		} else {
			p.prev = tl
			tl.next = p
		}
		tl = p
	}
	tab[index] = hd
	if hd != nil {
		treeify(tab, hd)
	}
}

// putTreeVal is TreeNode.putTreeVal: the existing node for the key, or
// nil after inserting a new one.
func (m *hashMapBase) putTreeVal(first *hashNode, h int32, k, v any) *hashNode {
	var kc *Class
	kcDone := false
	searched := false
	root := first
	if first.parent != nil {
		root = first.root()
	}
	for p := root; ; {
		var dir int32
		ph := p.hash
		switch {
		case ph > h:
			dir = -1
		case ph < h:
			dir = 1
		case Same(p.key, k) || k != nil && keyEquals(k, p.key):
			return p
		default:
			if !kcDone {
				kc, kcDone = comparableClassFor(k), true
			}
			if kc != nil {
				dir = compareComparables(kc, k, p.key)
			}
			if kc == nil || dir == 0 {
				if !searched {
					searched = true
					if ch := p.left; ch != nil {
						if q := ch.find(h, k, kc); q != nil {
							return q
						}
					}
					if ch := p.right; ch != nil {
						if q := ch.find(h, k, kc); q != nil {
							return q
						}
					}
				}
				dir = tieBreakOrder(k, p.key)
			}
		}
		xp := p
		if dir <= 0 {
			p = p.left
		} else {
			p = p.right
		}
		if p == nil {
			xpn := xp.next
			x := m.newNode(h, k, v, xpn)
			x.tree = true
			if dir <= 0 {
				xp.left = x
			} else {
				xp.right = x
			}
			xp.next = x
			x.parent, x.prev = xp, xp
			if xpn != nil {
				xpn.prev = x
			}
			moveRootToFront(m.table, balanceInsertion(root, x))
			return nil
		}
	}
}

// removeTreeNode is TreeNode.removeTreeNode.
func (m *hashMapBase) removeTreeNode(p *hashNode, movable bool) {
	tab := m.table
	n := len(tab)
	if n == 0 {
		return
	}
	index := (n - 1) & int(p.hash)
	first := tab[index]
	root := first
	succ, pred := p.next, p.prev
	if pred == nil {
		tab[index] = succ
		first = succ
	} else {
		pred.next = succ
	}
	if succ != nil {
		succ.prev = pred
	}
	if first == nil {
		return
	}
	if root.parent != nil {
		root = root.root()
	}
	if root == nil || movable && (root.right == nil || root.left == nil || root.left.left == nil) {
		tab[index] = m.untreeify(first)
		return
	}
	pl, pr := p.left, p.right
	var replacement *hashNode
	switch {
	case pl != nil && pr != nil:
		s := pr
		for s.left != nil {
			s = s.left
		}
		s.red, p.red = p.red, s.red
		sr := s.right
		pp := p.parent
		if s == pr {
			p.parent = s
			s.right = p
		} else {
			sp := s.parent
			p.parent = sp
			if sp != nil {
				if s == sp.left {
					sp.left = p
				} else {
					sp.right = p
				}
			}
			s.right = pr
			if pr != nil {
				pr.parent = s
			}
		}
		p.left = nil
		p.right = sr
		if sr != nil {
			sr.parent = p
		}
		s.left = pl
		if pl != nil {
			pl.parent = s
		}
		s.parent = pp
		switch {
		case pp == nil:
			root = s
		case p == pp.left:
			pp.left = s
		default:
			pp.right = s
		}
		if sr != nil {
			replacement = sr
		} else {
			replacement = p
		}
	case pl != nil:
		replacement = pl
	case pr != nil:
		replacement = pr
	default:
		replacement = p
	}
	if replacement != p {
		pp := p.parent
		replacement.parent = pp
		switch {
		case pp == nil:
			root = replacement
			root.red = false
		case p == pp.left:
			pp.left = replacement
		default:
			pp.right = replacement
		}
		p.left, p.right, p.parent = nil, nil, nil
	}
	r := root
	if !p.red {
		r = balanceDeletion(root, replacement)
	}
	if replacement == p {
		pp := p.parent
		p.parent = nil
		if pp != nil {
			if p == pp.left {
				pp.left = nil
			} else if p == pp.right {
				pp.right = nil
			}
		}
	}
	if movable {
		moveRootToFront(tab, r)
	}
}

// split is TreeNode.split: the bin at index of the old table divides
// into its low and high halves of the new one, each untreeified when it
// is small and treeified again when the other half took nodes away.
func (m *hashMapBase) split(tab []*hashNode, b *hashNode, index, bit int) {
	var loHead, loTail, hiHead, hiTail *hashNode
	lc, hc := 0, 0
	for e := b; e != nil; {
		next := e.next
		e.next = nil
		if int(e.hash)&bit == 0 {
			e.prev = loTail
			if loTail == nil {
				loHead = e
			} else {
				loTail.next = e
			}
			loTail = e
			lc++
		} else {
			e.prev = hiTail
			if hiTail == nil {
				hiHead = e
			} else {
				hiTail.next = e
			}
			hiTail = e
			hc++
		}
		e = next
	}
	if loHead != nil {
		if lc <= untreeifyThreshold {
			tab[index] = m.untreeify(loHead)
		} else {
			tab[index] = loHead
			if hiHead != nil {
				treeify(tab, loHead)
			}
		}
	}
	if hiHead != nil {
		if hc <= untreeifyThreshold {
			tab[index+bit] = m.untreeify(hiHead)
		} else {
			tab[index+bit] = hiHead
			if loHead != nil {
				treeify(tab, hiHead)
			}
		}
	}
}

func rotateLeft(root, p *hashNode) *hashNode {
	if p != nil {
		if r := p.right; r != nil {
			rl := r.left
			p.right = rl
			if rl != nil {
				rl.parent = p
			}
			pp := p.parent
			r.parent = pp
			switch {
			case pp == nil:
				root = r
				r.red = false
			case pp.left == p:
				pp.left = r
			default:
				pp.right = r
			}
			r.left = p
			p.parent = r
		}
	}
	return root
}

func rotateRight(root, p *hashNode) *hashNode {
	if p != nil {
		if l := p.left; l != nil {
			lr := l.right
			p.left = lr
			if lr != nil {
				lr.parent = p
			}
			pp := p.parent
			l.parent = pp
			switch {
			case pp == nil:
				root = l
				l.red = false
			case pp.right == p:
				pp.right = l
			default:
				pp.left = l
			}
			l.right = p
			p.parent = l
		}
	}
	return root
}

func balanceInsertion(root, x *hashNode) *hashNode {
	x.red = true
	for {
		xp := x.parent
		if xp == nil {
			x.red = false
			return x
		}
		xpp := xp.parent
		if !xp.red || xpp == nil {
			return root
		}
		if xpl := xpp.left; xp == xpl {
			if xppr := xpp.right; xppr != nil && xppr.red {
				xppr.red = false
				xp.red = false
				xpp.red = true
				x = xpp
			} else {
				if x == xp.right {
					x = xp
					root = rotateLeft(root, x)
					xp = x.parent
					if xp != nil {
						xpp = xp.parent
					} else {
						xpp = nil
					}
				}
				if xp != nil {
					xp.red = false
					if xpp != nil {
						xpp.red = true
						root = rotateRight(root, xpp)
					}
				}
			}
		} else {
			if xpl != nil && xpl.red {
				xpl.red = false
				xp.red = false
				xpp.red = true
				x = xpp
			} else {
				if x == xp.left {
					x = xp
					root = rotateRight(root, x)
					xp = x.parent
					if xp != nil {
						xpp = xp.parent
					} else {
						xpp = nil
					}
				}
				if xp != nil {
					xp.red = false
					if xpp != nil {
						xpp.red = true
						root = rotateLeft(root, xpp)
					}
				}
			}
		}
	}
}

func balanceDeletion(root, x *hashNode) *hashNode {
	for {
		if x == nil || x == root {
			return root
		}
		xp := x.parent
		if xp == nil {
			x.red = false
			return x
		}
		if x.red {
			x.red = false
			return root
		}
		if xpl := xp.left; xpl == x {
			xpr := xp.right
			if xpr != nil && xpr.red {
				xpr.red = false
				xp.red = true
				root = rotateLeft(root, xp)
				xp = x.parent
				if xp == nil {
					xpr = nil
				} else {
					xpr = xp.right
				}
			}
			if xpr == nil {
				x = xp
			} else {
				sl, sr := xpr.left, xpr.right
				if (sr == nil || !sr.red) && (sl == nil || !sl.red) {
					xpr.red = true
					x = xp
				} else {
					if sr == nil || !sr.red {
						if sl != nil {
							sl.red = false
						}
						xpr.red = true
						root = rotateRight(root, xpr)
						xp = x.parent
						if xp == nil {
							xpr = nil
						} else {
							xpr = xp.right
						}
					}
					if xpr != nil {
						xpr.red = xp != nil && xp.red
						if sr = xpr.right; sr != nil {
							sr.red = false
						}
					}
					if xp != nil {
						xp.red = false
						root = rotateLeft(root, xp)
					}
					x = root
				}
			}
		} else {
			if xpl != nil && xpl.red {
				xpl.red = false
				xp.red = true
				root = rotateRight(root, xp)
				xp = x.parent
				if xp == nil {
					xpl = nil
				} else {
					xpl = xp.left
				}
			}
			if xpl == nil {
				x = xp
			} else {
				sl, sr := xpl.left, xpl.right
				if (sl == nil || !sl.red) && (sr == nil || !sr.red) {
					xpl.red = true
					x = xp
				} else {
					if sl == nil || !sl.red {
						if sr != nil {
							sr.red = false
						}
						xpl.red = true
						root = rotateLeft(root, xpl)
						xp = x.parent
						if xp == nil {
							xpl = nil
						} else {
							xpl = xp.left
						}
					}
					if xpl != nil {
						xpl.red = xp != nil && xp.red
						if sl = xpl.left; sl != nil {
							sl.red = false
						}
					}
					if xp != nil {
						xp.red = false
						root = rotateRight(root, xp)
					}
					x = root
				}
			}
		}
	}
}
