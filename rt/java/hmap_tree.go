// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// Tree bins of the hashed maps (🎯T36, D89): a bin that grows long is
// kept as a red-black tree ordered by (hash, natural order, class name,
// identity hash), and, as a chain, in the order the iteration visits it.
//
// Written clean-room from Cormen, Leiserson, Rivest and Stein,
// Introduction to Algorithms (red-black trees: insertion with fix-up,
// deletion by the successor), and from what JDK 21 does with it, which
// scripts/mapsprobe/P.java reads off the table of a running map:
//
//   - a bin of 8 nodes that a put appends to (a bin of 7 that compute,
//     computeIfAbsent or merge inserts into) becomes a tree, if the
//     table has 64 slots or more; its nodes are copies (entries held
//     from before stop being live) in the chain's order, the tree built
//     by inserting them one by one, and the root then moved to the
//     chain's front;
//   - a node put into a tree bin goes into the chain right after its
//     parent, and the root is moved to the front again;
//   - a removal through the map (not an iterator's) gives the bin back
//     as a chain, copied, if its tree has become too thin; otherwise it
//     takes the node out of the chain and the tree, and moves the root to
//     the front;
//   - a bin that a resize splits keeps the order of its chain in both
//     halves; a half of 6 or fewer nodes is a chain again, a longer half
//     is a tree: the same one when the other half is empty, a rebuilt
//     one (root first) when it is not.

// comparableSelfJDK are the JDK classes the runtime models that declare
// "implements Comparable<itself>" (read off the JVM by reflection).
var comparableSelfJDK = map[string]bool{
	"java.lang.Boolean": true, "java.lang.Byte": true, "java.lang.Character": true,
	"java.lang.Double": true, "java.lang.Float": true, "java.lang.Integer": true,
	"java.lang.Long": true, "java.lang.Short": true, "java.lang.String": true,
	"java.lang.StringBuffer": true, "java.lang.StringBuilder": true,
	"java.math.BigDecimal": true, "java.math.BigInteger": true, "java.net.URI": true,
	"java.nio.charset.Charset": true, "java.time.Duration": true, "java.time.Instant": true,
	"java.time.LocalTime": true, "java.time.OffsetDateTime": true, "java.time.ZoneOffset": true,
	"java.util.Date": true, "java.util.UUID": true,
}

// comparableClassFor is the class of x when it declares "implements
// Comparable<itself>", else nil.
func comparableClassFor(x any) *Class {
	switch x.(type) {
	case string:
		return stringClass
	case *int32:
		return integerClass
	case nil:
		return nil
	}
	c := GetClass(x)
	if c.comparableSelf || comparableSelfJDK[c.name] {
		return c
	}
	return nil
}

// compareSameClass is k.compareTo(x) when x is of class kc, else 0.
func compareSameClass(kc *Class, k, x any) int32 {
	if x == nil || GetClass(x) != kc {
		return 0
	}
	return CompareTo(k, x)
}

// tieBreakOrder orders two keys the natural order does not: by class
// name, then by identity hash.
func tieBreakOrder(a, b any) int32 {
	if a != nil && b != nil {
		if d := StringCompareTo(GetClass(a).GetName(), GetClass(b).GetName()); d != 0 {
			return d
		}
	}
	if IdentityHashCode(a) <= IdentityHashCode(b) {
		return -1
	}
	return 1
}

// treeRoot is the root of the tree n belongs to.
func treeRoot(n *hashNode) *hashNode {
	for n.ext.parent != nil {
		n = n.ext.parent
	}
	return n
}

// treeFind looks for the key k of hash h in the subtree p.
func treeFind(p *hashNode, h int32, k any, kc *Class, kcKnown bool) *hashNode {
	for p != nil {
		switch {
		case p.hash > h:
			p = p.ext.left
			continue
		case p.hash < h:
			p = p.ext.right
			continue
		case keysMatch(k, p.key):
			return p
		case p.ext.left == nil:
			p = p.ext.right
			continue
		case p.ext.right == nil:
			p = p.ext.left
			continue
		}
		if !kcKnown {
			kc, kcKnown = comparableClassFor(k), true
		}
		if kc != nil {
			if d := compareSameClass(kc, k, p.key); d != 0 {
				if d < 0 {
					p = p.ext.left
				} else {
					p = p.ext.right
				}
				continue
			}
		}
		if q := treeFind(p.ext.right, h, k, kc, kcKnown); q != nil {
			return q
		}
		p = p.ext.left
	}
	return nil
}

