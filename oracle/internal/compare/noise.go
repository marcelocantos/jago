// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package compare derives noise from control runs and compares a
// candidate's recording with the reference.
package compare

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

type position struct {
	channel string
	path    string
	token   int
}

// structuralField names the item fields whose value says what happened,
// not what was generated. A difference there between identical runs
// means the reference is not reproducible; it is never noise.
var structuralField = map[string]map[string]bool{
	model.ChanHTTP:     {"status": true, "transport": true, "method": true, "request": true, "step": true},
	model.ChanSQL:      {"kind": true, "tx": true, "result": true, "interference": true, "step": true, "reads": true},
	model.ChanTx:       {"outcome": true, "implicit": true, "isolation": true, "readOnly": true, "effects": true, "induced": true, "fired": true, "step": true},
	model.ChanMessage:  {"topic": true, "headers": true},
	model.ChanOutbound: {"stub": true, "method": true, "answered": true, "unmatched": true, "step": true},
	model.ChanState:    {"table": true, "columns": true, "rows": true},
	model.ChanPeer:     {"fired": true, "outcome": true, "error": true, "columns": true, "at": true, "name": true, "step": true},
}

func isStructural(ch string, path []string, refItems, ctlItems []any) bool {
	if len(path) < 2 {
		return true
	}
	if structuralField[ch][path[1]] {
		return true
	}
	// A partition follows its key: it may vary only when the key does.
	if ch == model.ChanMessage && path[1] == "partition" {
		i, _ := strconv.Atoi(path[0])
		if i < len(refItems) && i < len(ctlItems) {
			a, _ := refItems[i].(map[string]any)
			b, _ := ctlItems[i].(map[string]any)
			return project.LeafEqual(a["key"], b["key"])
		}
	}
	return false
}

