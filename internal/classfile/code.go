// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package classfile

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

// Code is a method body reduced to what refers outside the method: the
// instructions that name a class, a member, a constant or a call site.
type Code struct {
	Refs     []Ref
	Handlers []string // catch types, in table order; "" is catch-all
	Err      error    // non-nil when the bytecode could not be decoded
	// ReturnAllocation is the type of the new object returned at every
	// reference return, or empty when a return value could not be resolved.
	ReturnAllocation string
	// FirstLine is the lowest source line the body maps to, 0 when the
	// class was compiled without line numbers.
	FirstLine int
	// Branches reports a jump, a switch, a subroutine call or an
	// exception handler: the references are then in code order, not
	// necessarily in execution order.
	Branches bool
	// Digest is a hash of the instructions with every constant-pool
	// operand replaced by what it names, so it changes when the method
	// changes and not when the constant pool is merely renumbered.
	Digest [32]byte

	// A short opcode prefix lets callers recognize compiler idioms
	// without treating an instruction-reference list as the body.
	opcodes [6]byte
	opcount uint8
	// forward tracks straight-line parameter loads, casts, one call and
	// a return, the body shape used by compiler-generated bridges.
	forward bool

	// typeAnnotations holds the body's type annotations until the
	// member takes them over.
	typeAnnotations []*Annotation
}

// MatchesOpcodes requires the entire decoded instruction sequence.
func (c *Code) MatchesOpcodes(ops ...byte) bool {
	return c.Err == nil && int(c.opcount) == len(ops) &&
		len(ops) < len(c.opcodes) && slices.Equal(c.opcodes[:len(ops)], ops)
}

// IsForwardingBody identifies the bytecode shape of a simple bridge.
func (c *Code) IsForwardingBody() bool { return c.Err == nil && c.forward }

// Ref is one referring instruction.
type Ref struct {
	PC   int
	Line int // source line, 0 if unknown
	Op   uint8
	// Member is set for field and method instructions.
	Member MemberRef
	// Class is set for new, anewarray, checkcast, instanceof and
	// multianewarray.
	Class string
	// Const is set for ldc of a string, class, method handle or method
	// type (numeric constants are not recorded).
	Const any
	// Dynamic is set for invokedynamic.
	Dynamic *Dynamic
	// Recv and Args are what is statically known about the receiver and
	// each argument of an invoke: a string, a ClassConst, an int32, Null,
	// or nil when unknown.
	Recv any
	Args []any
	// Values is Args and Recv's richer counterpart for the constants a
	// registration method builds: what Args holds, and also a static
	// field read (StaticField), an array built in place (Array) and the
	// result of a pure collection factory (Collection). Args keeps its
	// narrower meaning for callers that treat a non-nil argument as a
	// constant. Values[i] is nil when argument i is not known.
	Values []any
	// ArgTypes[i] is argument i's class as far as the straight-line
	// run shows it: an allocation's or a string constant's exact class,
	// or the bound a cast, a field or a call declares (Object, which
	// bounds nothing, is not recorded); "" when not known.
	ArgTypes []string
	// ArgLocal[i] is set on if_acmpeq/if_acmpne when operand i was
	// loaded from a local rather than sitting on the stack.
	ArgLocal []bool
	// RecvCall is set on an invoke whose receiver is known to be what an
	// earlier call in the same straight-line run returned (through local
	// variables and casts). It is not a constant, so Args, Values and
	// Recv never report it.
	RecvCall *CallResult
}

// CallResult is the value an invoke returned: the method and what was
// known of its arguments (as Values reports them).
type CallResult struct {
	Op     uint8
	Member MemberRef
	Args   []any
}

// StaticField is the value of a getstatic: the field, not what it holds.
type StaticField struct{ Owner, Name string }

// Array is the elements of an array built in place (anewarray and the
// aastore instructions that fill it), as they were when the call was
// made. An element that is not known is nil.
type Array struct {
	Class string
	Elems []any
}

// Collection is what a pure JDK factory returns for known arguments:
// Kind is "list", "set" or "enumset", Elems the elements in order.
type Collection struct {
	Kind  string
	Elems []any
}

// NewObject identifies the allocation type of an observed new value.
type NewObject struct{ Class string }

// Null is the known value of aconst_null.
type Null struct{}

// Opcodes that appear in Ref.Op.
const (
	OpLdc             = 0x12
	OpGetstatic       = 0xb2
	OpPutstatic       = 0xb3
	OpMonitorenter    = 0xc2
	OpGetfield        = 0xb4
	OpPutfield        = 0xb5
	OpInvokevirtual   = 0xb6
	OpInvokespecial   = 0xb7
	OpInvokestatic    = 0xb8
	OpInvokeinterface = 0xb9
	OpInvokedynamic   = 0xba
	OpNew             = 0xbb
	OpAnewarray       = 0xbd
	OpCheckcast       = 0xc0
	OpInstanceof      = 0xc1
	OpIfacmpeq        = 0xa5
	OpIfacmpne        = 0xa6
	OpMultianewarray  = 0xc5
)

