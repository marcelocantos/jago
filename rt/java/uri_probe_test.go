// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestURIProbe runs probe lines (scripts/uriprobe/U.java is the JVM side)
// against this runtime's java.net.URI and writes what U.java would have
// printed. It does nothing unless URIPROBE names a probe file.
func TestURIProbe(t *testing.T) {
	in := os.Getenv("URIPROBE")
	if in == "" {
		t.Skip("URIPROBE not set")
	}
	data, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		op, s := f[0], uriProbeUnesc(f[1])
		fmt.Fprintf(&out, "== %s %s", op, uriProbeEsc(s))
		if len(f) > 2 {
			fmt.Fprintf(&out, " %s", uriProbeEsc(uriProbeUnesc(f[2])))
		}
		out.WriteString("\n")
		var u *URI
		if x := try(func() { u = NewURI(s) }); x != nil {
			if se, ok := x.Self().(*URISyntaxException); ok {
				fmt.Fprintf(&out, "  !! URISyntaxException reason=%s index=%d input=%s message=%s\n",
					uriProbeEsc(se.GetReason()), se.GetIndex(), uriProbeEsc(se.GetInput()), uriProbeEsc(se.GetMessage()))
			} else {
				fmt.Fprintf(&out, "  !! %s: %s\n", GetClass(x.Self()).GetName(), uriProbeEsc(x.GetMessage()))
			}
			continue
		}
		run := func(what string, f func() any) {
			var v any
			if x := try(func() { v = f() }); x != nil {
				fmt.Fprintf(&out, "  %s !! %s: %s\n", what, GetClass(x.Self()).GetName(), uriProbeEsc(x.GetMessage()))
				return
			}
			if str, ok := v.(string); ok {
				v = uriProbeEsc(str)
			}
			fmt.Fprintf(&out, "  %s %v\n", what, v)
		}
		switch op {
		case "p":
			fmt.Fprintf(&out, "  %s\n", uriProbeDescribe(u))
			run("ascii", func() any { return u.ToASCIIString() })
			run("hash", func() any { return u.HashCode() })
		case "n":
			run("normalize", func() any { return uriProbeDescribe(u.Normalize()) })
		case "r":
			run("resolve", func() any { return uriProbeDescribe(u.ResolveString(uriProbeUnesc(f[2]))) })
		case "c", "rr":
			var w *URI
			if x := try(func() { w = NewURI(uriProbeUnesc(f[2])) }); x != nil {
				if se, ok := x.Self().(*URISyntaxException); ok {
					fmt.Fprintf(&out, "  !! URISyntaxException reason=%s index=%d input=%s message=%s\n",
						uriProbeEsc(se.GetReason()), se.GetIndex(), uriProbeEsc(se.GetInput()), uriProbeEsc(se.GetMessage()))
				}
				continue
			}
			if op == "c" {
				run("compare", func() any {
					return uriProbeRaw(fmt.Sprintf("%v %v %d %d %d %d", u.Equals(w), w.Equals(u), u.CompareTo(w), w.CompareTo(u), u.HashCode(), w.HashCode()))
				})
			} else {
				run("resolve", func() any { return uriProbeDescribe(u.Resolve(w)) })
			}
		}
	}
	if err := os.WriteFile(os.Getenv("URIPROBE_OUT"), []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func uriProbeUnesc(s string) string {
	var u []uint16
	for _, c := range units(s) {
		u = append(u, c)
	}
	var out []uint16
	for i := 0; i < len(u); i++ {
		if u[i] == '\\' && i+5 < len(u)+0 && u[i+1] == 'U' {
			v, _ := strconv.ParseUint(fromUnits(u[i+2:i+6]), 16, 16)
			out = append(out, uint16(v))
			i += 5
			continue
		}
		out = append(out, u[i])
	}
	return fromUnits(out)
}

func uriProbeEsc(s string) string {
	if s == NullString {
		return "null"
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range units(s) {
		if c < 0x20 || c > 0x7e {
			fmt.Fprintf(&b, "\\u%04x", c)
		} else {
			b.WriteByte(byte(c))
		}
	}
	b.WriteByte('"')
	return b.String()
}

func uriProbeDescribe(u *URI) string {
	e := uriProbeEsc
	return "scheme=" + e(u.GetScheme()) + " ssp=" + e(u.GetRawSchemeSpecificPart()) + "/" + e(u.GetSchemeSpecificPart()) +
		" auth=" + e(u.GetRawAuthority()) + "/" + e(u.GetAuthority()) + " user=" + e(u.GetRawUserInfo()) + "/" + e(u.GetUserInfo()) +
		" host=" + e(u.GetHost()) + " port=" + strconv.Itoa(int(u.GetPort())) + " path=" + e(u.GetRawPath()) + "/" + e(u.GetPath()) +
		" query=" + e(u.GetRawQuery()) + "/" + e(u.GetQuery()) + " frag=" + e(u.GetRawFragment()) + "/" + e(u.GetFragment()) +
		" abs=" + strconv.FormatBool(u.IsAbsolute()) + " opaque=" + strconv.FormatBool(u.IsOpaque()) + " str=" + e(u.ToString())
}

// uriProbeRaw is printed as it is, where a string would be quoted.
type uriProbeRaw string
