//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// emit writes class files javac will not. The sweep parses them; they
// are not verified or run.
//
//	CraftThread.ownedBySub     invokevirtual CraftThread.getContextClassLoader
//	CraftThread.ownedByThread  invokevirtual Thread.getContextClassLoader
//	CraftLoader.ownedBySub     invokevirtual CraftLoader.loadClass
//	CraftLoader.ownedByLoader  invokevirtual ClassLoader.loadClass
//	CraftBuiltin.ownedBySub    invokevirtual CraftBuiltin.loadClass
//	CraftBuiltin.ownedByBuiltin invokevirtual BuiltinClassLoader.loadClass
//	CraftBuiltin.ownedByLoader invokevirtual ClassLoader.loadClass
//	CraftRefs.ldcForName       ldc MethodHandle Class.forName; pop
//	CraftRefs.arrayStringClone invokevirtual [Ljava/lang/String;.clone
//	CraftRefs.arrayIntClone    invokevirtual [I.clone
//	CraftRefs.arrayClassForName invokevirtual [Ljava/lang/Class;.forName
//	CraftRefs.fieldIn          getstatic FileDescriptor.in
//	CraftRefs.charset          invokestatic Charset.forName
//	StubCharset.forName        returns null; no further call
//
// Run: GOWORK=off go run -tags t4review ./docs/reviews/T4-round5/emit.go <dir>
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
	write(dir, "rev/r5/CraftThread.class", craftThread())
	write(dir, "rev/r5/CraftLoader.class", craftLoader())
	write(dir, "rev/r5/CraftBuiltin.class", craftBuiltin())
	write(dir, "rev/r5/CraftRefs.class", craftRefs())
	write(dir, "java/nio/charset/StubMarker.class", stubMarker())
	write(dir, "java/nio/charset/Charset.class", stubCharset())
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
	str   map[string]int
	nats  map[string]int
	mets  map[string]int
	flds  map[string]int
	hands map[string]int
}