// IsInvoke reports whether the reference is a method call.
func (r *Ref) IsInvoke() bool { return r.Op >= OpInvokevirtual && r.Op <= OpInvokedynamic }

// Instruction adds the instruction stream to the resolved references, for
// callers that must check control flow as well as the referenced symbols.
type Instruction struct {
	Ref
	Target int // absolute target of goto, or -1
}

type ExceptionHandler struct {
	Start, End, Target int
	Type               string
}

// InspectMethod decodes a single method for a structural check. The ordinary
// class-file inventory retains only references to keep its memory bounded.
func InspectMethod(data []byte, name, descriptor string) ([]Instruction, []ExceptionHandler, error) {
	var instructions []Instruction
	var handlers []ExceptionHandler
	var found bool
	var decodeErr error
	_, err := parse(data, func(m *Member, body []byte) {
		if m.Name != name || m.Descriptor != descriptor {
			return
		}
		if found {
			decodeErr = fmt.Errorf("duplicate Code for %s%s", name, descriptor)
			return
		}
		found = true
		if decodeErr = m.Code.Err; decodeErr != nil {
			return
		}
		r := &reader{b: body}
		r.u2() // max_stack
		r.u2() // max_locals
		code := r.bytes(int(r.u4()))
		refs := m.Code.Refs
		decodeErr = walk(code, func(pc int, op uint8, operand []byte, wide bool) {
			i := Instruction{Ref: Ref{PC: pc, Op: op}, Target: -1}
			if len(refs) != 0 && refs[0].PC == pc {
				i.Ref = refs[0]
				refs = refs[1:]
			}
			if op == 0xa7 {
				i.Target = pc + int(int16(binary.BigEndian.Uint16(operand)))
			}
			instructions = append(instructions, i)
		})
		r.u2() // exception_table_length
		for _, typ := range m.Code.Handlers {
			handlers = append(handlers, ExceptionHandler{int(r.u2()), int(r.u2()), int(r.u2()), typ})
			r.u2() // catch_type
		}
		if r.err != nil {
			decodeErr = r.err
		}
	})
	if err != nil {
		return nil, nil, err
	}
	if !found {
		return nil, nil, fmt.Errorf("missing Code for %s%s", name, descriptor)
	}
	return instructions, handlers, decodeErr
}

type sval struct {
	c    any // what Ref.Args reports
	v    any // a richer value: see Ref.Values
	wide bool
	// call is the invoke that produced the value, if any (Ref.RecvCall).
	call *CallResult
	// t is the value's class, if known (Ref.ArgTypes); exact when it
	// is the class itself (an allocation, a string constant), not a
	// bound a declaration gives.
	t     string
	exact bool
	// fromLocal is set when the value was loaded from a local
	// variable. A string constant carried through a store and load
	// is not an ldc sitting on the stack (🎯T47 review B2).
	fromLocal bool
}

// value is what Ref.Values reports for a stack entry.
func (s sval) value() any {
	if a, ok := s.v.(*liveArray); ok {
		if a.escaped {
			return nil
		}
		return Array{Class: a.class, Elems: append([]any{}, a.elems...)}
	}
	if s.c != nil {
		return s.c
	}
	return s.v
}

// liveArray is an array under construction. It stops being known once
// it is handed to a call that may keep it, or filled at an unknown
// index.
type liveArray struct {
	class   string
	elems   []any
	escaped bool
}

type symStack struct{ s []sval }

func (st *symStack) push(v sval) { st.s = append(st.s, v) }

// pop returns an unknown narrow value when the tracked stack is empty:
// knowledge is dropped at every join point, so the true stack may be
// deeper than the tracked one.
func (st *symStack) pop() sval {
	if len(st.s) == 0 {
		return sval{}
	}
	v := st.s[len(st.s)-1]
	st.s = st.s[:len(st.s)-1]
	return v
}

func (st *symStack) popN(n int) {
	for i := 0; i < n; i++ {
		st.pop()
	}
}

func (st *symStack) clear() { st.s = st.s[:0] }

