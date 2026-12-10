// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "sort"

// Hangul syllables decompose and compose algorithmically (Unicode 3.12).
const (
	hangulSBase  = 0xAC00
	hangulLBase  = 0x1100
	hangulVBase  = 0x1161
	hangulTBase  = 0x11A7
	hangulLCount = 19
	hangulVCount = 21
	hangulTCount = 28
	hangulNCount = hangulVCount * hangulTCount
	hangulSCount = hangulLCount * hangulNCount
)

func nfcClassOf(cp rune) int32 {
	i := sort.Search(len(nfcClass), func(i int) bool { return nfcClass[i][1] >= int32(cp) })
	if i < len(nfcClass) && nfcClass[i][0] <= int32(cp) {
		return nfcClass[i][2]
	}
	return 0
}

func nfcCompose2(x, y rune) (rune, bool) {
	if x >= hangulLBase && x < hangulLBase+hangulLCount && y >= hangulVBase && y < hangulVBase+hangulVCount {
		return hangulSBase + ((x-hangulLBase)*hangulVCount+(y-hangulVBase))*hangulTCount, true
	}
	if x >= hangulSBase && x < hangulSBase+hangulSCount && (x-hangulSBase)%hangulTCount == 0 &&
		y > hangulTBase && y < hangulTBase+hangulTCount {
		return x + (y - hangulTBase), true
	}
	i := sort.Search(len(nfcCompose), func(i int) bool {
		e := nfcCompose[i]
		return e[0] > x || e[0] == x && e[1] >= y
	})
	if i < len(nfcCompose) && nfcCompose[i][0] == x && nfcCompose[i][1] == y {
		return nfcCompose[i][2], true
	}
	return 0, false
}

// nfcRunes is java.text.Normalizer.normalize(s, NFC) over code points
// (a lone surrogate is a code point with class 0 that neither
// decomposes nor composes, as in the JDK): canonical decomposition,
// canonical ordering, then canonical composition.
func nfcRunes(in []rune) []rune {
	d := make([]rune, 0, len(in))
	for _, c := range in {
		if c >= hangulSBase && c < hangulSBase+hangulSCount {
			s := c - hangulSBase
			d = append(d, hangulLBase+s/hangulNCount, hangulVBase+(s%hangulNCount)/hangulTCount)
			if t := hangulTBase + s%hangulTCount; t != hangulTBase {
				d = append(d, t)
			}
			continue
		}
		i := sort.Search(len(nfcDecomp), func(i int) bool { return nfcDecomp[i].cp >= c })
		if i < len(nfcDecomp) && nfcDecomp[i].cp == c {
			for _, r := range nfcDecomp[i].d {
				d = append(d, r)
			}
			continue
		}
		d = append(d, c)
	}
	// A stable sort of each run of non-zero classes by class.
	for i := 1; i < len(d); i++ {
		cc := nfcClassOf(d[i])
		if cc == 0 {
			continue
		}
		for j := i; j > 0 && nfcClassOf(d[j-1]) > cc; j-- {
			d[j], d[j-1] = d[j-1], d[j]
		}
	}
	// A character composes with the last starter unless something
	// between them has a class as high as its own (or is a starter).
	out := d[:0]
	starter := -1
	lastClass := int32(0)
	for _, c := range d {
		cc := nfcClassOf(c)
		if starter >= 0 && (lastClass < cc || lastClass == 0 && len(out)-1 == starter) {
			if p, ok := nfcCompose2(out[starter], c); ok {
				out[starter] = p
				continue
			}
		}
		if cc == 0 {
			starter = len(out)
		}
		lastClass = cc
		out = append(out, c)
	}
	return out
}

// nfcUnits is nfcRunes over UTF-16 code units.
func nfcUnits(a []uint16) []uint16 {
	cps := make([]rune, 0, len(a))
	for i := 0; i < len(a); {
		cp := cpAt(a, i)
		cps = append(cps, rune(cp))
		i += charCount(cp)
	}
	var out []uint16
	for _, r := range nfcRunes(cps) {
		if r >= 0x10000 {
			r -= 0x10000
			out = append(out, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
		} else {
			out = append(out, uint16(r))
		}
	}
	return out
}
