// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package project

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// Presence says which side of a walk has a value.
type Presence int

const (
	Both    Presence = iota
	OnlyRef          // the reference has it, the other side does not
	OnlyOther
)

// Visit is called for every leaf (and for every subtree present on one
// side only, or whose shapes differ).
type Visit func(path []string, ref, other any, p Presence, shape bool)

// Walk visits two trees in parallel, in a fixed order: arrays by index,
// maps by sorted key. shape is true when both sides are present but one
// is a container and the other is not, or they are different kinds of
// container.
func Walk(path []string, ref, other any, fn Visit) {
	switch a := ref.(type) {
	case map[string]any:
		b, ok := other.(map[string]any)
		if !ok {
			fn(path, ref, other, Both, true)
			return
		}
		keys := map[string]bool{}
		for k := range a {
			keys[k] = true
		}
		for k := range b {
			keys[k] = true
		}
		names := make([]string, 0, len(keys))
		for k := range keys {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			p := append(append([]string(nil), path...), k)
			av, aok := a[k]
			bv, bok := b[k]
			switch {
			case aok && bok:
				Walk(p, av, bv, fn)
			case aok:
				fn(p, av, nil, OnlyRef, false)
			default:
				fn(p, nil, bv, OnlyOther, false)
			}
		}
	case []any:
		b, ok := other.([]any)
		if !ok {
			fn(path, ref, other, Both, true)
			return
		}
		n := max(len(a), len(b))
		for i := 0; i < n; i++ {
			p := append(append([]string(nil), path...), strconv.Itoa(i))
			switch {
			case i < len(a) && i < len(b):
				Walk(p, a[i], b[i], fn)
			case i < len(a):
				fn(p, a[i], nil, OnlyRef, false)
			default:
				fn(p, nil, b[i], OnlyOther, false)
			}
		}
	default:
		switch other.(type) {
		case map[string]any, []any:
			fn(path, ref, other, Both, true)
			return
		}
		fn(path, ref, other, Both, false)
	}
}

// LeafEqual compares two scalars. Numbers compare by value, so 100.00
// equals 100.
func LeafEqual(a, b any) bool {
	an, aok := a.(json.Number)
	bn, bok := b.(json.Number)
	if aok && bok {
		ra, ok1 := new(big.Rat).SetString(an.String())
		rb, ok2 := new(big.Rat).SetString(bn.String())
		if ok1 && ok2 {
			return ra.Cmp(rb) == 0
		}
		return an == bn
	}
	return fmt.Sprintf("%T:%v", a, a) == fmt.Sprintf("%T:%v", b, b)
}

// PathString writes path segments as a JSON pointer.
func PathString(path []string) string {
	if len(path) == 0 {
		return ""
	}
	var b strings.Builder
	for _, s := range path {
		b.WriteByte('/')
		b.WriteString(strings.NewReplacer("~", "~0", "/", "~1").Replace(s))
	}
	return b.String()
}

// Under reports whether path p is prefix or equal to path q (as strings).
func Under(q, p string) bool {
	return q == p || p == "" || strings.HasPrefix(q, p+"/")
}

// LeafString is the text of a scalar leaf for tokenising and binding.
func LeafString(v any) (string, bool) {
	switch t := v.(type) {
	case string:
		return t, true
	case json.Number:
		return t.String(), true
	}
	return "", false
}
