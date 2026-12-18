// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "testing"

// Benchmarks for java.net.URI: what a Spring application does with it
// (parse a request or configuration URL, read the components, resolve a
// redirect against it, compare it). They run on any implementation
// behind the same API, so a replacement is measured against the one it
// replaces.

const (
	uriBenchFull   = "https://user:pw@example.com:8443/a/b/../c/./d%20e.html?x=1&y=%7E#frag"
	uriBenchSimple = "http://example.com/index.html"
	uriBenchV6     = "http://[fe80::1:2:3:4%25eth0]:8080/p?q"
	uriBenchOpaque = "mailto:bob.smith@example.com?subject=hello"
	uriBenchNonASC = "http://example.com/café/日本?q=ü#ß"
	uriBenchBad    = "http://exa mple.com/path"
)

func BenchmarkURIParseFull(b *testing.B) {
	for i := 0; i < b.N; i++ {
		NewURI(uriBenchFull)
	}
}

func BenchmarkURIParseSimple(b *testing.B) {
	for i := 0; i < b.N; i++ {
		NewURI(uriBenchSimple)
	}
}

func BenchmarkURIParseIPv6(b *testing.B) {
	for i := 0; i < b.N; i++ {
		NewURI(uriBenchV6)
	}
}

func BenchmarkURIParseOpaque(b *testing.B) {
	for i := 0; i < b.N; i++ {
		NewURI(uriBenchOpaque)
	}
}

func BenchmarkURIParseError(b *testing.B) {
	for i := 0; i < b.N; i++ {
		func() {
			defer func() { _ = recover() }()
			NewURI(uriBenchBad)
		}()
	}
}

func BenchmarkURIGetters(b *testing.B) {
	u := NewURI(uriBenchFull)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = u.GetHost()
		_ = u.GetPort()
		_ = u.GetPath()
		_ = u.GetQuery()
		_ = u.GetFragment()
		_ = u.GetUserInfo()
		_ = u.GetScheme()
		_ = u.GetRawPath()
	}
}

func BenchmarkURIToString(b *testing.B) {
	u := NewURI(uriBenchFull)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = u.ToString()
	}
}

func BenchmarkURIToASCIIString(b *testing.B) {
	u := NewURI(uriBenchNonASC)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = u.ToASCIIString()
	}
}

func BenchmarkURIResolve(b *testing.B) {
	base := NewURI("http://example.com/a/b/c/d?q")
	rel := NewURI("../x/./y?z#f")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		base.Resolve(rel)
	}
}

func BenchmarkURIResolveString(b *testing.B) {
	base := NewURI("http://example.com/a/b/c/d?q")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		base.ResolveString("../x/./y?z#f")
	}
}

func BenchmarkURINormalize(b *testing.B) {
	u := NewURI("http://example.com/a/./b/../c/../../d/e/./f")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		u.Normalize()
	}
}

func BenchmarkURIEqualsHash(b *testing.B) {
	u := NewURI(uriBenchFull)
	v := NewURI("HTTPS://user:pw@EXAMPLE.com:8443/a/b/../c/./d%20e.html?x=1&y=%7e#frag")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !u.Equals(v) || u.HashCode() != v.HashCode() {
			b.Fatal("not equal")
		}
	}
}

func BenchmarkURICompareTo(b *testing.B) {
	u := NewURI(uriBenchFull)
	v := NewURI("https://user:pw@example.com:8443/a/b/../c/./d%20e.html?x=1&y=%7e#g")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = u.CompareTo(v)
	}
}
