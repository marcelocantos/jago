//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// emit writes the class files javac will not. Run:
//
//	GOWORK=off go run -tags t4review ./docs/reviews/T4-round9/emit.go <dir>
package main

import (
	"archive/zip"
	"math"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: emit <dir>")
	}
	dir := os.Args[1]
	write(dir, "rev/r9/Run.class", runClass())
	write(dir, "rev/r9/NestArgs.class", nestClass())
	write(dir, "rev/r9/WideD.class", wideDClass())
	write(dir, "rev/r9/Handles.class", handlesClass())
	write(dir, "rev/r9/OldJsr.class", oldJsrClass())
	write(dir, "rev/r9/LiveThrow.class", liveThrowClass())
	write(dir, "rev/r9/DeadThrow.class", deadThrowClass())
	write(dir, "rev/r9/WidePrefix.class", widePrefixClass())
	write(dir, "rev/r9/Switches.class", switchesClass())
	write(dir, "rev/r9/BigCode.class", bigClass(65527))
	write(dir, "rev/r9/HugeCode.class", bigClass(70000))
	write(dir, "rev/r9/OldMajor.class", oldMajorClass())
	write(dir, "rev/r9/PreviewCraft.class", previewClass())
	write(dir, "rev/r9/TypeOnly.class", typeOnlyClass())
	write(dir, "rev/r9/MtArg.class", mtArgClass())
	write(dir, "rev/r9/FileOnly.class", namedClass("rev/r9/InternalName", true))
	write(dir, "rev/r9/InternalName.class", namedClass("rev/r9/FileOnly", false))
	writeZip(filepath.Join(dir, "dup-benign-first.jar"), false)
	writeZip(filepath.Join(dir, "dup-danger-first.jar"), true)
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
func (p *pool) mtype(desc string) int { return p.add("t:"+desc, 16, u2(p.utf(desc))) }
func (p *pool) str(s string) int      { return p.add("s:"+s, 8, u2(p.utf(s))) }
func (p *pool) i32(n int) int         { return p.add("", 3, u4(uint32(n))) }
func (p *pool) f32(n float32) int     { return p.add("", 4, u4(math.Float32bits(n))) }
func (p *pool) i64(n uint64) int      { return p.add("", 5, append(u4(uint32(n>>32)), u4(uint32(n))...)) }
func (p *pool) f64(n float64) int {
	b := math.Float64bits(n)
	return p.add("", 6, append(u4(uint32(b>>32)), u4(uint32(b))...))
}

func finish(p *pool, major, minor, this, super, nMethods int, methods []byte, boots []byte) []byte {
	var out []byte
	out = append(out, 0xca, 0xfe, 0xba, 0xbe)
	out = append(out, u2(minor)...)
	out = append(out, u2(major)...)
	out = append(out, u2(p.slot+1)...)
	for _, e := range p.raw {
		out = append(out, e...)
	}
	out = append(out, u2(0x0021)...) // public super
	out = append(out, u2(this)...)
	out = append(out, u2(super)...)
	out = append(out, u2(0)...) // interfaces
	out = append(out, u2(0)...) // fields
	out = append(out, u2(nMethods)...)
	out = append(out, methods...)
	if boots == nil {
		out = append(out, u2(0)...)
		return out
	}
	name := p.utf("BootstrapMethods")
	// utf may have grown the pool; rewrite the count.
	out = out[:0]
	out = append(out, 0xca, 0xfe, 0xba, 0xbe)
	out = append(out, u2(minor)...)
	out = append(out, u2(major)...)
	out = append(out, u2(p.slot+1)...)
	for _, e := range p.raw {
		out = append(out, e...)
	}
	out = append(out, u2(0x0021)...)
	out = append(out, u2(this)...)
	out = append(out, u2(super)...)
	out = append(out, u2(0)...)
	out = append(out, u2(0)...)
	out = append(out, u2(nMethods)...)
	out = append(out, methods...)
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
	ex         []byte // exception table entries, no count
	extra      []byte // extra method attributes, complete
	nExtra     int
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
		body = append(body, u2(len(m.ex)/8)...)
		body = append(body, m.ex...)
		body = append(body, u2(1)...)
		body = append(body, u2(lnName)...)
		body = append(body, u4(uint32(len(lt)))...)
		body = append(body, lt...)
		flags := m.flags
		if flags == 0 {
			flags = 0x0009 // public static
		}
		out = append(out, u2(flags)...)
		out = append(out, u2(p.utf(m.name))...)
		out = append(out, u2(p.utf(m.desc))...)
		out = append(out, u2(1+m.nExtra)...)
		out = append(out, u2(codeName)...)
		out = append(out, u4(uint32(len(body)))...)
		out = append(out, body...)
		out = append(out, m.extra...)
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
	b = append(b, 0x57) // pop
	return b
}

