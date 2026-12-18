// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestSortProbe is the Go side of scripts/sortedprobe: it runs a file of
// sort probes (SORTPROBE) and writes what the JVM's S.java would print
// (SORTPROBE_OUT): the number of comparator calls, a hash of the calls in
// order and a hash of the order the elements ended in. Without the
// environment it does nothing.
func TestSortProbe(t *testing.T) {
	in, outp := os.Getenv("SORTPROBE"), os.Getenv("SORTPROBE_OUT")
	if in == "" || outp == "" {
		t.Skip("SORTPROBE not set")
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
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fmt.Fprintln(w, sortProbeRun(line))
	}
}

type sortProbeP struct {
	id, v int32
	log   *sortProbeLog
}

type sortProbeLog struct {
	calls int32
	hash  int32
}

func (l *sortProbeLog) note(a, b *sortProbeP, r int32) int32 {
	l.calls++
	l.hash = l.hash*1000003 ^ (a.id*4099 + b.id)
	return r
}

func (p *sortProbeP) CompareTo(o any) int32 {
	if o == nil {
		panic(NewNullPointerException("Cannot read field \"v\" because \"<parameter1>\" is null"))
	}
	q := o.(*sortProbeP)
	r := int32(0)
	if p.v < q.v {
		r = -1
	} else if p.v > q.v {
		r = 1
	}
	return p.log.note(p, q, r)
}

func sortProbeMixRaw(id1, id2, seed int32) int32 {
	h := uint32(id1*-1640531535) ^ uint32(id2*-2048144789) ^ uint32(seed*-1028477387)
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	return int32(h >> 8)
}

func sortProbeMix(id1, id2, seed int32) int32 { return sortProbeMixRaw(id1, id2, seed)%5 - 2 }

func sortProbeRun(line string) (res string) {
	t := strings.Fields(line)
	log := &sortProbeLog{}
	mk := func(from int) []any {
		a := make([]any, len(t)-from)
		for i := range a {
			if t[from+i] == "N" {
				a[i] = nil
				continue
			}
			v, _ := strconv.Atoi(t[from+i])
			a[i] = &sortProbeP{int32(i), int32(v), log}
		}
		return a
	}
	byValue := Comparator(func(x, y any) int32 {
		return x.(*sortProbeP).CompareTo(y)
	})
	var a []any
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(Throwable)
			if !ok {
				panic(r)
			}
			res = fmt.Sprintf("ex %s: %s calls=%d h=%x", GetClass(e).GetName(), e.GetMessage(), log.calls, uint32(log.hash))
		}
	}()
	switch t[0] {
	case "s", "l":
		a = mk(1)
		sortObjects(a, 0, len(a), byValue)
	case "n", "t":
		a = mk(1)
		sortObjects(a, 0, len(a), nil)
	case "x":
		seed, _ := strconv.Atoi(t[1])
		n, _ := strconv.Atoi(t[2])
		a = make([]any, n)
		for i := range a {
			a[i] = &sortProbeP{int32(i), 0, log}
		}
		sortObjects(a, 0, n, func(x, y any) int32 {
			p, q := x.(*sortProbeP), y.(*sortProbeP)
			return log.note(p, q, sortProbeMix(p.id, q.id, int32(seed)))
		})
	case "y":
		seed, _ := strconv.Atoi(t[1])
		k, _ := strconv.Atoi(t[2])
		a = mk(3)
		sortObjects(a, 0, len(a), func(x, y any) int32 {
			p, q := x.(*sortProbeP), y.(*sortProbeP)
			r := int32(0)
			if p.v < q.v {
				r = -1
			} else if p.v > q.v {
				r = 1
			}
			if sortProbeMixRaw(p.id, q.id, int32(seed))%int32(k) == 0 {
				if r == 0 {
					r = 1
				} else {
					r = -r
				}
			}
			return log.note(p, q, r)
		})
	case "e":
		k, _ := strconv.Atoi(t[1])
		a = mk(2)
		thrown := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, ok := r.(*IllegalStateException); !ok {
						panic(r)
					}
					thrown = true
				}
			}()
			sortObjects(a, 0, len(a), func(x, y any) int32 {
				if int(log.calls)+1 == k {
					panic(NewIllegalStateException(fmt.Sprintf("call %d", k)))
				}
				return x.(*sortProbeP).CompareTo(y)
			})
		}()
		if thrown {
			h := int32(17)
			for _, o := range a {
				h = h*31 + o.(*sortProbeP).id
			}
			return fmt.Sprintf("thrown calls=%d h=%x order=%x", log.calls, uint32(log.hash), uint32(h))
		}
	case "r":
		lo, _ := strconv.Atoi(t[1])
		hi, _ := strconv.Atoi(t[2])
		a = mk(3)
		sortObjects(a, lo, hi, byValue)
	default:
		return "?? " + line
	}
	h := int32(17)
	for _, o := range a {
		if o == nil {
			h = h*31 - 1
			continue
		}
		h = h*31 + o.(*sortProbeP).id
	}
	return fmt.Sprintf("ok calls=%d h=%x order=%x", log.calls, uint32(log.hash), uint32(h))
}
