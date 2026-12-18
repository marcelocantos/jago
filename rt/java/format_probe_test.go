// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// TestFormatProbe prints, in the format of scripts/fmtprobe/P.java, what
// this runtime's String.format does with the "format<TAB>arg..." lines of
// the file named by FMTPROBE, so a run can be diffed against the JVM's
// (scripts/fmtprobe/diff.sh). Without FMTPROBE it does nothing.
func TestFormatProbe(t *testing.T) {
	f := os.Getenv("FMTPROBE")
	if f == "" {
		t.Skip("FMTPROBE names a probe file")
	}
	data, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	out := &strings.Builder{}
	esc := func(s string, null bool) string {
		if null {
			return "null"
		}
		var b strings.Builder
		b.WriteByte('"')
		for _, u := range units(s) {
			if u < 0x20 || u > 0x7e {
				fmt.Fprintf(&b, "\\u%04x", u)
			} else {
				b.WriteByte(byte(u))
			}
		}
		b.WriteByte('"')
		return b.String()
	}
	unesc := func(s string) string {
		var u []uint16
		rs := []rune(s)
		for i := 0; i < len(rs); i++ {
			if rs[i] == '\\' && i+1 < len(rs) && rs[i+1] == 'U' && i+5 < len(rs) {
				var v int
				fmt.Sscanf(string(rs[i+2:i+6]), "%x", &v)
				u = append(u, uint16(v))
				i += 5
				continue
			}
			u = append(u, utf16.Encode([]rune{rs[i]})...)
		}
		return fromUnits(u)
	}
	arg := func(a string) any {
		pre := func(p string) bool { return strings.HasPrefix(a, p) }
		switch {
		case a == "N":
			return nil
		case pre("Dx:"):
			v, _ := strconv.ParseUint(a[3:], 16, 64)
			return BoxDouble(math.Float64frombits(v))
		case pre("Fx:"):
			v, _ := strconv.ParseUint(a[3:], 16, 32)
			return BoxFloat(math.Float32frombits(uint32(v)))
		case pre("BD"):
			return NewBigDecimalString(a[2:])
		case pre("BI"):
			return NewBigIntegerString(a[2:])
		case pre("LDT:"):
			return LocalDateTimeParse(a[4:])
		case pre("LD:"):
			return LocalDateParse(a[3:])
		case pre("LT:"):
			return LocalTimeParse(a[3:])
		case pre("ODT:"):
			return OffsetDateTimeParse(a[4:])
		case pre("ZDT:"):
			return ZonedDateTimeParse(a[4:])
		case pre("INS:"):
			return InstantParse(a[4:])
		case pre("s:"):
			return a[2:]
		case pre("Z:"):
			return BoxBool(a[2:] == "true")
		case pre("C:"):
			return BoxChar(units(a[2:])[0])
		case pre("Cn"):
			v, _ := strconv.Atoi(a[2:])
			return BoxChar(uint16(v))
		case pre("O:"):
			n, _ := strconv.Atoi(a[2:])
			return &probeObj{int32(n)}
		}
		v := a[1:]
		switch a[0] {
		case 'I':
			n, _ := strconv.ParseInt(v, 10, 32)
			return BoxInt(int32(n))
		case 'L':
			n, _ := strconv.ParseInt(v, 10, 64)
			return BoxLong(n)
		case 'S':
			n, _ := strconv.ParseInt(v, 10, 16)
			return BoxShort(int16(n))
		case 'B':
			n, _ := strconv.ParseInt(v, 10, 8)
			return BoxByte(int8(n))
		case 'D':
			return BoxDouble(ParseDouble(v))
		case 'F':
			return BoxFloat(ParseFloat(v))
		}
		panic("bad probe argument " + a)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fld := strings.Split(line, "\t")
		fmtS := unesc(fld[0])
		var args []any
		for _, a := range fld[1:] {
			args = append(args, arg(unesc(a)))
		}
		fmt.Fprintf(out, "== %s [%s]\n", esc(fmtS, false), strings.Join(fld[1:], ", "))
		func() {
			defer func() {
				if r := recover(); r != nil {
					if e, ok := r.(Throwable); ok {
						fmt.Fprintf(out, "  !! %s: %s\n", GetClass(e).GetName(), esc(e.GetMessage(), e.GetMessage() == NullString))
					} else {
						fmt.Fprintf(out, "  !! %v\n", r)
					}
				}
			}()
			fmt.Fprintf(out, "  -> %s\n", esc(StringFormat(fmtS, args), false))
		}()
	}
	if o := os.Getenv("FMTPROBE_OUT"); o != "" {
		if err := os.WriteFile(o, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	fmt.Print(out.String())
}

// probeObj is an object whose toString is "Obj"+n and hashCode n.
type probeObj struct{ n int32 }

func (o *probeObj) Class_() *Class   { return jdkClass("java.lang.Object", KindClass) }
func (o *probeObj) ToString() string { return "Obj" + strconv.Itoa(int(o.n)) }
func (o *probeObj) HashCode() int32  { return o.n }