// runClass is executed. loadHidden is an ldc2_w whose bootstrap calls
// Class.forName on the string argument rev.r9.lib.Hidden. loadTouch is
// an ldc whose dynamic constant has type rev.r9.lib.Touch. fwType is an
// ldc whose dynamic constant has type BeanDefinitionRegistry.
func runClass() []byte {
	p := newPool()
	this := p.class("rev/r9/Run")
	super := p.class("java/lang/Object")
	forName := forNameRef(p)
	nullC := p.handle(6, p.method("java/lang/invoke/ConstantBootstraps", "nullConstant",
		"(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;"))
	boot := p.handle(6, p.method("rev/r9/Run", "boot",
		"(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;Ljava/lang/String;)J"))
	hidden := p.str("rev.r9.lib.Hidden")
	dHidden := p.dyn(0, "loadHidden", "J")
	dTouch := p.dyn(1, "loadTouch", "Lrev/r9/lib/Touch;")
	dFw := p.dyn(1, "fwType", "Lorg/springframework/beans/factory/support/BeanDefinitionRegistry;")
	var main []byte
	main = append(main, say(p, "before-hidden")...)
	main = append(main, invokestatic(p.method("rev/r9/Run", "loadHidden", "()J"))...)
	main = append(main, 0x58) // pop2
	main = append(main, say(p, "after-hidden")...)
	main = append(main, invokestatic(p.method("rev/r9/Run", "loadTouch", "()V"))...)
	main = append(main, say(p, "after-touch")...)
	main = append(main, invokestatic(p.method("rev/r9/Run", "fwType", "()V"))...)
	main = append(main, say(p, "after-fw")...)
	main = append(main, 0xb1)
	loadH := append(append([]byte{0x14}, u2(dHidden)...), 0xad)
	loadT := append(append(ldcw(dTouch), 0x57), 0xb1)
	fw := append(append(ldcw(dFw), 0x57), 0xb1)
	// boot: aload_3; invokestatic forName; pop; lconst_0; lreturn
	var bootBC []byte
	bootBC = append(bootBC, 0x2d)
	bootBC = append(bootBC, invokestatic(forName)...)
	bootBC = append(bootBC, 0x57, 0x09, 0xad)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 1, bc: main},
		{name: "loadHidden", desc: "()J", maxS: 2, maxL: 0, line: 2, bc: loadH},
		{name: "loadTouch", desc: "()V", maxS: 1, maxL: 0, line: 3, bc: loadT},
		{name: "fwType", desc: "()V", maxS: 1, maxL: 0, line: 4, bc: fw},
		{name: "boot", desc: "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;Ljava/lang/String;)J", maxS: 2, maxL: 4, line: 5, bc: bootBC},
	})
	boots := bootTable(bootRow(boot, hidden), bootRow(nullC))
	return finish(p, 65, 0, this, super, 5, ms, boots)
}

