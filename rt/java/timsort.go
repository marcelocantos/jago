// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The JDK's TimSort and ComparableTimSort (Arrays.sort of objects,
// List.sort, Collections.sort), with the same comparisons in the same
// order: a comparator with side effects, a comparison that throws part
// way through, and the "Comparison method violates its general
// contract!" of an inconsistent comparator all behave as on the JVM.
// For natural ordering each comparison names the receiver expression of
// the JDK's source, because the JVM's NullPointerException does.

const (
	timMinMerge  = 32
	timMinGallop = 7
)

// sortCmp compares two elements; site is the receiver expression of the
// JDK's code at that comparison (used only for natural ordering).
type sortCmp func(x, y any, site string) int32

func comparatorCmp(c Comparator) sortCmp {
	return func(x, y any, _ string) int32 { return c(x, y) }
}

func naturalCmp(x, y any, site string) int32 { return naturalCompare(x, y, site) }

// naturalCompare is ((Comparable) x).compareTo(y) where x is the value of
// the JDK's expression recv: a null x is the NullPointerException naming
// recv, a null y the one the box's or String's compareTo throws, a y of
// another class the ClassCastException of the bridge method's cast, and
// an x that is not Comparable the ClassCastException of the cast.
func naturalCompare(x, y any, recv string) int32 {
	return naturalCompareWhy(x, y, `"`+recv+`"`)
}

// naturalCompareWhy is naturalCompare where the receiver is described by
// why, as the JVM's NullPointerException describes it ("\"a\"", or
// "the return value of \"...\"").
func naturalCompareWhy(x, y any, why string) int32 {
	if x == nil {
		panic(NewNullPointerException(`Cannot invoke "java.lang.Comparable.compareTo(Object)" because ` + why + ` is null`))
	}
	field := func(param string) {
		if y == nil {
			panic(NewNullPointerException(`Cannot read field "value" because "` + param + `" is null`))
		}
	}
	switch v := x.(type) {
	case string:
		field("anotherString")
		s, ok := y.(string)
		if !ok {
			panic(classCast(y, stringClass))
		}
		return StringCompareTo(v, s)
	case *int32:
		field("anotherInteger")
		return IntCompare(*v, *castBox[int32](y, integerClass))
	case *int64:
		field("anotherLong")
		return LongCompare(*v, *castBox[int64](y, longClass))
	case *float64:
		field("anotherDouble")
		return DoubleCompare(*v, *castBox[float64](y, doubleClass))
	case *float32:
		field("anotherFloat")
		return FloatCompare(*v, *castBox[float32](y, floatClass))
	case *int16:
		field("anotherShort")
		return int32(*v) - int32(*castBox[int16](y, shortClass))
	case *int8:
		field("anotherByte")
		return int32(*v) - int32(*castBox[int8](y, byteClass))
	case *uint16:
		field("anotherCharacter")
		return int32(*v) - int32(*castBox[uint16](y, characterClass))
	case *bool:
		field("b")
		return BooleanCompare(*v, *castBox[bool](y, booleanClass))
	}
	return CompareTo(x, y)
}

// timSort sorts a[lo:hi] as TimSort.sort (cmp from a comparator) and
// ComparableTimSort.sort (natural ordering) do.
func timSort(a []any, lo, hi int, cmp sortCmp) {
	n := hi - lo
	if n < 2 {
		return
	}
	if n < timMinMerge {
		run := countRunAndMakeAscending(a, lo, hi, cmp)
		binarySort(a, lo, hi, lo+run, cmp)
		return
	}
	ts := &timState{a: a, cmp: cmp, minGallop: timMinGallop}
	minRun := minRunLength(n)
	for {
		runLen := countRunAndMakeAscending(a, lo, hi, cmp)
		if runLen < minRun {
			force := minRun
			if n <= minRun {
				force = n
			}
			binarySort(a, lo, lo+force, lo+runLen, cmp)
			runLen = force
		}
		ts.runBase = append(ts.runBase, lo)
		ts.runLen = append(ts.runLen, runLen)
		ts.mergeCollapse()
		lo += runLen
		n -= runLen
		if n == 0 {
			break
		}
	}
	ts.mergeForceCollapse()
}

