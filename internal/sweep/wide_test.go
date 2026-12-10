// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/packs"
)

// javac never emits a long or double dynamic constant, so the class
// under test is written by hand: three methods, each an ldc2_w of a
// dynamic constant followed by a return.
//
//	wideBoot   long;   the bootstrap is Class.forName, its argument Lookup.defineClass
//	wideArg    long;   the bootstrap is ConstantBootstraps.nullConstant, its argument Class.forName
//	wideDouble double; the bootstrap is Class.forName
type craftPool struct {
	entries [][]byte
	index   map[string]int
	slots   int
}

func be2(n int) []byte { return []byte{byte(n >> 8), byte(n)} }
func be4(n int) []byte { return []byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)} }

func (p *craftPool) add(key string, tag byte, body ...[]byte) int {
	if i, ok := p.index[key]; ok {
		return i
	}
	e := []byte{tag}
	for _, b := range body {
		e = append(e, b...)
	}
	p.entries = append(p.entries, e)
	p.slots++
	p.index[key] = p.slots
	return p.slots
}

func (p *craftPool) utf8(s string) int {
	return p.add("u:"+s, 1, be2(len(s)), []byte(s))
}

func (p *craftPool) class(name string) int {
	return p.add("c:"+name, 7, be2(p.utf8(name)))
}

func (p *craftPool) nameAndType(name, desc string) int {
	return p.add("n:"+name+desc, 12, be2(p.utf8(name)), be2(p.utf8(desc)))
}

func (p *craftPool) method(owner, name, desc string) int {
	return p.add("m:"+owner+name+desc, 10, be2(p.class(owner)), be2(p.nameAndType(name, desc)))
}

const (
	refInvokeVirtual = 5
	refInvokeStatic  = 6
)

func (p *craftPool) handle(kind int, owner, name, desc string) int {
	return p.add("h:"+owner+name+desc, 15, []byte{byte(kind)}, be2(p.method(owner, name, desc)))
}

func (p *craftPool) dynamic(bootstrap int, name, desc string) int {
	return p.add("d:"+name+desc, 17, be2(bootstrap), be2(p.nameAndType(name, desc)))
}

func (p *craftPool) str(v string) int {
	return p.add("s:"+v, 8, be2(p.utf8(v)))
}

func (p *craftPool) methodType(desc string) int {
	return p.add("t:"+desc, 16, be2(p.utf8(desc)))
}

// condy is one dynamic constant of a crafted class: a static method
// named name loads it and returns it. bootstrap and args are
// constant-pool indexes.
type condy struct {
	name, desc string
	bootstrap  int
	args       []int
}

// condyClass writes a class whose static methods each load one
// dynamic constant: with ldc2_w when it is a long or a double, with
// ldc_w otherwise.
func condyClass(p *craftPool, this string, constants []condy) []byte {
	thisClass := p.class(this)
	super := p.class("java/lang/Object")
	code := p.utf8("Code")
	bootstraps := p.utf8("BootstrapMethods")

	const (
		ldcw    = 0x13
		ldc2w   = 0x14
		lreturn = 0xad
		dreturn = 0xaf
		areturn = 0xb0
	)
	var body []byte
	for i, k := range constants {
		load, ret, slots := byte(ldcw), byte(areturn), 1
		switch k.desc {
		case "J":
			load, ret, slots = ldc2w, lreturn, 2
		case "D":
			load, ret, slots = ldc2w, dreturn, 2
		}
		bc := append([]byte{load}, be2(p.dynamic(i, k.name, k.desc))...)
		bc = append(bc, ret)
		attr := append(be2(slots), be2(0)...) // max_stack, max_locals
		attr = append(attr, be4(len(bc))...)
		attr = append(attr, bc...)
		attr = append(attr, be2(0)...) // exception table
		attr = append(attr, be2(0)...) // attributes
		const publicStatic = 0x0009
		body = append(body, be2(publicStatic)...)
		body = append(body, be2(p.utf8(k.name))...)
		body = append(body, be2(p.utf8("()"+k.desc))...)
		body = append(body, be2(1)...)
		body = append(body, be2(code)...)
		body = append(body, be4(len(attr))...)
		body = append(body, attr...)
	}

	boot := be2(len(constants))
	for _, k := range constants {
		boot = append(boot, be2(k.bootstrap)...)
		boot = append(boot, be2(len(k.args))...)
		for _, arg := range k.args {
			boot = append(boot, be2(arg)...)
		}
	}

	const java17 = 61
	out := []byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, java17}
	out = append(out, be2(p.slots+1)...)
	for _, e := range p.entries {
		out = append(out, e...)
	}
	const publicSuper = 0x0021
	out = append(out, be2(publicSuper)...)
	out = append(out, be2(thisClass)...)
	out = append(out, be2(super)...)
	out = append(out, be2(0)...) // interfaces
	out = append(out, be2(0)...) // fields
	out = append(out, be2(len(constants))...)
	out = append(out, body...)
	out = append(out, be2(1)...) // class attributes
	out = append(out, be2(bootstraps)...)
	out = append(out, be4(len(boot))...)
	out = append(out, boot...)
	return out
}

const (
	forNameDesc      = "(Ljava/lang/String;)Ljava/lang/Class;"
	nullConstantDesc = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;"
)

func wideClass() []byte {
	p := &craftPool{index: map[string]int{}}
	forName := p.handle(refInvokeStatic, "java/lang/Class", "forName", forNameDesc)
	defineClass := p.handle(refInvokeVirtual, "java/lang/invoke/MethodHandles$Lookup", "defineClass", "([B)Ljava/lang/Class;")
	nullConstant := p.handle(refInvokeStatic, "java/lang/invoke/ConstantBootstraps", "nullConstant", nullConstantDesc)
	return condyClass(p, "craft/Wide", []condy{
		{"wideBoot", "J", forName, []int{defineClass}},
		{"wideArg", "J", nullConstant, []int{forName}},
		{"wideDouble", "D", forName, nil},
	})
}

// A long or double dynamic constant is loaded with ldc2_w, and its
// bootstrap runs like any other. Found by the round 8 review: the
// instruction pushed a wide value and reported nothing.
func TestWideDynamicConstantIsReported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "craft", "Wide.class")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, wideClass(), 0o644); err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	rep := run(t, dir, model)
	if len(rep.Skipped) != 0 {
		t.Fatalf("the crafted class did not parse: %v", rep.Skipped)
	}
	for _, method := range []string{"wideBoot", "wideArg", "wideDouble"} {
		var primitives, members []string
		for _, p := range rep.Primitives {
			if p.Class == "craft/Wide" && strings.HasPrefix(p.Member, method+"(") {
				primitives = append(primitives, p.Primitive+" ["+p.Status+"]")
			}
		}
		for _, m := range rep.JDKMembers {
			for _, w := range m.Sites {
				if w.Class == "craft/Wide" && strings.HasPrefix(w.Member, method+"(") {
					members = append(members, m.Member+" ["+m.Status+"]")
				}
			}
		}
		t.Logf("%s: primitives %v, JDK members %v", method, primitives, members)
		open := false
		forName := false
		for _, p := range primitives {
			open = open || strings.HasSuffix(p, "[open]")
			forName = forName || strings.Contains(p, "Class.forName")
		}
		if !open || !forName {
			t.Errorf("%s: want an open primitive naming Class.forName, got %v", method, primitives)
		}
		if len(members) == 0 {
			t.Errorf("%s: want the bootstrap's JDK members reported, got none", method)
		}
	}
}
