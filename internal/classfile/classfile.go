// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package classfile reads JVM class files (JVMS chapter 4) into a plain
// model: declarations, annotations, and for each method body the
// instructions that refer to other classes and members.
package classfile

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// Access flags used by the readers of this package.
const (
	AccPublic       = 0x0001
	AccPrivate      = 0x0002
	AccProtected    = 0x0004
	AccStatic       = 0x0008
	AccFinal        = 0x0010
	AccInterface    = 0x0200
	AccAbstract     = 0x0400
	AccSynthetic    = 0x1000
	AccAnnotation   = 0x2000
	AccEnum         = 0x4000
	AccModule       = 0x8000
	AccBridge       = 0x0040 // methods
	AccNative       = 0x0100 // methods
	AccSynchronized = 0x0020 // methods
)

// Class is one parsed class file. Names are internal names
// ("java/lang/String").
type Class struct {
	Minor, Major uint16
	Access       uint16
	Name         string
	Super        string // "" for java/lang/Object and module-info
	Interfaces   []string
	Fields       []*Member
	Methods      []*Member
	Signature    string // generic signature, "" if none
	SourceFile   string
	Annotations  []*Annotation // visible then invisible
	// TypeAnnotations are the annotations on uses of types in the
	// class's own declaration (JVMS 4.7.20) and the annotations of its
	// record components. Reflection reads them like any other.
	TypeAnnotations []*Annotation
	InnerClasses    []InnerClass
	NestHost        string
	Record          bool
	Bootstrap       []BootstrapMethod

	cp []cpEntry
}

// Member is a field or a method.
type Member struct {
	Access      uint16
	Name        string
	Descriptor  string
	Signature   string
	Annotations []*Annotation
	// TypeAnnotations are the annotations on uses of types in the
	// member's declaration and, for a method, inside its body.
	TypeAnnotations []*Annotation
	// ParamAnnotations is indexed by declared parameter (methods only).
	ParamAnnotations [][]*Annotation
	// ParamNames are the declared parameter names when the class was
	// compiled with -parameters (Spring Boot builds are); else nil.
	ParamNames        []string
	Exceptions        []string
	ConstantValue     any   // fields: int32, int64, float32, float64 or string
	Code              *Code // nil for abstract and native methods
	AnnotationDefault *ElementValue
}

// InnerClass is one entry of the InnerClasses attribute.
type InnerClass struct {
	Inner, Outer, Name string
	Access             uint16
}

// BootstrapMethod is one entry of the BootstrapMethods attribute.
type BootstrapMethod struct {
	Handle MethodHandle
	Args   []any // Constant values: see Class.constant
}

// MethodHandle is a CONSTANT_MethodHandle.
type MethodHandle struct {
	Kind uint8 // JVMS 4.4.8 reference_kind
	Ref  MemberRef
}

// Virtual reports an invocation whose receiver can select an override.
func (h MethodHandle) Virtual() bool {
	const invokeVirtual, invokeInterface = 5, 9
	return h.Kind == invokeVirtual || h.Kind == invokeInterface
}

// BodyError reports when a method that needs bytecode cannot be read.
// Abstract and native methods have no Code attribute by definition.
func (m *Member) BodyError() error {
	if m.Code == nil {
		if m.Access&(AccAbstract|AccNative) == 0 {
			return fmt.Errorf("missing Code attribute")
		}
		return nil
	}
	if m.Access&(AccAbstract|AccNative) != 0 {
		return fmt.Errorf("unexpected Code attribute for an abstract or native method")
	}
	return m.Code.Err
}

// jdkJavax lists the javax packages that belong to the JDK; every other
// javax package is Java EE and comes from a dependency jar.
var jdkJavax = []string{"accessibility", "annotation/processing", "crypto", "imageio", "lang/model", "management", "naming", "net", "print", "rmi", "script", "security", "smartcardio", "sound", "sql", "swing", "tools", "transaction/xa", "xml"}

