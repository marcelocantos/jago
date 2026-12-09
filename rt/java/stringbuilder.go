// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

var (
	stringBuilderClass = jdkClass("java.lang.StringBuilder", KindClass)
	stringJoinerClass  = jdkClass("java.util.StringJoiner", KindClass)
)

// StringBuilder is java.lang.StringBuilder (and StringBuffer): a
// sequence of UTF-16 code units.
type StringBuilder struct {
	u []uint16
}

// NewStringBuilder is `new StringBuilder()` and
// `new StringBuilder(int)`.
func NewStringBuilder() *StringBuilder { return &StringBuilder{} }

// NewStringBuilderCap is `new StringBuilder(int capacity)`.
func NewStringBuilderCap(n int32) *StringBuilder {
	if n < 0 {
		panic(NewNegativeArraySizeException(IntToString(n)))
	}
	return &StringBuilder{u: make([]uint16, 0, n)}
}

// NewStringBuilderString is `new StringBuilder(String)`.
func NewStringBuilderString(s string) *StringBuilder {
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"str\" is null"))
	}
	return &StringBuilder{u: units(s)}
}

// NewStringBuilderSeq is `new StringBuilder(CharSequence)`.
func NewStringBuilderSeq(cs any) *StringBuilder {
	return NewStringBuilderString(CharSequenceToString(nonNullArg(cs)))
}

func (b *StringBuilder) Class_() *Class { return stringBuilderClass }

func (b *StringBuilder) appendText(s string) *StringBuilder {
	if s == NullString {
		s = "null"
	}
	if isASCII(s) {
		for i := 0; i < len(s); i++ {
			b.u = append(b.u, uint16(s[i]))
		}
		return b
	}
	b.u = append(b.u, units(s)...)
	return b
}

func (b *StringBuilder) AppendString(s string) *StringBuilder { return b.appendText(s) }
func (b *StringBuilder) AppendObject(x any) *StringBuilder    { return b.appendText(Str(x)) }
func (b *StringBuilder) AppendChar(c uint16) *StringBuilder {
	b.u = append(b.u, c)
	return b
}
func (b *StringBuilder) AppendInt(v int32) *StringBuilder  { return b.appendText(IntToString(v)) }
func (b *StringBuilder) AppendLong(v int64) *StringBuilder { return b.appendText(LongToString(v)) }
func (b *StringBuilder) AppendBoolean(v bool) *StringBuilder {
	return b.appendText(BooleanToString(v))
}
func (b *StringBuilder) AppendDouble(v float64) *StringBuilder {
	return b.appendText(DoubleToString(v))
}
func (b *StringBuilder) AppendFloat(v float32) *StringBuilder {
	return b.appendText(FloatToString(v))
}
func (b *StringBuilder) AppendChars(c []uint16) *StringBuilder {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	b.u = append(b.u, c...)
	return b
}

// AppendRange is append(CharSequence, int, int).
func (b *StringBuilder) AppendRange(cs any, start, end int32) *StringBuilder {
	s := "null"
	if cs != nil {
		s = CharSequenceToString(cs)
	}
	u := units(s)
	if start < 0 || start > end || int(end) > len(u) {
		panic(NewIndexOutOfBoundsException("start " + IntToString(start) + ", end " + IntToString(end) + ", length " + IntToString(int32(len(u)))))
	}
	b.u = append(b.u, u[start:end]...)
	return b
}

// AppendCodePoint is appendCodePoint.
func (b *StringBuilder) AppendCodePoint(cp int32) *StringBuilder {
	return b.appendText(fromCodePoint(cp))
}

func (b *StringBuilder) ToString() string { return fromUnits(b.u) }
func (b *StringBuilder) Length() int32    { return int32(len(b.u)) }
func (b *StringBuilder) IsEmpty() bool    { return len(b.u) == 0 }

func (b *StringBuilder) CharAt(i int32) uint16 {
	if i < 0 || int(i) >= len(b.u) {
		panic(newStringIndexOutOfBounds("index " + IntToString(i) + ",length " + IntToString(int32(len(b.u)))))
	}
	return b.u[i]
}

func (b *StringBuilder) SetCharAt(i int32, c uint16) {
	if i < 0 || int(i) >= len(b.u) {
		panic(newStringIndexOutOfBounds("index " + IntToString(i) + ",length " + IntToString(int32(len(b.u)))))
	}
	b.u[i] = c
}

func (b *StringBuilder) SetLength(n int32) {
	if n < 0 {
		panic(newStringIndexOutOfBounds("String index out of range: " + IntToString(n)))
	}
	for int(n) > len(b.u) {
		b.u = append(b.u, 0)
	}
	b.u = b.u[:n]
}

func (b *StringBuilder) insertUnits(offset int32, ins []uint16) *StringBuilder {
	if offset < 0 || int(offset) > len(b.u) {
		panic(newStringIndexOutOfBounds("offset " + IntToString(offset) + ", length " + IntToString(int32(len(b.u)))))
	}
	out := make([]uint16, 0, len(b.u)+len(ins))
	out = append(out, b.u[:offset]...)
	out = append(out, ins...)
	out = append(out, b.u[offset:]...)
	b.u = out
	return b
}

