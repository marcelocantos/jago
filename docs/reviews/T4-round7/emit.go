//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// emit writes class files javac will not. The sweep parses them; they
// are not verified or run.
//
//	Dyn.threeDeep       indy, three nested condys, innermost arg is Class.forName
//	Dyn.threeDeepBoot   same, innermost bootstrap handle is Class.forName
//	Dyn.threeDeepSeam   innermost arg is StringUtils.trimWhitespace
//	Dyn.threeDeepDefine innermost arg is Lookup.defineClass
//	Dyn.cycle           two condys that name each other, plus Class.forName
//	Dyn.cycleLdc        ldc of that cycle
//	Dyn.ldcThree        ldc of the three-deep condy
//	Dyn.bootIsForName   indy whose own bootstrap is Class.forName
//	Dyn.ldcBoot         ldc condy whose bootstrap is Class.forName and whose arg is defineClass
//	Bind.newInstance    invokestatic javax.xml.bind.JAXBContext.newInstance(String)
//
// Stubs declare the JDK methods the round calls, so a sweep beside the
// stub jar can hide a call whose package is not pinned.
//
// Run: GOWORK=off go run -tags t4review ./docs/reviews/T4-round7/emit.go <dir>
package main

import (
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: emit <dir>")
	}
	dir := os.Args[1]
	write(dir, "rev/r7/Dyn.class", dyn())
	write(dir, "rev/r7/Bind.class", bind())
	write(dir, "com/sun/media/sound/JARSoundbankReader.class", stubMethod(
		"com/sun/media/sound/JARSoundbankReader", "getSoundbank",
		"(Ljava/net/URL;)Ljavax/sound/midi/Soundbank;", true, []byte{0x01, 0xb0}))
	write(dir, "com/sun/imageio/plugins/common/I18NImpl.class", stubMethod(
		"com/sun/imageio/plugins/common/I18NImpl", "getString",
		"(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", true, []byte{0x01, 0xb0}))
	write(dir, "netscape/javascript/JSObject.class", stubJS())
	write(dir, "javax/xml/bind/JAXBContext.class", stubMethod(
		"javax/xml/bind/JAXBContext", "newInstance",
		"(Ljava/lang/String;)Ljavax/xml/bind/JAXBContext;", true, []byte{0x01, 0xb0}))
	write(dir, "com/apple/eawt/Application.class", stubMethod(
		"com/apple/eawt/Application", "getApplication",
		"()Lcom/apple/eawt/Application;", true, []byte{0x01, 0xb0}))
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
func u4(n int) []byte { return []byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)} }

type pool struct {
	raw   [][]byte
	utf8s map[string]int
	cls   map[string]int
	nats  map[string]int
	mets  map[string]int
	hands map[string]int
}

func newPool() *pool {
	return &pool{
		utf8s: map[string]int{}, cls: map[string]int{}, nats: map[string]int{},
		mets: map[string]int{}, hands: map[string]int{},
	}
}

func (p *pool) add(tag byte, body []byte) int {
	p.raw = append(p.raw, append([]byte{tag}, body...))
	return len(p.raw)
}

func (p *pool) utf(s string) int {
	if i, ok := p.utf8s[s]; ok {
		return i
	}
	i := p.add(1, append(u2(len(s)), []byte(s)...))
	p.utf8s[s] = i
	return i
}

func (p *pool) class(name string) int {
	if i, ok := p.cls[name]; ok {
		return i
	}
	i := p.add(7, u2(p.utf(name)))
	p.cls[name] = i
	return i
}

func (p *pool) nat(name, desc string) int {
	key := name + " " + desc
	if i, ok := p.nats[key]; ok {
		return i
	}
	i := p.add(12, append(u2(p.utf(name)), u2(p.utf(desc))...))
	p.nats[key] = i
	return i
}

func (p *pool) method(owner, name, desc string) int {
	key := owner + "." + name + desc
	if i, ok := p.mets[key]; ok {
		return i
	}
	i := p.add(10, append(u2(p.class(owner)), u2(p.nat(name, desc))...))
	p.mets[key] = i
	return i
}

func (p *pool) handle(kind byte, member int) int {
	key := string([]byte{kind}) + ":" + itoa(member)
	if i, ok := p.hands[key]; ok {
		return i
	}
	i := p.add(15, append([]byte{kind}, u2(member)...))
	p.hands[key] = i
	return i
}

