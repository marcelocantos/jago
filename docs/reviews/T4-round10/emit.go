//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// emit writes the class files javac will not. Run:
//
//	GOWORK=off go run -tags t4review ./docs/reviews/T4-round10/emit.go <dir>
package main

import (
	"archive/zip"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: emit <dir>")
	}
	dir := os.Args[1]
	write(dir, "rev/r10/NatFace.class", natFace())
	// CondyOob names a bootstrap the attribute does not have. The JVM
	// rejects the class at load (the highest bootstrap index must be
	// below the attribute's count). CondySelf's only bootstrap argument
	// is the constant itself; the class loads and main runs.
	write(dir, "rev/r10/CondyOob.class", condyOobClass())
	write(dir, "rev/r10/CondySelf.class", condySelfClass())
	write(dir, "rev/r10/Handles10.class", handlesClass())
	write(dir, "rev/r10/FieldH.class", fieldClass())
	write(dir, "rev/r10/ModPack.class", modPackClass())
	write(dir, "rev/r10/BadOp.class", badOpClass())
	for _, v := range []struct {
		name         string
		major, minor int
	}{
		{"Major65p", 65, 65535},
		{"Major66", 66, 0},
		{"Major67", 67, 0},
		{"Major68", 68, 0},
		{"Major69", 69, 0},
		{"Major69p", 69, 65535},
	} {
		write(dir, "rev/r10/"+v.name+".class", verClass(v.major, v.minor, v.name, v.name))
	}
	write(dir, "bad/BadMagic.class", []byte{0, 0, 0, 0, 0, 0, 0, 0})
	write(dir, "bad/Trunc.class", []byte{0xca, 0xfe, 0xba, 0xbe, 0, 0})
	write(dir, "bad/BadTag.class", badTag())
	write(dir, "bad/Broken.class", badTag())
	writeZip(filepath.Join(dir, "tri.jar"))
}

func write(dir, name string, data []byte) {
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		panic(err)
	}
}

func writeZip(path string) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	// Archive order is the load order the JDK does not use: it loads the last.
	for i, lit := range []string{"java.lang.Byte", "java.lang.Short", "java.lang.Character"} {
		w, err := z.Create("rev/r10/Tri.class")
		if err != nil {
			panic(err)
		}
		if _, err := w.Write(triClass(i+1, lit)); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
}

func u2(n int) []byte { return []byte{byte(n >> 8), byte(n)} }
func u4(n uint32) []byte {
	return []byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}
}

type pool struct {
	raw   [][]byte
	slot  int
	index map[string]int
}

func newPool() *pool { return &pool{index: map[string]int{}} }

func (p *pool) add(key string, tag byte, body []byte) int {
	if key != "" {
		if i, ok := p.index[key]; ok {
			return i
		}
	}
	p.raw = append(p.raw, append([]byte{tag}, body...))
	p.slot++
	idx := p.slot
	if tag == 5 || tag == 6 {
		p.slot++
	}
	if key != "" {
		p.index[key] = idx
	}
	return idx
}

func (p *pool) utf(s string) int {
	return p.add("u:"+s, 1, append(u2(len(s)), []byte(s)...))
}
func (p *pool) class(name string) int { return p.add("c:"+name, 7, u2(p.utf(name))) }
func (p *pool) nat(name, desc string) int {
	return p.add("n:"+name+" "+desc, 12, append(u2(p.utf(name)), u2(p.utf(desc))...))
}
func (p *pool) qref(tag byte, owner, name, desc string) int {
	key := string([]byte{tag}) + " " + owner + " " + name + " " + desc
	return p.add(key, tag, append(u2(p.class(owner)), u2(p.nat(name, desc))...))
}
func (p *pool) method(owner, name, desc string) int  { return p.qref(10, owner, name, desc) }
func (p *pool) imethod(owner, name, desc string) int { return p.qref(11, owner, name, desc) }
func (p *pool) field(owner, name, desc string) int   { return p.qref(9, owner, name, desc) }
func (p *pool) handle(kind int, ref int) int {
	return p.add("", 15, append([]byte{byte(kind)}, u2(ref)...))
}
func (p *pool) dyn(boot int, name, desc string) int {
	return p.add("", 17, append(u2(boot), u2(p.nat(name, desc))...))
}
func (p *pool) str(s string) int { return p.add("s:"+s, 8, u2(p.utf(s))) }

