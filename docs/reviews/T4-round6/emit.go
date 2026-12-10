//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// emit writes class files javac will not. The sweep parses them; they
// are not verified or run.
//
//	CraftSub.staticOnSub     invokestatic CraftSub.getSystemResource
//	CraftStatic.staticFieldOnSub getstatic CraftStatic.in (extends FileDescriptor)
//	Craft.staticOnLoader     invokestatic ClassLoader.getSystemResource
//	Craft.staticDeclared     invokestatic Craft.getSystemResource, and Craft declares it
//	Craft.fieldOnSub         getfield Craft.in
//	Craft.fieldOnFilter      getfield FilterInputStream.in
//	Craft.unsafe             invokestatic jdk/internal/misc/Unsafe.getUnsafe
//	Handles.*                ldc of one MethodHandle, one reference kind each
//	Handles.ldcLoadOnSub     ldc invokevirtual Craft.loadClass
//	Handles.ldcCondy         ldc condy whose bootstrap argument is Class.forName
//	Handles.ldcCondyBoot     ldc condy whose bootstrap handle is Class.forName
//	Handles.indyDirect       invokedynamic, known bootstrap, MethodHandle argument Class.forName
//	Handles.indyNested       invokedynamic, known bootstrap, condy argument wrapping Class.forName
//
// Stubs are dependency classes with a JDK name and a body that calls nothing.
//
// Run: GOWORK=off go run -tags t4review ./docs/reviews/T4-round6/emit.go <dir>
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
	write(dir, "rev/r6/Craft.class", craft())
	write(dir, "rev/r6/CraftSub.class", craftSub())
	write(dir, "rev/r6/CraftField.class", craftField())
	write(dir, "rev/r6/CraftStatic.class", craftStatic())
	write(dir, "rev/r6/Handles.class", handles())
	write(dir, "java/nio/charset/Charset.class", stubMethod("java/nio/charset/Charset", "forName", "(Ljava/lang/String;)Ljava/nio/charset/Charset;", true, []byte{0x01, 0xb0}))
	write(dir, "javax/crypto/Cipher.class", stubMethod("javax/crypto/Cipher", "getInstance", "(Ljava/lang/String;)Ljavax/crypto/Cipher;", true, []byte{0x01, 0xb0}))
	write(dir, "javax/xml/parsers/DocumentBuilderFactory.class", stubFactory())
	write(dir, "org/w3c/dom/bootstrap/DOMImplementationRegistry.class", stubMethod("org/w3c/dom/bootstrap/DOMImplementationRegistry", "newInstance", "()Lorg/w3c/dom/bootstrap/DOMImplementationRegistry;", true, []byte{0x01, 0xb0}))
	write(dir, "org/xml/sax/helpers/XMLReaderFactory.class", stubReaders())
	write(dir, "jdk/jfr/FlightRecorder.class", stubMethod("jdk/jfr/FlightRecorder", "isInitialized", "()Z", true, []byte{0x03, 0xac}))
	write(dir, "com/sun/net/httpserver/HttpServer.class", stubMethod("com/sun/net/httpserver/HttpServer", "create", "()Lcom/sun/net/httpserver/HttpServer;", true, []byte{0x01, 0xb0}))
	write(dir, "javax/naming/InitialContext.class", stubMethod("javax/naming/InitialContext", "<init>", "()V", false, []byte{0x2a, 0xb7, 0x00, 0x01, 0xb1}))
	write(dir, "jdk/internal/misc/Unsafe.class", stubMethod("jdk/internal/misc/Unsafe", "getUnsafe", "()Ljdk/internal/misc/Unsafe;", true, []byte{0x01, 0xb0}))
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
	ims   map[string]int
	hands map[string]int
}