// IsPlatformType recognizes the platform packages outside the app archive.
func IsPlatformType(name string) bool {
	for _, p := range []string{"java/", "jdk/", "sun/", "com/sun/", "org/w3c/", "org/xml/", "org/ietf/"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	if rest, ok := strings.CutPrefix(name, "javax/"); ok {
		for _, p := range jdkJavax {
			if strings.HasPrefix(rest, p+"/") {
				return true
			}
		}
	}
	return false
}

// MemberRef names a field or method of another class.
type MemberRef struct {
	Owner, Name, Descriptor string
}

func (r MemberRef) String() string { return r.Owner + "." + r.Name + r.Descriptor }

// ClassConst is a class literal in the constant pool or an annotation.
type ClassConst struct{ Name string }

// MethodType is a CONSTANT_MethodType.
type MethodType struct{ Descriptor string }

// Dynamic is a CONSTANT_Dynamic or the call site of an invokedynamic.
type Dynamic struct {
	Bootstrap  int
	Name       string
	Descriptor string
}

// Annotation is one annotation with its element values.
type Annotation struct {
	Type     string // descriptor, e.g. "Lorg/springframework/stereotype/Service;"
	Visible  bool
	Elements []Element
}

// TypeName returns the internal name of the annotation's type.
func (a *Annotation) TypeName() string {
	if len(a.Type) >= 2 && a.Type[0] == 'L' {
		return a.Type[1 : len(a.Type)-1]
	}
	return a.Type
}

// Element is a named element value of an annotation.
type Element struct {
	Name  string
	Value ElementValue
}

// ElementValue is a value in an annotation (JVMS 4.7.16.1).
type ElementValue struct {
	Tag byte
	// Const holds int32/int64/float32/float64/string/bool for constant tags.
	Const any
	// EnumType and EnumName for tag 'e'.
	EnumType, EnumName string
	// Class descriptor for tag 'c'.
	Class string
	// Nested annotation for tag '@'.
	Annotation *Annotation
	// Array values for tag '['.
	Array []ElementValue
}

type cpEntry struct {
	tag  uint8
	a, b uint16
	val  any // decoded utf8 string, int32, int64, float32, float64
}

const (
	cpUtf8               = 1
	cpInteger            = 3
	cpFloat              = 4
	cpLong               = 5
	cpDouble             = 6
	cpClass              = 7
	cpString             = 8
	cpFieldref           = 9
	cpMethodref          = 10
	cpInterfaceMethodref = 11
	cpNameAndType        = 12
	cpMethodHandle       = 15
	cpMethodType         = 16
	cpDynamic            = 17
	cpInvokeDynamic      = 18
	cpModule             = 19
	cpPackage            = 20
)

type reader struct {
	b   []byte
	pos int
	err error
}

func (r *reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if r.pos+n > len(r.b) {
		r.err = fmt.Errorf("classfile: truncated at offset %d (need %d bytes)", r.pos, n)
		return false
	}
	return true
}

func (r *reader) u1() uint8 {
	if !r.need(1) {
		return 0
	}
	v := r.b[r.pos]
	r.pos++
	return v
}

func (r *reader) u2() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.BigEndian.Uint16(r.b[r.pos:])
	r.pos += 2
	return v
}

func (r *reader) u4() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.BigEndian.Uint32(r.b[r.pos:])
	r.pos += 4
	return v
}

func (r *reader) bytes(n int) []byte {
	if n < 0 || !r.need(n) {
		if r.err == nil {
			r.err = fmt.Errorf("classfile: negative length at offset %d", r.pos)
		}
		return nil
	}
	v := r.b[r.pos : r.pos+n]
	r.pos += n
	return v
}

// Parse reads one class file.
func Parse(data []byte) (*Class, error) {
	return parse(data, nil)
}