// DeriveNoise finds what differs between the reference and control runs
// of the same stand. Only leaf values may vary: a difference in structure
// (an item present in one run and not another, a different count) or in
// a field that says what happened (a status, an outcome, a statement's
// result) is returned as an error, because it means the reference is not
// reproducible. Varying values that move together across runs (one
// generated id seen in a response, a later request, a bind value and a
// row) become one correlated group; the rest are masked. Each varying
// value records what bounds its plausibility: an instant its window
// relative to its step, a UUID its version, and every run's agreed
// ordering between varying instants and between varying numbers.
func DeriveNoise(ref *model.Case, controls []*model.Case, o project.Options) (*model.CaseNoise, []string) {
	runs := append([]*model.Case{ref}, controls...)
	views := make([]project.Views, len(runs))
	for i, c := range runs {
		views[i] = project.Project(c, o)
	}
	rv := views[0]
	var errs []string
	noisy := map[position]bool{}
	for k, cv := range views[1:] {
		for _, ch := range model.Channels {
			project.Walk(nil, any(rv[ch]), any(cv[ch]), func(path []string, a, b any, p project.Presence, shape bool) {
				ps := project.PathString(path)
				if p != project.Both || shape {
					what := "present in the reference, absent in control %d"
					switch {
					case shape:
						what = "different in shape in control %d"
					case p == project.OnlyOther:
						what = "absent in the reference, present in control %d"
					}
					errs = append(errs, fmt.Sprintf("%s%s: "+what, ch, ps, k+1))
					return
				}
				if project.Equal(a, b, o.NumbersByValue) {
					return
				}
				if isStructural(ch, path, rv[ch], cv[ch]) {
					errs = append(errs, fmt.Sprintf("%s%s: %s in the reference, %s in control %d", ch, ps, show(a), show(b), k+1))
					return
				}
				as, aok := project.LeafString(a)
				bs, bok := project.LeafString(b)
				if !aok || !bok {
					noisy[position{ch, ps, -1}] = true
					return
				}
				at, bt := project.Tokenize(as), project.Tokenize(bs)
				if len(at) != len(bt) {
					noisy[position{ch, ps, -1}] = true
					return
				}
				for i := range at {
					if at[i].Text != bt[i].Text {
						noisy[position{ch, ps, i}] = true
					}
				}
			})
		}
	}
	errs = dedupe(errs)
	if len(errs) > 0 {
		return nil, errs
	}
	for pos := range noisy {
		if pos.token >= 0 && noisy[position{pos.channel, pos.path, -1}] {
			delete(noisy, pos)
		}
	}
	positions := make([]position, 0, len(noisy))
	for pos := range noisy {
		positions = append(positions, pos)
	}
	sortPositions(positions)

	// Group positions by the tuple of their values across all runs.
	values := map[position][]string{}
	tuples := map[position]string{}
	for _, pos := range positions {
		var vals []string
		ok := true
		for _, v := range views {
			s, found := valueAt(v[pos.channel], pos.path, pos.token)
			if !found {
				ok = false
				break
			}
			vals = append(vals, s)
		}
		if !ok {
			continue
		}
		values[pos] = vals
		tuples[pos] = strings.Join(vals, "\x00")
	}
	members := map[string][]position{}
	for _, pos := range positions {
		if t, ok := tuples[pos]; ok {
			members[t] = append(members[t], pos)
		}
	}
	groupAnchor := map[string]int{}
	for t, ms := range members {
		a := -1
		for _, pos := range ms {
			if st := anchorOf(rv[pos.channel], pos.path); st >= 0 && (a < 0 || st < a) {
				a = st
			}
		}
		groupAnchor[t] = a
	}
	out := &model.CaseNoise{Entries: []model.NoiseEntry{}}
	groupOf := map[string]int{}
	next := 0
	for _, pos := range positions {
		vals := values[pos]
		e := model.NoiseEntry{Channel: pos.channel, Path: pos.path, Token: pos.token, Kind: model.NoiseMask,
			Class: classAt(rv[pos.channel], pos), Anchor: -1}
		if len(vals) > 0 {
			e.Sample = vals[0]
		}
		if t, ok := tuples[pos]; ok && len(members[t]) > 1 {
			g, seen := groupOf[t]
			if !seen {
				next++
				g = next
				groupOf[t] = g
			}
			e.Kind = model.NoiseCorrelate
			e.Group = g
		}
		e.Distinct = pairwiseDistinct(vals)
		switch e.Class {
		case project.ClassTime:
			e.Anchor = anchorOf(rv[pos.channel], pos.path)
			together := []position{pos}
			if e.Group > 0 {
				// A value is generated once and may be read back in a
				// later step: anchor it to the earliest step it appears in,
				// and bound it by the first place any run showed it.
				e.Anchor = groupAnchor[tuples[pos]]
				together = members[tuples[pos]]
			}
			e.Digits = maxDigits(vals)
			ok, bad := seenWindows(&e, runs, views, together, vals)
			if bad != "" {
				// A statement time that cannot be read is not a bound,
				// and neither is a fallback that pretends it was checked.
				e.Rule, e.Lo, e.Hi, e.LoNs, e.HiNs, e.After = "", nil, nil, nil, nil, nil
			} else if !ok {
				windows(&e, runs, vals)
			}
		case project.ClassUUID:
			e.Version = uuidVersion(vals)
			e.Random = e.Version == "4" && e.Distinct && randomPairs(vals)
		case project.ClassWord:
			e.Fixed = fixedSegments(vals)
		}
		out.Entries = append(out.Entries, e)
	}
	out.Order = orderings(out.Entries, values, positions)
	return out, nil
}

// fixedSegments finds the parts of a varying word that every run kept
// (D56): nil unless every run split it into the same number of parts,
// digits and not digits alike, and at least one part was the same in all.
func fixedSegments(vals []string) []string {
	if len(vals) < 2 {
		return nil
	}
	first := project.Segments(vals[0])
	fixed := append([]string(nil), first...)
	for _, v := range vals[1:] {
		segs := project.Segments(v)
		if len(segs) != len(first) {
			return nil
		}
		for i, seg := range segs {
			if project.IsDigit(seg[0]) != project.IsDigit(first[i][0]) {
				return nil
			}
			if seg != fixed[i] {
				fixed[i] = ""
			}
		}
	}
	for _, f := range fixed {
		if f != "" {
			return fixed
		}
	}
	return nil
}

