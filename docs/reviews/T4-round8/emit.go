//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// emit writes rev.r8.Wide. The sweep parses it; it is not run.
//
//	wideBoot   ldc2_w of a long dynamic constant whose bootstrap is Class.forName
//	wideArg    ldc2_w of a long dynamic constant whose argument is Class.forName
//	narrow     ldc_w of the same bootstrap as wideBoot, descriptor Object
//
// Run: GOWORK=off go run -tags t4review ./docs/reviews/T4-round8/emit.go <dir>
package main

import (
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: emit <dir>")
	}
	write(os.Args[1], "rev/r8/Wide.class", wide())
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

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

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

func wide() []byte {
	p := newPool()
	forName := p.method("java/lang/Class", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
	define := p.method("java/lang/invoke/MethodHandles$Lookup", "defineClass", "([B)Ljava/lang/Class;")
	nullC := p.method("java/lang/invoke/ConstantBootstraps", "nullConstant", "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;")
	hFor := p.handle(6, forName)
	hDef := p.handle(5, define)
	// 0: bootstrap is forName, argument is defineClass. Descriptor J forces ldc2_w.
	boot := p.dynamic(17, 0, "wideBoot", "J")
	// 1: bootstrap is nullConstant, argument is forName.
	arg := p.dynamic(17, 1, "wideArg", "J")
	// Same bootstrap as 0, loaded with ldc_w. The control.
	narrow := p.dynamic(17, 0, "narrow", "Ljava/lang/Object;")
	// pop2; return
	wideCode := func(idx int) []byte {
		return []byte{0x14, byte(idx >> 8), byte(idx), 0x58, 0xb1}
	}
	narrowCode := []byte{0x13, byte(narrow >> 8), byte(narrow), 0x57, 0xb1}
	return classFile("rev/r8/Wide", "java/lang/Object", []meth{
		{"wideBoot", "()V", 0x0009, 0, 1, wideCode(boot)},
		{"wideArg", "()V", 0x0009, 0, 2, wideCode(arg)},
		{"narrow", "()V", 0x0009, 0, 3, narrowCode},
	}, []bsm{
		{kind: 6, ref: forName, args: []int{hDef}},
		{kind: 6, ref: nullC, args: []int{hFor}},
	}, p)
}