func newPool() *pool {
	return &pool{
		utf8s: map[string]int{}, cls: map[string]int{}, str: map[string]int{}, nats: map[string]int{},
		mets: map[string]int{}, flds: map[string]int{}, ims: map[string]int{},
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
	key := name + " " + desc
	if i, ok := p.nats[key]; ok {
		return i
	}
	i := p.add(12, append(u2(p.utf(name)), u2(p.utf(desc))...))
	p.nats[key] = i
	return i
}

func (p *pool) ref(tag byte, m map[string]int, owner, name, desc string) int {
	key := owner + "." + name + desc
	if i, ok := m[key]; ok {
		return i
	}
	i := p.add(tag, append(u2(p.class(owner)), u2(p.nat(name, desc))...))
	m[key] = i
	return i
}

func (p *pool) method(owner, name, desc string) int {
	return p.ref(10, p.mets, owner, name, desc)
}

func (p *pool) field(owner, name, desc string) int {
	return p.ref(9, p.flds, owner, name, desc)
}

func (p *pool) iface(owner, name, desc string) int {
	return p.ref(11, p.ims, owner, name, desc)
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

func ldc(idx int) []byte { return []byte{0x13, byte(idx >> 8), byte(idx)} }
func call(op byte, idx int) []byte {
	return []byte{op, byte(idx >> 8), byte(idx)}
}
func indy(idx int) []byte {
	return []byte{0xba, byte(idx >> 8), byte(idx), 0, 0}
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

func popRet() []byte { return []byte{0x57, 0xb1} }

func craft() []byte {
	p := newPool()
	res := "(Ljava/lang/String;)Ljava/net/URL;"
	onSub := p.method("rev/r6/Craft", "getSystemResource", res)
	onLoader := p.method("java/lang/ClassLoader", "getSystemResource", res)
	name := p.string("x")
	staticCode := func(idx int) []byte {
		return cat(ldc(name), call(0xb8, idx), []byte{0xb0})
	}
	unsafe := p.method("jdk/internal/misc/Unsafe", "getUnsafe", "()Ljdk/internal/misc/Unsafe;")
	// Craft declares getSystemResource. staticDeclared names Craft as the
	// owner, so the kept declaration wins the member walk.
	return classFile("rev/r6/Craft", "java/lang/ClassLoader", []meth{
		{"staticDeclared", res, 0x0009, 0, 1, staticCode(onSub)},
		{"getSystemResource", res, 0x0009, 0, 2, staticCode(onLoader)},
		{"unsafe", "()Ljdk/internal/misc/Unsafe;", 0x0009, 0, 3, cat(call(0xb8, unsafe), []byte{0xb0})},
		{"staticOnLoader", res, 0x0009, 0, 4, staticCode(onLoader)},
	}, nil, p)
}

func craftSub() []byte {
	p := newPool()
	res := "(Ljava/lang/String;)Ljava/net/URL;"
	onSub := p.method("rev/r6/CraftSub", "getSystemResource", res)
	name := p.string("x")
	return classFile("rev/r6/CraftSub", "java/lang/ClassLoader", []meth{
		{"staticOnSub", res, 0x0009, 0, 1, cat(ldc(name), call(0xb8, onSub), []byte{0xb0})},
	}, nil, p)
}

func craftStatic() []byte {
	p := newPool()
	// FileDescriptor is final, so javac will not extend it. The class file
	// still names the kept type as the owner of the static field.
	fd := p.field("rev/r6/CraftStatic", "in", "Ljava/io/FileDescriptor;")
	return classFile("rev/r6/CraftStatic", "java/io/FileDescriptor", []meth{
		{"staticFieldOnSub", "()Ljava/io/FileDescriptor;", 0x0009, 0, 1, cat(call(0xb2, fd), []byte{0xb0})},
	}, nil, p)
}

func craftField() []byte {
	p := newPool()
	onSub := p.field("rev/r6/CraftField", "in", "Ljava/io/InputStream;")
	onFilter := p.field("java/io/FilterInputStream", "in", "Ljava/io/InputStream;")
	code := func(idx int) []byte {
		return cat([]byte{0x2a}, call(0xb4, idx), []byte{0xb0})
	}
	return classFile("rev/r6/CraftField", "java/io/FilterInputStream", []meth{
		{"fieldOnSub", "()Ljava/io/InputStream;", 0x0001, 1, 1, code(onSub)},
		{"fieldOnFilter", "()Ljava/io/InputStream;", 0x0001, 1, 2, code(onFilter)},
	}, nil, p)
}

func handles() []byte {
	p := newPool()
	getField := p.field("java/io/FilterInputStream", "in", "Ljava/io/InputStream;")
	getStatic := p.field("java/io/FileDescriptor", "in", "Ljava/io/FileDescriptor;")
	putField := p.field("java/io/FilterInputStream", "in", "Ljava/io/InputStream;")
	putStatic := p.field("java/io/FileDescriptor", "in", "Ljava/io/FileDescriptor;")
	invokeVirtual := p.method("java/lang/Thread", "getContextClassLoader", "()Ljava/lang/ClassLoader;")
	invokeStatic := p.method("java/lang/Class", "forName", "(Ljava/lang/String;)Ljava/lang/Class;")
	invokeSpecial := p.method("java/lang/ClassLoader", "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;")
	newSpecial := p.method("java/lang/ProcessBuilder", "<init>", "(Ljava/util/List;)V")
	invokeIface := p.iface("javax/naming/Context", "lookup", "(Ljava/lang/String;)Ljava/lang/Object;")
	loadOnSub := p.method("rev/r6/Handles", "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;")

	hGetField := p.handle(1, getField)
	hGetStatic := p.handle(2, getStatic)
	hPutField := p.handle(3, putField)
	hPutStatic := p.handle(4, putStatic)
	hVirtual := p.handle(5, invokeVirtual)
	hStatic := p.handle(6, invokeStatic)
	hSpecial := p.handle(7, invokeSpecial)
	hNew := p.handle(8, newSpecial)
	hIface := p.handle(9, invokeIface)
	hLoadSub := p.handle(5, loadOnSub)

	bootMeth := p.method("java/lang/invoke/ConstantBootstraps", "nullConstant", "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/Object;")
	lam := p.method("java/lang/invoke/LambdaMetafactory", "metafactory", "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;")
	// bsm 0: condy whose argument is the Class.forName handle.
	// bsm 1: known bootstrap, argument is that condy.
	// bsm 2: known bootstrap, argument is the Class.forName handle itself.
	// bsm 3: condy whose bootstrap handle is Class.forName.
	dyn := p.dynamic(17, 0, "hiddenForName", "Ljava/lang/Object;")
	dynBoot := p.dynamic(17, 3, "bootIsForName", "Ljava/lang/Object;")
	indyNested := p.dynamic(18, 1, "nested", "()Ljava/lang/Object;")
	indyDirect := p.dynamic(18, 2, "direct", "()Ljava/lang/Object;")
	ldcPop := func(idx int) []byte { return cat(ldc(idx), popRet()) }
	indyPop := func(idx int) []byte { return cat(indy(idx), popRet()) }
	return classFile("rev/r6/Handles", "java/lang/ClassLoader", []meth{
		{"getField", "()V", 0x0009, 0, 1, ldcPop(hGetField)},
		{"getStatic", "()V", 0x0009, 0, 2, ldcPop(hGetStatic)},
		{"putField", "()V", 0x0009, 0, 3, ldcPop(hPutField)},
		{"putStatic", "()V", 0x0009, 0, 4, ldcPop(hPutStatic)},
		{"invokeVirtual", "()V", 0x0009, 0, 5, ldcPop(hVirtual)},
		{"invokeStatic", "()V", 0x0009, 0, 6, ldcPop(hStatic)},
		{"invokeSpecial", "()V", 0x0009, 0, 7, ldcPop(hSpecial)},
		{"newInvokeSpecial", "()V", 0x0009, 0, 8, ldcPop(hNew)},
		{"invokeInterface", "()V", 0x0009, 0, 9, ldcPop(hIface)},
		{"ldcLoadOnSub", "()V", 0x0009, 0, 10, ldcPop(hLoadSub)},
		{"ldcCondy", "()V", 0x0009, 0, 11, ldcPop(dyn)},
		{"ldcCondyBoot", "()V", 0x0009, 0, 12, ldcPop(dynBoot)},
		{"indyDirect", "()V", 0x0009, 0, 13, indyPop(indyDirect)},
		{"indyNested", "()V", 0x0009, 0, 14, indyPop(indyNested)},
	}, []bsm{
		{kind: 6, ref: bootMeth, args: []int{hStatic}},
		{kind: 6, ref: lam, args: []int{dyn}},
		{kind: 6, ref: lam, args: []int{hStatic}},
		{kind: 6, ref: invokeStatic, args: nil},
	}, p)
}

// stubMethod is a class of a JDK name. code is the method body.
// The InitialContext constructor's body is fixed up by stubInit.
func stubMethod(name, method, desc string, static bool, code []byte) []byte {
	p := newPool()
	if method == "<init>" {
		obj := p.method("java/lang/Object", "<init>", "()V")
		code = cat([]byte{0x2a}, call(0xb7, obj), []byte{0xb1})
	}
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

func stubFactory() []byte {
	p := newPool()
	return classFile("javax/xml/parsers/DocumentBuilderFactory", "java/lang/Object", []meth{
		{"newInstance", "()Ljavax/xml/parsers/DocumentBuilderFactory;", 0x0009, 0, 1, []byte{0x01, 0xb0}},
		{"newInstance", "(Ljava/lang/String;Ljava/lang/ClassLoader;)Ljavax/xml/parsers/DocumentBuilderFactory;", 0x0009, 2, 2, []byte{0x01, 0xb0}},
	}, nil, p)
}

func stubReaders() []byte {
	p := newPool()
	ret := []byte{0x01, 0xb0}
	return classFile("org/xml/sax/helpers/XMLReaderFactory", "java/lang/Object", []meth{
		{"createXMLReader", "()Lorg/xml/sax/XMLReader;", 0x0009, 0, 1, ret},
		{"createXMLReader", "(Ljava/lang/String;)Lorg/xml/sax/XMLReader;", 0x0009, 1, 2, ret},
	}, nil, p)
}