// mtArgClass is executed. go loads one reference dynamic constant whose
// bootstrap is nullConstant. One argument is a method type naming
// BeanDefinition; another is a class constant naming Controller.
// A correct sweep reports Controller (a class constant) and
// BeanDefinition (a method type the bootstrap resolves).
func mtArgClass() []byte {
	p := newPool()
	this := p.class("rev/r9/MtArg")
	super := p.class("java/lang/Object")
	nullC := p.handle(6, p.method("java/lang/invoke/ConstantBootstraps", "nullConstant",
		"(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;"))
	mt := p.mtype("(Lorg/springframework/beans/factory/config/BeanDefinition;)V")
	cls := p.class("org/springframework/stereotype/Controller")
	d := p.dyn(0, "mt", "Ljava/lang/Object;")
	goBC := append(append(ldcw(d), 0x57), 0xb1)
	var main []byte
	main = append(main, invokestatic(p.method("rev/r9/MtArg", "go", "()V"))...)
	main = append(main, say(p, "MT-RAN")...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 1, bc: main},
		{name: "go", desc: "()V", maxS: 1, maxL: 0, line: 2, bc: goBC},
	})
	return finish(p, 65, 0, this, super, 2, ms, bootTable(bootRow(nullC, mt, cls)))
}

// nestClass loads one long dynamic constant whose bootstrap arguments
// cover every constant kind, plus an invokedynamic whose argument is a
// method type naming Environment.
func nestClass() []byte {
	p := newPool()
	this := p.class("rev/r9/NestArgs")
	super := p.class("java/lang/Object")
	nullC := p.handle(6, p.method("java/lang/invoke/ConstantBootstraps", "nullConstant",
		"(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;"))
	forNameH := p.handle(6, forNameRef(p))
	evalH := p.handle(9, p.imethod("javax/script/ScriptEngine", "eval", "(Ljava/lang/String;)Ljava/lang/Object;"))
	getH := p.handle(2, p.field("java/lang/System", "out", "Ljava/io/PrintStream;"))
	putH := p.handle(4, p.field("java/lang/System", "out", "Ljava/io/PrintStream;"))
	newH := p.handle(8, p.method("java/net/URLClassLoader", "<init>", "([Ljava/net/URL;)V"))
	getFieldH := p.handle(1, p.field("java/io/File", "path", "Ljava/lang/String;"))
	innerBoot := p.handle(6, forNameRef(p))
	inner := p.dyn(1, "inner", "Ljava/lang/Object;")
	args := []int{
		p.i32(1),
		p.f32(1),
		p.i64(1),
		p.f64(1),
		p.str("rev.r9.lib.NotAnLdc"),
		p.class("org/springframework/stereotype/Service"),
		forNameH,
		evalH,
		getH,
		putH,
		newH,
		getFieldH,
		p.mtype("(Lorg/springframework/beans/factory/config/BeanDefinition;)V"),
		inner,
	}
	d := p.dyn(0, "nest", "J")
	bc := append(append([]byte{0x14}, u2(d)...), 0xad)
	// invokedynamic: ba index 0000
	indy := p.dyn(2, "indy", "()V")
	indyBC := append([]byte{0xba}, u2(indy)...)
	indyBC = append(indyBC, 0x00, 0x00, 0xb1)
	ms := p.methods([]meth{
		{name: "nest", desc: "()J", maxS: 2, maxL: 0, line: 1, bc: bc},
		{name: "indy", desc: "()V", maxS: 0, maxL: 0, line: 2, bc: indyBC},
	})
	env := p.mtype("(Lorg/springframework/core/env/Environment;)V")
	boots := bootTable(bootRow(nullC, args...), bootRow(innerBoot), bootRow(nullC, env))
	return finish(p, 65, 0, this, super, 2, ms, boots)
}

func wideDClass() []byte {
	p := newPool()
	this := p.class("rev/r9/WideD")
	super := p.class("java/lang/Object")
	h := p.handle(6, forNameRef(p))
	d := p.dyn(0, "wideDouble", "D")
	bc := append(append([]byte{0x14}, u2(d)...), 0xaf) // dreturn
	ms := p.methods([]meth{{name: "wideDouble", desc: "()D", maxS: 2, maxL: 0, line: 1, bc: bc}})
	return finish(p, 65, 0, this, super, 1, ms, bootTable(bootRow(h)))
}