func pairwiseDistinct(vals []string) bool {
	if len(vals) < 2 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range vals {
		if seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}

// Digits counts the significant fractional-second digits of a normalised
// instant (trailing zeros do not count): 6 for .986539, 0 for a whole
// second.
func Digits(s string) int {
	t, ok := InstantOf(s)
	if !ok {
		return -1
	}
	ns := t.Nanosecond()
	if ns == 0 {
		return 0
	}
	d := 9
	for ns%10 == 0 {
		ns /= 10
		d--
	}
	return d
}

func maxDigits(vals []string) int {
	m := 0
	for _, v := range vals {
		if d := Digits(v); d > m {
			m = d
		}
	}
	return m
}

// AnchorStart is when a run's anchor step began (its request was sent
// just after); for the whole case (-1), when the implementation was
// started.
func AnchorStart(c *model.Case, anchor int) (time.Time, bool) {
	if anchor >= 0 && anchor < len(c.Steps) {
		t, err := time.Parse(time.RFC3339Nano, c.Steps[anchor].Start)
		return t, err == nil
	}
	if c.Started != "" {
		t, err := time.Parse(time.RFC3339Nano, c.Started)
		return t, err == nil
	}
	if len(c.Steps) > 0 {
		t, err := time.Parse(time.RFC3339Nano, c.Steps[0].Start)
		return t, err == nil
	}
	return time.Time{}, false
}

// FirstSeen is the earliest moment the oracle saw any of the positions on
// its channel (an HTTP answer read, a statement received, a stub called,
// a record in the log, a peer's answer, the state read), and where.
func FirstSeen(v project.Views, members []NoisePos) (time.Time, string, bool) {
	return firstSeenValue(v, members, "")
}

// firstSeenValue counts only positions that hold want (any value when
// want is empty). A shifted position holding another value says nothing
// about when want was first seen.
func firstSeenValue(v project.Views, members []NoisePos, want string) (time.Time, string, bool) {
	var best time.Time
	where := ""
	for _, m := range members {
		items := v[m.Channel]
		segs := strings.SplitN(strings.TrimPrefix(m.Path, "/"), "/", 2)
		i, err := strconv.Atoi(segs[0])
		if err != nil || i < 0 || i >= len(items) {
			continue
		}
		if want != "" {
			if got, ok := valueAt(items, m.Path, m.Token); !ok || got != want {
				continue
			}
		}
		t, ok := project.SeenAt(items[i])
		if !ok {
			continue
		}
		at := m.Channel + "/" + segs[0]
		if where == "" || t.Before(best) {
			best, where = t, at
		}
	}
	return best, where, where != ""
}

// NoisePos names a position by channel and path, and the token within
// the leaf (-1: the whole leaf).
type NoisePos struct {
	Channel, Path string
	Token         int
}

// seenWindows bounds an instant by its own run's evidence: after the
// request of its anchor step was sent, and no later than the oracle first
// saw it. It records, across runs, how far each value lay from those
// bounds (normally inside both; a value read back from an earlier step
// lies before its anchor, and that is kept). False when a run lacks the
// timings (a recording made before they were kept).
func seenWindows(e *model.NoiseEntry, runs []*model.Case, views []project.Views, members []position, vals []string) (bool, string) {
	if len(vals) != len(runs) {
		return false, ""
	}
	ms := make([]NoisePos, len(members))
	for i, m := range members {
		ms[i] = NoisePos{m.channel, m.path, m.token}
	}
	var lo, hi *int64
	for i, c := range runs {
		start, ok1 := AnchorStart(c, e.Anchor)
		seen, _, ok2 := firstSeenValue(views[i], ms, vals[i])
		v, ok3 := InstantOf(vals[i])
		if !ok1 || !ok2 || !ok3 {
			return false, ""
		}
		l, h := v.Sub(start).Nanoseconds(), v.Sub(seen).Nanoseconds()
		if lo == nil || l < *lo {
			lo = &l
		}
		if hi == nil || h > *hi {
			hi = &h
		}
	}
	after, bad := precedingEvent(runs, views, ms, e.Anchor, vals)
	if bad != "" {
		return false, bad
	}
	e.Rule, e.LoNs, e.HiNs = RuleSeen, lo, hi
	e.After = after
	return true, ""
}

// RuleSeen is the noise rule that bounds an instant by its step's request
// and its first sighting (model.NoiseEntry.Rule).
const RuleSeen = "seen"

func show(v any) string {
	s, ok := project.LeafString(v)
	if !ok {
		return fmt.Sprint(v)
	}
	return strconv.Quote(s)
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// classAt names what kind of value varies at a position.
func classAt(items []any, pos position) string {
	leaf, ok := leafAt(items, pos.path)
	if !ok {
		return "value"
	}
	s, ok := project.LeafString(leaf)
	if !ok {
		return "value"
	}
	toks := project.Tokenize(s)
	switch {
	case pos.token >= 0 && pos.token < len(toks):
		return toks[pos.token].Class
	case len(toks) == 1:
		return toks[0].Class
	}
	return "value"
}

// anchorOf is the step an item belongs to (-1: the whole case).
func anchorOf(items []any, path string) int {
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	i, err := strconv.Atoi(segs[0])
	if err != nil || i < 0 || i >= len(items) {
		return -1
	}
	return project.ItemStep(items[i])
}

// window returns a run's start and end for an anchor.
func window(c *model.Case, anchor int) (time.Time, time.Time, bool) {
	parse := func(s string) (time.Time, bool) {
		t, err := time.Parse(time.RFC3339Nano, s)
		return t, err == nil
	}
	if len(c.Steps) == 0 {
		return time.Time{}, time.Time{}, false
	}
	if anchor < 0 || anchor >= len(c.Steps) {
		a, ok1 := parse(c.Steps[0].Start)
		b, ok2 := parse(c.Steps[len(c.Steps)-1].End)
		return a, b, ok1 && ok2
	}
	a, ok1 := parse(c.Steps[anchor].Start)
	b, ok2 := parse(c.Steps[anchor].End)
	return a, b, ok1 && ok2
}

// InstantOf parses a normalised time token.
func InstantOf(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02T15:04:05.000000000Z", s)
	return t, err == nil
}

// windows records, across runs, where an instant fell relative to its
// anchor's window.
func windows(e *model.NoiseEntry, runs []*model.Case, vals []string) {
	if len(vals) != len(runs) {
		return
	}
	var lo, hi *int64
	for i, c := range runs {
		start, end, ok := window(c, e.Anchor)
		v, ok2 := InstantOf(vals[i])
		if !ok || !ok2 {
			return
		}
		l := v.Sub(start).Milliseconds()
		h := v.Sub(end).Milliseconds()
		if lo == nil || l < *lo {
			lo = &l
		}
		if hi == nil || h > *hi {
			hi = &h
		}
	}
	e.Lo, e.Hi = lo, hi
}

func uuidVersion(vals []string) string {
	v := ""
	for _, s := range vals {
		if len(s) != 36 {
			return ""
		}
		if v == "" {
			v = s[14:15]
		} else if v != s[14:15] {
			return ""
		}
	}
	return v
}

// orderable turns a normalised value into something comparable: an
// instant (class time) or a number (class num, or a numeric leaf).
func orderable(class, s string) (*big.Rat, bool) {
	switch class {
	case project.ClassTime:
		t, ok := InstantOf(s)
		if !ok {
			return nil, false
		}
		return new(big.Rat).SetInt64(t.UnixNano()), true
	case project.ClassNum, "value":
		r, ok := new(big.Rat).SetString(strings.TrimPrefix(s, "num:"))
		return r, ok
	}
	return nil, false
}

// orderings keeps, for times and for numbers, the relation between
// neighbouring varying values (one per correlated group) that every run
// agreed on. A constant clock or a reused counter breaks them.
func orderings(entries []model.NoiseEntry, values map[position][]string, positions []position) []model.OrderRel {
	idxOf := map[position]int{}
	for i, pos := range positions {
		idxOf[pos] = i
	}
	type rep struct {
		entry int
		vals  []*big.Rat
	}
	var out []model.OrderRel
	for _, class := range []string{project.ClassTime, project.ClassNum} {
		var reps []rep
		seenGroup := map[int]bool{}
		for i, e := range entries {
			if e.Class != class && !(class == project.ClassNum && e.Class == "value") {
				continue
			}
			if e.Group > 0 {
				if seenGroup[e.Group] {
					continue
				}
				seenGroup[e.Group] = true
			}
			pos := positions[i]
			vs := values[pos]
			if len(vs) == 0 {
				continue
			}
			var rs []*big.Rat
			ok := true
			for _, v := range vs {
				r, good := orderable(class, v)
				if !good {
					ok = false
					break
				}
				rs = append(rs, r)
			}
			if ok {
				reps = append(reps, rep{entry: i, vals: rs})
			}
		}
		sort.SliceStable(reps, func(a, b int) bool { return reps[a].vals[0].Cmp(reps[b].vals[0]) < 0 })
		if class == project.ClassTime {
			out = append(out, fixedSeparations(entries, reps2(reps, func(r rep) (int, []*big.Rat) { return r.entry, r.vals }))...)
		}
		for k := 0; k+1 < len(reps); k++ {
			a, b := reps[k], reps[k+1]
			rel := a.vals[0].Cmp(b.vals[0])
			agreed := true
			for r := range a.vals {
				if a.vals[r].Cmp(b.vals[r]) != rel {
					agreed = false
				}
			}
			if !agreed {
				continue
			}
			s := "<"
			if rel == 0 {
				s = "="
			}
			out = append(out, model.OrderRel{A: a.entry, B: b.entry, Rel: s})
		}
	}
	return out
}

type ratRep struct {
	entry int
	vals  []*big.Rat
}

func reps2[T any](xs []T, f func(T) (int, []*big.Rat)) []ratRep {
	out := make([]ratRep, len(xs))
	for i, x := range xs {
		out[i].entry, out[i].vals = f(x)
	}
	return out
}

// fixedSeparations finds pairs of generated instants whose difference was
// the same in every run (an expiry an hour after a creation): the
// candidate must keep it exactly. Two readings of a clock taken close
// together can coincide in their difference by chance when the clock is
// coarse, so a pair is kept only when the separation is at least a second
// or both values carry at least five fractional digits in some run.
func fixedSeparations(entries []model.NoiseEntry, reps []ratRep) []model.OrderRel {
	var out []model.OrderRel
	for i := 0; i < len(reps); i++ {
		for j := i + 1; j < len(reps); j++ {
			a, b := reps[i], reps[j]
			if len(a.vals) < 2 || len(a.vals) != len(b.vals) {
				continue
			}
			d := new(big.Rat).Sub(b.vals[0], a.vals[0])
			if d.Sign() == 0 {
				continue
			}
			same := true
			for r := 1; r < len(a.vals); r++ {
				if new(big.Rat).Sub(b.vals[r], a.vals[r]).Cmp(d) != 0 {
					same = false
					break
				}
			}
			if !same || !d.IsInt() {
				continue
			}
			ns := d.Num().Int64()
			abs := ns
			if abs < 0 {
				abs = -abs
			}
			if abs < int64(time.Second) && (entries[a.entry].Digits < 5 || entries[b.entry].Digits < 5) {
				continue
			}
			out = append(out, model.OrderRel{A: a.entry, B: b.entry, Rel: "+", DeltaNs: ns})
		}
	}
	return out
}

func channelOrder(ch string) int {
	for i, c := range model.Channels {
		if c == ch {
			return i
		}
	}
	return len(model.Channels)
}

func sortPositions(ps []position) {
	sort.Slice(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.channel != b.channel {
			return channelOrder(a.channel) < channelOrder(b.channel)
		}
		if a.path != b.path {
			return pathLess(a.path, b.path)
		}
		return a.token < b.token
	})
}

// pathLess orders paths segment by segment, numbers numerically.
func pathLess(a, b string) bool {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		ai, aerr := strconv.Atoi(as[i])
		bi, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			return ai < bi
		}
		return as[i] < bs[i]
	}
	return len(as) < len(bs)
}

