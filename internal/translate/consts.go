// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/rt/java"
)

// cval is the value of a Java constant expression (JLS 15.29). The
// translator folds constant expressions itself: Go's constant
// arithmetic is arbitrary-precision and rejects what Java wraps
// (Integer.MAX_VALUE + 1, (byte) 200).
type cval struct {
	k byte // primitive tag, or 's' for String
	i int64
	d float64
	s string
}

func (v cval) isInt() bool { return isIntKind(v.k) }

func (v cval) asDouble() float64 {
	if isFloatKind(v.k) {
		return v.d
	}
	return float64(v.i)
}

// wrap narrows an integer value to kind k.
func wrap(i int64, k byte) int64 {
	switch k {
	case 'B':
		return int64(int8(i))
	case 'S':
		return int64(int16(i))
	case 'C':
		return int64(uint16(i))
	case 'I':
		return int64(int32(i))
	}
	return i
}

// convert is a primitive conversion of a constant.
func (v cval) convert(k byte) cval {
	switch {
	case v.k == k || v.k == 's' || v.k == 'Z':
		return v
	case isIntKind(k):
		if isFloatKind(v.k) {
			if k == 'J' {
				return cval{k: k, i: java.D2L(v.d)}
			}
			return cval{k: k, i: wrap(int64(java.D2I(v.d)), k)}
		}
		return cval{k: k, i: wrap(v.i, k)}
	case k == 'F':
		if v.k == 'D' {
			return cval{k: k, d: float64(float32(v.d))}
		}
		if v.k == 'F' {
			return v
		}
		return cval{k: k, d: float64(float32(v.i))}
	case k == 'D':
		if isFloatKind(v.k) {
			return cval{k: k, d: v.d}
		}
		return cval{k: k, d: float64(v.i)}
	}
	return v
}

// text is the string form used in a constant concatenation.
func (v cval) text() string {
	switch v.k {
	case 's':
		return v.s
	case 'Z':
		if v.i != 0 {
			return "true"
		}
		return "false"
	case 'C':
		return java.CharToString(uint16(v.i))
	case 'F':
		return java.FloatToString(float32(v.d))
	case 'D':
		return java.DoubleToString(v.d)
	}
	return strconv.FormatInt(v.i, 10)
}

// goLit is the Go expression for the constant.
func (v cval) goLit() string {
	switch v.k {
	case 's':
		return lit(v.s)
	case 'Z':
		if v.i != 0 {
			return "true"
		}
		return "false"
	case 'F', 'D':
		return floatLit(v.d, v.k)
	}
	return intLit(v.i, v.k)
}

func (v cval) jtype() *jtype {
	if v.k == 's' {
		return tString
	}
	return prim(v.k)
}

func boolVal(b bool) cval {
	if b {
		return cval{k: 'Z', i: 1}
	}
	return cval{k: 'Z'}
}

// symConst decodes a symbol's constant value with the type t.
func symConst(raw json.RawMessage, t *jtype) (cval, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return cval{}, false
	}
	switch {
	case s == "true":
		return boolVal(true), true
	case s == "false":
		return boolVal(false), true
	case s[0] == '"':
		var str string
		if json.Unmarshal(raw, &str) != nil {
			return cval{}, false
		}
		return cval{k: 's', s: str}, true
	case s[0] == '{':
		l, err := frontend.DecodeLiteral(raw)
		if err != nil {
			return cval{}, false
		}
		switch l.Type {
		case "Long":
			return cval{k: 'J', i: l.Int}, true
		case "Character":
			return cval{k: 'C', i: l.Int}, true
		case "Float":
			return cval{k: 'F', d: l.Float}, true
		case "Double":
			return cval{k: 'D', d: l.Float}, true
		}
		return cval{}, false
	}
	i, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return cval{}, false
	}
	k := byte('I')
	if t != nil && isIntKind(t.k) {
		k = t.k
	}
	return cval{k: k, i: wrap(i, k)}, true
}

// constOf evaluates n as a constant expression.
// constQualified reports whether a name that resolves to a constant
// variable is a constant expression: a simple name, or a qualified name
// whose qualifier is a type.
func constQualified(n *frontend.Node) bool {
	if n.Kind != "MEMBER_SELECT" {
		return true
	}
	q := n.Child("expression")
	return q != nil && isTypeSym(q.Sym)
}