func finish(p *pool, major, minor, access, this, super, nMethods int, methods, boots []byte) []byte {
	build := func() []byte {
		var out []byte
		out = append(out, 0xca, 0xfe, 0xba, 0xbe)
		out = append(out, u2(minor)...)
		out = append(out, u2(major)...)
		out = append(out, u2(p.slot+1)...)
		for _, e := range p.raw {
			out = append(out, e...)
		}
		out = append(out, u2(access)...)
		out = append(out, u2(this)...)
		out = append(out, u2(super)...)
		out = append(out, u2(0)...)
		out = append(out, u2(0)...)
		out = append(out, u2(nMethods)...)
		out = append(out, methods...)
		return out
	}
	if boots == nil {
		out := build()
		out = append(out, u2(0)...)
		return out
	}
	name := p.utf("BootstrapMethods")
	out := build()
	out = append(out, u2(1)...)
	out = append(out, u2(name)...)
	out = append(out, u4(uint32(len(boots)))...)
	out = append(out, boots...)
	return out
}

type meth struct {
	flags      int
	name, desc string
	maxS, maxL int
	line       int
	bc         []byte
}

func (p *pool) methods(ms []meth) []byte {
	codeName := p.utf("Code")
	lnName := p.utf("LineNumberTable")
	var out []byte
	for _, m := range ms {
		lt := append(u2(1), u2(0)...)
		lt = append(lt, u2(m.line)...)
		var body []byte
		body = append(body, u2(m.maxS)...)
		body = append(body, u2(m.maxL)...)
		body = append(body, u4(uint32(len(m.bc)))...)
		body = append(body, m.bc...)
		body = append(body, u2(0)...) // exception table
		body = append(body, u2(1)...)
		body = append(body, u2(lnName)...)
		body = append(body, u4(uint32(len(lt)))...)
		body = append(body, lt...)
		flags := m.flags
		if flags == 0 {
			flags = 0x0009
		}
		out = append(out, u2(flags)...)
		out = append(out, u2(p.utf(m.name))...)
		out = append(out, u2(p.utf(m.desc))...)
		out = append(out, u2(1)...)
		out = append(out, u2(codeName)...)
		out = append(out, u4(uint32(len(body)))...)
		out = append(out, body...)
	}
	return out
}

func bootRow(handle int, args ...int) []byte {
	b := append(u2(handle), u2(len(args))...)
	for _, a := range args {
		b = append(b, u2(a)...)
	}
	return b
}

func bootTable(rows ...[]byte) []byte {
	b := u2(len(rows))
	for _, r := range rows {
		b = append(b, r...)
	}
	return b
}

