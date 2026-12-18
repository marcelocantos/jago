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

// The Go side of scripts/mapsprobe: runs a probe script (the commands
// P.java reads) on this runtime's maps and prints the same lines P.java
// prints on the JVM, so that `scripts/mapsprobe/diff.sh` can show where
// the table of a map leaves the JVM's: its length, its threshold, and
// each bin as a chain or a tree with the keys in chain order.
//
//	MAPSPROBE=script.txt MAPSPROBE_OUT=out.txt go test -run TestMapsProbe

var (
	probeCClass = NewClass("P$C", "C", KindClass).ComparableSelf()
	probeXClass = NewClass("P$X", "X", KindClass).ComparableSelf()
	probeYClass = NewClass("P$Y", "Y", KindClass)
	probeWClass = NewClass("P$W", "W", KindClass)
)

type probeKey struct {
	class    *Class
	id, hash int32
}

func (k *probeKey) Class_() *Class { return k.class }
func (k *probeKey) HashCode() int32 {
	if k.class == probeCClass {
		return k.id % (1 + k.id%3)
	}
	return k.hash
}
func (k *probeKey) Equals(o any) bool {
	x, ok := o.(*probeKey)
	return ok && x.class == k.class && x.id == k.id
}
func (k *probeKey) CompareTo(o any) int32 { return IntCompare(k.id, o.(*probeKey).id) }
func (k *probeKey) ToString() string {
	if k.class == probeCClass {
		return "C" + strconv.Itoa(int(k.id))
	}
	return k.class.simple + strconv.Itoa(int(k.id)) + "h" + strconv.Itoa(int(k.hash))
}

func probeParseKey(s string) any {
	if s == "null" {
		return nil
	}
	p := strings.Split(s, ":")
	atoi := func(x string) int32 { n, _ := strconv.Atoi(x); return int32(n) }
	switch p[0] {
	case "S":
		return s[2:]
	case "I":
		return BoxInt(atoi(p[1]))
	case "C":
		return &probeKey{probeCClass, atoi(p[1]), 0}
	case "X":
		return &probeKey{probeXClass, atoi(p[1]), atoi(p[2])}
	case "Y":
		return &probeKey{probeYClass, atoi(p[1]), atoi(p[2])}
	case "W":
		return &probeKey{probeWClass, atoi(p[1]), atoi(p[2])}
	}
	panic("bad key " + s)
}

type probeRng struct{ seed int64 }

func (r *probeRng) next(bound int) int32 {
	r.seed += -0x61c8864680b583eb
	z := uint64(r.seed)
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	z ^= z >> 31
	return int32((z >> 1) % uint64(bound))
}

func probeDumpHash(m *hashMapBase, w *bufio.Writer) {
	fmt.Fprintf(w, "size=%d table=%d thr=%d\n", m.size, len(m.table), m.threshold)
	for i, n := range m.table {
		if n == nil {
			continue
		}
		kind := "L"
		if n.tree {
			kind = "T"
		}
		fmt.Fprintf(w, "[%d] %s", i, kind)
		for e := n; e != nil; e = e.next {
			fmt.Fprintf(w, " %s", Str(e.key))
		}
		fmt.Fprintln(w)
	}
}

func probeDumpConcurrent(m *ConcurrentHashMap, w *bufio.Writer) {
	fmt.Fprintf(w, "size=%d table=%d ctl=%d\n", m.Size(), len(m.table), m.ctl)
	for i, n := range m.table {
		if n == nil {
			continue
		}
		kind := "L"
		if n.hash == cmapTreeBin {
			kind, n = "T", n.value.(*cmapTree).first
		}
		fmt.Fprintf(w, "[%d] %s", i, kind)
		for e := n; e != nil; e = e.next {
			fmt.Fprintf(w, " %s", Str(e.key))
		}
		fmt.Fprintln(w)
	}
}