func minRunLength(n int) int {
	r := 0
	for n >= timMinMerge {
		r |= n & 1
		n >>= 1
	}
	return n + r
}

func binarySort(a []any, lo, hi, start int, cmp sortCmp) {
	if start == lo {
		start++
	}
	for ; start < hi; start++ {
		pivot := a[start]
		left, right := lo, start
		for left < right {
			mid := int(uint(left+right) >> 1)
			if cmp(pivot, a[mid], "pivot") < 0 {
				right = mid
			} else {
				left = mid + 1
			}
		}
		copy(a[left+1:start+1], a[left:start])
		a[left] = pivot
	}
}

func countRunAndMakeAscending(a []any, lo, hi int, cmp sortCmp) int {
	runHi := lo + 1
	if runHi == hi {
		return 1
	}
	runHi++
	if cmp(a[runHi-1], a[lo], "a[runHi]") < 0 {
		for runHi < hi && cmp(a[runHi], a[runHi-1], "a[runHi]") < 0 {
			runHi++
		}
		for i, j := lo, runHi-1; i < j; i, j = i+1, j-1 {
			a[i], a[j] = a[j], a[i]
		}
	} else {
		for runHi < hi && cmp(a[runHi], a[runHi-1], "a[runHi]") >= 0 {
			runHi++
		}
	}
	return runHi - lo
}

type timState struct {
	a         []any
	cmp       sortCmp
	minGallop int
	tmp       []any
	runBase   []int
	runLen    []int
}

func (ts *timState) mergeCollapse() {
	for len(ts.runLen) > 1 {
		n := len(ts.runLen) - 2
		rl := ts.runLen
		if n > 0 && rl[n-1] <= rl[n]+rl[n+1] || n > 1 && rl[n-2] <= rl[n]+rl[n-1] {
			if rl[n-1] < rl[n+1] {
				n--
			}
		} else if n < 0 || rl[n] > rl[n+1] {
			break
		}
		ts.mergeAt(n)
	}
}

func (ts *timState) mergeForceCollapse() {
	for len(ts.runLen) > 1 {
		n := len(ts.runLen) - 2
		if n > 0 && ts.runLen[n-1] < ts.runLen[n+1] {
			n--
		}
		ts.mergeAt(n)
	}
}

func (ts *timState) mergeAt(i int) {
	a := ts.a
	base1, len1 := ts.runBase[i], ts.runLen[i]
	base2, len2 := ts.runBase[i+1], ts.runLen[i+1]
	ts.runLen[i] = len1 + len2
	if i == len(ts.runLen)-3 {
		ts.runBase[i+1] = ts.runBase[i+2]
		ts.runLen[i+1] = ts.runLen[i+2]
	}
	ts.runBase = ts.runBase[:len(ts.runBase)-1]
	ts.runLen = ts.runLen[:len(ts.runLen)-1]
	k := gallopRight(a[base2], a, base1, len1, 0, ts.cmp)
	base1 += k
	len1 -= k
	if len1 == 0 {
		return
	}
	len2 = gallopLeft(a[base1+len1-1], a, base2, len2, len2-1, ts.cmp)
	if len2 == 0 {
		return
	}
	if len1 <= len2 {
		ts.mergeLo(base1, len1, base2, len2)
	} else {
		ts.mergeHi(base1, len1, base2, len2)
	}
}

func gallopLeft(key any, a []any, base, n, hint int, cmp sortCmp) int {
	lastOfs, ofs := 0, 1
	if cmp(key, a[base+hint], "key") > 0 {
		maxOfs := n - hint
		for ofs < maxOfs && cmp(key, a[base+hint+ofs], "key") > 0 {
			lastOfs = ofs
			ofs = ofs<<1 + 1
			if ofs <= 0 {
				ofs = maxOfs
			}
		}
		if ofs > maxOfs {
			ofs = maxOfs
		}
		lastOfs += hint
		ofs += hint
	} else {
		maxOfs := hint + 1
		for ofs < maxOfs && cmp(key, a[base+hint-ofs], "key") <= 0 {
			lastOfs = ofs
			ofs = ofs<<1 + 1
			if ofs <= 0 {
				ofs = maxOfs
			}
		}
		if ofs > maxOfs {
			ofs = maxOfs
		}
		lastOfs, ofs = hint-ofs, hint-lastOfs
	}
	lastOfs++
	for lastOfs < ofs {
		m := lastOfs + int(uint(ofs-lastOfs)>>1)
		if cmp(key, a[base+m], "key") > 0 {
			lastOfs = m + 1
		} else {
			ofs = m
		}
	}
	return ofs
}