func (c *Class) code(r *reader, m *Member) *Code {
	r.u2() // max_stack
	r.u2() // max_locals
	bc := r.bytes(int(r.u4()))
	out := &Code{}
	targets := map[int]bool{}
	for i, n := 0, int(r.u2()); i < n; i++ {
		r.u2()
		r.u2()
		targets[int(r.u2())] = true
		out.Handlers = append(out.Handlers, c.className(r.u2()))
	}
	type lineEntry struct{ pc, line int }
	var lines []lineEntry
	for i, n := 0, int(r.u2()); i < n; i++ {
		name := c.utf8(r.u2())
		body := &reader{b: r.bytes(int(r.u4()))}
		switch name {
		case "LineNumberTable":
			for j, m := 0, int(body.u2()); j < m; j++ {
				lines = append(lines, lineEntry{int(body.u2()), int(body.u2())})
			}
		case "RuntimeVisibleTypeAnnotations", "RuntimeInvisibleTypeAnnotations":
			// On types used inside the body: a cast, a local variable,
			// a new expression. A malformed attribute here does not
			// stop the instructions from being read.
			if ann := c.typeAnnotations(body, name == "RuntimeVisibleTypeAnnotations"); body.err == nil {
				out.typeAnnotations = append(out.typeAnnotations, ann...)
			}
		}
	}
	if r.err != nil {
		out.Err = r.err
		return out
	}
	if len(bc) == 0 || len(bc) > 65535 {
		out.Err = fmt.Errorf("invalid bytecode length %d", len(bc))
		return out
	}
	for _, l := range lines {
		if out.FirstLine == 0 || l.line < out.FirstLine {
			out.FirstLine = l.line
		}
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].pc < lines[j].pc })
	lineAt := func(pc int) int {
		i := sort.Search(len(lines), func(i int) bool { return lines[i].pc > pc })
		if i == 0 {
			return 0
		}
		return lines[i-1].line
	}

	// Pass 1: branch targets and the small compiler-bridge instruction set.
	out.forward = len(out.Handlers) == 0
	calls, returns := 0, 0
	subroutines := false     // jsr, jsr_w or ret: no local variable is followed
	stored := map[int]bool{} // the local slots any store writes
	if err := walk(bc, func(pc int, op uint8, operand []byte, wide bool) {
		switch {
		case op >= 0x36 && op <= 0x4e:
			// A long or double store spans the next slot too.
			slot, wideValue := 0, op == 0x37 || op == 0x39 || op >= 0x3f && op <= 0x42 || op >= 0x47 && op <= 0x4a
			switch {
			case op > 0x3a:
				slot = int(op-0x3b) % 4
			case len(operand) == 2:
				slot = int(binary.BigEndian.Uint16(operand))
			default:
				slot = int(operand[0])
			}
			stored[slot] = true
			if wideValue {
				stored[slot+1] = true
			}
		}
		switch {
		case op >= 0x15 && op <= 0x2d, op == OpCheckcast:
		case op == OpInvokevirtual || op == OpInvokespecial || op == OpInvokeinterface:
			calls++
		case op >= 0xac && op <= 0xb1:
			returns++
			out.forward = out.forward && pc == len(bc)-1
		default:
			out.forward = false
		}
		if int(out.opcount) < len(out.opcodes) {
			out.opcodes[out.opcount] = op
			out.opcount++
		}
		if op == 0xa8 || op == 0xa9 || op == 0xc9 {
			subroutines = true
		}
		switch {
		case op >= 0x99 && op <= 0xa8, op == 0xc6, op == 0xc7:
			targets[pc+int(int16(binary.BigEndian.Uint16(operand)))] = true
		case op == 0xc8, op == 0xc9:
			targets[pc+int(int32(binary.BigEndian.Uint32(operand)))] = true
		case op == 0xaa, op == 0xab:
			pad := (4 - (pc+1)%4) % 4
			p := operand[pad:]
			targets[pc+int(int32(binary.BigEndian.Uint32(p)))] = true
			if op == 0xaa {
				lo := int32(binary.BigEndian.Uint32(p[4:]))
				hi := int32(binary.BigEndian.Uint32(p[8:]))
				for k := 0; k <= int(hi-lo); k++ {
					targets[pc+int(int32(binary.BigEndian.Uint32(p[12+4*k:])))] = true
				}
			} else {
				n := int(binary.BigEndian.Uint32(p[4:]))
				for k := 0; k < n; k++ {
					targets[pc+int(int32(binary.BigEndian.Uint32(p[8+8*k+4:])))] = true
				}
			}
		}
	}); err != nil {
		out.Err = err
		return out
	}

	out.forward = out.forward && calls == 1 && returns == 1
	out.Branches = len(targets) > 0 || subroutines

	// Pass 2: symbolic stack, references, digest.
	st := &symStack{}
	seenReferenceReturn := false
	u2 := func(b []byte) uint16 { return binary.BigEndian.Uint16(b) }
	h := sha256.New()
	for _, hc := range out.Handlers {
		fmt.Fprintf(h, "catch %s\n", hc)
	}
	// What is known of a local variable's reference (its value as the
	// stack held it). Only the instructions between two branch targets
	// are followed, and any store clears the slots it can overwrite, so
	// the value read is always the one stored. A method with a
	// subroutine (jsr, ret) follows no local variable.
	locals := map[int]sval{}
	// A parameter's declared class is known until its slot is stored
	// to. A slot no instruction stores to keeps that class at a join
	// as well; a slot that is stored to is forgotten at the join.
	params := map[int]sval{}
	if m != nil {
		slot := 0
		if m.Access&AccStatic == 0 {
			locals[0] = sval{t: c.Name}
			if !stored[0] {
				params[0] = locals[0]
			}
			slot = 1
		}
		ps, _ := SplitDescriptor(m.Descriptor)
		for _, p := range ps {
			if t := boundOf(p); t != "" {
				locals[slot] = sval{t: t}
				if !stored[slot] {
					params[slot] = locals[slot]
				}
			}
			slot++
			if p == "J" || p == "D" {
				slot++
			}
		}
	}
	localIndex := func(op uint8, operand []byte) int {
		switch {
		case op >= 0x15 && op <= 0x19 || op >= 0x36 && op <= 0x3a:
			if len(operand) == 2 {
				return int(u2(operand))
			}
			return int(operand[0])
		case op >= 0x1a && op <= 0x2d:
			return int(op-0x1a) % 4
		}
		return int(op-0x3b) % 4
	}
	_ = walk(bc, func(pc int, op uint8, operand []byte, wide bool) {
		if targets[pc] {
			st.clear()
			clear(locals)
			maps.Copy(locals, params)
		}
		if subroutines {
			clear(locals)
		}
		switch {
		case op == 0x12:
			fmt.Fprintf(h, "%02x %#v\n", op, c.constant(uint16(operand[0])))
		case op == 0x13, op == 0x14, op >= 0xb2 && op <= 0xb8, op == 0xbb, op == 0xbd, op == 0xc0, op == 0xc1:
			idx := u2(operand)
			if k := c.constant(idx); k != nil {
				fmt.Fprintf(h, "%02x %#v\n", op, k)
			} else {
				fmt.Fprintf(h, "%02x %s\n", op, c.memberRef(idx))
			}
		case op == 0xb9:
			fmt.Fprintf(h, "%02x %s\n", op, c.memberRef(u2(operand)))
		case op == 0xba:
			// The bootstrap method and its arguments are added by
			// digestBootstraps once the class's table is parsed.
			d, _ := c.constant(u2(operand)).(Dynamic)
			fmt.Fprintf(h, "%02x %s %s\n", op, d.Name, d.Descriptor)
		case op == 0xc5:
			fmt.Fprintf(h, "%02x %s %d\n", op, c.className(u2(operand)), operand[2])
		default:
			h.Write([]byte{op})
			h.Write(operand)
			h.Write([]byte{'\n'})
		}
		ref := Ref{PC: pc, Line: lineAt(pc), Op: op}
		emit := false
		switch {
		case op == 0x00: // nop
		case op == 0x01:
			st.push(sval{c: Null{}})
		case op >= 0x02 && op <= 0x08:
			st.push(sval{c: int32(op) - 3})
		case op == 0x09, op == 0x0a, op == 0x0e, op == 0x0f:
			st.push(sval{wide: true})
		case op >= 0x0b && op <= 0x0d:
			st.push(sval{})
		case op == 0x10:
			st.push(sval{c: int32(int8(operand[0]))})
		case op == 0x11:
			st.push(sval{c: int32(int16(u2(operand)))})
		case op == 0x12, op == 0x13:
			var idx uint16
			if op == 0x12 {
				idx = uint16(operand[0])
			} else {
				idx = u2(operand)
			}
			k := c.constant(idx)
			switch k.(type) {
			case string, ClassConst, MethodHandle, MethodType, Dynamic:
				ref.Op = OpLdc
				ref.Const = k
				emit = true
				v := sval{c: k}
				if _, ok := k.(string); ok {
					v.t, v.exact = "java/lang/String", true
				}
				st.push(v)
			case int32:
				st.push(sval{c: k})
			default:
				st.push(sval{})
			}
		case op == 0x14:
			// ldc2_w loads a long or double; a dynamic constant of
			// either type runs a bootstrap exactly as ldc's does.
			if k, ok := c.constant(u2(operand)).(Dynamic); ok {
				ref.Op = OpLdc
				ref.Const = k
				emit = true
			}
			st.push(sval{wide: true})
		case op == 0x19, op >= 0x2a && op <= 0x2d:
			v := locals[localIndex(op, operand)]
			v.fromLocal = true
			st.push(v)
		case op == 0x3a, op >= 0x4b && op <= 0x4e:
			v := st.pop()
			idx := localIndex(op, operand)
			// locals holds only references, so the slot before (which a
			// long or double might have spanned) holds nothing to forget.
			if v.c != nil || v.v != nil || v.call != nil || v.t != "" {
				locals[idx] = sval{c: v.c, v: v.v, call: v.call, t: v.t, exact: v.exact}
			} else {
				delete(locals, idx)
			}
		case op == 0x15, op == 0x17:
			st.push(sval{})
		case op == 0x16, op == 0x18:
			st.push(sval{wide: true})
		case op >= 0x1a && op <= 0x2d:
			k := (op - 0x1a) / 4 // 0 i, 1 l, 2 f, 3 d, 4 a
			st.push(sval{wide: k == 1 || k == 3})
		case op == 0x32:
			// aaload: the element's class is the array's component.
			st.pop()
			a := st.pop()
			v := sval{}
			if strings.HasPrefix(a.t, "[") {
				v.t = boundOf(a.t[1:])
			}
			st.push(v)
		case op >= 0x2e && op <= 0x35:
			st.popN(2)
			st.push(sval{wide: op == 0x2f || op == 0x31})
		case op >= 0x36 && op <= 0x4e:
			// istore, lstore, fstore, dstore: the slot no longer holds a
			// reference, nor, for a long or double, the next one, which
			// it spans. The slot before keeps its reference: only a wide
			// value there would span this one, and locals holds none.
			idx := localIndex(op, operand)
			delete(locals, idx)
			if op == 0x37 || op == 0x39 || op >= 0x3f && op <= 0x42 || op >= 0x47 && op <= 0x4a {
				delete(locals, idx+1)
			}
			st.pop()
		case op == 0x53: // aastore
			value, index, array := st.pop(), st.pop(), st.pop()
			if a, ok := array.v.(*liveArray); ok {
				i, known := index.c.(int32)
				if !known || i < 0 || int(i) >= len(a.elems) {
					a.escaped = true
				} else {
					a.elems[i] = value.value()
				}
			}
		case op >= 0x4f && op <= 0x56:
			st.popN(3)
		case op == 0x57:
			st.pop()
		case op == 0x58:
			if v := st.pop(); !v.wide {
				st.pop()
			}
		case op == 0x59:
			v := st.pop()
			st.push(v)
			st.push(v)
		case op == 0x5a:
			a, b := st.pop(), st.pop()
			st.push(a)
			st.push(b)
			st.push(a)
		case op == 0x5b:
			a, b := st.pop(), st.pop()
			if b.wide {
				st.push(a)
				st.push(b)
				st.push(a)
			} else {
				d := st.pop()
				st.push(a)
				st.push(d)
				st.push(b)
				st.push(a)
			}
		case op == 0x5c:
			a := st.pop()
			if a.wide {
				st.push(a)
				st.push(a)
			} else {
				b := st.pop()
				st.push(b)
				st.push(a)
				st.push(b)
				st.push(a)
			}
		case op == 0x5d, op == 0x5e:
			// Rare in javac output; give up on what is known here.
			st.clear()
		case op == 0x5f:
			a, b := st.pop(), st.pop()
			st.push(a)
			st.push(b)
		case op >= 0x60 && op <= 0x73:
			st.popN(2)
			st.push(sval{wide: op&1 == 1})
		case op >= 0x74 && op <= 0x77:
			st.pop()
			st.push(sval{wide: op&1 == 1})
		case op >= 0x78 && op <= 0x83:
			st.popN(2)
			st.push(sval{wide: op&1 == 1})
		case op == 0x84: // iinc
		case op >= 0x85 && op <= 0x93:
			st.pop()
			st.push(sval{wide: op == 0x85 || op == 0x87 || op == 0x8a || op == 0x8c || op == 0x8d || op == 0x8f})
		case op >= 0x94 && op <= 0x98:
			st.popN(2)
			st.push(sval{})
		case op >= 0x99 && op <= 0x9e, op == 0xc6, op == 0xc7:
			st.pop()
		case op == 0xa5, op == 0xa6:
			// if_acmpeq / if_acmpne: recorded so a closure can see a
			// reference comparison of two Strings (🎯T47).
			right, left := st.pop(), st.pop()
			ref.Op = op
			ref.Args = []any{left.c, right.c}
			ref.Values = []any{left.value(), right.value()}
			ref.ArgTypes = []string{left.t, right.t}
			ref.ArgLocal = []bool{left.fromLocal, right.fromLocal}
			emit = true
		case op >= 0x9f && op <= 0xa4:
			st.popN(2)
		case op == 0xa7, op == 0xc8:
			st.clear()
		case op == 0xa8, op == 0xc9:
			st.push(sval{})
		case op == 0xa9:
			st.clear()
		case op == 0xaa, op == 0xab:
			st.clear()
		case op == 0xb0: // areturn
			object, _ := st.pop().c.(NewObject)
			if !seenReferenceReturn {
				out.ReturnAllocation = object.Class
			} else if out.ReturnAllocation != object.Class {
				out.ReturnAllocation = ""
			}
			seenReferenceReturn = true
			st.clear()
		case op >= 0xac && op <= 0xb1, op == 0xbf:
			st.clear()
		case op >= 0xb2 && op <= 0xb5:
			ref.Member = c.memberRef(u2(operand))
			emit = true
			w := len(ref.Member.Descriptor) > 0 && (ref.Member.Descriptor[0] == 'J' || ref.Member.Descriptor[0] == 'D')
			switch op {
			case 0xb2:
				st.push(sval{wide: w, v: StaticField{Owner: ref.Member.Owner, Name: ref.Member.Name}, t: boundOf(ref.Member.Descriptor)})
			case 0xb3:
				st.pop()
			case 0xb4:
				st.pop()
				st.push(sval{wide: w, t: boundOf(ref.Member.Descriptor)})
			case 0xb5:
				st.popN(2)
			}
		case op >= 0xb6 && op <= 0xba:
			emit = true
			var desc string
			if op == 0xba {
				d, _ := c.constant(u2(operand)).(Dynamic)
				ref.Dynamic = &d
				desc = d.Descriptor
			} else {
				ref.Member = c.memberRef(u2(operand))
				desc = ref.Member.Descriptor
			}
			params, ret := SplitDescriptor(desc)
			ref.Args = make([]any, len(params))
			ref.Values = make([]any, len(params))
			ref.ArgTypes = make([]string, len(params))
			popped := make([]sval, len(params))
			for i := len(params) - 1; i >= 0; i-- {
				popped[i] = st.pop()
				ref.Args[i] = popped[i].c
				ref.Values[i] = popped[i].value()
				ref.ArgTypes[i] = popped[i].t
			}
			if op != 0xb8 && op != 0xba {
				recv := st.pop()
				ref.Recv = recv.c
				ref.RecvCall = recv.call
			}
			result := sval{wide: ret == "J" || ret == "D", t: boundOf(ret)}
			if op == 0xb8 {
				result.v = pureFactory(ref.Member, popped)
			}
			if op != 0xba && result.v == nil && (strings.HasPrefix(ret, "L") || strings.HasPrefix(ret, "[")) {
				result.call = &CallResult{Op: op, Member: ref.Member, Args: append([]any(nil), ref.Values...)}
			}
			if result.v == nil {
				// Whatever the call is, it may keep an array it was handed.
				for _, a := range popped {
					if live, ok := a.v.(*liveArray); ok {
						live.escaped = true
					}
				}
			}
			if ret != "V" {
				st.push(result)
			}
		case op == 0xbb:
			ref.Class = c.className(u2(operand))
			emit = true
			st.push(sval{c: NewObject{Class: ref.Class}, t: ref.Class, exact: true})
		case op == 0xbc:
			st.pop()
			st.push(sval{})
		case op == 0xbd:
			ref.Class = c.className(u2(operand))
			emit = true
			count := st.pop()
			if n, ok := count.c.(int32); ok && n >= 0 && n <= 64 {
				st.push(sval{v: &liveArray{class: ref.Class, elems: make([]any, n)}, t: arrayOf(ref.Class)})
			} else {
				st.push(sval{t: arrayOf(ref.Class)})
			}
		case op == 0xbe:
			st.pop()
			st.push(sval{})
		case op == 0xc0:
			ref.Class = c.className(u2(operand))
			emit = true
			// The value is unchanged by a cast. Its known class becomes
			// the cast's unless it is exact: javac casts to the type the
			// use needs (an erased generic result to its argument, a
			// declared supertype down), never up, so the cast's class is
			// the narrower bound.
			v := st.pop()
			if !v.exact {
				v.t = ref.Class
			}
			st.push(v)
		case op == 0xc1:
			ref.Class = c.className(u2(operand))
			emit = true
			st.pop()
			st.push(sval{})
		case op == 0xc2:
			// monitorenter: recorded, so a closure can see a
			// synchronized block (a Temporal workflow's may not hold one).
			st.pop()
			emit = true
		case op == 0xc3:
			st.pop()
		case op == 0xc5:
			ref.Class = c.className(u2(operand))
			emit = true
			st.popN(int(operand[2]))
			st.push(sval{})
		}
		if emit {
			out.Refs = append(out.Refs, ref)
		}
	})
	copy(out.Digest[:], h.Sum(nil))
	return out
}