func TestMapsProbe(t *testing.T) {
	path := os.Getenv("MAPSPROBE")
	if path == "" {
		t.Skip("MAPSPROBE not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	outf, err := os.Create(os.Getenv("MAPSPROBE_OUT"))
	if err != nil {
		t.Fatal(err)
	}
	defer outf.Close()
	w := bufio.NewWriter(outf)
	defer w.Flush()

	var m Map
	var kind string
	var srcMap Map = NewLinkedHashMap()
	dump := func() {
		switch x := m.(type) {
		case *HashMap:
			probeDumpHash(&x.hashMapBase, w)
		case *LinkedHashMap:
			probeDumpHash(&x.hashMapBase, w)
		case *ConcurrentHashMap:
			probeDumpConcurrent(x, w)
		}
	}
	srcOf := func(n int, seed int64) Map {
		r := &probeRng{seed}
		src := NewHashMap()
		for i := 0; i < n; i++ {
			src.Put(BoxInt(r.next(1000)), BoxInt(int32(i)))
		}
		return src
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		tk := strings.Fields(line)
		fmt.Fprintln(w, "> "+line)
		func() {
			defer func() {
				if p := recover(); p != nil {
					th, ok := p.(Throwable)
					if !ok {
						panic(p)
					}
					msg := th.GetMessage()
					if msg == NullString {
						msg = "null"
					}
					fmt.Fprintf(w, "!! %s: %s\n", GetClass(th).GetName(), msg)
				}
			}()
			atoi := func(s string) int32 { n, _ := strconv.Atoi(s); return int32(n) }
			switch tk[0] {
			case "new":
				kind = tk[1]
				cap, lf := int32(-1), float32(-1)
				if len(tk) > 2 {
					cap = atoi(tk[2])
				}
				if len(tk) > 3 {
					v, _ := strconv.ParseFloat(tk[3], 32)
					lf = float32(v)
				}
				switch {
				case kind == "hm" && cap == -1:
					m = NewHashMap()
				case kind == "hm" && lf < 0:
					m = NewHashMapCap(cap)
				case kind == "hm":
					m = NewHashMapCapLoad(cap, lf)
				case kind == "lhm" && cap == -1:
					m = NewLinkedHashMap()
				case kind == "lhm" && lf < 0:
					m = NewLinkedHashMapCap(cap)
				case kind == "lhm":
					m = NewLinkedHashMapAccess(cap, lf, false)
				case kind == "chm" && cap == -1:
					m = NewConcurrentHashMap()
				case kind == "chm" && lf < 0:
					m = NewConcurrentHashMapCap(cap)
				default:
					m = NewConcurrentHashMapCapLoad(cap, lf)
				}
			case "newof":
				kind = tk[1]
				src := srcOf(int(atoi(tk[2])), int64(atoi(tk[3])))
				switch kind {
				case "hm":
					m = NewHashMapOf(src)
				case "lhm":
					m = NewLinkedHashMapOf(src)
				default:
					m = NewConcurrentHashMapOf(src)
				}
			case "put":
				var v any = "v"
				if len(tk) > 2 {
					v = BoxInt(atoi(tk[2]))
				}
				fmt.Fprintln(w, "-> "+Str(m.Put(probeParseKey(tk[1]), v)))
			case "rm":
				fmt.Fprintln(w, "-> "+Str(m.Remove(probeParseKey(tk[1]))))
			case "get":
				fmt.Fprintln(w, "-> "+Str(m.Get(probeParseKey(tk[1]))))
			case "cia":
				fmt.Fprintln(w, "-> "+Str(m.ComputeIfAbsent(probeParseKey(tk[1]), func(any) any { return "c" })))
			case "cip":
				fmt.Fprintln(w, "-> "+Str(m.ComputeIfPresent(probeParseKey(tk[1]), func(a, b any) any { return "p" })))
			case "cmp":
				fmt.Fprintln(w, "-> "+Str(m.Compute(probeParseKey(tk[1]), func(a, b any) any { return "q" })))
			case "cmpn":
				fmt.Fprintln(w, "-> "+Str(m.Compute(probeParseKey(tk[1]), func(a, b any) any { return nil })))
			case "mrg":
				fmt.Fprintln(w, "-> "+Str(m.Merge(probeParseKey(tk[1]), "m", func(a, b any) any { return "g" })))
			case "putall":
				m.PutAll(srcOf(int(atoi(tk[1])), int64(atoi(tk[2]))))
			case "srcnew":
				srcMap = NewLinkedHashMap()
			case "srcput":
				var v any = "v"
				if len(tk) > 2 {
					v = BoxInt(atoi(tk[2]))
				}
				srcMap.Put(probeParseKey(tk[1]), v)
			case "putsrc":
				m.PutAll(srcMap)
			case "putallc":
				src := NewLinkedHashMap()
				h := atoi(tk[2])
				for i := int32(0); i < atoi(tk[1]); i++ {
					src.Put(&probeKey{probeXClass, i, h + 0x45*(i%4)}, BoxInt(i))
				}
				m.PutAll(src)
			case "iter-rm":
				every, i := int(atoi(tk[1])), 0
				for it := m.KeySet().Iterator(); it.HasNext(); {
					it.Next()
					if i%every == 0 {
						IteratorRemove(it)
					}
					i++
				}
			case "iter-grow":
				r := &probeRng{int64(atoi(tk[3]))}
				every, i := int(atoi(tk[2])), 0
				var it Iterator
				switch tk[1] {
				case "k":
					it = m.KeySet().Iterator()
				case "v":
					it = m.Values().Iterator()
				default:
					it = m.EntrySet().Iterator()
				}
				var sb strings.Builder
				for it.HasNext() {
					sb.WriteString(Str(it.Next()) + " ")
					i++
					if i%every == 0 {
						if r.next(3) == 0 {
							m.Remove(BoxInt(int32(r.next(1000))))
						} else {
							m.Put(BoxInt(int32(r.next(1000))), "n")
						}
					}
					if i > 5000 {
						break
					}
				}
				fmt.Fprintln(w, "-> "+sb.String())
			case "order":
				fmt.Fprintln(w, "-> "+m.ToString())
			case "dump":
				dump()
			default:
				panic("bad command " + line)
			}
		}()
	}
}