// treeLookup is the node of key k in the bin that starts at first.
func treeLookup(first *hashNode, h int32, k any) *hashNode {
	return treeFind(treeRoot(first), h, k, nil, false)
}

// moveRootToFront makes the root of a tree the first node of its bin.
func moveRootToFront(tab []*hashNode, root *hashNode) {
	if root == nil || len(tab) == 0 {
		return
	}
	i := int(root.hash) & (len(tab) - 1)
	first := tab[i]
	if root == first {
		return
	}
	tab[i] = root
	if p := root.ext.prev; p != nil {
		p.next = root.next
	}
	if n := root.next; n != nil {
		n.ext.prev = root.ext.prev
	}
	if first != nil {
		first.ext.prev = root
	}
	root.next = first
	root.ext.prev = nil
}

// replaceNode makes the node that takes the place of p, as a tree node
// or a chain node; in a linked map it takes p's place in the order too.
func (m *hashMapBase) replaceNode(p *hashNode, tree bool) *hashNode {
	var q *hashNode
	if tree || m.linked {
		q = newExtNode(p.hash, p.key, p.value)
	} else {
		q = &hashNode{hash: p.hash, key: p.key, value: p.value}
	}
	q.tree, q.linked = tree, p.linked
	if m.linked {
		q.ext.before, q.ext.after = p.ext.before, p.ext.after
		if q.ext.before == nil {
			m.head = q
		} else {
			q.ext.before.ext.after = q
		}
		if q.ext.after == nil {
			m.tail = q
		} else {
			q.ext.after.ext.before = q
		}
	}
	return q
}

// untreeify gives a bin's nodes back as a chain of copies.
func (m *hashMapBase) untreeify(first *hashNode) *hashNode {
	var hd, tl *hashNode
	for e := first; e != nil; e = e.next {
		q := m.replaceNode(e, false)
		if tl == nil {
			hd = q
		} else {
			tl.next = q
		}
		tl = q
	}
	return hd
}

// treeifyBin handles the bin of hash h that has grown long: a small
// table grows instead, a large one turns the bin into a tree.
func (m *hashMapBase) treeifyBin(h int32) {
	tab := m.table
	if len(tab) < minTreeifyCapacity {
		m.resize()
		return
	}
	i := int(h) & (len(tab) - 1)
	var hd, tl *hashNode
	for e := tab[i]; e != nil; e = e.next {
		q := m.replaceNode(e, true)
		q.ext.prev = tl
		if tl == nil {
			hd = q
		} else {
			tl.next = q
		}
		tl = q
	}
	if hd == nil {
		return
	}
	tab[i] = hd
	buildTree(tab, hd)
}

// buildTree arranges the nodes of the chain hd (tree nodes with their
// prev and next set) into a red-black tree and moves its root to the
// front of the chain.
func buildTree(tab []*hashNode, hd *hashNode) {
	moveRootToFront(tab, treeFromChain(hd))
}

// treeFromChain inserts the nodes of the chain hd into a red-black tree,
// in chain order, and returns its root.
func treeFromChain(hd *hashNode) *hashNode {
	var root *hashNode
	for x := hd; x != nil; {
		next := x.next
		x.ext.left, x.ext.right = nil, nil
		if root == nil {
			x.ext.parent, x.red = nil, false
			root = x
			x = next
			continue
		}
		k, h := x.key, x.hash
		kc, kcKnown := (*Class)(nil), false
		for p := root; ; {
			var dir int32
			switch {
			case p.hash > h:
				dir = -1
			case p.hash < h:
				dir = 1
			default:
				if !kcKnown {
					kc, kcKnown = comparableClassFor(k), true
				}
				if kc != nil {
					dir = compareSameClass(kc, k, p.key)
				}
				if dir == 0 {
					dir = tieBreakOrder(k, p.key)
				}
			}
			xp := p
			if dir <= 0 {
				p = p.ext.left
			} else {
				p = p.ext.right
			}
			if p == nil {
				x.ext.parent = xp
				if dir <= 0 {
					xp.ext.left = x
				} else {
					xp.ext.right = x
				}
				root = balanceInsertion(root, x)
				break
			}
		}
		x = next
	}
	return root
}

