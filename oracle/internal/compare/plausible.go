// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

// PrecisionAlpha is the false-alarm probability of the replay-wide
// precision test: a candidate whose generated instants have the
// reference's sub-second precision is reported with at most this
// probability (D23).
const PrecisionAlpha = 1e-5

// precisionObs is one generated instant of the candidate: the most
// fractional digits any reference run gave it, and the candidate's.
type precisionObs struct {
	entry     int
	channel   string
	path      string
	value     string
	refDigits int
	digits    int
}

// members lists the positions that hold one generated value: the whole
// correlated group, or the masked position alone.
func (cc *caseCheck) members(i int) []NoisePos {
	e := cc.idx.entries[i]
	if e.Kind != model.NoiseCorrelate || e.Group == 0 {
		return []NoisePos{{e.Channel, e.Path, e.Token}}
	}
	var out []NoisePos
	for _, f := range cc.idx.entries {
		if f.Kind == model.NoiseCorrelate && f.Group == e.Group {
			out = append(out, NoisePos{f.Channel, f.Path, f.Token})
		}
	}
	return out
}

// firstOfGroup reports whether entry i is the first entry of its value
// (one check per generated value, not per position).
func (cc *caseCheck) firstOfGroup(i int) bool {
	e := cc.idx.entries[i]
	if e.Kind != model.NoiseCorrelate || e.Group == 0 {
		return true
	}
	for j := 0; j < i; j++ {
		f := cc.idx.entries[j]
		if f.Kind == model.NoiseCorrelate && f.Group == e.Group {
			return false
		}
	}
	return true
}

// clockSlack is how far a correct instant may lie outside [sent, seen]
// on the oracle's clock: the database's measured offset (a value the
// database generated is on its clock) and the measurement's uncertainty,
// one unit of the value's own resolution below (a truncated reading is
// earlier than the moment it was taken), and the suite's clockTolerance
// on both sides when the implementation's clock was not shown to be the
// host's.
func clockSlack(c *model.Case, digits int, tolMs int64) (low, high time.Duration, why string) {
	res := time.Second
	for d := 0; d < digits && d < 9; d++ {
		res /= 10
	}
	low, high = res+time.Microsecond, time.Microsecond
	var parts []string
	parts = append(parts, fmt.Sprintf("resolution %s", res))
	// DBSamples == 0 is not a measured offset of zero. Applying it would
	// report a perfect clock the oracle never read (D49).
	if c.Clock != nil && c.Clock.DBSamples > 0 {
		off, unc := time.Duration(c.Clock.DBOffsetNs), time.Duration(c.Clock.DBUncertaintyNs)
		if off > 0 {
			high += off
		} else {
			low -= off
		}
		low += unc
		high += unc
		parts = append(parts, fmt.Sprintf("database clock %+v ± %v", off, unc))
	}
	if c.Clock == nil || c.Clock.Service == "" {
		t := time.Duration(tolMs) * time.Millisecond
		low += t
		high += t
		parts = append(parts, fmt.Sprintf("implementation's clock not shown to be this host's: ± %s (timeouts.clockTolerance)", t))
	}
	return low, high, strings.Join(parts, ", ")
}

