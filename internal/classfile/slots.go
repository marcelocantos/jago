// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package classfile

import "encoding/binary"

// proveSlots reports what a straight-line method does with each entry
// parameter. The caller has already rejected joins and handlers. A nil
// result means the body mentions a wide value, an invokedynamic, or an
// instruction the proof does not follow: the parameters then stay uses.
// Origins are not written into Ref.Recv or Ref.Args.
func (c *Class) proveSlots(bc []byte, access uint16, desc string) map[int]SlotEffect {
	params, _ := SplitDescriptor(desc)
	static := access&AccStatic != 0
	locals := []int{}
	slot := 0
	if !static {
		locals = append(locals, 0) // this
		slot = 1
	}
	effects := map[int]SlotEffect{}
	for _, p := range params {
		if p == "J" || p == "D" {
			return nil
		}
		for len(locals) <= slot {
			locals = append(locals, -1)
		}
		locals[slot] = slot
		effects[slot] = SlotEffect{}
		slot++
	}
	var st []int
	push := func(v int) { st = append(st, v) }
	pop := func() (int, bool) {
		if len(st) == 0 {
			return -1, false
		}
		v := st[len(st)-1]
		st = st[:len(st)-1]
		return v, true
	}
	popN := func(n int) ([]int, bool) {
		out := make([]int, n)
		for i := n - 1; i >= 0; i-- {
			v, ok := pop()
			if !ok {
				return nil, false
			}
			out[i] = v
		}
		return out, true
	}
	setLocal := func(s, v int) bool {
		if s < 0 {
			return false
		}
		for len(locals) <= s {
			locals = append(locals, -1)
		}
		locals[s] = v
		return true
	}
	getLocal := func(s int) (int, bool) {
		if s < 0 || s >= len(locals) {
			return -1, false
		}
		return locals[s], true
	}
	escape := func(s int) {
		if e, ok := effects[s]; ok {
			e.Escapes = true
			effects[s] = e
		}
	}
	store := func(s int, ref MemberRef) {
		e, ok := effects[s]
		if !ok {
			return
		}
		for _, have := range e.Stores {
			if have == ref {
				return
			}
		}
		e.Stores = append(e.Stores, ref)
		effects[s] = e
	}
	index := func(op uint8, operand []byte) (int, bool) {
		switch {
		case op >= 0x1a && op <= 0x2d:
			return int((op - 0x1a) % 4), true
		case op >= 0x3b && op <= 0x4e:
			return int((op - 0x3b) % 4), true
		case (op >= 0x15 && op <= 0x19) || (op >= 0x36 && op <= 0x3a):
			if len(operand) >= 2 {
				return int(binary.BigEndian.Uint16(operand)), true
			}
			if len(operand) == 1 {
				return int(operand[0]), true
			}
		}
		return 0, false
	}
	bad := false
	err := walk(bc, func(pc int, op uint8, operand []byte, wide bool) {
		if bad {
			return
		}
		if wide {
			bad = true
			return
		}
		u2op := func() (uint16, bool) {
			if len(operand) < 2 {
				return 0, false
			}
			return binary.BigEndian.Uint16(operand), true
		}
		loadRef := func() {
			s, ok := index(op, operand)
			if !ok {
				bad = true
				return
			}
			v, ok := getLocal(s)
			if !ok {
				bad = true
				return
			}
			push(v)
		}
		storeRef := func() {
			s, ok := index(op, operand)
			v, ok2 := pop()
			if !ok || !ok2 || !setLocal(s, v) {
				bad = true
			}
		}
		storePrim := func() {
			s, ok := index(op, operand)
			if _, ok2 := pop(); !ok || !ok2 || !setLocal(s, -1) {
				bad = true
			}
		}
		pushUnknown := func() { push(-1) }
		switch {
		case op == 0x00: // nop
		case op == 0x01, (op >= 0x02 && op <= 0x08), (op >= 0x0b && op <= 0x0d), op == 0x10, op == 0x11, op == 0x12, op == 0x13:
			pushUnknown()
		case op == 0x09 || op == 0x0a || op == 0x0e || op == 0x0f || op == 0x14 || op == 0x16 || op == 0x18:
			bad = true
		case op == 0x15 || op == 0x17 || (op >= 0x1a && op <= 0x1d) || (op >= 0x22 && op <= 0x25):
			if _, ok := index(op, operand); !ok {
				bad = true
				return
			}
			pushUnknown()
		case (op >= 0x1e && op <= 0x21) || (op >= 0x26 && op <= 0x29):
			bad = true
		case op == 0x19 || (op >= 0x2a && op <= 0x2d):
			loadRef()
		case op >= 0x2e && op <= 0x35:
			if op == 0x2f || op == 0x31 {
				bad = true
				return
			}
			vs, ok := popN(2)
			if !ok {
				bad = true
				return
			}
			if vs[0] >= 0 {
				escape(vs[0]) // the array
			}
			pushUnknown()
		case op == 0x36 || op == 0x38 || (op >= 0x3b && op <= 0x3e) || (op >= 0x43 && op <= 0x46):
			storePrim()
		case op == 0x37 || op == 0x39 || (op >= 0x3f && op <= 0x42) || (op >= 0x47 && op <= 0x4a):
			bad = true
		case op == 0x3a || (op >= 0x4b && op <= 0x4e):
			storeRef()
		case op >= 0x4f && op <= 0x56:
			if op == 0x50 || op == 0x52 {
				bad = true
				return
			}
			vs, ok := popN(3)
			if !ok {
				bad = true
				return
			}
			if vs[0] >= 0 {
				escape(vs[0])
			}
			if vs[2] >= 0 {
				escape(vs[2])
			}
		case op == 0x57:
			if _, ok := pop(); !ok {
				bad = true
			}
		case op == 0x58:
			if _, ok := popN(2); !ok {
				bad = true
			}
		case op == 0x59:
			v, ok := pop()
			if !ok {
				bad = true
				return
			}
			push(v)
			push(v)
		case op == 0x5a:
			a, ok1 := pop()
			b, ok2 := pop()
			if !ok1 || !ok2 {
				bad = true
				return
			}
			push(a)
			push(b)
			push(a)
		case op >= 0x5b && op <= 0x5e:
			bad = true
		case op == 0x5f:
			a, ok1 := pop()
			b, ok2 := pop()
			if !ok1 || !ok2 {
				bad = true
				return
			}
			push(a)
			push(b)
		case op >= 0x60 && op <= 0x83:
			// int/float forms are 0 and 2 mod 4; long/double are 1 and 3.
			// 0x74–0x77 are unary negation; the rest of this span pops two.
			if op%4 == 1 || op%4 == 3 {
				bad = true
				return
			}
			n := 2
			if op >= 0x74 && op <= 0x77 {
				n = 1
			}
			if _, ok := popN(n); !ok {
				bad = true
				return
			}
			pushUnknown()
		case op == 0x84:
		case op >= 0x85 && op <= 0x93:
			// A conversion to or from a wide value changes the stack width.
			bad = true
		case op >= 0x94 && op <= 0x98:
			bad = true // comparisons of wide or float values; none is needed for a store
		case op >= 0x99 && op <= 0xaa, op == 0xc6, op == 0xc7, op == 0xc8, op == 0xc9:
			bad = true
		case op == 0xac || op == 0xae:
			if _, ok := pop(); !ok {
				bad = true
			}
		case op == 0xad || op == 0xaf:
			bad = true
		case op == 0xb0:
			v, ok := pop()
			if !ok {
				bad = true
				return
			}
			if v >= 0 {
				escape(v)
			}
		case op == 0xb1:
		case op >= 0xb2 && op <= 0xb5:
			idx, ok := u2op()
			if !ok {
				bad = true
				return
			}
			ref := c.memberRef(idx)
			wide := len(ref.Descriptor) > 0 && (ref.Descriptor[0] == 'J' || ref.Descriptor[0] == 'D')
			if wide {
				bad = true
				return
			}
			switch op {
			case 0xb2: // getstatic
				pushUnknown()
			case 0xb3: // putstatic
				v, ok := pop()
				if !ok {
					bad = true
					return
				}
				if v >= 0 {
					store(v, ref)
				}
			case 0xb4: // getfield
				obj, ok := pop()
				if !ok {
					bad = true
					return
				}
				if obj >= 0 {
					escape(obj)
				}
				pushUnknown()
			case 0xb5: // putfield
				val, ok1 := pop()
				obj, ok2 := pop()
				if !ok1 || !ok2 {
					bad = true
					return
				}
				if !static && obj == 0 {
					if val >= 0 {
						store(val, ref)
					}
					return
				}
				if val >= 0 {
					escape(val)
				}
				if obj >= 0 {
					escape(obj)
				}
			}
		case op >= 0xb6 && op <= 0xb9:
			idx, ok := u2op()
			if !ok {
				bad = true
				return
			}
			ref := c.memberRef(idx)
			ps, ret := SplitDescriptor(ref.Descriptor)
			for _, p := range ps {
				if p == "J" || p == "D" {
					bad = true
					return
				}
			}
			if ret == "J" || ret == "D" {
				bad = true
				return
			}
			args, ok := popN(len(ps))
			if !ok {
				bad = true
				return
			}
			if op != 0xb8 {
				recv, ok := pop()
				if !ok {
					bad = true
					return
				}
				initThis := op == 0xb7 && ref.Name == "<init>" && !static && recv == 0
				if !initThis && recv >= 0 {
					escape(recv)
				}
			}
			for _, a := range args {
				if a >= 0 {
					escape(a)
				}
			}
			if ret != "V" {
				pushUnknown()
			}
		case op == 0xba:
			bad = true
		case op == 0xbb:
			pushUnknown()
		case op == 0xbc || op == 0xbd || op == 0xbe:
			v, ok := pop()
			if !ok {
				bad = true
				return
			}
			if op == 0xbe && v >= 0 {
				escape(v)
			}
			pushUnknown()
		case op == 0xbf || op == 0xc2 || op == 0xc3:
			v, ok := pop()
			if !ok {
				bad = true
				return
			}
			if v >= 0 {
				escape(v)
			}
		case op == 0xc0:
		case op == 0xc1:
			v, ok := pop()
			if !ok {
				bad = true
				return
			}
			if v >= 0 {
				escape(v)
			}
			pushUnknown()
		case op == 0xc5:
			if len(operand) < 3 {
				bad = true
				return
			}
			if _, ok := popN(int(operand[2])); !ok {
				bad = true
				return
			}
			pushUnknown()
		default:
			bad = true
		}
	})
	if err != nil || bad {
		return nil
	}
	return effects
}
