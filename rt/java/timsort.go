// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// A stable merge sort for object arrays, written from Tim Peters'
// description of his list sort (CPython's Objects/listsort.txt): find
// natural runs, extend short ones to a minimum length by binary insertion,
// keep the pending runs on a stack that obeys a size invariant, and merge
// neighbours with the smaller run copied aside and "galloping" (exponential
// search) when one side keeps winning.
//
// What a program can see of this is the order in which the comparator is
// called, the arguments it receives, and the IllegalArgumentException a
// comparator that contradicts itself can provoke; List.sort, Arrays.sort
// and Collections.sort all show it, so the constants and the order of the
// comparisons are the JDK 21 ones, settled by running the JVM (a probe that
// logs the comparator's calls, scripts/sortedprobe, and the lists and
// listsb generators), not by reading its source. No OpenJDK source, no
// GPL fork, and not CPython's listobject.c was opened; the earlier file of
// this name (a port of the JDK's) was not read beyond the signature of
// sortObjects and the comparison adapters in sortcmp.go, which are
// unchanged.

const (
	// A shorter array is sorted by binary insertion alone, and runs are
	// extended to between half this and this.
	sortMinMerge = 32
	// A merge starts galloping when one side has won this many times in
	// a row (the threshold adapts, starting here).
	sortMinGallop = 7
)

// timSort sorts a[lo:hi] stably by cmp.
func timSort(a []any, lo, hi int, cmp sortCmp) {
	n := hi - lo
	if n < 2 {
		return
	}
	s := &sorter{a: a, cmp: cmp, gallop: sortMinGallop}
	if n < sortMinMerge {
		run := s.countRun(lo, hi)
		s.insert(lo, hi, lo+run)
		return
	}
	minRun := minRunLength(n)
	for n > 0 {
		run := s.countRun(lo, lo+n)
		if run < minRun {
			force := min(n, minRun)
			s.insert(lo, lo+force, lo+run)
			run = force
		}
		s.push(lo, run)
		s.collapse()
		lo += run
		n -= run
	}
	s.collapseAll()
}

// minRunLength is the length runs are extended to: n halved until it is
// below sortMinMerge, plus one if any bit shifted out was set, so that
// n / minRun is a power of two or just under.
func minRunLength(n int) int {
	r := 0
	for n >= sortMinMerge {
		r |= n & 1
		n >>= 1
	}
	return n + r
}

// sorter is the state of one sort.
type sorter struct {
	a      []any
	cmp    sortCmp
	gallop int   // the current gallop threshold
	tmp    []any // scratch for the smaller run of a merge
	base   []int // pending runs: where each starts
	size   []int // and how long it is
}

// countRun returns the length of the run that starts at lo: strictly
// descending runs are reversed in place, so every run ends up ascending
// (non-descending).
func (s *sorter) countRun(lo, hi int) int {
	a := s.a
	if lo+1 == hi {
		return 1
	}
	end := lo + 1
	if s.cmp(a[end], a[lo], sortSiteRunNext) < 0 {
		end++
		for end < hi && s.cmp(a[end], a[end-1], sortSiteRunNext) < 0 {
			end++
		}
		for i, j := lo, end-1; i < j; i, j = i+1, j-1 {
			a[i], a[j] = a[j], a[i]
		}
	} else {
		end++
		for end < hi && s.cmp(a[end], a[end-1], sortSiteRunNext) >= 0 {
			end++
		}
	}
	return end - lo
}

// insert sorts a[lo:hi] given that a[lo:start] is already sorted, by binary
// insertion: each further element goes after any equal ones.
func (s *sorter) insert(lo, hi, start int) {
	a := s.a
	if start == lo {
		start++
	}
	for ; start < hi; start++ {
		pivot := a[start]
		left, right := lo, start
		for left < right {
			mid := int(uint(left+right) >> 1)
			if s.cmp(pivot, a[mid], sortSitePivot) < 0 {
				right = mid
			} else {
				left = mid + 1
			}
		}
		copy(a[left+1:start+1], a[left:start])
		a[left] = pivot
	}
}

func (s *sorter) push(base, size int) {
	s.base = append(s.base, base)
	s.size = append(s.size, size)
}

// collapse merges pending runs until the top of the stack satisfies the
// invariant: each run is longer than the next, and longer than the next
// two together.
func (s *sorter) collapse() {
	z := s.size
	for len(z) > 1 {
		i := len(z) - 2
		switch {
		case i > 0 && z[i-1] <= z[i]+z[i+1] || i > 1 && z[i-2] <= z[i-1]+z[i]:
			if z[i-1] < z[i+1] {
				i--
			}
		case z[i] > z[i+1]:
			return
		}
		s.mergeAt(i)
		z = s.size
	}
}

// collapseAll merges every pending run.
func (s *sorter) collapseAll() {
	for len(s.size) > 1 {
		i := len(s.size) - 2
		if i > 0 && s.size[i-1] < s.size[i+1] {
			i--
		}
		s.mergeAt(i)
	}
}