// instant checks a generated instant v (entry i) and settles name.
// It returns a difference when v is not the instant the evidence allows.
// A value classed as time that is not a real instant is a difference.
// Missing timings are left undecidable: they are not a pass.
func (cc *caseCheck) instant(i int, v, name string) (diff, bool) {
	e := cc.idx.entries[i]
	t, ok := InstantOf(v)
	what := "generated instant"
	if e.Kind == model.NoiseCorrelate {
		what = fmt.Sprintf("generated instant (correlated group %d)", e.Group)
	}
	l := &model.Leniency{Channel: e.Channel, Path: e.Path, What: what}
	cc.applied[i] = l
	if !ok {
		l.Check = "a value classed as time is not a real instant"
		cc.settle(name, model.CheckDiffered, l.Check)
		return diff{expected: "a real instant", actual: v, note: l.Check}, true
	}
	// Precision is part of the value's form.
	if e.Digits > 0 && cc.firstOfGroup(i) {
		cc.precision = append(cc.precision, precisionObs{entry: i, channel: e.Channel, path: e.Path, value: v,
			refDigits: e.Digits, digits: Digits(v)})
	}
	prec := ""
	if e.Digits > 0 {
		prec = fmt.Sprintf("; precision: %d fractional digits in some reference run, %d here (tested across the replay, false alarm ≤ %g)", e.Digits, Digits(v), PrecisionAlpha)
	}
	if e.Rule == RuleSeen && e.LoNs != nil && e.HiNs != nil {
		start, ok1 := AnchorStart(cc.cand, e.Anchor)
		if !ok1 {
			l.Check = "not checked against a window: the candidate's run lacks the timings" + prec
			cc.settle(name, model.CheckUndecidable, "the candidate's run lacks the timings")
			return diff{}, false
		}
		low, high, why := clockSlack(cc.cand, e.Digits, cc.o.ClockToleranceMs)
		anchor := "the candidate started"
		if e.Anchor >= 0 {
			anchor = "step " + cc.cand.StepName(e.Anchor) + " began"
		}
		from, fromWhat := start.Add(time.Duration(min(*e.LoNs, 0))), anchor
		after := ""
		members := cc.members(i)
		seen, where, ok2 := firstSeenValue(cc.cv, members, v)
		events, badTime := causalEvents(cc.cand, cc.cv, members, e.Anchor, v)
		if !ok2 {
			l.Check = "the candidate's run has no timed sighting at a position holding this value" + prec
			cc.inverted = append(cc.inverted, diff{path: strings.Split(strings.TrimPrefix(e.Path, "/"), "/"),
				expected: "a timed sighting of the generated value", actual: v, note: l.Check})
			cc.invertedCh = append(cc.invertedCh, e.Channel)
			cc.settle(name, model.CheckDiffered, l.Check)
			return diff{}, false
		}
		if badTime != "" {
			l.Check = "not checked against a window: " + badTime + prec
			cc.settle(name, model.CheckUndecidable, badTime)
			return diff{}, false
		}
		if a := e.After; a != nil {
			evName := fmt.Sprintf("%s event %d of %s (%q)", a.Channel, a.Ordinal, stepLabel(cc.cand, a.Step), a.Text)
			at, related := findEvent(events, *a)
			switch {
			case !related:
				after = "; lower bound from " + evName + " unavailable in the candidate's value-bearing transaction"
			case at.After(seen):
				after = "; observed sighting precedes the inferred lower bound from " + evName
			case at.After(from):
				from, fromWhat = at, "the oracle saw "+evName+fmt.Sprintf(", which came at least %s before the value in every reference run", time.Duration(a.LeadNs))
			}
		}
		lo := from.Add(-low)
		hi := seen.Add(time.Duration(max(*e.HiNs, 0))).Add(high)
		l.Check = fmt.Sprintf("an instant between when %s (%s) and when the oracle first saw it on %s (%s)%s%s",
			fromWhat, stampOf(from), where, stampOf(seen), after, prec)
		l.Residual = fmt.Sprintf("window %s wide: [%s, %s] (reference runs lay %s from the start and %s from the first sighting at the extremes; slack: %s)",
			hi.Sub(lo), stampOf(lo), stampOf(hi), time.Duration(*e.LoNs), time.Duration(*e.HiNs), why)
		if t.Before(lo) || t.After(hi) {
			note := "a generated instant must fall between the last event that preceded it in every reference run (at least its step's request) and the moment the oracle first saw it, on the candidate's own run (widened only by the measured clock offsets and the value's resolution)"
			cc.settle(name, model.CheckDiffered, note)
			return diff{expected: fmt.Sprintf("an instant in [%s, %s]", stampOf(lo), stampOf(hi)), actual: v, note: note}, true
		}
		cc.confirm(name, fmt.Sprintf("%s is inside [%s, %s]", v, stampOf(lo), stampOf(hi)))
		return diff{}, false
	}
	if e.Lo == nil || e.Hi == nil {
		l.Check = "not checked against a window: the noise file has no bound for it (checked only for its kind)" + prec
		cc.settle(name, model.CheckUndecidable, "the noise file has no bound for this instant")
		return diff{}, false
	}
	// A noise file or recording from before 10 December 2026 (second
	// review): the step's start and end, ± clockTolerance.
	tol := cc.o.ClockToleranceMs
	start, end, ok2 := window(cc.cand, e.Anchor)
	if !ok2 {
		l.Check = "not checked against a window: the candidate's run lacks step times" + prec
		cc.settle(name, model.CheckUndecidable, "the candidate's run lacks step times")
		return diff{}, false
	}
	lo := start.Add(time.Duration(*e.Lo-tol) * time.Millisecond)
	hi := end.Add(time.Duration(*e.Hi+tol) * time.Millisecond)
	l.Check = "an instant within its step's start and end, as in every reference run, ± timeouts.clockTolerance (old noise file or recording: no sighting times)" + prec
	l.Residual = fmt.Sprintf("window %s wide: [%s, %s]", hi.Sub(lo), stampOf(lo), stampOf(hi))
	if t.Before(lo) || t.After(hi) {
		note := "a generated instant must fall in its step's own time, as every reference run's did (± timeouts.clockTolerance)"
		cc.settle(name, model.CheckDiffered, note)
		return diff{expected: fmt.Sprintf("an instant in [%s, %s]", stampOf(lo), stampOf(hi)), actual: v, note: note}, true
	}
	cc.confirm(name, fmt.Sprintf("%s is inside [%s, %s]", v, stampOf(lo), stampOf(hi)))
	return diff{}, false
}