// putTreeVal puts a key into the tree bin that starts at first: the node
// of the key when it is there, or nil after adding one.
func (m *hashMapBase) putTreeVal(first *hashNode, h int32, k, v any) *hashNode {
	root := treeRoot(first)
	kc, kcKnown, searched := (*Class)(nil), false, false
	p := root
	for {
		var dir int32
		switch {
		case p.hash > h:
			dir = -1
		case p.hash < h:
			dir = 1
		case keysMatch(k, p.key):
			return p
		default:
			if !kcKnown {
				kc, kcKnown = comparableClassFor(k), true
			}
			if kc != nil {
				dir = compareSameClass(kc, k, p.key)
			}
			if dir == 0 {
				if !searched {
					searched = true
					if q := treeFind(p.ext.left, h, k, kc, kcKnown); q != nil {
						return q
					}
					if q := treeFind(p.ext.right, h, k, kc, kcKnown); q != nil {
						return q
					}
				}
				dir = tieBreakOrder(k, p.key)
			}
		}
		xp := p
		if dir <= 0 {
			p = p.ext.left
		} else {
			p = p.ext.right
		}
		if p != nil {
			continue
		}
		x := m.newNodeIn(h, k, v, true)
		x.tree = true
		xpn := xp.next
		xp.next = x
		x.next = xpn
		x.ext.prev = xp
		if xpn != nil {
			xpn.ext.prev = x
		}
		x.ext.parent = xp
		if dir <= 0 {
			xp.ext.left = x
		} else {
			xp.ext.right = x
		}
		moveRootToFront(m.table, balanceInsertion(root, x))
		return nil
	}
}

// removeTreeNode takes node p out of the tree bin at slot i. A
// movable removal may turn a thin tree back into a chain and puts the
// root first; an iterator's leaves the shape of the bin alone.
func (m *hashMapBase) removeTreeNode(p *hashNode, i int, movable bool) {
	tab := m.table
	first := tab[i]
	succ, pred := p.next, p.ext.prev
	if pred == nil {
		first = succ
		tab[i] = succ
	} else {
		pred.next = succ
	}
	if succ != nil {
		succ.ext.prev = pred
	}
	if first == nil {
		return
	}
	root := treeRoot(first)
	if movable && (root.ext.right == nil || root.ext.left == nil || root.ext.left.ext.left == nil) {
		tab[i] = m.untreeify(first)
		return
	}
	root = deleteFromTree(root, p)
	if movable {
		moveRootToFront(tab, root)
	}
}

// splitTree divides the tree bin that starts at first (slot j of a table
// of oldCap slots) between slots j and j+oldCap of the new table.
func (m *hashMapBase) splitTree(newTab []*hashNode, first *hashNode, j, oldCap int) {
	var loHead, loTail, hiHead, hiTail *hashNode
	lo, hi := 0, 0
	for e := first; e != nil; {
		next := e.next
		e.next = nil
		if int(e.hash)&oldCap == 0 {
			e.ext.prev = loTail
			if loTail == nil {
				loHead = e
			} else {
				loTail.next = e
			}
			loTail = e
			lo++
		} else {
			e.ext.prev = hiTail
			if hiTail == nil {
				hiHead = e
			} else {
				hiTail.next = e
			}
			hiTail = e
			hi++
		}
		e = next
	}
	place := func(head *hashNode, n, slot int, other *hashNode) {
		if head == nil {
			return
		}
		if n <= untreeifyThreshold {
			newTab[slot] = m.untreeify(head)
			return
		}
		newTab[slot] = head
		if other != nil {
			buildTree(newTab, head)
		}
	}
	place(loHead, lo, j, hiHead)
	place(hiHead, hi, j+oldCap, loHead)
}

// ---- the red-black tree (CLRS) --------------------------------------

func rotateLeft(root, p *hashNode) *hashNode {
	r := p.ext.right
	p.ext.right = r.ext.left
	if r.ext.left != nil {
		r.ext.left.ext.parent = p
	}
	r.ext.parent = p.ext.parent
	switch {
	case p.ext.parent == nil:
		root = r
	case p.ext.parent.ext.left == p:
		p.ext.parent.ext.left = r
	default:
		p.ext.parent.ext.right = r
	}
	r.ext.left = p
	p.ext.parent = r
	return root
}

func rotateRight(root, p *hashNode) *hashNode {
	l := p.ext.left
	p.ext.left = l.ext.right
	if l.ext.right != nil {
		l.ext.right.ext.parent = p
	}
	l.ext.parent = p.ext.parent
	switch {
	case p.ext.parent == nil:
		root = l
	case p.ext.parent.ext.right == p:
		p.ext.parent.ext.right = l
	default:
		p.ext.parent.ext.left = l
	}
	l.ext.right = p
	p.ext.parent = l
	return root
}

