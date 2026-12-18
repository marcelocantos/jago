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

// TestTreeMapProbe is the Go side of scripts/sortedprobe/T.java: it runs a
// file of tree probes (TREEPROBE) and writes what the JVM probe prints
// (TREEPROBE_OUT): after every operation a hash of the shape of the tree
// and a hash of what the kept entries show, then the whole shape and the
// kept entries. Without the environment it does nothing.
func TestTreeMapProbe(t *testing.T) {
	in, outp := os.Getenv("TREEPROBE"), os.Getenv("TREEPROBE_OUT")
	if in == "" || outp == "" {
		t.Skip("TREEPROBE not set")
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
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			fmt.Fprintln(w, treeProbeRun(line))
		}
	}
}

func javaStringHash(s string) int32 {
	var h int32
	for i := 0; i < len(s); i++ {
		h = 31*h + int32(s[i])
	}
	return h
}

func treeProbeShape(n *tmEntry, sb *strings.Builder) {
	if n == nil {
		sb.WriteByte('-')
		return
	}
	c := 'B'
	if n.red {
		c = 'R'
	}
	fmt.Fprintf(sb, "(%d:%d%c ", *n.key.(*int32), *n.value.(*int32), c)
	treeProbeShape(n.left, sb)
	sb.WriteByte(' ')
	treeProbeShape(n.right, sb)
	sb.WriteByte(')')
}

func treeProbeRun(line string) string {
	counter := int32(0)
	m := NewTreeMap()
	var held []*tmEntry
	shape := func() string {
		var sb strings.Builder
		treeProbeShape(m.root, &sb)
		return sb.String()
	}
	heldStr := func() string {
		var sb strings.Builder
		for _, e := range held {
			fmt.Fprintf(&sb, "%d=%d,", *e.key.(*int32), *e.value.(*int32))
		}
		return sb.String()
	}
	sorted := func(n int) *TreeMap {
		s := NewTreeMap()
		for i := 0; i < n; i++ {
			s.Put(BoxInt(int32(i)), BoxInt(counter))
			counter++
		}
		return s
	}
	var out strings.Builder
	for _, op := range strings.Fields(line) {
		c, arg := op[0], op[1:]
		k, _ := strconv.Atoi(arg)
		switch c {
		case '+':
			m.Put(BoxInt(int32(k)), BoxInt(counter))
			counter++
		case '-':
			m.Remove(BoxInt(int32(k)))
		case 'f':
			m.PollFirstEntry()
		case 'l':
			m.PollLastEntry()
		case 'h':
			held = held[:0]
			for it := m.EntrySet().Iterator(); it.HasNext(); {
				held = append(held, it.Next().(*tmEntry))
			}
		case 'B':
			m = NewTreeMapOfSorted(sorted(k))
		case 'P':
			m = NewTreeMap()
			m.PutAll(sorted(k))
		case 'i':
			it := m.EntrySet().Iterator()
			for j := 0; j <= k && it.HasNext(); j++ {
				it.Next()
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						if _, ok := r.(*IllegalStateException); !ok {
							panic(r)
						}
					}
				}()
				IteratorRemove(it)
			}()
		case 'c':
			m.Clear()
		case 'H':
			m.HeadMap(BoxInt(int32(k))).Clear()
		case 'T':
			m.TailMap(BoxInt(int32(k))).Clear()
		default:
			panic("op " + op)
		}
		fmt.Fprintf(&out, "%x/%x ", uint32(javaStringHash(shape())), uint32(javaStringHash(heldStr())))
	}
	return out.String() + "\n  " + shape() + "\n  " + heldStr()
}