func forNameRef(p *pool) int {
	return p.method("java/lang/Class", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
}

func ldcw(idx int) []byte         { return append([]byte{0x13}, u2(idx)...) }
func invokestatic(idx int) []byte { return append([]byte{0xb8}, u2(idx)...) }

func say(p *pool, text string) []byte {
	out := p.field("java/lang/System", "out", "Ljava/io/PrintStream;")
	ln := p.method("java/io/PrintStream", "println", "(Ljava/lang/String;)V")
	var b []byte
	b = append(b, 0xb2)
	b = append(b, u2(out)...)
	b = append(b, ldcw(p.str(text))...)
	b = append(b, 0xb6)
	b = append(b, u2(ln)...)
	return b
}

func forNameCall(p *pool, literal string) []byte {
	var b []byte
	b = append(b, ldcw(p.str(literal))...)
	b = append(b, invokestatic(forNameRef(p))...)
	b = append(b, 0x57)
	return b
}

func mainRet(p *pool, name string, bc []byte) []byte {
	ms := p.methods([]meth{{name: "main", desc: "([Ljava/lang/String;)V", maxS: 3, maxL: 1, line: 1, bc: bc}})
	return finish(p, 65, 0, 0x0021, p.class("rev/r10/"+name), p.class("java/lang/Object"), 1, ms, nil)
}

func verClass(major, minor int, name, msg string) []byte {
	p := newPool()
	var bc []byte
	bc = append(bc, forNameCall(p, "java.lang.String")...)
	bc = append(bc, say(p, msg)...)
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "main", desc: "([Ljava/lang/String;)V", maxS: 3, maxL: 1, line: 1, bc: bc}})
	return finish(p, major, minor, 0x0021, p.class("rev/r10/"+name), p.class("java/lang/Object"), 1, ms, nil)
}

func triClass(n int, literal string) []byte {
	p := newPool()
	var goBC []byte
	goBC = append(goBC, forNameCall(p, literal)...)
	goBC = append(goBC, say(p, "tri-"+string(rune('0'+n)))...)
	goBC = append(goBC, 0xb1)
	var main []byte
	main = append(main, invokestatic(p.method("rev/r10/Tri", "go", "()V"))...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 1, maxL: 1, line: 1, bc: main},
		{name: "go", desc: "()V", maxS: 3, maxL: 0, line: n, bc: goBC},
	})
	return finish(p, 65, 0, 0x0021, p.class("rev/r10/Tri"), p.class("java/lang/Object"), 2, ms, nil)
}

func natFace() []byte {
	p := newPool()
	this := p.class("rev/r10/NatFace")
	super := p.class("java/lang/Object")
	var m []byte
	m = append(m, u2(0x0109)...) // public static native
	m = append(m, u2(p.utf("probe"))...)
	m = append(m, u2(p.utf("(J)I"))...)
	m = append(m, u2(0)...)
	return finish(p, 65, 0, 0x0601, this, super, 1, m, nil)
}

func nullConstantHandle(p *pool) int {
	return p.handle(6, p.method("java/lang/invoke/ConstantBootstraps", "nullConstant",
		"(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;"))
}

func condyOobClass() []byte {
	p := newPool()
	this := p.class("rev/r10/CondyOob")
	super := p.class("java/lang/Object")
	nullC := nullConstantHandle(p)
	// Bootstrap index 5 is past the single BootstrapMethods row.
	oob := p.dyn(5, "oob", "Ljava/lang/Object;")
	bc := append(forNameCall(p, "java.lang.Integer"), say(p, "oob-ran")...)
	bc = append(bc, ldcw(oob)...)
	bc = append(bc, 0x57, 0xb1)
	ms := p.methods([]meth{{name: "main", desc: "([Ljava/lang/String;)V", maxS: 3, maxL: 1, line: 1, bc: bc}})
	return finish(p, 65, 0, 0x0021, this, super, 1, ms, bootTable(bootRow(nullC)))
}

func condySelfClass() []byte {
	p := newPool()
	this := p.class("rev/r10/CondySelf")
	super := p.class("java/lang/Object")
	nullC := nullConstantHandle(p)
	self := p.dyn(0, "self", "Ljava/lang/Object;")
	loop := append(append(ldcw(self), 0x57), 0xb1)
	var main []byte
	main = append(main, forNameCall(p, "java.lang.String")...)
	main = append(main, say(p, "condy-forname")...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 3, maxL: 1, line: 1, bc: main},
		{name: "loop", desc: "()V", maxS: 1, maxL: 0, line: 3, bc: loop},
	})
	// The only bootstrap row's argument is the dynamic constant itself.
	return finish(p, 65, 0, 0x0021, this, super, 2, ms, bootTable(bootRow(nullC, self)))
}