func (b *StringBuilder) InsertString(offset int32, s string) *StringBuilder {
	if s == NullString {
		s = "null"
	}
	return b.insertUnits(offset, units(s))
}
func (b *StringBuilder) InsertObject(offset int32, x any) *StringBuilder {
	return b.insertUnits(offset, units(Str(x)))
}
func (b *StringBuilder) InsertChar(offset int32, c uint16) *StringBuilder {
	return b.insertUnits(offset, []uint16{c})
}
func (b *StringBuilder) InsertInt(offset int32, v int32) *StringBuilder {
	return b.insertUnits(offset, units(IntToString(v)))
}
func (b *StringBuilder) InsertLong(offset int32, v int64) *StringBuilder {
	return b.insertUnits(offset, units(LongToString(v)))
}
func (b *StringBuilder) InsertBoolean(offset int32, v bool) *StringBuilder {
	return b.insertUnits(offset, units(BooleanToString(v)))
}
func (b *StringBuilder) InsertDouble(offset int32, v float64) *StringBuilder {
	return b.insertUnits(offset, units(DoubleToString(v)))
}

// Reverse is reverse(): surrogate pairs stay in order.
func (b *StringBuilder) Reverse() *StringBuilder {
	n := len(b.u)
	out := make([]uint16, n)
	for i, c := range b.u {
		out[n-1-i] = c
	}
	for i := 0; i+1 < n; i++ {
		if out[i] >= 0xDC00 && out[i] <= 0xDFFF && out[i+1] >= 0xD800 && out[i+1] <= 0xDBFF {
			out[i], out[i+1] = out[i+1], out[i]
			i++
		}
	}
	b.u = out
	return b
}

func (b *StringBuilder) DeleteCharAt(i int32) *StringBuilder {
	if i < 0 || int(i) >= len(b.u) {
		panic(newStringIndexOutOfBounds("index " + IntToString(i) + ",length " + IntToString(int32(len(b.u)))))
	}
	b.u = append(b.u[:i], b.u[i+1:]...)
	return b
}

func (b *StringBuilder) Delete(start, end int32) *StringBuilder {
	n := int32(len(b.u))
	if end > n {
		end = n
	}
	if start < 0 || start > end {
		panic(newStringIndexOutOfBounds("start " + IntToString(start) + ", end " + IntToString(end) + ", length " + IntToString(n)))
	}
	b.u = append(b.u[:start], b.u[end:]...)
	return b
}

func (b *StringBuilder) Replace(start, end int32, s string) *StringBuilder {
	n := int32(len(b.u))
	if end > n {
		end = n
	}
	if start < 0 || start > n || start > end {
		panic(newStringIndexOutOfBounds("start " + IntToString(start) + ", end " + IntToString(end) + ", length " + IntToString(n)))
	}
	ins := units(argString(s))
	out := make([]uint16, 0, len(b.u)+len(ins))
	out = append(out, b.u[:start]...)
	out = append(out, ins...)
	out = append(out, b.u[end:]...)
	b.u = out
	return b
}

func (b *StringBuilder) Substring(start, end int32) string {
	n := int32(len(b.u))
	if start < 0 || end > n || start > end {
		panic(newStringIndexOutOfBounds("start " + IntToString(start) + ", end " + IntToString(end) + ", length " + IntToString(n)))
	}
	return fromUnits(b.u[start:end])
}

func (b *StringBuilder) SubstringFrom(start int32) string {
	return b.Substring(start, int32(len(b.u)))
}

func (b *StringBuilder) IndexOf(s string) int32 { return StringIndexOf(b.ToString(), s) }
func (b *StringBuilder) IndexOfFrom(s string, from int32) int32 {
	return StringIndexOfFrom(b.ToString(), s, from)
}
func (b *StringBuilder) LastIndexOf(s string) int32 { return StringLastIndexOf(b.ToString(), s) }

func (b *StringBuilder) CompareTo(other any) int32 {
	o, _ := nonNullArg(other).(*StringBuilder)
	return StringCompareTo(b.ToString(), o.ToString())
}

func (b *StringBuilder) Chars() *IntStream { return StringChars(b.ToString()) }

// StringJoiner is java.util.StringJoiner.
type StringJoiner struct {
	sep, prefix, suffix string
	parts               []string
	empty               string
	hasEmpty            bool
}

// NewStringJoiner is `new StringJoiner(delimiter)`.
func NewStringJoiner(sep any) *StringJoiner { return NewStringJoinerWith(sep, "", "") }

// NewStringJoinerWith is `new StringJoiner(delimiter, prefix, suffix)`.
func NewStringJoinerWith(sep, prefix, suffix any) *StringJoiner {
	return &StringJoiner{
		sep:    CharSequenceToString(nonNullArg(sep)),
		prefix: CharSequenceToString(nonNullArg(prefix)),
		suffix: CharSequenceToString(nonNullArg(suffix)),
	}
}

func (j *StringJoiner) Class_() *Class { return stringJoinerClass }

func (j *StringJoiner) Add(cs any) *StringJoiner {
	j.parts = append(j.parts, Str(cs))
	return j
}

func (j *StringJoiner) SetEmptyValue(cs any) *StringJoiner {
	j.empty, j.hasEmpty = CharSequenceToString(nonNullArg(cs)), true
	return j
}

func (j *StringJoiner) Length() int32 { return StringLength(j.ToString()) }

func (j *StringJoiner) ToString() string {
	if len(j.parts) == 0 && j.hasEmpty {
		return j.empty
	}
	s := j.prefix
	for i, p := range j.parts {
		if i > 0 {
			s += j.sep
		}
		s += p
	}
	return canonical(s + j.suffix)
}