func (f *fn) constOf(n *frontend.Node) (cval, bool) {
	if n == nil {
		return cval{}, false
	}
	switch n.Kind {
	case "INT_LITERAL":
		v, _ := n.Props["value"].(float64)
		return cval{k: 'I', i: int64(int32(int64(v)))}, true
	case "LONG_LITERAL":
		if l, ok := n.Props["value"].(*frontend.Literal); ok {
			return cval{k: 'J', i: l.Int}, true
		}
	case "CHAR_LITERAL":
		if l, ok := n.Props["value"].(*frontend.Literal); ok {
			return cval{k: 'C', i: l.Int}, true
		}
	case "FLOAT_LITERAL":
		if l, ok := n.Props["value"].(*frontend.Literal); ok {
			return cval{k: 'F', d: l.Float}, true
		}
	case "DOUBLE_LITERAL":
		if l, ok := n.Props["value"].(*frontend.Literal); ok {
			return cval{k: 'D', d: l.Float}, true
		}
	case "BOOLEAN_LITERAL":
		b, _ := n.Props["value"].(bool)
		return boolVal(b), true
	case "STRING_LITERAL":
		s, _ := n.Props["value"].(string)
		return cval{k: 's', s: s}, true
	case "PARENTHESIZED":
		return f.constOf(n.Child("expression"))
	case "IDENTIFIER", "MEMBER_SELECT":
		// JLS 15.29: a constant variable is a constant expression by its
		// simple name or as TypeName.Identifier; through any other
		// qualifier (`q().K`) the qualifier is evaluated first.
		if n.Sym != nil && len(n.Sym.Const) > 0 && constQualified(n) {
			return symConst(n.Sym.Const, parseType(n.Type))
		}
	case "TYPE_CAST":
		v, ok := f.constOf(n.Child("expression"))
		if !ok {
			return cval{}, false
		}
		t := parseType(n.Type)
		switch {
		case t.isPrim() && v.k != 's' && (t.k == 'Z') == (v.k == 'Z'):
			return v.convert(t.k), true
		case t.isString() && v.k == 's':
			return v, true
		}
	case "UNARY_MINUS", "UNARY_PLUS", "BITWISE_COMPLEMENT", "LOGICAL_COMPLEMENT":
		v, ok := f.constOf(n.Child("expression"))
		if !ok || v.k == 's' {
			return cval{}, false
		}
		if n.Kind == "LOGICAL_COMPLEMENT" {
			if v.k != 'Z' {
				return cval{}, false
			}
			return boolVal(v.i == 0), true
		}
		if v.k == 'Z' {
			return cval{}, false
		}
		v = v.convert(unaryPromote(v.k))
		switch n.Kind {
		case "UNARY_MINUS":
			if isFloatKind(v.k) {
				v.d = -v.d
			} else {
				v.i = wrap(-v.i, v.k)
			}
		case "BITWISE_COMPLEMENT":
			if !v.isInt() {
				return cval{}, false
			}
			v.i = wrap(^v.i, v.k)
		}
		return v, true
	case "CONDITIONAL_EXPRESSION":
		c, ok := f.constOf(n.Child("condition"))
		if !ok || c.k != 'Z' {
			return cval{}, false
		}
		a, ok1 := f.constOf(n.Child("trueExpression"))
		b, ok2 := f.constOf(n.Child("falseExpression"))
		if !ok1 || !ok2 {
			return cval{}, false
		}
		t := parseType(n.Type)
		pick := b
		if c.i != 0 {
			pick = a
		}
		if t.isPrim() && pick.k != 's' {
			return pick.convert(t.k), true
		}
		if t.isString() && pick.k == 's' {
			return pick, true
		}
		return cval{}, false
	}
	if op, ok := binaryOps[n.Kind]; ok {
		a, ok1 := f.constOf(n.Child("leftOperand"))
		if !ok1 {
			return cval{}, false
		}
		b, ok2 := f.constOf(n.Child("rightOperand"))
		if !ok2 {
			return cval{}, false
		}
		return constBinary(op, a, b)
	}
	return cval{}, false
}