func handlesClass() []byte {
	p := newPool()
	this := p.class("rev/r10/Handles10")
	super := p.class("java/lang/Object")
	nw := p.handle(8, p.method("java/lang/ProcessBuilder", "<init>", "([Ljava/lang/String;)V"))
	iv := p.handle(9, p.imethod("javax/script/ScriptEngine", "eval", "(Ljava/lang/String;)Ljava/lang/Object;"))
	newBC := append(append(ldcw(nw), 0x57), 0xb1)
	ifcBC := append(append(ldcw(iv), 0x57), 0xb1)
	var main []byte
	main = append(main, invokestatic(p.method("rev/r10/Handles10", "nw", "()V"))...)
	main = append(main, invokestatic(p.method("rev/r10/Handles10", "ifc", "()V"))...)
	main = append(main, say(p, "handles-ran")...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 3, maxL: 1, line: 1, bc: main},
		{name: "nw", desc: "()V", maxS: 1, maxL: 0, line: 2, bc: newBC},
		{name: "ifc", desc: "()V", maxS: 1, maxL: 0, line: 3, bc: ifcBC},
	})
	return finish(p, 65, 0, 0x0021, this, super, 3, ms, nil)
}

func fieldClass() []byte {
	p := newPool()
	this := p.class("rev/r10/FieldH")
	super := p.class("java/lang/Object")
	h := p.handle(2, p.field("org/springframework/core/Ordered", "HIGHEST_PRECEDENCE", "I"))
	bc := append(append(ldcw(h), 0x57), 0xb1)
	var main []byte
	main = append(main, invokestatic(p.method("rev/r10/FieldH", "go", "()V"))...)
	main = append(main, say(p, "field-ran")...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 3, maxL: 1, line: 1, bc: main},
		{name: "go", desc: "()V", maxS: 1, maxL: 0, line: 2, bc: bc},
	})
	return finish(p, 65, 0, 0x0021, this, super, 2, ms, nil)
}

func modPackClass() []byte {
	p := newPool()
	// CONSTANT_Module and CONSTANT_Package, unused by any instruction.
	p.add("mod", 19, u2(p.utf("java.base")))
	p.add("pkg", 20, u2(p.utf("java/lang")))
	this := p.class("rev/r10/ModPack")
	super := p.class("java/lang/Object")
	var bc []byte
	bc = append(bc, forNameCall(p, "java.lang.Integer")...)
	bc = append(bc, say(p, "modpack-ran")...)
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "main", desc: "([Ljava/lang/String;)V", maxS: 3, maxL: 1, line: 1, bc: bc}})
	return finish(p, 65, 0, 0x0021, this, super, 1, ms, nil)
}

func badOpClass() []byte {
	p := newPool()
	this := p.class("rev/r10/BadOp")
	super := p.class("java/lang/Object")
	ok := append(forNameCall(p, "java.lang.String"), 0xb1)
	// A forName the decoder never reaches, then an opcode the JVM rejects.
	bad := append(forNameCall(p, "java.lang.Thread"), 0xfe, 0xb1)
	ms := p.methods([]meth{
		{name: "ok", desc: "()V", maxS: 2, maxL: 0, line: 1, bc: ok},
		{name: "bad", desc: "()V", maxS: 2, maxL: 0, line: 2, bc: bad},
	})
	return finish(p, 65, 0, 0x0021, this, super, 2, ms, nil)
}

func badTag() []byte {
	// magic, minor 0, major 65, constant_pool_count 2, tag 99.
	var b []byte
	b = append(b, 0xca, 0xfe, 0xba, 0xbe)
	b = append(b, u2(0)...)
	b = append(b, u2(65)...)
	b = append(b, u2(2)...)
	b = append(b, 99)
	return b
}
