//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// stackemit writes rev.r2.StackCases, a class file javac will not emit.
// The methods are parsed by the sweep; they are not verified or run.
//
//	forNameKeep    ldc "java.lang.Integer"; dup; pop; forName
//	               static, value java.lang.Integer
//	forNameSwap    ldc "decoy"; ldc "java.lang.Integer"; swap; forName
//	               static, value decoy
//	forNameDrop    ldc "java.lang.String"; aconst_null; swap; pop; forName
//	               open (the argument is null)
//	forNameDupX1   ldc "buried"; aconst_null; dup_x1; pop; pop; forName
//	               open (the argument is null)
//	getFieldDrop   String.class, ldc "length", aload name, swap, pop, getField
//	               open
//	findGetterDrop lookup, Holder-as-String.class, ldc "n", aload name, swap, pop, int.class, findGetter
//	               open
//	loadDrop       Marker.class, aload service, swap, pop, ServiceLoader.load
//	               open
//	loadSwap       ldc Marker; ldc Runnable; swap; ServiceLoader.load
//	               static, value rev/r2/Marker
//	bundleDrop     ldc "rev.r2.Messages"; aload name; swap; pop; getBundle
//	               open
//	resourceDrop   String.class, ldc "fixed.txt", aload name, swap, pop, getResource
//	               open
//	methodsDrop    String.class, aload type, swap, pop, getMethods
//	               open
//
// Run: GOWORK=off go run -tags t4review ./docs/reviews/T4-round2/stackemit.go <StackCases.class>
package main

import (
	"os"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: stackemit <StackCases.class>")
	}
	if err := os.WriteFile(os.Args[1], classFile(), 0o644); err != nil {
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
}

func newPool() *pool {
	return &pool{utf8s: map[string]int{}, cls: map[string]int{}, str: map[string]int{}, nats: map[string]int{}, mets: map[string]int{}}
}

func (p *pool) add(tag byte, body []byte) int {
	p.raw = append(p.raw, append([]byte{tag}, body...))
	return len(p.raw)
}

func (p *pool) utf(s string) int {
	if i, ok := p.utf8s[s]; ok {
		return i
	}
	body := append(u2(len(s)), []byte(s)...)
	i := p.add(1, body)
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
	locals     int
	line       int
	code       []byte
}

func classFile() []byte {
	p := newPool()
	forName := p.method("java/lang/Class", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
	getField := p.method("java/lang/Class", "getField", "(Ljava/lang/String;)Ljava/lang/reflect/Field;")
	getMethods := p.method("java/lang/Class", "getMethods", "()[Ljava/lang/reflect/Method;")
	getResource := p.method("java/lang/Class", "getResource", "(Ljava/lang/String;)Ljava/net/URL;")
	lookup := p.method("java/lang/invoke/MethodHandles", "lookup", "()Ljava/lang/invoke/MethodHandles$Lookup;")
	findGetter := p.method("java/lang/invoke/MethodHandles$Lookup", "findGetter", "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/invoke/MethodHandle;")
	load := p.method("java/util/ServiceLoader", "load", "(Ljava/lang/Class;)Ljava/util/ServiceLoader;")
	bundle := p.method("java/util/ResourceBundle", "getBundle", "(Ljava/lang/String;)Ljava/util/ResourceBundle;")
	intStr := p.string("java.lang.Integer")
	decoy := p.string("decoy")
	jstring := p.string("java.lang.String")
	buried := p.string("buried")
	length := p.string("length")
	fieldN := p.string("n")
	fixed := p.string("fixed.txt")
	messages := p.string("rev.r2.Messages")
	clsString := p.class("java/lang/String")
	clsInteger := p.class("java/lang/Integer")
	clsMarker := p.class("rev/r2/Marker")
	clsRunnable := p.class("java/lang/Runnable")

	methods := []meth{
		{"forNameKeep", "()Ljava/lang/Class;", 0, 1, cat(ldc(intStr), []byte{0x59, 0x57}, call(0xb8, forName), []byte{0xb0})},
		{"forNameSwap", "()Ljava/lang/Class;", 0, 2, cat(ldc(decoy), ldc(intStr), []byte{0x5f}, call(0xb8, forName), []byte{0xb0})},
		{"forNameDrop", "()Ljava/lang/Class;", 0, 3, cat(ldc(jstring), []byte{0x01, 0x5f, 0x57}, call(0xb8, forName), []byte{0xb0})},
		{"forNameDupX1", "()Ljava/lang/Class;", 0, 4, cat(ldc(buried), []byte{0x01, 0x5a, 0x57, 0x57}, call(0xb8, forName), []byte{0xb0})},
		{"getFieldDrop", "(Ljava/lang/String;)Ljava/lang/reflect/Field;", 1, 5, cat(ldc(clsString), ldc(length), []byte{0x2a, 0x5f, 0x57}, call(0xb6, getField), []byte{0xb0})},
		{"findGetterDrop", "(Ljava/lang/String;)Ljava/lang/invoke/MethodHandle;", 1, 6, cat(call(0xb8, lookup), ldc(clsString), ldc(fieldN), []byte{0x2a, 0x5f, 0x57}, ldc(clsInteger), call(0xb6, findGetter), []byte{0xb0})},
		{"loadDrop", "(Ljava/lang/Class;)Ljava/util/ServiceLoader;", 1, 7, cat(ldc(clsMarker), []byte{0x2a, 0x5f, 0x57}, call(0xb8, load), []byte{0xb0})},
		{"loadSwap", "()Ljava/util/ServiceLoader;", 0, 8, cat(ldc(clsMarker), ldc(clsRunnable), []byte{0x5f}, call(0xb8, load), []byte{0xb0})},
		{"bundleDrop", "(Ljava/lang/String;)Ljava/util/ResourceBundle;", 1, 9, cat(ldc(messages), []byte{0x2a, 0x5f, 0x57}, call(0xb8, bundle), []byte{0xb0})},
		{"resourceDrop", "(Ljava/lang/String;)Ljava/net/URL;", 1, 10, cat(ldc(clsString), ldc(fixed), []byte{0x2a, 0x5f, 0x57}, call(0xb6, getResource), []byte{0xb0})},
		{"methodsDrop", "(Ljava/lang/Class;)[Ljava/lang/reflect/Method;", 1, 11, cat(ldc(clsString), []byte{0x2a, 0x5f, 0x57}, call(0xb6, getMethods), []byte{0xb0})},
	}

	var body []byte
	body = append(body, u2(len(methods))...)
	codeName := p.utf("Code")
	for _, m := range methods {
		attr := codeAttr(p, m.code, m.locals, m.line)
		body = append(body, u2(0x0009)...)
		body = append(body, u2(p.utf(m.name))...)
		body = append(body, u2(p.utf(m.desc))...)
		body = append(body, u2(1)...)
		body = append(body, u2(codeName)...)
		body = append(body, u4(len(attr))...)
		body = append(body, attr...)
	}

	this := p.class("rev/r2/StackCases")
	super := p.class("java/lang/Object")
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
	out = append(out, u2(super)...)
	out = append(out, u2(0)...) // interfaces
	out = append(out, u2(0)...) // fields
	out = append(out, body...)
	out = append(out, u2(0)...) // class attributes
	return out
}
