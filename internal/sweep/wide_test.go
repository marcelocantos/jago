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

func wideClass() []byte {
	p := &craftPool{index: map[string]int{}}
	this := p.class("craft/Wide")
	super := p.class("java/lang/Object")
	code := p.utf8("Code")
	bootstraps := p.utf8("BootstrapMethods")

	forName := p.handle(refInvokeStatic, "java/lang/Class", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
	defineClass := p.handle(refInvokeVirtual, "java/lang/invoke/MethodHandles$Lookup", "defineClass", "([B)Ljava/lang/Class;")
	nullConstant := p.handle(refInvokeStatic, "java/lang/invoke/ConstantBootstraps", "nullConstant",
		"(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;")

	// Bootstrap 0: Class.forName with Lookup.defineClass as argument.
	// Bootstrap 1: nullConstant with Class.forName as argument.
	// Bootstrap 2: Class.forName alone.
	table := [][]int{{forName, defineClass}, {nullConstant, forName}, {forName}}

	const (
		lreturn = 0xad
		dreturn = 0xaf
		ldc2w   = 0x14
	)
	type method struct {
		name, desc string
		constant   int
		ret        byte
	}
	methods := []method{
		{"wideBoot", "()J", p.dynamic(0, "wideBoot", "J"), lreturn},
		{"wideArg", "()J", p.dynamic(1, "wideArg", "J"), lreturn},
		{"wideDouble", "()D", p.dynamic(2, "wideDouble", "D"), dreturn},
	}
	var body []byte
	for _, m := range methods {
		bc := append([]byte{ldc2w}, be2(m.constant)...)
		bc = append(bc, m.ret)
		attr := append(be2(2), be2(0)...) // max_stack, max_locals
		attr = append(attr, be4(len(bc))...)
		attr = append(attr, bc...)
		attr = append(attr, be2(0)...) // exception table
		attr = append(attr, be2(0)...) // attributes
		const publicStatic = 0x0009
		body = append(body, be2(publicStatic)...)
		body = append(body, be2(p.utf8(m.name))...)
		body = append(body, be2(p.utf8(m.desc))...)
		body = append(body, be2(1)...)
		body = append(body, be2(code)...)
		body = append(body, be4(len(attr))...)
		body = append(body, attr...)
	}

	boot := be2(len(table))
	for _, row := range table {
		boot = append(boot, be2(row[0])...)
		boot = append(boot, be2(len(row)-1)...)
		for _, arg := range row[1:] {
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
	out = append(out, be2(this)...)
	out = append(out, be2(super)...)
	out = append(out, be2(0)...) // interfaces
	out = append(out, be2(0)...) // fields
	out = append(out, be2(len(methods))...)
	out = append(out, body...)
	out = append(out, be2(1)...) // class attributes
	out = append(out, be2(bootstraps)...)
	out = append(out, be4(len(boot))...)
	out = append(out, boot...)
	return out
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