// walk decodes instruction boundaries and calls f for each instruction
// with its operand bytes (for the switches, including padding).
func walk(bc []byte, f func(pc int, op uint8, operand []byte, wide bool)) error {
	for pc := 0; pc < len(bc); {
		op := bc[pc]
		n := 0
		wide := false
		switch {
		case op == 0xc4: // wide
			if pc+1 >= len(bc) {
				return fmt.Errorf("classfile: truncated wide at %d", pc)
			}
			wide = true
			sub := bc[pc+1]
			size := 4
			if sub == 0x84 {
				size = 6
			}
			if pc+size > len(bc) {
				return fmt.Errorf("classfile: truncated wide at %d", pc)
			}
			f(pc, sub, bc[pc+2:pc+size], true)
			pc += size
			continue
		case op == 0xaa:
			pad := (4 - (pc+1)%4) % 4
			base := pc + 1 + pad
			if base+12 > len(bc) {
				return fmt.Errorf("classfile: truncated tableswitch at %d", pc)
			}
			lo := int32(binary.BigEndian.Uint32(bc[base+4:]))
			hi := int32(binary.BigEndian.Uint32(bc[base+8:]))
			if hi < lo {
				return fmt.Errorf("classfile: bad tableswitch at %d", pc)
			}
			n = pad + 12 + 4*int(hi-lo+1)
		case op == 0xab:
			pad := (4 - (pc+1)%4) % 4
			base := pc + 1 + pad
			if base+8 > len(bc) {
				return fmt.Errorf("classfile: truncated lookupswitch at %d", pc)
			}
			np := int(binary.BigEndian.Uint32(bc[base+4:]))
			n = pad + 8 + 8*np
		default:
			n = operandLen[op]
			if n < 0 {
				return fmt.Errorf("classfile: unknown opcode 0x%02x at %d", op, pc)
			}
		}
		if pc+1+n > len(bc) {
			return fmt.Errorf("classfile: truncated instruction 0x%02x at %d", op, pc)
		}
		f(pc, op, bc[pc+1:pc+1+n], wide)
		pc += 1 + n
	}
	return nil
}