func handlesClass() []byte {
	p := newPool()
	this := p.class("rev/r9/Handles")
	super := p.class("java/lang/Object")
	kind := []struct {
		k          int
		ref        int
		name, desc string
	}{
		{6, forNameRef(p), "hInvokeStatic", "()V"},
		{9, p.imethod("javax/script/ScriptEngine", "eval", "(Ljava/lang/String;)Ljava/lang/Object;"), "hInvokeInterface", "()V"},
		{8, p.method("java/net/URLClassLoader", "<init>", "([Ljava/net/URL;)V"), "hNewSpecial", "()V"},
		{2, p.field("java/lang/System", "out", "Ljava/io/PrintStream;"), "hGetStatic", "()V"},
		{4, p.field("java/lang/System", "out", "Ljava/io/PrintStream;"), "hPutStatic", "()V"},
		{1, p.field("java/io/File", "path", "Ljava/lang/String;"), "hGetField", "()V"},
	}
	var ms []meth
	var main []byte
	for i, k := range kind {
		h := p.handle(k.k, k.ref)
		var bc []byte
		bc = append(bc, ldcw(h)...)
		bc = append(bc, 0x57)
		bc = append(bc, forNameCall(p, "java.lang.String")...)
		bc = append(bc, 0xb1)
		ms = append(ms, meth{name: k.name, desc: "()V", maxS: 1, maxL: 0, line: i + 1, bc: bc})
		if k.name == "hGetStatic" {
			main = append(main, invokestatic(p.method("rev/r9/Handles", k.name, "()V"))...)
		}
	}
	main = append(main, say(p, "HANDLES-RAN")...)
	main = append(main, 0xb1)
	ms = append([]meth{{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 10, bc: main}}, ms...)
	return finish(p, 65, 0, this, super, len(ms), p.methods(ms), nil)
}

func oldJsrClass() []byte {
	p := newPool()
	this := p.class("rev/r9/OldJsr")
	super := p.class("java/lang/Object")
	// pc 0 jsr +6, pc 3 return, pc 4 nop, pc 5 nop, pc 6 astore_0.
	sub := []byte{0xa8, 0x00, 0x06, 0xb1, 0x00, 0x00, 0x4b}
	sub = append(sub, forNameCall(p, "java.lang.String")...)
	sub = append(sub, 0xa9, 0x00) // ret 0
	var main []byte
	main = append(main, invokestatic(p.method("rev/r9/OldJsr", "sub", "()V"))...)
	main = append(main, say(p, "JSR-RAN")...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 1, bc: main},
		{name: "sub", desc: "()V", maxS: 2, maxL: 1, line: 2, bc: sub},
	})
	return finish(p, 49, 0, this, super, 2, ms, nil)
}

func liveThrowClass() []byte {
	p := newPool()
	this := p.class("rev/r9/LiveThrow")
	super := p.class("java/lang/Object")
	// 0 aconst_null; 1 athrow; handler at 2: pop, forName, return
	bc := []byte{0x01, 0xbf, 0x57}
	bc = append(bc, forNameCall(p, "java.lang.String")...)
	bc = append(bc, 0xb1)
	ex := append(u2(0), u2(2)...)
	ex = append(ex, u2(2)...)
	ex = append(ex, u2(0)...) // catch-all
	var main []byte
	main = append(main, invokestatic(p.method("rev/r9/LiveThrow", "live", "()V"))...)
	main = append(main, say(p, "THROW-RAN")...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 1, bc: main},
		{name: "live", desc: "()V", maxS: 2, maxL: 0, line: 2, bc: bc, ex: ex},
	})
	return finish(p, 49, 0, this, super, 2, ms, nil)
}