func stampOf(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// repeatCheck compares the candidate's values with its second run of the
// case: where every reference run generated a different value, the two
// candidate runs must too. A constant, or one derived only from the
// request, passes every other check of a single case.
func (cc *caseCheck) repeatCheck(ch string, repeat *model.Case) []diff {
	views := project.Project(repeat, cc.o)
	var out []diff
	for i, e := range cc.idx.entries {
		if e.Channel != ch || !e.Distinct || (e.Class != project.ClassUUID && e.Class != project.ClassTime) || !cc.firstOfGroup(i) {
			continue
		}
		name := fmt.Sprintf("repeat %s%s#%d", e.Channel, e.Path, i)
		cc.open(name)
		v1, ok := cc.seen[i]
		if !ok {
			cc.settle(name, model.CheckUndecidable, "the first candidate run has no value at this generated position")
			continue
		}
		v2, ok := valueAt(views[e.Channel], e.Path, e.Token)
		if !ok {
			note := "the repeat run did not reproduce this generated position"
			cc.settle(name, model.CheckDiffered, note)
			out = append(out, diff{path: strings.Split(strings.TrimPrefix(e.Path, "/"), "/"),
				expected: "the generated value again", actual: v1, note: note})
			continue
		}
		if note := repeatClass(e, v2); note != "" {
			cc.settle(name, model.CheckDiffered, note)
			out = append(out, diff{path: strings.Split(strings.TrimPrefix(e.Path, "/"), "/"),
				expected: "another generated " + e.Class, actual: v2, note: note})
			continue
		}
		if v1 == v2 {
			note := fmt.Sprintf("every reference run generated a different %s here; two runs of the candidate generated the same one", e.Class)
			cc.settle(name, model.CheckDiffered, note)
			out = append(out, diff{path: strings.Split(strings.TrimPrefix(e.Path, "/"), "/"),
				expected: "a value the candidate did not generate in its other run of this case", actual: v1, note: note})
			continue
		}
		if e.Random {
			s, ok := sharedRandomDigits(v1, v2)
			if !ok {
				note := "the repeat run's value is not a version-4 UUID, so its random digits cannot be checked"
				cc.settle(name, model.CheckDiffered, note)
				out = append(out, diff{path: strings.Split(strings.TrimPrefix(e.Path, "/"), "/"),
					expected: "a version-4 UUID", actual: v2, note: note})
				continue
			}
			if p := sharedTail(s); p <= RandomAlpha {
				note := fmt.Sprintf("the two runs share %d of the 30 random hex digits in place; two random UUIDs share that many with probability %.2g (reported at ≤ %g): part of the id is a function of the request, not random", s, p, RandomAlpha)
				cc.settle(name, model.CheckDiffered, note)
				out = append(out, diff{path: strings.Split(strings.TrimPrefix(e.Path, "/"), "/"),
					expected: "a version-4 UUID independent of the candidate's other run of this case", actual: v1 + " and " + v2, note: note})
				continue
			}
			cc.confirm(name, fmt.Sprintf("both runs are version-4 UUIDs and share %d of 30 random digits", s))
			continue
		}
		cc.confirm(name, fmt.Sprintf("both runs hold a different %s", e.Class))
	}
	return out
}

// repeatClass reports why v is not a value of the class the reference
// generated. An empty string means it is.
func repeatClass(e model.NoiseEntry, v string) string {
	switch e.Class {
	case project.ClassUUID:
		if e.Version != "" && (len(v) != 36 || v[14:15] != e.Version || !hexUUID(v)) {
			return fmt.Sprintf("a generated UUID of version %s became %q", e.Version, v)
		}
		if e.Version == "" && !hexUUID(v) {
			return fmt.Sprintf("a generated UUID became %q", v)
		}
	case project.ClassTime:
		if _, ok := InstantOf(v); !ok {
			return fmt.Sprintf("a generated instant became %q", v)
		}
	}
	return ""
}

// RandomAlpha is the false-alarm probability, per generated id, of the
// test that a version-4 UUID's random digits are independent between the
// candidate's two runs of a case (D37).
const RandomAlpha = 1e-6

// randomDigits are the hex positions of a version-4 UUID that carry only
// random bits: all 32 but the version digit (12) and the variant digit
// (16), whose top bits are fixed.
func hexUUID(u string) bool {
	if len(u) != 36 || u[8] != '-' || u[13] != '-' || u[18] != '-' || u[23] != '-' {
		return false
	}
	for i, c := range u {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func randomDigits(u string) (string, bool) {
	if !hexUUID(u) {
		return "", false
	}
	h := strings.ReplaceAll(u, "-", "")
	return h[:12] + h[13:16] + h[17:], true
}

// sharedRandomDigits counts the random hex digits two UUIDs have equal
// in the same place.
func sharedRandomDigits(a, b string) (int, bool) {
	x, ok1 := randomDigits(strings.ToLower(a))
	y, ok2 := randomDigits(strings.ToLower(b))
	if !ok1 || !ok2 {
		return 0, false
	}
	n := 0
	for i := range x {
		if x[i] == y[i] {
			n++
		}
	}
	return n, true
}

// sharedTail is the probability that two independent random version-4
// UUIDs share at least s of their 30 random hex digits in place:
// binomial, 30 trials, 1/16 each.
func sharedTail(s int) float64 {
	p := 0.0
	for k := s; k <= 30; k++ {
		p += binom(30, k) * math.Pow(1.0/16, float64(k)) * math.Pow(15.0/16, float64(30-k))
	}
	return p
}

func binom(n, k int) float64 {
	r := 1.0
	for i := 1; i <= k; i++ {
		r = r * float64(n-k+i) / float64(i)
	}
	return r
}

// randomPairs reports whether every pair of reference values looks
// independent (the test would not fire on the reference itself).
func randomPairs(vals []string) bool {
	for i := range vals {
		for j := i + 1; j < len(vals); j++ {
			s, ok := sharedRandomDigits(vals[i], vals[j])
			if !ok || sharedTail(s) <= RandomAlpha {
				return false
			}
		}
	}
	return true
}

// leniencies lists what this case's comparison did not compare exactly,
// from what it did: every varying position with the check applied, the
// channels compared without order, what was set aside.
func (cc *caseCheck) leniencies(repeated bool) []model.Leniency {
	var out []model.Leniency
	ref := cc.ref
	for i, e := range cc.idx.entries {
		if l, ok := cc.applied[i]; ok {
			out = append(out, *l)
			continue
		}
		what := "generated " + e.Class
		if e.Class == "value" {
			what = "varying value"
		}
		if e.Kind == model.NoiseCorrelate {
			what += fmt.Sprintf(" (correlated group %d: one value wherever the group appears, distinct from other groups' values)", e.Group)
		}
		if e.Token >= 0 {
			what += fmt.Sprintf(", token %d of the text (the rest compared exactly)", e.Token)
		}
		l := model.Leniency{Channel: e.Channel, Path: e.Path, What: what}
		_, checked := cc.seen[i]
		switch e.Class {
		case project.ClassUUID:
			var parts []string
			if e.Version != "" {
				parts = append(parts, "version "+e.Version)
			}
			parts = append(parts, "not equal to another generated value of this case", "not reused in another case")
			switch {
			case !e.Distinct:
				parts = append(parts, "not required to differ between runs (the reference runs repeated it)")
			case repeated && e.Random:
				parts = append(parts, fmt.Sprintf("different in the candidate's second run, and sharing no more of its 30 random hex digits with it than chance allows (false alarm ≤ %g)", RandomAlpha))
			case repeated:
				parts = append(parts, "different in the candidate's second run")
			default:
				parts = append(parts, "NOT checked against a second candidate run (none was made)")
			}
			l.Check = "a UUID: " + strings.Join(parts, "; ")
			l.Residual = "the value itself is not compared: any fresh UUID of that version passes"
		case project.ClassNum, "value":
			if cc.inOrder(i) {
				l.Check = "its order relative to the case's other generated numbers"
				l.Residual = "the value itself is not compared"
			} else {
				l.Check = "only its kind (a number where the reference had a number)"
				l.Residual = "any value of that kind passes"
			}
		default:
			l.Check = "only its kind (" + e.Class + ")"
			l.Residual = "any value of that kind passes"
			if len(e.Fixed) > 0 {
				l.Check = fmt.Sprintf("its kind and its constant parts %q (D56)", e.Fixed)
				l.Residual = "the parts that varied may take any value of their kind (digits or not)"
			}
		}
		if !checked {
			l.Check = "not reached in this comparison (the item differed or was absent); " + l.Check
		}
		out = append(out, l)
	}
	o := cc.o
	if ref.SQLMode == "writes" {
		out = append(out, model.Leniency{Channel: model.ChanSQL, What: "plain reads", Check: "counted per step, not compared by text or bind values (sqlMode: writes)"})
	}
	if o.NumbersByValue {
		out = append(out, model.Leniency{Channel: "*", What: "numbers", Check: "compared by value, scale ignored (numbers: value)"})
	}
	if !o.CompareStartup {
		out = append(out, model.Leniency{Channel: model.ChanSQL, What: "SQL before the first step", Check: "not compared (compareStartup: false)"})
	}
	for i, st := range ref.Steps {
		if st.Parallel {
			out = append(out, model.Leniency{Channel: "*", What: "order within parallel step " + ref.StepName(i),
				Check:    "transactions, stub calls and (for the whole case) broker records compared as multisets; HTTP exchanges by request name",
				Residual: "the order in which the parallel requests reached the database, the stubs and the broker is not compared, and only the one interleaving this run took is seen"})
		}
	}
	if len(ref.State) > 0 {
		out = append(out, model.Leniency{Channel: model.ChanState, What: "row order within each table",
			Check:    "rows compared as a multiset per table, with each table's columns and row count",
			Residual: "physical row order is not compared; the order of the statements that wrote the rows is (sql channel)"})
	}
	if n := len(ref.Housekeeping) + len(cc.cand.Housekeeping); n > 0 {
		texts := map[string]bool{}
		for _, c := range []*model.Case{ref, cc.cand} {
			for _, h := range c.Housekeeping {
				if h.SQL == "" {
					texts["(empty statement)"] = true
				} else {
					texts[h.SQL] = true
				}
			}
		}
		out = append(out, model.Leniency{Channel: model.ChanSQL, What: "driver housekeeping",
			Check:    fmt.Sprintf("set aside, not compared: %d statements in the reference, %d in the candidate", len(ref.Housekeeping), len(cc.cand.Housekeeping)),
			Residual: strings.Join(model.SortedKeys(texts), " | ")})
	}
	if !o.AllResponseHeaders {
		out = append(out, model.Leniency{Channel: model.ChanHTTP, What: "response headers outside the contract set",
			Check: "not compared (responseHeaders: contract); listed under info when they differ", Residual: "a header added, dropped or changed outside " + strings.Join(o.ContractHeaders, ", ") + " passes"})
	}
	if names := uncomparedHeaderNames(ref, cc.cand, o); len(names) > 0 {
		out = append(out, model.Leniency{Channel: model.ChanHTTP, What: "response headers not compared",
			Check:    "recorded, not compared (the transport's own headers and the clock, and the suite's ignoreResponseHeaders); listed under info when they differ, except the transport's",
			Residual: strings.Join(names, ", ")})
	}
	if names := uncomparedOutboundHeaders(ref, cc.cand, o); len(names) > 0 {
		out = append(out, model.Leniency{Channel: model.ChanOutbound, What: "outbound request headers outside the compared set",
			Check: "not compared (they belong to the HTTP client library)", Residual: strings.Join(names, ", ")})
	}
	out = append(out, model.Leniency{Channel: model.ChanSQL, What: "connection start-up parameters (TimeZone, DateStyle, client_encoding, …)",
		Check: "listed under info when they differ, not compared; the SQL and values they could change are compared in canonical form"})
	out = append(out, skippedPositions(ref, cc.cand)...)
	errs := 0
	for _, st := range ref.SQL {
		if st.Error != "" {
			errs++
		}
	}
	if errs > 0 {
		out = append(out, model.Leniency{Channel: model.ChanSQL, What: "database error messages",
			Check: fmt.Sprintf("SQLSTATE compared, message text not (%d failing statements)", errs)})
	}
	if c := cc.cand.Clock; c != nil {
		svc := c.Service
		if svc == "" {
			svc = "not shown to be this host's (clockTolerance applies)"
		}
		out = append(out, model.Leniency{Channel: "*", What: "clocks of the candidate run",
			Check: fmt.Sprintf("implementation: %s; database: offset %v ± %v from %d samples", svc,
				time.Duration(c.DBOffsetNs), time.Duration(c.DBUncertaintyNs), c.DBSamples)})
	}
	return out
}

// skippedPositions lists what the recording holds, or could hold, that
// no view compares (the third review's finding 9): response header order,
// a record's offset and read time, a statement's fetch count, the cells
// a read returned.
func skippedPositions(ref, cand *model.Case) []model.Leniency {
	var out []model.Leniency
	if len(ref.HTTP)+len(cand.HTTP) > 0 {
		out = append(out, model.Leniency{Channel: model.ChanHTTP, What: "order of response headers",
			Check:    "not recorded: response headers are compared by name and value, a repeated header's values joined in the order they arrived",
			Residual: "the same headers in another order pass"})
		out = append(out, model.Leniency{Channel: model.ChanHTTP, What: "message framing (Content-Length or chunked transfer)",
			Check:    "not compared as headers: each body's bytes are compared exactly (a JSON body by its values and its layout, D54), so its length is; a declared length longer than the body is a transport error",
			Residual: "the same bytes sent with Content-Length by one and chunked by the other pass, and bytes sent after a declared length are not read"})
	}
	if len(ref.Messages)+len(cand.Messages) > 0 {
		out = append(out, model.Leniency{Channel: model.ChanMessage, What: "each record's offset in its partition, and when the oracle read it",
			Check:    "not compared: records are compared in partition order (as a multiset when the case ran a parallel step), and the read time bounds generated instants only",
			Residual: "a record's offset within the case (index) passes whatever it is, so long as the records come in the same order"})
	}
	reads, chunked := map[string]int{}, map[string]int{}
	for side, c := range map[string]*model.Case{"reference": ref, "candidate": cand} {
		for _, st := range c.SQL {
			if k := pgwire.Kind(st.Kind); k == pgwire.KindRead || k == pgwire.KindLock {
				reads[side]++
			}
			if st.Fetches > 1 || st.Partial {
				chunked[side]++
			}
		}
	}
	if reads["reference"]+reads["candidate"] > 0 {
		out = append(out, model.Leniency{Channel: model.ChanSQL, What: "the rows each read returned",
			Check: "not recorded: a read is compared by its text, bind values and command tag (with its row count); what it returned is compared where the service used it (HTTP answers, writes, messages, final state)",
			Residual: fmt.Sprintf("a read that returns other values under the same text, binds and row count passes unless the values reach another channel (%d reads in the reference, %d in the candidate)",
				reads["reference"], reads["candidate"])})
		out = append(out, model.Leniency{Channel: model.ChanSQL, What: "how many fetches read each statement's rows (a JDBC fetch size), and a portal left partly read",
			Check:    "not compared: a statement read in several fetches is one statement",
			Residual: fmt.Sprintf("statements read in several fetches or left partly read: %d in the reference, %d in the candidate", chunked["reference"], chunked["candidate"])})
	}
	return out
}

// inOrder reports whether an entry takes part in an agreed ordering.
func (cc *caseCheck) inOrder(i int) bool {
	for _, r := range cc.order {
		if r.A == i || r.B == i {
			return true
		}
	}
	return false
}

func uncomparedHeaderNames(ref, cand *model.Case, o project.Options) []string {
	names := map[string]bool{}
	for _, c := range []*model.Case{ref, cand} {
		for _, ex := range c.HTTP {
			for k := range ex.Headers {
				if !project.ComparedHeader(k, o) {
					names[k] = true
				}
			}
		}
	}
	return model.SortedKeys(names)
}

func uncomparedOutboundHeaders(ref, cand *model.Case, o project.Options) []string {
	keep := map[string]bool{}
	for _, h := range o.OutboundHeaders {
		keep[h] = true
	}
	names := map[string]bool{}
	for _, c := range []*model.Case{ref, cand} {
		for _, call := range c.Outbound {
			for k := range call.Headers {
				if !keep[k] && !strings.HasPrefix(k, "X-") {
					names[k] = true
				}
			}
		}
	}
	return model.SortedKeys(names)
}

// precisionTest asks whether the candidate's generated instants are
// coarser than the reference's. Under the hypothesis that the candidate
// has the reference's precision, the trailing digits of a value are
// uniform, so a value with D digits of precision loses j of them (its
// last j digits are zero) with probability 0.9·0.1^j, or all D with
// 0.1^D. The statistic is the total loss S over the candidate's values;
// the result is P(S ≥ observed) under that hypothesis, exactly, by
// convolution. Values with more digits than the reference lose nothing.
func precisionTest(obs []precisionObs) (p float64, loss, values int) {
	dist := []float64{1}
	for _, o := range obs {
		d := o.refDigits
		if d <= 0 {
			continue
		}
		values++
		if o.digits >= 0 && o.digits < d {
			loss += d - o.digits
		}
		step := make([]float64, d+1)
		for j := 0; j < d; j++ {
			step[j] = 0.9 * math.Pow(0.1, float64(j))
		}
		step[d] = math.Pow(0.1, float64(d))
		next := make([]float64, len(dist)+d)
		for a, pa := range dist {
			for b, pb := range step {
				next[a+b] += pa * pb
			}
		}
		dist = next
	}
	for s := loss; s < len(dist); s++ {
		p += dist[s]
	}
	if loss == 0 {
		p = 1
	}
	return p, loss, values
}

// precisionDiffs applies the replay-wide precision test and, when it
// fails, names every case whose instants lost digits.
func precisionDiffs(byCase map[string][]precisionObs, order []string) (map[string]model.Difference, string) {
	var all []precisionObs
	for _, name := range order {
		all = append(all, byCase[name]...)
	}
	p, loss, n := precisionTest(all)
	summary := fmt.Sprintf("%d generated instants with sub-second digits in the reference; the candidate's lost %d digits in all; "+
		"a candidate with the reference's precision loses that many or more with probability %.3g; reported when ≤ %g", n, loss, p, PrecisionAlpha)
	if n == 0 {
		return nil, "no generated instant with sub-second digits in the reference: precision not tested"
	}
	if p > PrecisionAlpha {
		return nil, summary
	}
	out := map[string]model.Difference{}
	names := make([]string, 0, len(byCase))
	for name := range byCase {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, o := range byCase[name] {
			if o.digits >= o.refDigits || o.digits < 0 {
				continue
			}
			out[name] = model.Difference{Channel: o.channel, Path: o.path,
				Expected: fmt.Sprintf("an instant with %d fractional-second digits, as in the reference", o.refDigits),
				Actual:   o.value,
				Note:     fmt.Sprintf("generated instants are coarser than the reference's: %s", summary)}
			break
		}
	}
	return out, summary
}

// RepeatCases lists the cases a replay runs a second time: those where
// every reference run generated a different UUID or instant, which a
// candidate must vary too.
func RepeatCases(n *model.Noise, order []string) []string {
	var out []string
	for _, name := range order {
		cn := n.Cases[name]
		if cn == nil {
			continue
		}
		for _, e := range cn.Entries {
			if e.Distinct && (e.Class == project.ClassUUID || e.Class == project.ClassTime) {
				out = append(out, name)
				break
			}
		}
	}
	return out
}