// operandLen is the operand byte count per opcode; -1 for opcodes that
// do not exist. Switches and wide are handled by walk.
var operandLen = func() [256]int {
	var t [256]int
	for i := range t {
		t[i] = -1
	}
	for i := 0x00; i <= 0xc9; i++ {
		t[i] = 0
	}
	for _, op := range []int{0x10, 0x12, 0x15, 0x16, 0x17, 0x18, 0x19, 0x36, 0x37, 0x38, 0x39, 0x3a, 0xa9, 0xbc} {
		t[op] = 1
	}
	for _, op := range []int{0x11, 0x13, 0x14, 0x84, 0xb2, 0xb3, 0xb4, 0xb5, 0xb6, 0xb7, 0xb8, 0xbb, 0xbd, 0xc0, 0xc1, 0xc6, 0xc7} {
		t[op] = 2
	}
	for op := 0x99; op <= 0xa8; op++ {
		t[op] = 2
	}
	t[0xc5] = 3
	for _, op := range []int{0xb9, 0xba, 0xc8, 0xc9} {
		t[op] = 4
	}
	return t
}()

// SplitDescriptor splits a method descriptor into parameter descriptors
// and the return descriptor.
func SplitDescriptor(desc string) (params []string, ret string) {
	if len(desc) == 0 || desc[0] != '(' {
		return nil, desc
	}
	i := 1
	for i < len(desc) && desc[i] != ')' {
		start := i
		for i < len(desc) && desc[i] == '[' {
			i++
		}
		if i < len(desc) && desc[i] == 'L' {
			for i < len(desc) && desc[i] != ';' {
				i++
			}
		}
		i++
		if i > len(desc) {
			i = len(desc)
		}
		params = append(params, desc[start:i])
	}
	if i < len(desc) {
		ret = desc[i+1:]
	}
	return params, ret
}

