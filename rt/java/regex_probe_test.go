// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

// TestRegexProbe prints, in the format of scripts/regexprobe/P.java, what
// this runtime's engine does with the "flags<TAB>regex<TAB>input" lines of
// the file named by RXPROBE, so a run can be diffed against the JVM's
// (scripts/regexprobe/diff.sh). It is how an observed JVM behaviour is
// reproduced and fitted. Without RXPROBE it does nothing.
func TestRegexProbe(t *testing.T) {
	f := os.Getenv("RXPROBE")
	if f == "" {
		t.Skip("RXPROBE names a probe file")
	}
	data, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	out := &strings.Builder{}
	esc := func(s string) string {
		if s == NullString {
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
	groups := func(m *Matcher) string {
		var b strings.Builder
		fmt.Fprintf(&b, "%d-%d %s", m.Start(), m.End(), esc(m.Group()))
		for g := int32(1); g <= m.GroupCount(); g++ {
			fmt.Fprintf(&b, " | %d:%d-%d %s", g, m.StartN(g), m.EndN(g), esc(m.GroupN(g)))
		}
		return b.String()
	}
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fld := strings.Split(line, "\t")
		var fl int32
		fmt.Sscan(fld[0], &fl)
		re, in := unesc(fld[1]), ""
		if len(fld) > 2 {
			in = unesc(fld[2])
		}
		fmt.Fprintf(out, "== %s flags=%d on %s\n", esc(re), fl, esc(in))
		func() {
			defer func() {
				if r := recover(); r != nil {
					if e, ok := r.(*PatternSyntaxException); ok {
						fmt.Fprintf(out, "  !! %s index=%d\n", esc(e.GetDescription()), e.GetIndex())
					} else {
						fmt.Fprintf(out, "  !! %v\n", r)
					}
				}
			}()
			p := PatternCompileFlags(re, fl)
			m := p.Matcher(in)
			ok := m.Matches()
			s := ""
			if ok {
				s = " " + groups(m)
			}
			req := "-"
			if ok {
				req = fmt.Sprint(m.RequireEnd())
			}
			fmt.Fprintf(out, "  matches %v%s hitEnd=%v requireEnd=%s\n", ok, s, m.HitEnd(), req)
			m = p.Matcher(in)
			ok = m.LookingAt()
			s = ""
			req = "-"
			if ok {
				s = " " + groups(m)
				req = fmt.Sprint(m.RequireEnd())
			}
			fmt.Fprintf(out, "  lookingAt %v%s hitEnd=%v requireEnd=%s\n", ok, s, m.HitEnd(), req)
			m = p.Matcher(in)
			var b strings.Builder
			for n := 0; m.Find() && n < 40; n++ {
				b.WriteString("{" + groups(m) + "}")
				if m.HitEnd() {
					b.WriteByte('h')
				}
				if m.RequireEnd() {
					b.WriteByte('r')
				}
			}
			fmt.Fprintf(out, "  find %s hitEnd=%v\n", b.String(), m.HitEnd())
		}()
	}
	if o := os.Getenv("RXPROBE_OUT"); o != "" {
		if err := os.WriteFile(o, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	fmt.Print(out.String())
}