func deadThrowClass() []byte {
	p := newPool()
	this := p.class("rev/r9/DeadThrow")
	super := p.class("java/lang/Object")
	bc := []byte{0x01, 0xbf}
	bc = append(bc, forNameCall(p, "java.lang.String")...)
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "dead", desc: "()V", maxS: 1, maxL: 0, line: 1, bc: bc}})
	return finish(p, 49, 0, this, super, 1, ms, nil)
}

func widePrefixClass() []byte {
	p := newPool()
	this := p.class("rev/r9/WidePrefix")
	super := p.class("java/lang/Object")
	// iconst_0; wide istore 300; wide iload 300; pop; forName; return
	bc := []byte{0x03, 0xc4, 0x36, 0x01, 0x2c, 0xc4, 0x15, 0x01, 0x2c, 0x57}
	bc = append(bc, forNameCall(p, "java.lang.String")...)
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "go", desc: "()V", maxS: 1, maxL: 301, line: 1, bc: bc}})
	return finish(p, 49, 0, this, super, 1, ms, nil)
}

func switchesClass() []byte {
	p := newPool()
	this := p.class("rev/r9/Switches")
	super := p.class("java/lang/Object")
	// iconst_0; tableswitch at pc 1 (pad 2); forName at pc 20.
	// Offsets are relative to the tableswitch opcode, so 19.
	table := []byte{0x03, 0xaa, 0, 0}
	table = append(table, u4(19)...) // default
	table = append(table, u4(0)...)  // low
	table = append(table, u4(0)...)  // high
	table = append(table, u4(19)...) // case 0
	table = append(table, forNameCall(p, "java.lang.String")...)
	table = append(table, 0xb1)
	// iconst_0; nop; nop; lookupswitch at pc 3 (pad 0); forName at pc 20.
	look := []byte{0x03, 0x00, 0x00, 0xab}
	look = append(look, u4(17)...) // default, relative to pc 3
	look = append(look, u4(1)...)  // npairs
	look = append(look, u4(0)...)  // match
	look = append(look, u4(17)...) // offset
	look = append(look, forNameCall(p, "java.lang.Integer")...)
	look = append(look, 0xb1)
	var main []byte
	main = append(main, invokestatic(p.method("rev/r9/Switches", "table", "()V"))...)
	main = append(main, invokestatic(p.method("rev/r9/Switches", "look", "()V"))...)
	main = append(main, say(p, "SWITCH-RAN")...)
	main = append(main, 0xb1)
	ms := p.methods([]meth{
		{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 1, bc: main},
		{name: "table", desc: "()V", maxS: 1, maxL: 0, line: 2, bc: table},
		{name: "look", desc: "()V", maxS: 1, maxL: 0, line: 3, bc: look},
	})
	return finish(p, 49, 0, this, super, 3, ms, nil)
}

func bigClass(nops int) []byte {
	p := newPool()
	name := "rev/r9/BigCode"
	if nops > 65535 {
		name = "rev/r9/HugeCode"
	}
	this := p.class(name)
	super := p.class("java/lang/Object")
	bc := make([]byte, nops)
	bc = append(bc, forNameCall(p, "java.lang.String")...)
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "big", desc: "()V", maxS: 1, maxL: 0, line: 1, bc: bc}})
	return finish(p, 49, 0, this, super, 1, ms, nil)
}

func oldMajorClass() []byte {
	p := newPool()
	this := p.class("rev/r9/OldMajor")
	super := p.class("java/lang/Object")
	var bc []byte
	bc = append(bc, forNameCall(p, "java.lang.String")...)
	bc = append(bc, say(p, "OLD-RAN")...)
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 1, bc: bc}})
	return finish(p, 45, 3, this, super, 1, ms, nil)
}

func previewClass() []byte {
	p := newPool()
	this := p.class("rev/r9/PreviewCraft")
	super := p.class("java/lang/Object")
	var bc []byte
	bc = append(bc, forNameCall(p, "java.lang.String")...)
	bc = append(bc, say(p, "PREVIEW-RAN")...)
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "main", desc: "([Ljava/lang/String;)V", maxS: 2, maxL: 1, line: 1, bc: bc}})
	return finish(p, 65, 65535, this, super, 1, ms, nil)
}