func parse(data []byte, visitCode func(*Member, []byte)) (*Class, error) {
	r := &reader{b: data}
	if r.u4() != 0xCAFEBABE {
		return nil, fmt.Errorf("classfile: bad magic")
	}
	c := &Class{}
	c.Minor = r.u2()
	c.Major = r.u2()
	n := int(r.u2())
	c.cp = make([]cpEntry, n)
	for i := 1; i < n; i++ {
		e := cpEntry{tag: r.u1()}
		switch e.tag {
		case cpUtf8:
			l := int(r.u2())
			e.val = decodeMUTF8(r.bytes(l))
		case cpInteger:
			e.val = int32(r.u4())
		case cpFloat:
			e.val = math.Float32frombits(r.u4())
		case cpLong:
			hi := uint64(r.u4())
			lo := uint64(r.u4())
			e.val = int64(hi<<32 | lo)
		case cpDouble:
			hi := uint64(r.u4())
			lo := uint64(r.u4())
			e.val = math.Float64frombits(hi<<32 | lo)
		case cpClass, cpString, cpMethodType, cpModule, cpPackage:
			e.a = r.u2()
		case cpFieldref, cpMethodref, cpInterfaceMethodref, cpNameAndType, cpDynamic, cpInvokeDynamic:
			e.a = r.u2()
			e.b = r.u2()
		case cpMethodHandle:
			e.a = uint16(r.u1())
			e.b = r.u2()
		default:
			return nil, fmt.Errorf("classfile: unknown constant tag %d at index %d", e.tag, i)
		}
		if r.err != nil {
			return nil, r.err
		}
		c.cp[i] = e
		if e.tag == cpLong || e.tag == cpDouble {
			i++
		}
	}
	c.Access = r.u2()
	c.Name = c.className(r.u2())
	c.Super = c.className(r.u2())
	for i, n := 0, int(r.u2()); i < n; i++ {
		c.Interfaces = append(c.Interfaces, c.className(r.u2()))
	}
	for i, n := 0, int(r.u2()); i < n; i++ {
		c.Fields = append(c.Fields, c.member(r, false, nil))
	}
	for i, n := 0, int(r.u2()); i < n; i++ {
		c.Methods = append(c.Methods, c.member(r, true, visitCode))
	}
	for i, n := 0, int(r.u2()); i < n; i++ {
		name := c.utf8(r.u2())
		body := &reader{b: r.bytes(int(r.u4()))}
		switch name {
		case "Signature":
			c.Signature = c.utf8(body.u2())
		case "SourceFile":
			c.SourceFile = c.utf8(body.u2())
		case "RuntimeVisibleAnnotations":
			c.Annotations = append(c.Annotations, c.annotations(body, true)...)
		case "RuntimeInvisibleAnnotations":
			c.Annotations = append(c.Annotations, c.annotations(body, false)...)
		case "RuntimeVisibleTypeAnnotations", "RuntimeInvisibleTypeAnnotations":
			c.TypeAnnotations = append(c.TypeAnnotations, c.typeAnnotations(body, name == "RuntimeVisibleTypeAnnotations")...)
		case "InnerClasses":
			for j, m := 0, int(body.u2()); j < m; j++ {
				ic := InnerClass{Inner: c.className(body.u2()), Outer: c.className(body.u2()), Name: c.utf8(body.u2()), Access: body.u2()}
				c.InnerClasses = append(c.InnerClasses, ic)
			}
		case "NestHost":
			c.NestHost = c.className(body.u2())
		case "Record":
			c.Record = true
			// Each component carries its own attributes; its
			// annotations are kept with the class's type annotations.
			for j, m := 0, int(body.u2()); j < m && body.err == nil; j++ {
				body.u2() // name
				body.u2() // descriptor
				for k, na := 0, int(body.u2()); k < na && body.err == nil; k++ {
					attr := c.utf8(body.u2())
					sub := &reader{b: body.bytes(int(body.u4()))}
					switch attr {
					case "RuntimeVisibleAnnotations", "RuntimeInvisibleAnnotations":
						c.TypeAnnotations = append(c.TypeAnnotations, c.annotations(sub, attr == "RuntimeVisibleAnnotations")...)
					case "RuntimeVisibleTypeAnnotations", "RuntimeInvisibleTypeAnnotations":
						c.TypeAnnotations = append(c.TypeAnnotations, c.typeAnnotations(sub, attr == "RuntimeVisibleTypeAnnotations")...)
					}
					if sub.err != nil && body.err == nil {
						body.err = sub.err
					}
				}
			}
		case "BootstrapMethods":
			for j, m := 0, int(body.u2()); j < m; j++ {
				bm := BootstrapMethod{}
				if h, ok := c.constant(body.u2()).(MethodHandle); ok {
					bm.Handle = h
				}
				for k, na := 0, int(body.u2()); k < na; k++ {
					bm.Args = append(bm.Args, c.constant(body.u2()))
				}
				c.Bootstrap = append(c.Bootstrap, bm)
			}
		}
		if body.err != nil {
			return nil, fmt.Errorf("classfile: %s: attribute %s: %w", c.Name, name, body.err)
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	// The BootstrapMethods attribute follows the methods in a class
	// file, so a method's digest is finished only now.
	for _, m := range c.Methods {
		if m.Code != nil {
			m.Code.digestBootstraps(c)
		}
	}
	return c, nil
}

func (c *Class) member(r *reader, method bool, visitCode func(*Member, []byte)) *Member {
	m := &Member{Access: r.u2(), Name: c.utf8(r.u2()), Descriptor: c.utf8(r.u2())}
	for i, n := 0, int(r.u2()); i < n; i++ {
		name := c.utf8(r.u2())
		body := &reader{b: r.bytes(int(r.u4()))}
		switch name {
		case "Signature":
			m.Signature = c.utf8(body.u2())
		case "RuntimeVisibleAnnotations":
			m.Annotations = append(m.Annotations, c.annotations(body, true)...)
		case "RuntimeInvisibleAnnotations":
			m.Annotations = append(m.Annotations, c.annotations(body, false)...)
		case "RuntimeVisibleTypeAnnotations", "RuntimeInvisibleTypeAnnotations":
			m.TypeAnnotations = append(m.TypeAnnotations, c.typeAnnotations(body, name == "RuntimeVisibleTypeAnnotations")...)
		case "RuntimeVisibleParameterAnnotations", "RuntimeInvisibleParameterAnnotations":
			np := int(body.u1())
			for len(m.ParamAnnotations) < np {
				m.ParamAnnotations = append(m.ParamAnnotations, nil)
			}
			for p := 0; p < np; p++ {
				m.ParamAnnotations[p] = append(m.ParamAnnotations[p], c.annotations(body, name[7] == 'V')...)
			}
		case "MethodParameters":
			for j, k := 0, int(body.u1()); j < k; j++ {
				m.ParamNames = append(m.ParamNames, c.utf8(body.u2()))
				body.u2()
			}
		case "Exceptions":
			for j, k := 0, int(body.u2()); j < k; j++ {
				m.Exceptions = append(m.Exceptions, c.className(body.u2()))
			}
		case "ConstantValue":
			m.ConstantValue = c.constant(body.u2())
		case "AnnotationDefault":
			ev := c.elementValue(body)
			m.AnnotationDefault = &ev
		case "Code":
			if method {
				m.Code = c.code(body, m)
				if visitCode != nil {
					visitCode(m, body.b)
				}
				m.TypeAnnotations = append(m.TypeAnnotations, m.Code.typeAnnotations...)
				m.Code.typeAnnotations = nil
			}
		}
		if body.err != nil && r.err == nil {
			r.err = fmt.Errorf("classfile: %s.%s: attribute %s: %w", c.Name, m.Name, name, body.err)
		}
	}
	return m
}

func (c *Class) utf8(i uint16) string {
	if int(i) >= len(c.cp) || i == 0 {
		return ""
	}
	s, _ := c.cp[i].val.(string)
	return s
}

func (c *Class) className(i uint16) string {
	if int(i) >= len(c.cp) || i == 0 {
		return ""
	}
	return c.utf8(c.cp[i].a)
}

func (c *Class) nameAndType(i uint16) (string, string) {
	if int(i) >= len(c.cp) || i == 0 {
		return "", ""
	}
	return c.utf8(c.cp[i].a), c.utf8(c.cp[i].b)
}

func (c *Class) memberRef(i uint16) MemberRef {
	if int(i) >= len(c.cp) || i == 0 {
		return MemberRef{}
	}
	e := c.cp[i]
	name, desc := c.nameAndType(e.b)
	return MemberRef{Owner: c.className(e.a), Name: name, Descriptor: desc}
}

// constant returns the loadable constant at index i: int32, int64,
// float32, float64, string, ClassConst, MethodHandle, MethodType or
// Dynamic; nil when the entry is of another kind.
func (c *Class) constant(i uint16) any {
	if int(i) >= len(c.cp) || i == 0 {
		return nil
	}
	e := c.cp[i]
	switch e.tag {
	case cpInteger, cpFloat, cpLong, cpDouble:
		return e.val
	case cpString:
		return c.utf8(e.a)
	case cpClass:
		return ClassConst{Name: c.utf8(e.a)}
	case cpMethodHandle:
		return MethodHandle{Kind: uint8(e.a), Ref: c.memberRef(e.b)}
	case cpMethodType:
		return MethodType{Descriptor: c.utf8(e.a)}
	case cpDynamic, cpInvokeDynamic:
		name, desc := c.nameAndType(e.b)
		return Dynamic{Bootstrap: int(e.a), Name: name, Descriptor: desc}
	}
	return nil
}

// ConstantDescriptors returns every descriptor the constant pool
// holds: those of field, method, invokedynamic and dynamic-constant
// references (through their name-and-type entries) and of method-type
// constants, in constant-pool order. A class named only there (the
// type of a dynamic constant, a method type passed to a bootstrap) is
// resolved by the JVM like any other.
func (c *Class) ConstantDescriptors() []string {
	var out []string
	for i := range c.cp {
		switch c.cp[i].tag {
		case cpNameAndType:
			out = append(out, c.utf8(c.cp[i].b))
		case cpMethodType:
			out = append(out, c.utf8(c.cp[i].a))
		}
	}
	return out
}

// ConstantStrings returns every string constant in the pool, whether
// an instruction loads it or a bootstrap method receives it.
func (c *Class) ConstantStrings() []string {
	var out []string
	for i := range c.cp {
		if c.cp[i].tag == cpString {
			out = append(out, c.utf8(c.cp[i].a))
		}
	}
	return out
}

// ConstantClasses returns every class named by a CONSTANT_Class entry,
// in constant-pool order. Array classes appear as descriptors ("[I").
func (c *Class) ConstantClasses() []string {
	var out []string
	for i := range c.cp {
		if c.cp[i].tag == cpClass {
			out = append(out, c.utf8(c.cp[i].a))
		}
	}
	return out
}

func (c *Class) annotations(r *reader, visible bool) []*Annotation {
	n := int(r.u2())
	out := make([]*Annotation, 0, n)
	for i := 0; i < n && r.err == nil; i++ {
		out = append(out, c.annotation(r, visible))
	}
	return out
}

// typeAnnotations reads a Runtime(In)VisibleTypeAnnotations attribute
// (JVMS 4.7.20): each entry says where the annotated type stands and
// then is an ordinary annotation.
func (c *Class) typeAnnotations(r *reader, visible bool) []*Annotation {
	n := int(r.u2())
	out := make([]*Annotation, 0, n)
	for i := 0; i < n && r.err == nil; i++ {
		switch target := r.u1(); {
		case target <= 0x01, target == 0x16:
			r.u1() // type parameter, or formal parameter
		case target == 0x10, target == 0x17, target == 0x42, target >= 0x43 && target <= 0x46:
			r.u2() // supertype, throws, catch, or a bytecode offset
		case target == 0x11, target == 0x12:
			r.u1() // type parameter bound
			r.u1()
		case target >= 0x13 && target <= 0x15:
			// field, return type or receiver: nothing follows
		case target == 0x40, target == 0x41:
			for j, m := 0, int(r.u2()); j < m && r.err == nil; j++ {
				r.u2() // local variable: start, length, index
				r.u2()
				r.u2()
			}
		case target >= 0x47 && target <= 0x4b:
			r.u2() // type argument: offset and index
			r.u1()
		default:
			if r.err == nil {
				r.err = fmt.Errorf("unknown type annotation target %#x", target)
			}
		}
		for j, m := 0, int(r.u1()); j < m && r.err == nil; j++ {
			r.u1() // type path: kind and argument index
			r.u1()
		}
		if r.err == nil {
			out = append(out, c.annotation(r, visible))
		}
	}
	return out
}

func (c *Class) annotation(r *reader, visible bool) *Annotation {
	a := &Annotation{Type: c.utf8(r.u2()), Visible: visible}
	for i, n := 0, int(r.u2()); i < n && r.err == nil; i++ {
		name := c.utf8(r.u2())
		a.Elements = append(a.Elements, Element{Name: name, Value: c.elementValue(r)})
	}
	return a
}

func (c *Class) elementValue(r *reader) ElementValue {
	ev := ElementValue{Tag: r.u1()}
	switch ev.Tag {
	case 'B', 'C', 'I', 'S', 'Z', 'D', 'F', 'J':
		v := c.constant(r.u2())
		if ev.Tag == 'Z' {
			i, _ := v.(int32)
			v = i != 0
		}
		ev.Const = v
	case 's':
		ev.Const = c.utf8(r.u2())
	case 'e':
		ev.EnumType = c.utf8(r.u2())
		ev.EnumName = c.utf8(r.u2())
	case 'c':
		ev.Class = c.utf8(r.u2())
	case '@':
		ev.Annotation = c.annotation(r, true)
	case '[':
		for i, n := 0, int(r.u2()); i < n && r.err == nil; i++ {
			ev.Array = append(ev.Array, c.elementValue(r))
		}
	default:
		if r.err == nil {
			r.err = fmt.Errorf("unknown element value tag %q", ev.Tag)
		}
	}
	return ev
}

// decodeMUTF8 decodes the JVM's modified UTF-8 into a Go string.
// Surrogate pairs encoded as two three-byte sequences are joined.
func decodeMUTF8(b []byte) string {
	ascii := true
	for _, x := range b {
		if x >= 0x80 || x == 0 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(b)
	}
	units := make([]uint16, 0, len(b))
	for i := 0; i < len(b); {
		x := b[i]
		switch {
		case x < 0x80:
			units = append(units, uint16(x))
			i++
		case x&0xE0 == 0xC0 && i+1 < len(b):
			units = append(units, uint16(x&0x1F)<<6|uint16(b[i+1]&0x3F))
			i += 2
		case x&0xF0 == 0xE0 && i+2 < len(b):
			units = append(units, uint16(x&0x0F)<<12|uint16(b[i+1]&0x3F)<<6|uint16(b[i+2]&0x3F))
			i += 3
		default:
			units = append(units, 0xFFFD)
			i++
		}
	}
	out := make([]rune, 0, len(units))
	for i := 0; i < len(units); i++ {
		u := rune(units[i])
		if u >= 0xD800 && u < 0xDC00 && i+1 < len(units) {
			lo := rune(units[i+1])
			if lo >= 0xDC00 && lo < 0xE000 {
				out = append(out, 0x10000+(u-0xD800)<<10+(lo-0xDC00))
				i++
				continue
			}
		}
		out = append(out, u)
	}
	return string(out)
}