// mergeAt merges pending runs i and i+1.
func (s *sorter) mergeAt(i int) {
	a := s.a
	b1, n1 := s.base[i], s.size[i]
	b2, n2 := s.base[i+1], s.size[i+1]
	s.size[i] = n1 + n2
	if i == len(s.size)-3 {
		s.base[i+1], s.size[i+1] = s.base[i+2], s.size[i+2]
	}
	s.base, s.size = s.base[:len(s.base)-1], s.size[:len(s.size)-1]

	// Where the first element of run 2 goes in run 1: what is before it
	// is already in place.
	k := s.searchRight(a[b2], a, b1, n1, 0, sortSiteMergeKey2)
	b1 += k
	n1 -= k
	if n1 == 0 {
		return
	}
	// And where the last element of run 1 goes in run 2: what is after
	// it is already in place.
	n2 = s.searchLeft(a[b1+n1-1], a, b2, n2, n2-1, sortSiteMergeKey1)
	if n2 == 0 {
		return
	}
	if n1 <= n2 {
		s.mergeLow(b1, n1, b2, n2)
	} else {
		s.mergeHigh(b1, n1, b2, n2)
	}
}

// searchLeft finds, in the sorted a[base:base+n], the leftmost position k
// where key could be inserted (everything before it is less than key,
// everything from it on is not), starting the search at hint.
func (s *sorter) searchLeft(key any, a []any, base, n, hint int, site string) int {
	lo, hi := 0, 0 // the answer is in (lo, hi]
	if s.cmp(key, a[base+hint], site) > 0 {
		// Gallop right: a[hint+lo] < key <= a[hint+hi].
		limit := n - hint
		lo, hi = 0, 1
		for hi < limit && s.cmp(key, a[base+hint+hi], site) > 0 {
			lo = hi
			hi = hi<<1 + 1
			if hi <= 0 {
				hi = limit
			}
		}
		hi = min(hi, limit)
		lo, hi = lo+hint, hi+hint
	} else {
		// Gallop left: a[hint-hi] < key <= a[hint-lo].
		limit := hint + 1
		lo, hi = 0, 1
		for hi < limit && s.cmp(key, a[base+hint-hi], site) <= 0 {
			lo = hi
			hi = hi<<1 + 1
			if hi <= 0 {
				hi = limit
			}
		}
		hi = min(hi, limit)
		lo, hi = hint-hi, hint-lo
	}
	// a[lo] < key <= a[hi]: bisect.
	for lo++; lo < hi; {
		m := lo + (hi-lo)>>1
		if s.cmp(key, a[base+m], site) > 0 {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return hi
}

// searchRight is searchLeft for the rightmost position: everything before
// it is not greater than key, everything from it on is.
func (s *sorter) searchRight(key any, a []any, base, n, hint int, site string) int {
	lo, hi := 0, 0
	if s.cmp(key, a[base+hint], site) < 0 {
		// Gallop left: a[hint-hi] <= key < a[hint-lo].
		limit := hint + 1
		lo, hi = 0, 1
		for hi < limit && s.cmp(key, a[base+hint-hi], site) < 0 {
			lo = hi
			hi = hi<<1 + 1
			if hi <= 0 {
				hi = limit
			}
		}
		hi = min(hi, limit)
		lo, hi = hint-hi, hint-lo
	} else {
		// Gallop right: a[hint+lo] <= key < a[hint+hi].
		limit := n - hint
		lo, hi = 0, 1
		for hi < limit && s.cmp(key, a[base+hint+hi], site) >= 0 {
			lo = hi
			hi = hi<<1 + 1
			if hi <= 0 {
				hi = limit
			}
		}
		hi = min(hi, limit)
		lo, hi = lo+hint, hi+hint
	}
	for lo++; lo < hi; {
		m := lo + (hi-lo)>>1
		if s.cmp(key, a[base+m], site) < 0 {
			hi = m
		} else {
			lo = m + 1
		}
	}
	return hi
}

func (s *sorter) scratch(n int) []any {
	if cap(s.tmp) < n {
		s.tmp = make([]any, n)
	}
	return s.tmp[:n]
}

func contractViolated() Throwable {
	return NewIllegalArgumentException("Comparison method violates its general contract!")
}

// mergeLow merges a[b1:b1+n1] and a[b2:b2+n2], adjacent, n1 <= n2: the
// first run is copied aside and the result built from the left.
func (s *sorter) mergeLow(b1, n1, b2, n2 int) {
	a := s.a
	t := s.scratch(n1)
	copy(t, a[b1:b1+n1])
	i, j, out := 0, b2, b1 // next of t, next of run 2, next free
	gallop := s.gallop

	a[out] = a[j]
	out++
	j++
	n2--
	if n2 == 0 {
		copy(a[out:], t[i:i+n1])
		return
	}
	if n1 == 1 {
		copy(a[out:], a[j:j+n2])
		a[out+n2] = t[i]
		return
	}
merge:
	for {
		w1, w2 := 0, 0 // wins in a row
		for {
			if s.cmp(a[j], t[i], sortSiteMerge2) < 0 {
				a[out] = a[j]
				out++
				j++
				w2++
				w1 = 0
				n2--
				if n2 == 0 {
					break merge
				}
			} else {
				a[out] = t[i]
				out++
				i++
				w1++
				w2 = 0
				n1--
				if n1 == 1 {
					break merge
				}
			}
			if w1|w2 >= gallop {
				break
			}
		}
		for {
			w1 = s.searchRight(a[j], t, i, n1, 0, sortSiteGallopKey2)
			if w1 != 0 {
				copy(a[out:], t[i:i+w1])
				out += w1
				i += w1
				n1 -= w1
				if n1 <= 1 {
					break merge
				}
			}
			a[out] = a[j]
			out++
			j++
			n2--
			if n2 == 0 {
				break merge
			}
			w2 = s.searchLeft(t[i], a, j, n2, 0, sortSiteGallopKey1)
			if w2 != 0 {
				copy(a[out:], a[j:j+w2])
				out += w2
				j += w2
				n2 -= w2
				if n2 == 0 {
					break merge
				}
			}
			a[out] = t[i]
			out++
			i++
			n1--
			if n1 == 1 {
				break merge
			}
			gallop--
			if w1 < sortMinGallop && w2 < sortMinGallop {
				break
			}
		}
		if gallop < 0 {
			gallop = 0
		}
		gallop += 2
	}
	s.gallop = max(gallop, 1)
	switch n1 {
	case 1:
		copy(a[out:], a[j:j+n2])
		a[out+n2] = t[i]
	case 0:
		panic(contractViolated())
	default:
		copy(a[out:], t[i:i+n1])
	}
}

// mergeHigh is mergeLow for n1 > n2: the second run is copied aside and
// the result built from the right.
func (s *sorter) mergeHigh(b1, n1, b2, n2 int) {
	a := s.a
	t := s.scratch(n2)
	copy(t, a[b2:b2+n2])
	i, j, out := b1+n1-1, n2-1, b2+n2-1 // last of run 1, last of t, last free
	gallop := s.gallop

	a[out] = a[i]
	out--
	i--
	n1--
	if n1 == 0 {
		copy(a[out-(n2-1):], t[:n2])
		return
	}
	if n2 == 1 {
		out -= n1
		i -= n1
		copy(a[out+1:], a[i+1:i+1+n1])
		a[out] = t[j]
		return
	}
merge:
	for {
		w1, w2 := 0, 0
		for {
			if s.cmp(t[j], a[i], sortSiteMerge2) < 0 {
				a[out] = a[i]
				out--
				i--
				w1++
				w2 = 0
				n1--
				if n1 == 0 {
					break merge
				}
			} else {
				a[out] = t[j]
				out--
				j--
				w2++
				w1 = 0
				n2--
				if n2 == 1 {
					break merge
				}
			}
			if w1|w2 >= gallop {
				break
			}
		}
		for {
			w1 = n1 - s.searchRight(t[j], a, b1, n1, n1-1, sortSiteGallopKey2)
			if w1 != 0 {
				out -= w1
				i -= w1
				n1 -= w1
				copy(a[out+1:], a[i+1:i+1+w1])
				if n1 == 0 {
					break merge
				}
			}
			a[out] = t[j]
			out--
			j--
			n2--
			if n2 == 1 {
				break merge
			}
			w2 = n2 - s.searchLeft(a[i], t, 0, n2, n2-1, sortSiteGallopKey1)
			if w2 != 0 {
				out -= w2
				j -= w2
				n2 -= w2
				copy(a[out+1:], t[j+1:j+1+w2])
				if n2 <= 1 {
					break merge
				}
			}
			a[out] = a[i]
			out--
			i--
			n1--
			if n1 == 0 {
				break merge
			}
			gallop--
			if w1 < sortMinGallop && w2 < sortMinGallop {
				break
			}
		}
		if gallop < 0 {
			gallop = 0
		}
		gallop += 2
	}
	s.gallop = max(gallop, 1)
	switch n2 {
	case 1:
		out -= n1
		i -= n1
		copy(a[out+1:], a[i+1:i+1+n1])
		a[out] = t[j]
	case 0:
		panic(contractViolated())
	default:
		copy(a[out-(n2-1):], t[:n2])
	}
}

// The expressions the JVM names when a natural-order comparison finds a
// null where the receiver of compareTo should be ("because \"...\" is
// null"). Only the first two can happen: every element but the first of a
// run is the receiver of a comparison while runs are found and extended,
// before any merge, so a null never reaches the merge sites, and the
// names of those are not observable.
const (
	sortSiteRunNext    = "a[runHi]"
	sortSitePivot      = "pivot"
	sortSiteMergeKey2  = "key"
	sortSiteMergeKey1  = "key"
	sortSiteMerge2     = "key"
	sortSiteGallopKey2 = "key"
	sortSiteGallopKey1 = "key"
)

// sortObjects is Arrays.sort(Object[], from, to, Comparator): a nil
// comparator is natural ordering.
func sortObjects(a []any, lo, hi int, c Comparator) {
	if c == nil {
		timSort(a, lo, hi, naturalCmp)
		return
	}
	timSort(a, lo, hi, comparatorCmp(c))
}
