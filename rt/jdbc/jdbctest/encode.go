// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbctest

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
)

func str(s string) *string { return &s }

// Void is the recorded form of a body that returned nothing.
func Void() *Value { return &Value{Type: "void"} }

// Encode gives the recorded form of a Go value that stands for a Java
// value, the way the recorder's Enc.java encodes the Java value.
func Encode(v any) Value {
	switch x := v.(type) {
	case nil:
		return Value{Type: "null"}
	case string:
		if x == java.NullString {
			return Value{Type: "null"}
		}
		return Value{Type: "java.lang.String", Value: str(x)}
	case *int32:
		return Value{Type: "java.lang.Integer", Value: str(strconv.Itoa(int(*x)))}
	case int32:
		return Value{Type: "java.lang.Integer", Value: str(strconv.Itoa(int(x)))}
	case *int64:
		return Value{Type: "java.lang.Long", Value: str(strconv.FormatInt(*x, 10))}
	case int64:
		return Value{Type: "java.lang.Long", Value: str(strconv.FormatInt(x, 10))}
	case *int16:
		return Value{Type: "java.lang.Short", Value: str(strconv.Itoa(int(*x)))}
	case *int8:
		return Value{Type: "java.lang.Byte", Value: str(strconv.Itoa(int(*x)))}
	case *bool:
		return Value{Type: "java.lang.Boolean", Value: str(strconv.FormatBool(*x))}
	case bool:
		return Value{Type: "java.lang.Boolean", Value: str(strconv.FormatBool(x))}
	case *uint16:
		return Value{Type: "java.lang.Character", Value: str(java.CharToString(*x))}
	case *float64:
		// Double.doubleToLongBits and Float.floatToIntBits: every NaN
		// is the one canonical NaN.
		bits := math.Float64bits(*x)
		if math.IsNaN(*x) {
			bits = 0x7ff8000000000000
		}
		return Value{Type: "java.lang.Double", Value: str(strconv.FormatUint(bits, 16)), Text: java.DoubleToString(*x)}
	case *float32:
		bits := math.Float32bits(*x)
		if *x != *x {
			bits = 0x7fc00000
		}
		return Value{Type: "java.lang.Float", Value: str(strconv.FormatUint(uint64(bits), 16)), Text: java.FloatToString(*x)}
	case []int8:
		if x == nil {
			return Value{Type: "null"}
		}
		raw := make([]byte, len(x))
		for i, b := range x {
			raw[i] = byte(b)
		}
		return Value{Type: "byte[]", Value: str(hex.EncodeToString(raw))}
	case []int32:
		if x == nil {
			return Value{Type: "null"}
		}
		out := Value{Type: "int[]", Items: []Value{}}
		for _, n := range x {
			out.Items = append(out.Items, Encode(n))
		}
		return out
	case []string:
		if x == nil {
			return Value{Type: "null"}
		}
		out := Value{Type: "java.lang.String[]", Items: []Value{}}
		for _, item := range x {
			out.Items = append(out.Items, Encode(java.SAny(item)))
		}
		return out
	case [][]int32:
		out := Value{Type: "[I[]", Items: []Value{}}
		for _, n := range x {
			out.Items = append(out.Items, Encode(n))
		}
		return out
	case []any:
		if x == nil {
			return Value{Type: "null"}
		}
		out := Value{Type: "java.lang.Object[]", Items: []Value{}}
		for _, e := range x {
			out.Items = append(out.Items, Encode(e))
		}
		return out
	case *java.Optional:
		out := Value{Type: "java.util.Optional", Items: []Value{}}
		if x.IsPresent() {
			out.Items = append(out.Items, Encode(x.Get()))
		}
		return out
	case *jdbc.PGobject:
		return Value{Type: "org.postgresql.util.PGobject", Value: str(x.GetType() + ":" + x.GetValue())}
	case *jdbc.Array:
		return Value{Type: "java.sql.Array", Value: str(x.ToString())}
	case java.Map:
		if isNilInterface(x) {
			return Value{Type: "null"}
		}
		out := Value{Type: "map", Class: x.Class_().GetName(), Entries: [][2]Value{}}
		for _, e := range x.EntrySet().ToArray() {
			entry := e.(java.MapEntry)
			out.Entries = append(out.Entries, [2]Value{Encode(entry.GetKey()), Encode(entry.GetValue())})
		}
		return out
	case java.Collection:
		if isNilInterface(x) {
			return Value{Type: "null"}
		}
		kind := "collection"
		if _, ok := x.(java.List); ok {
			kind = "list"
		} else if java.Is[java.Set](x) {
			kind = "set"
		}
		out := Value{Type: kind, Class: x.Class_().GetName(), Items: []Value{}}
		for _, e := range x.ToArray() {
			out.Items = append(out.Items, Encode(e))
		}
		return out
	}
	return Value{Type: java.GetClass(v).GetName(), Value: str(java.ToString(v))}
}

func isNilInterface(v any) bool {
	return fmt.Sprintf("%v", v) == "<nil>"
}

// EncodeException gives the recorded form of a thrown Java throwable,
// nil when the value is not one.
func EncodeException(thrown any) *Exception {
	t := java.Caught(thrown)
	if t == nil {
		return nil
	}
	return encodeThrowable(t, 0)
}

func encodeThrowable(t java.Throwable, depth int) *Exception {
	e := &Exception{Class: t.Class_().GetName()}
	if m := t.GetMessage(); m != java.NullString {
		e.Message = str(m)
	}
	if sq, ok := t.(jdbc.SQLThrowable); ok {
		if state := sq.As_SQLException().GetSQLState(); state != java.NullString {
			e.SQLState = str(state)
		}
	}
	if b, ok := t.(interface {
		As_BatchUpdateException() *jdbc.BatchUpdateException
	}); ok {
		counts := Encode(b.As_BatchUpdateException().GetUpdateCounts())
		e.UpdateCounts = &counts
	}
	if cause := t.GetCause(); cause != nil && cause != t && depth < 6 {
		e.Cause = encodeThrowable(cause, depth+1)
	}
	return e
}
