// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package exercise reports which values a recording actually put on a
// compared channel. Route coverage does not: the same route with a
// different balance, or a missing field, is a different behaviour.
package exercise

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

// HighBalanceDigits is the significant-digit count a ledger balance must
// exceed, and be read twice, before a cache that skips only the wide
// values can show up as a second read. Balances the suite already read
// twice were coarser than this.
const HighBalanceDigits = 12

// Report is the inventory of one ledger recording.
type Report struct {
	// Balances lists each account read back over HTTP, how many times,
	// and the widest precision seen.
	Balances []Balance
	// Refusals are the distinct risk-refusal messages the service returned.
	Refusals []string
	Gaps     []string
}

// Balance is one account the recording read back.
type Balance struct {
	ID        string
	Reads     int
	Precision int
	Zero      bool
}

// Summary is one line for the run log.
func (r Report) Summary() string {
	parts := make([]string, 0, len(r.Balances))
	for _, b := range r.Balances {
		s := fmt.Sprintf("%s×%d p%d", b.ID, b.Reads, b.Precision)
		if b.Zero {
			s += " zero"
		}
		parts = append(parts, s)
	}
	balances := "none"
	if len(parts) > 0 {
		balances = strings.Join(parts, ", ")
	}
	refusals := "none"
	if len(r.Refusals) > 0 {
		refusals = strings.Join(r.Refusals, ", ")
	}
	gaps := "none"
	if len(r.Gaps) > 0 {
		gaps = strings.Join(r.Gaps, "; ")
	}
	return fmt.Sprintf("balances: %s; risk refusals: %s; gaps: %s", balances, refusals, gaps)
}

// Ledger inspects a ledger recording. Gaps name partitions that never
// appeared: a wide balance read twice, a zero balance read back, and a
// risk refusal that gave no reason (D48).
func Ledger(cases map[string]*model.Case) Report {
	type seen struct {
		reads int
		prec  int
		zero  bool
	}
	byID := map[string]*seen{}
	var refusals []string
	refusalSeen := map[string]bool{}
	var unspecified bool
	names := make([]string, 0, len(cases))
	for name := range cases {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		c := cases[name]
		if c == nil {
			continue
		}
		for _, ex := range c.HTTP {
			if ex.Status == 422 {
				msg := jsonField(ex.Body, "message")
				if msg != "" && !refusalSeen[msg] {
					refusalSeen[msg] = true
					refusals = append(refusals, msg)
				}
				if strings.Contains(msg, "unspecified") {
					unspecified = true
				}
			}
			if ex.Method != "GET" || ex.Status != 200 {
				continue
			}
			id, ok := accountID(ex.Path)
			if !ok {
				continue
			}
			raw := jsonField(ex.Body, "balance")
			prec, zero, ok := decimalPrecision(raw)
			if !ok {
				continue
			}
			s := byID[id]
			if s == nil {
				s = &seen{}
				byID[id] = s
			}
			s.reads++
			if prec > s.prec {
				s.prec = prec
			}
			if zero {
				s.zero = true
			}
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	rep := Report{Refusals: refusals}
	var wideTwice, zero bool
	for _, id := range ids {
		s := byID[id]
		rep.Balances = append(rep.Balances, Balance{ID: id, Reads: s.reads, Precision: s.prec, Zero: s.zero})
		if s.reads >= 2 && s.prec > HighBalanceDigits {
			wideTwice = true
		}
		if s.zero {
			zero = true
		}
	}
	if !wideTwice {
		rep.Gaps = append(rep.Gaps, fmt.Sprintf("no account whose balance has more than %d significant digits was read twice", HighBalanceDigits))
	}
	if !zero {
		rep.Gaps = append(rep.Gaps, "no account was read back with a zero balance")
	}
	if !unspecified {
		rep.Gaps = append(rep.Gaps, "no risk refusal was recorded without a reason")
	}
	return rep
}

func accountID(path string) (string, bool) {
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	const prefix = "/accounts/"
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	id := path[len(prefix):]
	if id == "" || strings.Contains(id, "/") {
		return "", false
	}
	return id, true
}

func jsonField(b model.Body, key string) string {
	if b.Kind != "json" {
		return ""
	}
	m, ok := b.Value.(map[string]any)
	if !ok {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case json.Number:
		return t.String()
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

// decimalPrecision is the number of digits in the unscaled value, which
// is what Java's BigDecimal.precision reports. zero is the numeric value.
func decimalPrecision(s string) (prec int, zero, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false, false
	}
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	if s == "" || strings.ContainsAny(s, "eE") || strings.Count(s, ".") > 1 {
		return 0, false, false
	}
	digits := strings.ReplaceAll(s, ".", "")
	if digits == "" {
		return 0, false, false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false, false
		}
	}
	trimmed := strings.TrimLeft(digits, "0")
	if trimmed == "" {
		return 1, true, true
	}
	return len(trimmed), false, true
}