func newPool() *pool {
	return &pool{
		utf8s: map[string]int{}, cls: map[string]int{}, str: map[string]int{},
		nats: map[string]int{}, mets: map[string]int{}, flds: map[string]int{},
		hands: map[string]int{},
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

func (p *pool) string(s string) int {
	if i, ok := p.str[s]; ok {
		return i
	}
	i := p.add(8, u2(p.utf(s)))
	p.str[s] = i
	return i
}

func (p *pool) nat(name, desc string) int {
	key := name + desc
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

func (p *pool) field(owner, name, desc string) int {
	key := owner + "." + name + desc
	if i, ok := p.flds[key]; ok {
		return i
	}
	i := p.add(9, append(u2(p.class(owner)), u2(p.nat(name, desc))...))
	p.flds[key] = i
	return i
}

// handle is a CONSTANT_MethodHandle. kind 6 is REF_invokeStatic.
func (p *pool) handle(kind byte, method int) int {
	key := string([]byte{kind}) + ":" + itoa(method)
	if i, ok := p.hands[key]; ok {
		return i
	}
	i := p.add(15, append([]byte{kind}, u2(method)...))
	p.hands[key] = i
	return i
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

func ldc(idx int) []byte { return []byte{0x13, byte(idx >> 8), byte(idx)} }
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

func classFile(name, super string, methods []meth, p *pool) []byte {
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
	out = append(out, u2(0)...)
	return out
}

func craftThread() []byte {
	p := newPool()
	onSub := p.method("rev/r5/CraftThread", "getContextClassLoader", "()Ljava/lang/ClassLoader;")
	onThread := p.method("java/lang/Thread", "getContextClassLoader", "()Ljava/lang/ClassLoader;")
	recv := []byte{0x2a}
	ret := []byte{0xb0}
	return classFile("rev/r5/CraftThread", "java/lang/Thread", []meth{
		{"ownedBySub", "()Ljava/lang/ClassLoader;", 0x0001, 1, 1, cat(recv, call(0xb6, onSub), ret)},
		{"ownedByThread", "()Ljava/lang/ClassLoader;", 0x0001, 1, 2, cat(recv, call(0xb6, onThread), ret)},
	}, p)
}

func craftLoader() []byte {
	p := newPool()
	desc := "(Ljava/lang/String;)Ljava/lang/Class;"
	onSub := p.method("rev/r5/CraftLoader", "loadClass", desc)
	onLoader := p.method("java/lang/ClassLoader", "loadClass", desc)
	name := p.string("rev.r5.Marker")
	code := func(idx int) []byte {
		return cat([]byte{0x2a}, ldc(name), call(0xb6, idx), []byte{0xb0})
	}
	return classFile("rev/r5/CraftLoader", "java/lang/ClassLoader", []meth{
		{"ownedBySub", desc, 0x0001, 1, 1, code(onSub)},
		{"ownedByLoader", desc, 0x0001, 1, 2, code(onLoader)},
	}, p)
}

func craftBuiltin() []byte {
	p := newPool()
	desc := "(Ljava/lang/String;)Ljava/lang/Class;"
	onSub := p.method("rev/r5/CraftBuiltin", "loadClass", desc)
	onBuiltin := p.method("jdk/internal/loader/BuiltinClassLoader", "loadClass", desc)
	onLoader := p.method("java/lang/ClassLoader", "loadClass", desc)
	name := p.string("rev.r5.Marker")
	code := func(idx int) []byte {
		return cat([]byte{0x2a}, ldc(name), call(0xb6, idx), []byte{0xb0})
	}
	return classFile("rev/r5/CraftBuiltin", "jdk/internal/loader/BuiltinClassLoader", []meth{
		{"ownedBySub", desc, 0x0001, 1, 1, code(onSub)},
		{"ownedByBuiltin", desc, 0x0001, 1, 2, code(onBuiltin)},
		{"ownedByLoader", desc, 0x0001, 1, 3, code(onLoader)},
	}, p)
}

func craftRefs() []byte {
	p := newPool()
	forName := p.method("java/lang/Class", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
	handle := p.handle(6, forName)
	stringClone := p.method("[Ljava/lang/String;", "clone", "()Ljava/lang/Object;")
	intClone := p.method("[I", "clone", "()Ljava/lang/Object;")
	arrayForName := p.method("[Ljava/lang/Class;", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
	fd := p.field("java/io/FileDescriptor", "in", "Ljava/io/FileDescriptor;")
	charset := p.method("java/nio/charset/Charset", "forName", "(Ljava/lang/String;)Ljava/nio/charset/Charset;")
	utf8 := p.string("UTF-8")
	marker := p.string("rev.r5.Marker")
	return classFile("rev/r5/CraftRefs", "java/lang/Object", []meth{
		{"ldcForName", "()V", 0x0009, 0, 1, cat(ldc(handle), []byte{0x57, 0xb1})},
		{"arrayStringClone", "([Ljava/lang/String;)Ljava/lang/Object;", 0x0009, 1, 2, cat([]byte{0x2a}, call(0xb6, stringClone), []byte{0xb0})},
		{"arrayIntClone", "([I)Ljava/lang/Object;", 0x0009, 1, 3, cat([]byte{0x2a}, call(0xb6, intClone), []byte{0xb0})},
		{"arrayClassForName", "()Ljava/lang/Class;", 0x0009, 0, 4, cat(ldc(marker), call(0xb6, arrayForName), []byte{0xb0})},
		{"fieldIn", "()Ljava/io/FileDescriptor;", 0x0009, 0, 5, cat(call(0xb2, fd), []byte{0xb0})},
		{"charset", "()Ljava/nio/charset/Charset;", 0x0009, 0, 6, cat(ldc(utf8), call(0xb8, charset), []byte{0xb0})},
	}, p)
}

// stubCharset is a dependency class with the JDK's name and none of
// its body. forName returns null.
func stubCharset() []byte {
	p := newPool()
	return classFile("java/nio/charset/Charset", "java/lang/Object", []meth{
		{"forName", "(Ljava/lang/String;)Ljava/nio/charset/Charset;", 0x0009, 0, 1, []byte{0x01, 0xb0}},
	}, p)
}

// stubMarker keeps the stub jar from being empty of a second entry.
func stubMarker() []byte {
	p := newPool()
	return classFile("java/nio/charset/StubMarker", "java/lang/Object", nil, p)
}