var binaryOps = map[string]string{
	"PLUS": "+", "MINUS": "-", "MULTIPLY": "*", "DIVIDE": "/", "REMAINDER": "%",
	"LEFT_SHIFT": "<<", "RIGHT_SHIFT": ">>", "UNSIGNED_RIGHT_SHIFT": ">>>",
	"LESS_THAN": "<", "GREATER_THAN": ">", "LESS_THAN_EQUAL": "<=", "GREATER_THAN_EQUAL": ">=",
	"EQUAL_TO": "==", "NOT_EQUAL_TO": "!=", "AND": "&", "XOR": "^", "OR": "|",
	"CONDITIONAL_AND": "&&", "CONDITIONAL_OR": "||",
}

func constBinary(op string, a, b cval) (cval, bool) {
	if a.k == 's' || b.k == 's' {
		switch op {
		case "+":
			return cval{k: 's', s: a.text() + b.text()}, true
		case "==":
			if a.k == 's' && b.k == 's' {
				return boolVal(a.s == b.s), true
			}
		case "!=":
			if a.k == 's' && b.k == 's' {
				return boolVal(a.s != b.s), true
			}
		}
		return cval{}, false
	}
	if a.k == 'Z' || b.k == 'Z' {
		if a.k != b.k {
			return cval{}, false
		}
		x, y := a.i != 0, b.i != 0
		switch op {
		case "&&", "&":
			return boolVal(x && y), true
		case "||", "|":
			return boolVal(x || y), true
		case "^", "!=":
			return boolVal(x != y), true
		case "==":
			return boolVal(x == y), true
		}
		return cval{}, false
	}
	switch op {
	case "<<", ">>", ">>>":
		if !a.isInt() || !b.isInt() {
			return cval{}, false
		}
		k := unaryPromote(a.k)
		v := a.convert(k).i
		bits := uint(32)
		if k == 'J' {
			bits = 64
		}
		n := uint(b.i) & (bits - 1)
		switch op {
		case "<<":
			v <<= n
		case ">>":
			v >>= n
		default:
			if k == 'J' {
				v = int64(uint64(v) >> n)
			} else {
				v = int64(uint32(v) >> n)
			}
		}
		return cval{k: k, i: wrap(v, k)}, true
	}
	k := binaryPromote(a.k, b.k)
	a, b = a.convert(k), b.convert(k)
	if isFloatKind(k) {
		x, y := a.d, b.d
		var r float64
		switch op {
		case "+":
			r = x + y
		case "-":
			r = x - y
		case "*":
			r = x * y
		case "/":
			r = x / y
		case "%":
			r = math.Mod(x, y)
		case "<":
			return boolVal(x < y), true
		case ">":
			return boolVal(x > y), true
		case "<=":
			return boolVal(x <= y), true
		case ">=":
			return boolVal(x >= y), true
		case "==":
			return boolVal(x == y), true
		case "!=":
			return boolVal(x != y), true
		default:
			return cval{}, false
		}
		if k == 'F' {
			// Float arithmetic rounds to binary32 after each operation.
			x32, y32 := float32(x), float32(y)
			switch op {
			case "+":
				r = float64(x32 + y32)
			case "-":
				r = float64(x32 - y32)
			case "*":
				r = float64(x32 * y32)
			case "/":
				r = float64(x32 / y32)
			case "%":
				r = float64(float32(math.Mod(float64(x32), float64(y32))))
			}
		}
		return cval{k: k, d: r}, true
	}
	x, y := a.i, b.i
	var r int64
	switch op {
	case "+":
		r = x + y
	case "-":
		r = x - y
	case "*":
		r = x * y
	case "/":
		if y == 0 {
			return cval{}, false
		}
		if k == 'I' {
			r = int64(int32(x) / int32(y))
			if int32(x) == math.MinInt32 && y == -1 {
				r = math.MinInt32
			}
		} else if x == math.MinInt64 && y == -1 {
			r = x
		} else {
			r = x / y
		}
	case "%":
		if y == 0 {
			return cval{}, false
		}
		if y == -1 {
			r = 0
		} else {
			r = x % y
		}
	case "&":
		r = x & y
	case "|":
		r = x | y
	case "^":
		r = x ^ y
	case "<":
		return boolVal(x < y), true
	case ">":
		return boolVal(x > y), true
	case "<=":
		return boolVal(x <= y), true
	case ">=":
		return boolVal(x >= y), true
	case "==":
		return boolVal(x == y), true
	case "!=":
		return boolVal(x != y), true
	default:
		return cval{}, false
	}
	return cval{k: k, i: wrap(r, k)}, true
}