func namedClass(internal string, call bool) []byte {
	p := newPool()
	this := p.class(internal)
	super := p.class("java/lang/Object")
	var bc []byte
	if call {
		bc = append(bc, forNameCall(p, "java.lang.String")...)
	}
	bc = append(bc, 0xb1)
	ms := p.methods([]meth{{name: "go", desc: "()V", maxS: 1, maxL: 0, line: 1, bc: bc}})
	return finish(p, 49, 0, this, super, 1, ms, nil)
}

func typeOnlyClass() []byte {
	p := newPool()
	this := p.class("rev/r9/TypeOnly")
	super := p.class("java/lang/Object")
	bc := []byte{0xb1}
	// Type annotation on the method return, naming Configuration, with
	// no CONSTANT_Class for that type.
	annName := p.utf("RuntimeVisibleTypeAnnotations")
	annType := p.utf("Lorg/springframework/context/annotation/Configuration;")
	ann := append(u2(1), 0x14) // one annotation, target type method return
	ann = append(ann, 0x00)    // empty type path
	ann = append(ann, u2(annType)...)
	ann = append(ann, u2(0)...) // no pairs
	extra := append(u2(annName), u4(uint32(len(ann)))...)
	extra = append(extra, ann...)
	ms := p.methods([]meth{{
		name: "go", desc: "()V", maxS: 0, maxL: 0, line: 1, bc: bc,
		extra: extra, nExtra: 1,
	}})
	// Class attributes: Record, EnclosingMethod, PermittedSubclasses, NestMembers.
	recName := p.utf("Record")
	recDesc := p.utf("Lorg/springframework/stereotype/Controller;")
	rec := u2(1)
	rec = append(rec, u2(p.utf("c"))...)
	rec = append(rec, u2(recDesc)...)
	rec = append(rec, u2(0)...)
	encName := p.utf("EnclosingMethod")
	enc := append(u2(this), u2(p.nat("m", "(Lorg/springframework/context/annotation/Bean;)V"))...)
	perName := p.utf("PermittedSubclasses")
	per := append(u2(1), u2(p.class("org/springframework/stereotype/Component"))...)
	nestName := p.utf("NestMembers")
	nest := append(u2(1), u2(p.class("org/springframework/context/ApplicationContext"))...)
	var attrs []byte
	put := func(name int, body []byte) {
		attrs = append(attrs, u2(name)...)
		attrs = append(attrs, u4(uint32(len(body)))...)
		attrs = append(attrs, body...)
	}
	put(recName, rec)
	put(encName, enc)
	put(perName, per)
	put(nestName, nest)
	body := finish(p, 65, 0, this, super, 1, ms, nil)
	// finish with a nil bootstrap writes a zero attribute count.
	// Replace that count and append these attributes. The pool grew
	// while building the attributes, so rebuild the header the same
	// way finish does: call finish again now that the pool is stable.
	// The attribute name indexes were allocated before this point and
	// methods() already ran, so the method bytes in `ms` still point
	// at the right utf indexes. Re-running finish rewrites the pool.
	return append(finish(p, 65, 0, this, super, 1, ms, nil)[:len(body)-2], append(u2(4), attrs...)...)
}

func writeZip(path string, dangerFirst bool) {
	benign := namedClass("rev/r9/Same", false)
	danger := namedClass("rev/r9/Same", true)
	order := [][]byte{benign, danger}
	if dangerFirst {
		order = [][]byte{danger, benign}
	}
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	w := zip.NewWriter(f)
	for _, b := range order {
		wr, err := w.CreateHeader(&zip.FileHeader{Name: "rev/r9/Same.class", Method: zip.Store})
		if err != nil {
			panic(err)
		}
		if _, err := wr.Write(b); err != nil {
			panic(err)
		}
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
}