func gallopRight(key any, a []any, base, n, hint int, cmp sortCmp) int {
	ofs, lastOfs := 1, 0
	if cmp(key, a[base+hint], "key") < 0 {
		maxOfs := hint + 1
		for ofs < maxOfs && cmp(key, a[base+hint-ofs], "key") < 0 {
			lastOfs = ofs
			ofs = ofs<<1 + 1
			if ofs <= 0 {
				ofs = maxOfs
			}
		}
		if ofs > maxOfs {
			ofs = maxOfs
		}
		lastOfs, ofs = hint-ofs, hint-lastOfs
	} else {
		maxOfs := n - hint
		for ofs < maxOfs && cmp(key, a[base+hint+ofs], "key") >= 0 {
			lastOfs = ofs
			ofs = ofs<<1 + 1
			if ofs <= 0 {
				ofs = maxOfs
			}
		}
		if ofs > maxOfs {
			ofs = maxOfs
		}
		lastOfs += hint
		ofs += hint
	}
	lastOfs++
	for lastOfs < ofs {
		m := lastOfs + int(uint(ofs-lastOfs)>>1)
		if cmp(key, a[base+m], "key") < 0 {
			ofs = m
		} else {
			lastOfs = m + 1
		}
	}
	return ofs
}

func contractViolated() Throwable {
	return NewIllegalArgumentException("Comparison method violates its general contract!")
}

func (ts *timState) mergeLo(base1, len1, base2, len2 int) {
	a := ts.a
	tmp := make([]any, len1)
	copy(tmp, a[base1:base1+len1])
	cursor1, cursor2, dest := 0, base2, base1
	a[dest] = a[cursor2]
	dest++
	cursor2++
	len2--
	if len2 == 0 {
		copy(a[dest:dest+len1], tmp[cursor1:cursor1+len1])
		return
	}
	if len1 == 1 {
		copy(a[dest:dest+len2], a[cursor2:cursor2+len2])
		a[dest+len2] = tmp[cursor1]
		return
	}
	cmp := ts.cmp
	minGallop := ts.minGallop
outer:
	for {
		count1, count2 := 0, 0
		for {
			if cmp(a[cursor2], tmp[cursor1], "a[cursor2]") < 0 {
				a[dest] = a[cursor2]
				dest++
				cursor2++
				count2++
				count1 = 0
				len2--
				if len2 == 0 {
					break outer
				}
			} else {
				a[dest] = tmp[cursor1]
				dest++
				cursor1++
				count1++
				count2 = 0
				len1--
				if len1 == 1 {
					break outer
				}
			}
			if (count1 | count2) >= minGallop {
				break
			}
		}
		for {
			count1 = gallopRight(a[cursor2], tmp, cursor1, len1, 0, cmp)
			if count1 != 0 {
				copy(a[dest:dest+count1], tmp[cursor1:cursor1+count1])
				dest += count1
				cursor1 += count1
				len1 -= count1
				if len1 <= 1 {
					break outer
				}
			}
			a[dest] = a[cursor2]
			dest++
			cursor2++
			len2--
			if len2 == 0 {
				break outer
			}
			count2 = gallopLeft(tmp[cursor1], a, cursor2, len2, 0, cmp)
			if count2 != 0 {
				copy(a[dest:dest+count2], a[cursor2:cursor2+count2])
				dest += count2
				cursor2 += count2
				len2 -= count2
				if len2 == 0 {
					break outer
				}
			}
			a[dest] = tmp[cursor1]
			dest++
			cursor1++
			len1--
			if len1 == 1 {
				break outer
			}
			minGallop--
			if !(count1 >= timMinGallop || count2 >= timMinGallop) {
				break
			}
		}
		if minGallop < 0 {
			minGallop = 0
		}
		minGallop += 2
	}
	if minGallop < 1 {
		minGallop = 1
	}
	ts.minGallop = minGallop
	switch {
	case len1 == 1:
		copy(a[dest:dest+len2], a[cursor2:cursor2+len2])
		a[dest+len2] = tmp[cursor1]
	case len1 == 0:
		panic(contractViolated())
	default:
		copy(a[dest:dest+len1], tmp[cursor1:cursor1+len1])
	}
}