// leafAt returns the leaf at a path.
func leafAt(items []any, path string) (any, bool) {
	var cur any = items
	if path != "" {
		for _, seg := range strings.Split(path[1:], "/") {
			seg = strings.NewReplacer("~1", "/", "~0", "~").Replace(seg)
			switch t := cur.(type) {
			case map[string]any:
				v, ok := t[seg]
				if !ok {
					return nil, false
				}
				cur = v
			case []any:
				i, err := strconv.Atoi(seg)
				if err != nil || i < 0 || i >= len(t) {
					return nil, false
				}
				cur = t[i]
			default:
				return nil, false
			}
		}
	}
	return cur, true
}

// valueAt extracts the leaf (or one token of it) at a path, normalised.
func valueAt(items []any, path string, token int) (string, bool) {
	cur, ok := leafAt(items, path)
	if !ok {
		return "", false
	}
	s, ok := project.LeafString(cur)
	if !ok {
		if cur == nil {
			s, ok = "null", true
		} else if b, isBool := cur.(bool); isBool {
			s, ok = strconv.FormatBool(b), true
		}
	}
	if !ok {
		return "", false
	}
	if token < 0 {
		return project.NormalizeLeaf(s), true
	}
	toks := project.Tokenize(s)
	if token >= len(toks) {
		return "", false
	}
	return project.NormalizeToken(toks[token]), true
}