// DescriptorClasses returns the class names (internal form) that a
// field or method descriptor, or a generic signature, mentions.
func DescriptorClasses(desc string) []string {
	var out []string
	for i := 0; i < len(desc); i++ {
		if desc[i] != 'L' {
			continue
		}
		// In a generic signature 'L' may also appear inside identifiers;
		// a class type always follows one of these positions.
		if i > 0 {
			switch desc[i-1] {
			case '(', ')', ';', '[', '<', ':', '+', '-', '*', '^', '>', 'V', 'Z', 'B', 'C', 'S', 'I', 'J', 'F', 'D':
			default:
				continue
			}
		}
		j := i + 1
		for j < len(desc) && desc[j] != ';' && desc[j] != '<' {
			j++
		}
		if j > i+1 && j < len(desc) {
			out = append(out, desc[i+1:j])
		}
		i = j - 1
	}
	return out
}

// digestBootstraps folds into the digest the bootstrap method and
// arguments of every invokedynamic and dynamic constant the code
// uses, following dynamic constants among the arguments to any depth.
// A string concatenation's recipe and constants, a lambda's target
// and a dynamic constant's inputs live there, not in the instruction,
// so without this an edit to them would leave the digest unchanged.
func (code *Code) digestBootstraps(c *Class) {
	h := sha256.New()
	h.Write(code.Digest[:])
	used := false
	var render func(d Dynamic, seen map[int]bool)
	render = func(d Dynamic, seen map[int]bool) {
		if d.Bootstrap < 0 || d.Bootstrap >= len(c.Bootstrap) {
			fmt.Fprintf(h, "bootstrap %d missing\n", d.Bootstrap)
			return
		}
		if seen[d.Bootstrap] {
			fmt.Fprintf(h, "bootstrap %d again\n", d.Bootstrap)
			return
		}
		seen[d.Bootstrap] = true
		bm := c.Bootstrap[d.Bootstrap]
		fmt.Fprintf(h, "bootstrap %#v\n", bm.Handle)
		for _, a := range bm.Args {
			if inner, ok := a.(Dynamic); ok {
				fmt.Fprintf(h, "arg dynamic %s %s\n", inner.Name, inner.Descriptor)
				render(inner, seen)
				continue
			}
			fmt.Fprintf(h, "arg %#v\n", a)
		}
		delete(seen, d.Bootstrap)
	}
	for i := range code.Refs {
		r := &code.Refs[i]
		var d *Dynamic
		switch {
		case r.Dynamic != nil:
			d = r.Dynamic
		default:
			if k, ok := r.Const.(Dynamic); ok {
				d = &k
			}
		}
		if d == nil {
			continue
		}
		used = true
		fmt.Fprintf(h, "at %d %s %s\n", r.PC, d.Name, d.Descriptor)
		render(*d, map[int]bool{})
	}
	if used {
		copy(code.Digest[:], h.Sum(nil))
	}
}