func isRed(n *hashNode) bool { return n != nil && n.red }

// balanceInsertion restores the red-black properties after x, a leaf,
// was linked in; it returns the root.
func balanceInsertion(root, x *hashNode) *hashNode {
	x.red = true
	for x != root && x.ext.parent.red {
		xp := x.ext.parent
		xpp := xp.ext.parent
		if xp == xpp.ext.left {
			if u := xpp.ext.right; isRed(u) {
				xp.red, u.red, xpp.red = false, false, true
				x = xpp
				continue
			}
			if x == xp.ext.right {
				x = xp
				root = rotateLeft(root, x)
				xp = x.ext.parent
				xpp = xp.ext.parent
			}
			xp.red, xpp.red = false, true
			root = rotateRight(root, xpp)
		} else {
			if u := xpp.ext.left; isRed(u) {
				xp.red, u.red, xpp.red = false, false, true
				x = xpp
				continue
			}
			if x == xp.ext.left {
				x = xp
				root = rotateRight(root, x)
				xp = x.ext.parent
				xpp = xp.ext.parent
			}
			xp.red, xpp.red = false, true
			root = rotateLeft(root, xpp)
		}
	}
	root.red = false
	return root
}

// transplant puts subtree v (possibly nil) where u was.
func transplant(root, u, v *hashNode) *hashNode {
	switch {
	case u.ext.parent == nil:
		root = v
	case u == u.ext.parent.ext.left:
		u.ext.parent.ext.left = v
	default:
		u.ext.parent.ext.right = v
	}
	if v != nil {
		v.ext.parent = u.ext.parent
	}
	return root
}

// deleteFromTree takes z out of the tree with the given root and
// rebalances; it returns the new root (nil for an emptied tree).
func deleteFromTree(root, z *hashNode) *hashNode {
	var x, xParent *hashNode
	removedRed := z.red
	switch {
	case z.ext.left == nil:
		x, xParent = z.ext.right, z.ext.parent
		root = transplant(root, z, z.ext.right)
	case z.ext.right == nil:
		x, xParent = z.ext.left, z.ext.parent
		root = transplant(root, z, z.ext.left)
	default:
		y := z.ext.right
		for y.ext.left != nil {
			y = y.ext.left
		}
		removedRed = y.red
		x = y.ext.right
		if y.ext.parent == z {
			xParent = y
		} else {
			xParent = y.ext.parent
			root = transplant(root, y, y.ext.right)
			y.ext.right = z.ext.right
			y.ext.right.ext.parent = y
		}
		root = transplant(root, z, y)
		y.ext.left = z.ext.left
		y.ext.left.ext.parent = y
		y.red = z.red
	}
	if !removedRed {
		root = balanceDeletion(root, x, xParent)
	}
	return root
}

// balanceDeletion restores the properties after a black node was removed:
// x is the node that took its place (possibly nil) and xp x's parent.
func balanceDeletion(root, x, xp *hashNode) *hashNode {
	for x != root && !isRed(x) {
		if xp == nil {
			break
		}
		if x == xp.ext.left {
			w := xp.ext.right
			if isRed(w) {
				w.red, xp.red = false, true
				root = rotateLeft(root, xp)
				w = xp.ext.right
			}
			if !isRed(w.ext.left) && !isRed(w.ext.right) {
				w.red = true
				x, xp = xp, xp.ext.parent
				continue
			}
			if !isRed(w.ext.right) {
				w.ext.left.red, w.red = false, true
				root = rotateRight(root, w)
				w = xp.ext.right
			}
			w.red, xp.red = xp.red, false
			if w.ext.right != nil {
				w.ext.right.red = false
			}
			root = rotateLeft(root, xp)
		} else {
			w := xp.ext.left
			if isRed(w) {
				w.red, xp.red = false, true
				root = rotateRight(root, xp)
				w = xp.ext.left
			}
			if !isRed(w.ext.left) && !isRed(w.ext.right) {
				w.red = true
				x, xp = xp, xp.ext.parent
				continue
			}
			if !isRed(w.ext.left) {
				w.ext.right.red, w.red = false, true
				root = rotateLeft(root, w)
				w = xp.ext.left
			}
			w.red, xp.red = xp.red, false
			if w.ext.left != nil {
				w.ext.left.red = false
			}
			root = rotateRight(root, xp)
		}
		x = root
		break
	}
	if x != nil {
		x.red = false
	}
	return root
}