func (p *pool) dynamic(tag byte, bsm int, name, desc string) int {
	return p.add(tag, append(u2(bsm), u2(p.nat(name, desc))...))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func ldc(idx int) []byte  { return []byte{0x13, byte(idx >> 8), byte(idx)} }
func indy(idx int) []byte { return []byte{0xba, byte(idx >> 8), byte(idx), 0, 0} }
func call(op byte, idx int) []byte {
	return []byte{op, byte(idx >> 8), byte(idx)}
}

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func popRet() []byte { return []byte{0x57, 0xb1} }

func codeAttr(p *pool, code []byte, locals, line int) []byte {
	lineBody := cat(u2(1), u2(0), u2(line))
	attrs := cat(u2(p.utf("LineNumberTable")), u4(len(lineBody)), lineBody)
	return cat(u2(8), u2(locals), u4(len(code)), code, u2(0), u2(1), attrs)
}

type meth struct {
	name, desc string
	flags      int
	locals     int
	line       int
	code       []byte
}

type bsm struct {
	kind byte
	ref  int
	args []int
}

func classFile(name, super string, methods []meth, boots []bsm, p *pool) []byte {
	var body []byte
	body = append(body, u2(len(methods))...)
	codeName := p.utf("Code")
	for _, m := range methods {
		attr := codeAttr(p, m.code, m.locals, m.line)
		body = append(body, u2(m.flags)...)
		body = append(body, u2(p.utf(m.name))...)
		body = append(body, u2(p.utf(m.desc))...)
		body = append(body, u2(1)...)
		body = append(body, u2(codeName)...)
		body = append(body, u4(len(attr))...)
		body = append(body, attr...)
	}
	var classAttrs []byte
	nAttr := 0
	if len(boots) > 0 {
		var bb []byte
		bb = append(bb, u2(len(boots))...)
		for _, b := range boots {
			bb = append(bb, u2(p.handle(b.kind, b.ref))...)
			bb = append(bb, u2(len(b.args))...)
			for _, a := range b.args {
				bb = append(bb, u2(a)...)
			}
		}
		classAttrs = cat(u2(p.utf("BootstrapMethods")), u4(len(bb)), bb)
		nAttr = 1
	}
	this := p.class(name)
	sup := p.class(super)
	var out []byte
	out = append(out, 0xCA, 0xFE, 0xBA, 0xBE)
	out = append(out, u2(0)...)
	out = append(out, u2(65)...)
	out = append(out, u2(len(p.raw)+1)...)
	for _, e := range p.raw {
		out = append(out, e...)
	}
	out = append(out, u2(0x0021)...)
	out = append(out, u2(this)...)
	out = append(out, u2(sup)...)
	out = append(out, u2(0)...)
	out = append(out, u2(0)...)
	out = append(out, body...)
	out = append(out, u2(nAttr)...)
	out = append(out, classAttrs...)
	return out
}

func dyn() []byte {
	p := newPool()
	forName := p.method("java/lang/Class", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
	trim := p.method("org/springframework/util/StringUtils", "trimWhitespace", "(Ljava/lang/String;)Ljava/lang/String;")
	define := p.method("java/lang/invoke/MethodHandles$Lookup", "defineClass", "([B)Ljava/lang/Class;")
	nullC := p.method("java/lang/invoke/ConstantBootstraps", "nullConstant", "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;")
	lam := p.method("java/lang/invoke/LambdaMetafactory", "metafactory", "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;")
	hFor := p.handle(6, forName)
	hTrim := p.handle(6, trim)
	hDef := p.handle(5, define)

	// 0 indy threeDeep; 1,2,3 nested condys; arg of 3 is forName.
	l3 := p.dynamic(17, 3, "L3", "Ljava/lang/Object;")
	l2 := p.dynamic(17, 2, "L2", "Ljava/lang/Object;")
	l1 := p.dynamic(17, 1, "L1", "Ljava/lang/Object;")
	indyThree := p.dynamic(18, 0, "three", "()Ljava/lang/Object;")
	// 4 indy threeDeepBoot; 5 condy; 6 condy whose handle is forName.
	b2 := p.dynamic(17, 6, "B2", "Ljava/lang/Object;")
	b1 := p.dynamic(17, 5, "B1", "Ljava/lang/Object;")
	indyBootNest := p.dynamic(18, 4, "bootNest", "()Ljava/lang/Object;")
	// 7 indy threeDeepSeam; 8 and 9 are nested condys; arg of 9 is trimWhitespace.
	s2 := p.dynamic(17, 9, "S2", "Ljava/lang/Object;")
	s1 := p.dynamic(17, 8, "S1", "Ljava/lang/Object;")
	indySeam := p.dynamic(18, 7, "seam", "()Ljava/lang/Object;")
	// 10 indy cycle; 11 and 12 name each other; 11 also carries forName.
	c1 := p.dynamic(17, 11, "C1", "Ljava/lang/Object;")
	c2 := p.dynamic(17, 12, "C2", "Ljava/lang/Object;")
	indyCycle := p.dynamic(18, 10, "cycle", "()Ljava/lang/Object;")
	// 13 indy whose handle is forName.
	indyBoot := p.dynamic(18, 13, "boot", "()Ljava/lang/Object;")
	// 14 ldc condy whose handle is forName and whose arg is defineClass.
	ldcBoot := p.dynamic(17, 14, "ldcBoot", "Ljava/lang/Object;")
	// 15,16,17 ldc-only three deep, innermost arg is defineClass.
	d3 := p.dynamic(17, 17, "D3", "Ljava/lang/Object;")
	d2 := p.dynamic(17, 16, "D2", "Ljava/lang/Object;")
	d1 := p.dynamic(17, 15, "D1", "Ljava/lang/Object;")

	ldcPop := func(idx int) []byte { return cat(ldc(idx), popRet()) }
	indyPop := func(idx int) []byte { return cat(indy(idx), popRet()) }
	return classFile("rev/r7/Dyn", "java/lang/Object", []meth{
		{"threeDeep", "()V", 0x0009, 0, 1, indyPop(indyThree)},
		{"threeDeepBoot", "()V", 0x0009, 0, 2, indyPop(indyBootNest)},
		{"threeDeepSeam", "()V", 0x0009, 0, 3, indyPop(indySeam)},
		{"threeDeepDefine", "()V", 0x0009, 0, 4, ldcPop(d1)},
		{"cycle", "()V", 0x0009, 0, 5, indyPop(indyCycle)},
		{"cycleLdc", "()V", 0x0009, 0, 6, ldcPop(c1)},
		{"ldcThree", "()V", 0x0009, 0, 7, ldcPop(l1)},
		{"bootIsForName", "()V", 0x0009, 0, 8, indyPop(indyBoot)},
		{"ldcBoot", "()V", 0x0009, 0, 9, ldcPop(ldcBoot)},
	}, []bsm{
		{kind: 6, ref: lam, args: []int{l1}},         // 0
		{kind: 6, ref: nullC, args: []int{l2}},       // 1
		{kind: 6, ref: nullC, args: []int{l3}},       // 2
		{kind: 6, ref: nullC, args: []int{hFor}},     // 3
		{kind: 6, ref: lam, args: []int{b1}},         // 4
		{kind: 6, ref: nullC, args: []int{b2}},       // 5
		{kind: 6, ref: forName, args: nil},           // 6 handle is forName
		{kind: 6, ref: lam, args: []int{s1}},         // 7
		{kind: 6, ref: nullC, args: []int{s2}},       // 8
		{kind: 6, ref: nullC, args: []int{hTrim}},    // 9
		{kind: 6, ref: lam, args: []int{c1}},         // 10
		{kind: 6, ref: nullC, args: []int{c2, hFor}}, // 11
		{kind: 6, ref: nullC, args: []int{c1}},       // 12
		{kind: 6, ref: forName, args: nil},           // 13
		{kind: 6, ref: forName, args: []int{hDef}},   // 14
		{kind: 6, ref: nullC, args: []int{d2}},       // 15
		{kind: 6, ref: nullC, args: []int{d3}},       // 16
		{kind: 6, ref: nullC, args: []int{hDef}},     // 17
	}, p)
}

func bind() []byte {
	p := newPool()
	m := p.method("javax/xml/bind/JAXBContext", "newInstance", "(Ljava/lang/String;)Ljavax/xml/bind/JAXBContext;")
	name := p.add(8, u2(p.utf("javax.xml.bind.JAXBContext")))
	code := cat(ldc(name), call(0xb8, m), []byte{0xb0})
	return classFile("rev/r7/Bind", "java/lang/Object", []meth{
		{"newInstance", "()Ljavax/xml/bind/JAXBContext;", 0x0009, 0, 1, code},
	}, nil, p)
}

func stubMethod(name, method, desc string, static bool, code []byte) []byte {
	p := newPool()
	flags := 0x0001
	locals := 1
	if static {
		flags = 0x0009
		locals = 0
	}
	return classFile(name, "java/lang/Object", []meth{
		{method, desc, flags, locals, 1, code},
	}, nil, p)
}

func stubJS() []byte {
	p := newPool()
	ret := []byte{0x01, 0xb0}
	return classFile("netscape/javascript/JSObject", "java/lang/Object", []meth{
		{"eval", "(Ljava/lang/String;)Ljava/lang/Object;", 0x0001, 2, 1, ret},
		{"call", "(Ljava/lang/String;[Ljava/lang/Object;)Ljava/lang/Object;", 0x0001, 3, 2, ret},
	}, nil, p)
}
