// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

// TestCompareProbe is the Go side of scripts/sortedprobe/C.java: it runs a
// file of natural-order probes (CMPPROBE) and writes what the JVM's C.java
// prints (CMPPROBE_OUT). Without the environment it does nothing.
func TestCompareProbe(t *testing.T) {
	in, outp := os.Getenv("CMPPROBE"), os.Getenv("CMPPROBE_OUT")
	if in == "" || outp == "" {
		t.Skip("CMPPROBE not set")
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out, err := os.Create(outp)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	w := bufio.NewWriter(out)
	defer w.Flush()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			fmt.Fprintln(w, strings.ReplaceAll(cmpProbeRun(strings.Fields(line)), "\n", " "))
		}
	}
}

// cmpProbeUser is the probe's own Comparable class: a user class whose
// compareTo reads a field of its argument.
type cmpProbeUser struct{ v int32 }

func (u *cmpProbeUser) CompareTo(o any) int32 {
	if o == nil {
		panic(NewNullPointerException(`Cannot read field "v" because "<parameter1>" is null`))
	}
	return IntCompare(u.v, o.(*cmpProbeUser).v)
}

func cmpProbeMake(t string) any {
	switch t {
	case "n":
		return nil
	case "s1":
		return "a"
	case "s2":
		return "b"
	case "i1":
		return BoxInt(1)
	case "i2":
		return BoxInt(2)
	case "l1":
		return BoxLong(1)
	case "l2":
		return BoxLong(2)
	case "d1":
		return BoxDouble(1.5)
	case "d2":
		return BoxDouble(2.5)
	case "dN":
		return BoxDouble(math.NaN())
	case "f1":
		return BoxFloat(1.5)
	case "f2":
		return BoxFloat(2.5)
	case "h1":
		return BoxShort(1)
	case "h2":
		return BoxShort(2)
	case "b1":
		return BoxByte(1)
	case "b2":
		return BoxByte(2)
	case "c1":
		return BoxChar('a')
	case "c2":
		return BoxChar('b')
	case "z1":
		return BoxBool(false)
	case "z2":
		return BoxBool(true)
	case "o":
		return NewObject()
	case "L":
		return NewArrayList()
	case "e1":
		return NewStringBuilderString("a")
	case "e2":
		return NewStringBuilderString("b")
	case "g1":
		return BigIntegerValueOf(1)
	case "g2":
		return BigIntegerValueOf(2)
	case "m1":
		return NewBigDecimalString("1.5")
	case "m2":
		return NewBigDecimalString("2.5")
	case "u1":
		return &cmpProbeUser{1}
	case "u2":
		return &cmpProbeUser{2}
	}
	panic("unknown token " + t)
}

func cmpProbeRun(t []string) (res string) {
	x, y := cmpProbeMake(t[1]), cmpProbeMake(t[2])
	defer func() {
		if r := recover(); r != nil {
			e := Caught(r)
			msg := e.GetMessage()
			if msg == NullString {
				msg = "null"
			}
			res = fmt.Sprintf("ex %s: %s", GetClass(e).GetName(), msg)
		}
	}()
	id := func(v any) any { return v }
	sorted := func(a []any, c Comparator) string {
		orig := append([]any(nil), a...)
		ArraysSortWith(a, c, id)
		s := "ok"
		for _, e := range a {
			k := 0
			for !Same(orig[k], e) {
				k++
			}
			s += fmt.Sprint(" ", k)
		}
		return s
	}
	list := func(l List, es ...any) List {
		for _, e := range es {
			l.Add(e)
		}
		return l
	}
	first := func(r any) string {
		if Same(r, x) {
			return "ok 0"
		}
		return "ok 1"
	}
	switch t[0] {
	case "sort2":
		return sorted([]any{x, y}, nil)
	case "sort3a":
		return sorted([]any{x, x, y}, nil)
	case "sort3b":
		return sorted([]any{x, y, x}, nil)
	case "sort3c":
		return sorted([]any{y, x, y}, nil)
	case "sort3d":
		return sorted([]any{x, y, y}, nil)
	case "csort":
		return sorted([]any{x, y, x}, naturalOrderCmp)
	case "rsort":
		return sorted([]any{x, y, x}, reverseOrderCmp)
	case "zsort":
		return sorted([]any{x, y, x}, func(a, b any) int32 { return 0 })
	case "bsearch":
		return fmt.Sprint("ret ", CollectionsBinarySearch(list(NewArrayList(), x), y, nil))
	case "bsearchL":
		return fmt.Sprint("ret ", CollectionsBinarySearch(list(NewLinkedList(), x), y, nil))
	case "max":
		return first(CollectionsMax(list(NewArrayList(), x, y), nil))
	case "min":
		return first(CollectionsMin(list(NewArrayList(), x, y), nil))
	case "tree":
		m := NewTreeMap()
		m.Put(x, BoxInt(1))
		m.Put(y, BoxInt(2))
		return fmt.Sprint("ok ", m.Size())
	case "natord":
		return fmt.Sprint("ret ", naturalOrderCmp(x, y))
	case "revord":
		return fmt.Sprint("ret ", reverseOrderCmp(x, y))
	case "ckey":
		return fmt.Sprint("ret ", MapEntryComparingByKey()(NewMapEntry(x, BoxInt(0)), NewMapEntry(y, BoxInt(0))))
	case "cval":
		return fmt.Sprint("ret ", MapEntryComparingByValue()(NewMapEntry(BoxInt(0), x), NewMapEntry(BoxInt(0), y)))
	}
	panic("unknown site " + t[0])
}