func (ts *timState) mergeHi(base1, len1, base2, len2 int) {
	a := ts.a
	tmp := make([]any, len2)
	copy(tmp, a[base2:base2+len2])
	cursor1, cursor2, dest := base1+len1-1, len2-1, base2+len2-1
	a[dest] = a[cursor1]
	dest--
	cursor1--
	len1--
	if len1 == 0 {
		copy(a[dest-(len2-1):dest+1], tmp[:len2])
		return
	}
	if len2 == 1 {
		dest -= len1
		cursor1 -= len1
		copy(a[dest+1:dest+1+len1], a[cursor1+1:cursor1+1+len1])
		a[dest] = tmp[cursor2]
		return
	}
	cmp := ts.cmp
	minGallop := ts.minGallop
outer:
	for {
		count1, count2 := 0, 0
		for {
			if cmp(tmp[cursor2], a[cursor1], "tmp[cursor2]") < 0 {
				a[dest] = a[cursor1]
				dest--
				cursor1--
				count1++
				count2 = 0
				len1--
				if len1 == 0 {
					break outer
				}
			} else {
				a[dest] = tmp[cursor2]
				dest--
				cursor2--
				count2++
				count1 = 0
				len2--
				if len2 == 1 {
					break outer
				}
			}
			if (count1 | count2) >= minGallop {
				break
			}
		}
		for {
			count1 = len1 - gallopRight(tmp[cursor2], a, base1, len1, len1-1, cmp)
			if count1 != 0 {
				dest -= count1
				cursor1 -= count1
				len1 -= count1
				copy(a[dest+1:dest+1+count1], a[cursor1+1:cursor1+1+count1])
				if len1 == 0 {
					break outer
				}
			}
			a[dest] = tmp[cursor2]
			dest--
			cursor2--
			len2--
			if len2 == 1 {
				break outer
			}
			count2 = len2 - gallopLeft(a[cursor1], tmp, 0, len2, len2-1, cmp)
			if count2 != 0 {
				dest -= count2
				cursor2 -= count2
				len2 -= count2
				copy(a[dest+1:dest+1+count2], tmp[cursor2+1:cursor2+1+count2])
				if len2 <= 1 {
					break outer
				}
			}
			a[dest] = a[cursor1]
			dest--
			cursor1--
			len1--
			if len1 == 0 {
				break outer
			}
			minGallop--
			if !(count1 >= timMinGallop || count2 >= timMinGallop) {
				break
			}
		}
		if minGallop < 0 {
			minGallop = 0
		}
		minGallop += 2
	}
	if minGallop < 1 {
		minGallop = 1
	}
	ts.minGallop = minGallop
	switch {
	case len2 == 1:
		dest -= len1
		cursor1 -= len1
		copy(a[dest+1:dest+1+len1], a[cursor1+1:cursor1+1+len1])
		a[dest] = tmp[cursor2]
	case len2 == 0:
		panic(contractViolated())
	default:
		copy(a[dest-(len2-1):dest+1], tmp[:len2])
	}
}

// sortObjects is Arrays.sort(Object[], from, to, Comparator): a nil
// comparator is natural ordering (ComparableTimSort).
func sortObjects(a []any, lo, hi int, c Comparator) {
	if c == nil {
		timSort(a, lo, hi, naturalCmp)
		return
	}
	timSort(a, lo, hi, comparatorCmp(c))
}