// pureFactory evaluates the JDK factories that build a small collection
// from their arguments and run no application code: the result is known
// when every element is. An element a factory would reject (a null, or
// a duplicate in Set.of) makes the result unknown, since the call then
// throws.
func pureFactory(m MemberRef, args []sval) any {
	vals := make([]any, len(args))
	for i, a := range args {
		vals[i] = a.value()
	}
	params, _ := SplitDescriptor(m.Descriptor)
	// elements spreads a single array argument, or takes the arguments
	// themselves.
	elements := func(from int) ([]any, bool) {
		var out []any
		for i := from; i < len(vals); i++ {
			if strings.HasPrefix(params[i], "[") {
				arr, ok := vals[i].(Array)
				if !ok {
					return nil, false
				}
				out = append(out, arr.Elems...)
			} else {
				out = append(out, vals[i])
			}
		}
		for _, e := range out {
			switch e.(type) {
			case string, int32, Null, StaticField, NewObject, ClassConst:
			default: // unknown, or a nested array or collection
				return nil, false
			}
		}
		return out, true
	}
	collection := func(kind string, from int) any {
		elems, ok := elements(from)
		if !ok {
			return nil
		}
		return Collection{Kind: kind, Elems: elems}
	}
	switch m.Owner + "." + m.Name {
	case "java/util/Arrays.asList":
		return collection("list", 0)
	case "java/util/List.of":
		if c, ok := collection("list", 0).(Collection); ok && !slices.Contains(c.Elems, any(Null{})) {
			return c
		}
	case "java/util/Set.of":
		if c, ok := collection("set", 0).(Collection); ok && !slices.Contains(c.Elems, any(Null{})) {
			seen := map[any]bool{}
			for _, e := range c.Elems {
				if seen[e] {
					return nil
				}
				seen[e] = true
			}
			return c
		}
	case "java/util/Collections.singletonList":
		return collection("list", 0)
	case "java/util/Collections.singleton":
		return collection("set", 0)
	case "java/util/Collections.emptyList":
		return Collection{Kind: "list"}
	case "java/util/Collections.emptySet":
		return Collection{Kind: "set"}
	case "java/util/EnumSet.of":
		if c, ok := collection("enumset", 0).(Collection); ok {
			var unique []any
			for _, e := range c.Elems {
				if _, field := e.(StaticField); !field {
					return nil
				}
				if !slices.Contains(unique, e) {
					unique = append(unique, e)
				}
			}
			return Collection{Kind: "enumset", Elems: unique}
		}
	case "java/util/EnumSet.noneOf":
		return Collection{Kind: "enumset"}
	}
	return nil
}

// arrayOf is the descriptor of an array of class (an internal name, or
// an array's descriptor).
func arrayOf(class string) string {
	if strings.HasPrefix(class, "[") {
		return "[" + class
	}
	return "[L" + class + ";"
}

// boundOf is the class a field or return descriptor declares ("" for
// a primitive or void); an array is its descriptor. Object bounds
// nothing: a generic method's erased result (List.get) is declared
// Object whatever it holds, and javac casts it only where the use
// needs the type, so Object counts as not known.
func boundOf(desc string) string {
	switch {
	case desc == "Ljava/lang/Object;":
		return ""
	case strings.HasPrefix(desc, "L"):
		return strings.TrimSuffix(desc[1:], ";")
	case strings.HasPrefix(desc, "["):
		return desc
	}
	return ""
}
