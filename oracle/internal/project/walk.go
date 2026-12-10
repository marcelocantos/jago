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
	"time"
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
			if !Hidden(k) {
				keys[k] = true
			}
		}
		for k := range b {
			if !Hidden(k) {
				keys[k] = true
			}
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

// Seen is the key under which an item carries when the oracle first saw
// it. Keys that start with "~" are never compared, walked or sorted on.
const Seen = "~seen"

// Hidden reports whether a key is information the comparison ignores.
func Hidden(k string) bool { return strings.HasPrefix(k, "~") }

// SeenAt reads an item's first-sighting time.
func SeenAt(item any) (time.Time, bool) {
	m, ok := item.(map[string]any)
	if !ok {
		return time.Time{}, false
	}
	s, _ := m[Seen].(string)
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// LeafEqual compares two scalars exactly: a JSON number by its text, so
// 30.00 differs from 30.
func LeafEqual(a, b any) bool { return Equal(a, b, false) }

// Equal compares two scalars. With byValue, JSON numbers and canonical
// numerics ("num:…", "money:…") compare by value, so 30.00 equals 30:
// the suite's numbers: value opt-out.
func Equal(a, b any, byValue bool) bool {
	if byValue {
		an, aok := a.(json.Number)
		bn, bok := b.(json.Number)
		if aok && bok {
			return ratEqual(an.String(), bn.String())
		}
		as, aok := a.(string)
		bs, bok := b.(string)
		if aok && bok && as != bs {
			for _, prefix := range []string{"num:", "money:"} {
				if strings.HasPrefix(as, prefix) && strings.HasPrefix(bs, prefix) {
					return ratEqual(as[len(prefix):], bs[len(prefix):])
				}
			}
		}
	}
	return fmt.Sprintf("%T:%v", a, a) == fmt.Sprintf("%T:%v", b, b)
}

func ratEqual(x, y string) bool {
	ra, ok1 := new(big.Rat).SetString(x)
	rb, ok2 := new(big.Rat).SetString(y)
	if ok1 && ok2 {
		return ra.Cmp(rb) == 0
	}
	return x == y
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

// ItemStep reads an item's step index from its "step" field ("3:name");
// -1 for the startup pseudo-step or an item without a step.
func ItemStep(item any) int {
	m, ok := item.(map[string]any)
	if !ok {
		return -1
	}
	s, _ := m["step"].(string)
	if s == "" {
		s, _ = m[HiddenStep].(string)
	}
	head, _, _ := strings.Cut(s, ":")
	n, err := strconv.Atoi(head)
	if err != nil {
		return -1
	}
	return n
}
