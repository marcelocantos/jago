// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/project"
	"github.com/marcelocantos/jago/oracle/internal/route"
)

// diff is one differing position on a channel.
type diff struct {
	path     []string
	expected any
	actual   any
	note     string
}

// binder checks correlated groups: every position of a group must hold
// one value in the candidate, and two groups whose reference values
// differ must not share a candidate value.
type binder struct {
	val      map[int]string // group → candidate value
	at       map[int]string // group → where it was bound
	refVal   map[int]string
	group    map[string]int // candidate value → group
	hasGroup map[int]bool
}

func newBinder() *binder {
	return &binder{val: map[int]string{}, at: map[int]string{}, refVal: map[int]string{}, group: map[string]int{}, hasGroup: map[int]bool{}}
}

func (b *binder) bind(g int, ref, cand, where, class string) string {
	if b.hasGroup[g] {
		if b.val[g] != cand {
			return fmt.Sprintf("must equal the value generated at %s (%s): the reference uses one value at both", b.at[g], b.val[g])
		}
		return ""
	}
	if g2, ok := b.group[cand]; ok && g2 != g && b.refVal[g2] != ref && distinct(class, ref, b.refVal[g2]) {
		return fmt.Sprintf("the same value appears at %s, where the reference generated a different one: distinct generated values collapsed into one", b.at[g2])
	}
	b.hasGroup[g] = true
	b.val[g] = cand
	b.at[g] = where
	b.refVal[g] = ref
	b.group[cand] = g
	return ""
}

type indexedEntry struct {
	idx int
	e   model.NoiseEntry
}

type noiseIndex struct {
	byPath   map[string][]indexedEntry // channel + path
	entries  []model.NoiseEntry
	unstable []string
}

func indexNoise(n *model.CaseNoise) *noiseIndex {
	idx := &noiseIndex{byPath: map[string][]indexedEntry{}}
	if n == nil {
		return idx
	}
	idx.entries = n.Entries
	for i, e := range n.Entries {
		if e.Kind == model.NoiseUnstable {
			idx.unstable = append(idx.unstable, e.Channel+e.Path)
			continue
		}
		k := e.Channel + "\x00" + e.Path
		idx.byPath[k] = append(idx.byPath[k], indexedEntry{i, e})
	}
	return idx
}

// Generated is a candidate value at a position the reference generated
// (a UUID), for the check across cases.
type Generated struct {
	Channel string
	Path    string
	Ref     string
	Cand    string
	Class   string
}

// caseCheck carries one case's comparison state.
type caseCheck struct {
	order []model.OrderRel
	o     project.Options
	b     *binder
	idx   *noiseIndex
	ref   *model.Case
	cand  *model.Case
	cv    project.Views
	seen  map[int]string // entry index → candidate value (normalised)
	where map[int]string
	gen   []Generated
	// applied records, per noise entry, the check made instead of
	// equality and how loose it was, for the report's leniencies.
	applied map[int]*model.Leniency
	// precision lists the generated instants and their digits, for the
	// replay-wide precision test.
	precision []precisionObs
	// inverted holds instants every sighting of which preceded their
	// window: not differences of their own (another one explains them),
	// but never allowed to pass silently.
	inverted   []diff
	invertedCh []string
	// checks is one outcome per expectation. Each starts undecidable;
	// only an explicit settle confirms it. Seal refuses a pass that
	// still has one open (D49).
	checks []model.Check
}

// open records an expectation. Until settle, it cannot confirm a pass.
func (cc *caseCheck) open(name string) {
	cc.checks = append(cc.checks, model.Check{Name: name, Outcome: model.CheckUndecidable, Note: "not checked"})
}

// settle replaces the open expectation with a difference or an
// undecidable result. It cannot confirm. Confirmation is confirm, which
// requires the evidence that was checked, so a check that falls through
// to settle — including settle(confirmed) — stays undecidable.
func (cc *caseCheck) settle(name, outcome, note string) {
	if outcome == model.CheckConfirmed {
		outcome = model.CheckUndecidable
		if note == "" {
			note = "confirmed without evidence"
		}
	} else if outcome != model.CheckDiffered {
		outcome = model.CheckUndecidable
	}
	for i := range cc.checks {
		if cc.checks[i].Name == name {
			cc.checks[i].Outcome = outcome
			cc.checks[i].Note = note
			return
		}
	}
	cc.checks = append(cc.checks, model.Check{Name: name, Outcome: outcome, Note: note})
}

// confirm records that name held, and the evidence that showed it.
// Empty evidence is not a confirmation.
func (cc *caseCheck) confirm(name, evidence string) {
	evidence = strings.TrimSpace(evidence)
	if evidence == "" {
		cc.settle(name, model.CheckUndecidable, "confirmed without evidence")
		return
	}
	for i := range cc.checks {
		if cc.checks[i].Name == name {
			cc.checks[i].Outcome = model.CheckConfirmed
			cc.checks[i].Note = evidence
			return
		}
	}
	cc.checks = append(cc.checks, model.Check{Name: name, Outcome: model.CheckConfirmed, Note: evidence})
}

// CompareCase compares one case of a candidate with the reference.
func CompareCase(ref, cand *model.Case, noise *model.CaseNoise, o project.Options) model.CaseReport {
	rep, _, _ := compareCase(ref, cand, nil, noise, o)
	return rep
}

// CompareCaseRepeat is CompareCase with the candidate's second run of
// the case, which must generate fresh values where the reference did.
func CompareCaseRepeat(ref, cand, repeat *model.Case, noise *model.CaseNoise, o project.Options) model.CaseReport {
	rep, _, _ := compareCase(ref, cand, repeat, noise, o)
	return rep
}

func compareCase(ref, cand, repeat *model.Case, noise *model.CaseNoise, o project.Options) (rep model.CaseReport, gen []Generated, prec []precisionObs) {
	// Seal runs after the return values are set, so no path can publish
	// a pass that still carries an error or a difference.
	defer func() { rep.Seal() }()
	rep = model.CaseReport{Case: ref.Case, Operation: ref.Operation}
	idx := indexNoise(noise)
	switch {
	case ref.Error != "":
		rep.Result = model.ResultError
		rep.Error = "the reference recording of this case is an error: " + ref.Error
		return rep, nil, nil
	case cand == nil:
		rep.Result = model.ResultError
		rep.Error = "the candidate has no recording of this case"
		return rep, nil, nil
	case cand.Error != "":
		rep.Result = model.ResultError
		rep.Error = "the candidate run could not be judged: " + cand.Error
		return rep, nil, nil
	case repeat != nil && repeat.Error != "":
		rep.Result = model.ResultError
		rep.Error = "the candidate's second run could not be judged: " + repeat.Error
		return rep, nil, nil
	case repeat != nil && len(repeat.Anomalies) > 0:
		rep.Result = model.ResultError
		rep.Error = "the candidate's second SQL record has anomalies: " + strings.Join(repeat.Anomalies, "; ")
		return rep, nil, nil
	case len(ref.Anomalies) > 0:
		rep.Result = model.ResultError
		rep.Error = "the reference SQL record has anomalies: " + strings.Join(ref.Anomalies, "; ")
		return rep, nil, nil
	case len(cand.Anomalies) > 0:
		rep.Result = model.ResultError
		rep.Error = "the candidate SQL record has anomalies: " + strings.Join(cand.Anomalies, "; ")
		return rep, nil, nil
	case bytesMissing(ref, cand) != "":
		rep.Result = model.ResultError
		rep.Error = bytesMissing(ref, cand)
		return rep, nil, nil
	case len(idx.unstable) > 0:
		// An old noise file switched these subtrees off. That is how a
		// missing message once passed; it is not accepted any more.
		rep.Result = model.ResultError
		rep.Error = "the noise file marks " + strings.Join(idx.unstable, ", ") +
			" unstable (not comparable); the reference is not reproducible there. Fix the suite and derive the noise again"
		return rep, nil, nil
	}
	for i, run := range []*model.Case{cand, repeat} {
		if run == nil || run.TxStopStep == nil {
			continue
		}
		step := *run.TxStopStep
		want, got := project.ExplicitTxStarts(ref, step), project.ExplicitTxStarts(run, step)
		if effect := project.ExtraTxStart(want, got); effect != "" {
			rep.Result = model.ResultFail
			note := "replay stopped once the candidate had started more explicit transactions with this first write or row lock than the whole reference step"
			if i == 1 {
				note = "second run: " + note
			}
			rep.Differences = []model.Difference{{Channel: model.ChanTx, Step: ref.StepName(step),
				Path: "/firstEffect", Expected: fmt.Sprintf("%s: %d", effect, want[effect]),
				Actual: fmt.Sprintf("%s: at least %d", effect, got[effect]), Note: note}}
		} else {
			rep.Result = model.ResultError
			rep.Error = "a partial candidate recording does not establish a transaction difference against this reference"
		}
		return rep, nil, nil
	}
	rv, cv := project.Project(ref, o), project.Project(cand, o)
	cc := &caseCheck{o: o, b: newBinder(), idx: idx, ref: ref, cand: cand, cv: cv, seen: map[int]string{}, where: map[int]string{},
		applied: map[int]*model.Leniency{}}
	if noise != nil {
		cc.order = noise.Order
	}
	perCh := map[string][]diff{}
	for _, ch := range model.Channels {
		var diffs []diff
		project.Walk(nil, any(rv[ch]), any(cv[ch]), func(path []string, a, c any, p project.Presence, shape bool) {
			ps := project.PathString(path)
			if p != project.Both || shape {
				note := "shape differs"
				switch p {
				case project.OnlyRef:
					note = "missing in the candidate"
				case project.OnlyOther:
					note = "not in the reference"
				}
				diffs = append(diffs, diff{path: path, expected: a, actual: c, note: note})
				return
			}
			if note, ok := cc.leaf(idx.byPath[ch+"\x00"+ps], a, c, ch+ps); !ok {
				diffs = append(diffs, diff{path: path, expected: a, actual: c, note: note})
			}
		})
		diffs = append(diffs, cc.plausibility(ch)...)
		if repeat != nil {
			diffs = append(diffs, cc.repeatCheck(ch, repeat)...)
		}
		perCh[ch] = diffs
	}
	// Order relations are judged once every channel has been read. A
	// value on a later channel is not missing just because this channel
	// was walked first.
	for ch, ds := range cc.orderDiffs() {
		perCh[ch] = append(perCh[ch], ds...)
	}
	for _, ch := range model.Channels {
		diffs := perCh[ch]
		if len(diffs) == 0 {
			continue
		}
		d := headline(diffs)
		item, _ := strconv.Atoi(d.path[0])
		out := model.Difference{
			Channel:  ch,
			Index:    item,
			Path:     project.PathString(d.path[1:]),
			Expected: d.expected,
			Actual:   d.actual,
			More:     len(diffs) - 1,
			Note:     d.note,
			Step:     stepOfItem(rv[ch], cv[ch], item),
		}
		if len(d.path) == 1 {
			out.Path = ""
		}
		if ch == model.ChanSQL && strings.HasSuffix(out.Path, "reads") {
			out.Detail = map[string]any{
				"expectedReads": readsOf(ref, out.Step),
				"actualReads":   readsOf(cand, out.Step),
			}
		}
		rep.Differences = append(rep.Differences, out)
	}
	if len(rep.Differences) == 0 && len(cc.inverted) > 0 {
		d := cc.inverted[0]
		item, _ := strconv.Atoi(d.path[0])
		ch := cc.invertedCh[0]
		rep.Differences = append(rep.Differences, model.Difference{Channel: ch, Index: item, Path: project.PathString(d.path[1:]),
			Expected: d.expected, Actual: d.actual, Note: d.note, Step: stepOfItem(rv[ch], cv[ch], item), More: len(cc.inverted) - 1})
	}
	wd, wl, werr := WorkflowReport(ref, cand, noise)
	if werr != "" {
		rep.Result = model.ResultError
		rep.Error = werr
		return rep, nil, nil
	}
	rep.Differences = append(rep.Differences, wd...)
	rep.Info = append(headerInfo(ref, cand, o), sessionInfo(ref, cand)...)
	rep.Lenient = append(lenient(ref, idx, o), wl...)
	rep.Leniencies = cc.leniencies(repeat != nil)
	rep.Result = model.ResultPass
	if len(rep.Differences) > 0 {
		rep.Result = model.ResultFail
	}
	// Coverage is judged after the comparison, so the differences of a
	// case that covers nothing are still listed; the case is an error.
	rep.Dispatched, rep.Covered = Coverage(cand)
	if msg := operationError(ref, cand, rep.Dispatched, rep.Covered); msg != "" {
		rep.Result = model.ResultError
		rep.Error = msg
	}
	rep.Checks = cc.checks
	rep.Expectations = len(cc.checks)
	return rep, cc.gen, cc.precision
}

// leaf compares one leaf under the noise entries for its path.
func (cc *caseCheck) leaf(entries []indexedEntry, a, c any, where string) (string, bool) {
	if len(entries) == 0 {
		if project.Equal(a, c, cc.o.NumbersByValue) {
			return "", true
		}
		return "", false
	}
	as, aok := project.LeafString(a)
	cs, cok := project.LeafString(c)
	for _, ie := range entries {
		e := ie.e
		if e.Token >= 0 {
			continue
		}
		if !aok || !cok {
			if fmt.Sprintf("%T", a) != fmt.Sprintf("%T", c) {
				return "a varying value changed its type", false
			}
			return "", true
		}
		at, ct := project.Tokenize(as), project.Tokenize(cs)
		if len(at) == 1 && (len(ct) != 1 || at[0].Class != ct[0].Class) {
			return fmt.Sprintf("a generated %s became %q", at[0].Class, cs), false
		}
		if !keepsFixed(e.Fixed, as, cs) {
			return fmt.Sprintf("a varying word's constant part changed: %q became %q", as, cs), false
		}
		return cc.noisy(ie, project.NormalizeLeaf(as), project.NormalizeLeaf(cs), where)
	}
	if !aok || !cok {
		return "", project.Equal(a, c, cc.o.NumbersByValue)
	}
	at, ct := project.Tokenize(as), project.Tokenize(cs)
	if len(at) != len(ct) {
		return "", false
	}
	byToken := map[int]indexedEntry{}
	for _, ie := range entries {
		byToken[ie.e.Token] = ie
	}
	for i := range at {
		ie, noisy := byToken[i]
		if !noisy {
			if at[i].Text != ct[i].Text {
				return "", false
			}
			continue
		}
		if at[i].Class != ct[i].Class {
			return fmt.Sprintf("a generated %s became a %s", at[i].Class, ct[i].Class), false
		}
		if !keepsFixed(ie.e.Fixed, at[i].Text, ct[i].Text) {
			return fmt.Sprintf("a varying word's constant part changed: %q became %q", at[i].Text, ct[i].Text), false
		}
		if msg, ok := cc.noisy(ie, project.NormalizeToken(at[i]), project.NormalizeToken(ct[i]), fmt.Sprintf("%s#%d", where, i)); !ok {
			return msg, false
		}
	}
	return "", true
}

// keepsFixed checks a varying word against the parts every reference run
// kept (D56): the same parts, each fixed one unchanged, each varying one
// still digits or still not.
func keepsFixed(fixed []string, ref, cand string) bool {
	if len(fixed) == 0 {
		return true
	}
	rs, cs := project.Segments(ref), project.Segments(cand)
	if len(rs) != len(fixed) || len(cs) != len(fixed) {
		return false
	}
	for i, f := range fixed {
		if f != "" && cs[i] != f {
			return false
		}
		if f == "" && project.IsDigit(rs[i][0]) != project.IsDigit(cs[i][0]) {
			return false
		}
	}
	return true
}

// noisy checks one varying value: correlation, and what can be checked
// at once about its plausibility (a UUID's version). Windows and
// orderings are checked per channel afterwards.
func (cc *caseCheck) noisy(ie indexedEntry, ref, cand, where string) (string, bool) {
	e := ie.e
	cc.seen[ie.idx] = cand
	cc.where[ie.idx] = where
	if e.Class == project.ClassUUID {
		if e.Version != "" && (len(cand) != 36 || cand[14:15] != e.Version) {
			return fmt.Sprintf("a generated UUID of version %s became %q", e.Version, cand), false
		}
		cc.gen = append(cc.gen, Generated{Channel: e.Channel, Path: where, Ref: ref, Cand: cand, Class: e.Class})
	}
	group := e.Group
	if e.Kind != model.NoiseCorrelate {
		// A masked value has no partner, but two different generated
		// values must still not collapse into one.
		group = -1 - ie.idx
		if e.Class != project.ClassUUID && e.Class != project.ClassTime {
			return "", true
		}
	}
	if msg := cc.b.bind(group, ref, cand, where, e.Class); msg != "" {
		return msg, false
	}
	return "", true
}

// plausibility checks a channel's generated instants against the
// candidate's own clock. Order relations are checked afterwards, once
// every channel has been read.
func (cc *caseCheck) plausibility(ch string) []diff {
	var out []diff
	pathOf := func(i int) []string {
		return strings.Split(strings.TrimPrefix(cc.idx.entries[i].Path, "/"), "/")
	}
	for i, e := range cc.idx.entries {
		if e.Channel != ch || e.Class != project.ClassTime {
			continue
		}
		name := fmt.Sprintf("instant %s%s#%d", e.Channel, e.Path, i)
		cc.open(name)
		v, ok := cc.seen[i]
		if !ok {
			cc.settle(name, model.CheckUndecidable, "the candidate has no value at this generated position")
			continue
		}
		if d, bad := cc.instant(i, v, name); bad {
			d.path = pathOf(i)
			out = append(out, d)
		}
	}
	return out
}

// orderDiffs checks the relations every reference run agreed on. It runs
// after every channel, so a value that lives on a later channel is
// present when the relation is judged. A value that is still absent is
// missing evidence, not a skipped check.
func (cc *caseCheck) orderDiffs() map[string][]diff {
	out := map[string][]diff{}
	pathOf := func(i int) []string {
		return strings.Split(strings.TrimPrefix(cc.idx.entries[i].Path, "/"), "/")
	}
	for _, r := range cc.order {
		ea, eb := cc.idx.entries[r.A], cc.idx.entries[r.B]
		name := fmt.Sprintf("order %d %s %d", r.A, r.Rel, r.B)
		cc.open(name)
		va, oka := cc.seen[r.A]
		vb, okb := cc.seen[r.B]
		if !oka || !okb {
			cc.settle(name, model.CheckUndecidable, "a generated value in this relation is missing")
			continue
		}
		x, ok1 := orderable(ea.Class, va)
		y, ok2 := orderable(eb.Class, vb)
		if !ok1 || !ok2 {
			cc.settle(name, model.CheckUndecidable, "a generated value in this relation is not ordered")
			continue
		}
		cmp := x.Cmp(y)
		holds := false
		switch r.Rel {
		case "<":
			holds = cmp < 0
		case "=":
			holds = cmp == 0
		case "+":
			holds = new(big.Rat).Sub(y, x).Cmp(new(big.Rat).SetInt64(r.DeltaNs)) == 0
		default:
			cc.settle(name, model.CheckUndecidable, "unknown order relation "+r.Rel)
			continue
		}
		if holds {
			cc.confirm(name, fmt.Sprintf("%s %s %s", va, r.Rel, vb))
			continue
		}
		var d diff
		if r.Rel == "+" {
			note := "every reference run separated these generated instants by the same amount"
			cc.settle(name, model.CheckDiffered, note)
			d = diff{path: pathOf(r.A),
				expected: fmt.Sprintf("the value at %s%s exactly %s later than this one", eb.Channel, eb.Path, time.Duration(r.DeltaNs)),
				actual:   fmt.Sprintf("%s vs %s", va, vb),
				note:     note}
		} else {
			note := "every reference run ordered these generated values this way (a constant clock or a reused counter breaks it)"
			cc.settle(name, model.CheckDiffered, note)
			d = diff{path: pathOf(r.A), expected: fmt.Sprintf("a value %s the value at %s%s", r.Rel, eb.Channel, eb.Path),
				actual: fmt.Sprintf("%s vs %s", va, vb), note: note}
		}
		out[ea.Channel] = append(out[ea.Channel], d)
	}
	return out
}

// distinct says whether two reference values were meaningfully
// different: any two UUIDs; instants at least a second apart (two
// clock readings a microsecond apart may coincide in another runtime).
func distinct(class, a, b string) bool {
	if class != project.ClassTime {
		return a != b
	}
	x, ok1 := InstantOf(a)
	y, ok2 := InstantOf(b)
	if !ok1 || !ok2 {
		return a != b
	}
	d := x.Sub(y)
	return d >= time.Second || d <= -time.Second
}

// fieldRank orders the fields of an item by how much a difference there
// tells a reader; the report leads with the most telling one.
var fieldRank = map[string]int{
	"transport": 1, "status": 2, "induced": 3, "fired": 4, "outcome": 5, "implicit": 6, "isolation": 7,
	"sql": 8, "kind": 9, "result": 10, "params": 11, "reads": 12, "effects": 13,
	"topic": 14, "partition": 15, "key": 16, "stub": 17, "method": 18, "path": 19, "answered": 20,
	"table": 21, "columns": 22, "headers": 23, "body": 24, "value": 25, "row": 26, "rows": 27,
}

// headline picks, within the first diverging item, the most telling
// difference.
func headline(diffs []diff) diff {
	best := diffs[0]
	rank := func(d diff) int {
		if len(d.path) < 2 {
			return 0 // the whole item
		}
		if r, ok := fieldRank[d.path[1]]; ok {
			return r
		}
		return 100
	}
	for _, d := range diffs[1:] {
		if d.path[0] != best.path[0] {
			break
		}
		if rank(d) < rank(best) {
			best = d
		}
	}
	return best
}

func stepOfItem(ref, cand []any, i int) string {
	for _, items := range [][]any{ref, cand} {
		if i < len(items) {
			if m, ok := items[i].(map[string]any); ok {
				if s, ok := m["step"].(string); ok {
					return s
				}
				if s, ok := m["table"].(string); ok {
					return "table " + s
				}
			}
		}
	}
	return ""
}

func readsOf(c *model.Case, step string) []string {
	var out []string
	for _, st := range c.SQL {
		if c.StepName(st.Step) == step && pgwire.Kind(st.Kind) == pgwire.KindRead {
			out = append(out, st.SQL)
		}
	}
	return out
}

// uncomparedHeaders are never worth reporting.
var uncomparedHeaders = map[string]bool{
	"Date": true, "Content-Length": true, "Keep-Alive": true, "Connection": true, "Transfer-Encoding": true,
}

// headerInfo lists differences in response headers outside the contract
// set. They do not fail a case.
func headerInfo(ref, cand *model.Case, o project.Options) []model.Difference {
	var out []model.Difference
	for i := 0; i < len(ref.HTTP) && i < len(cand.HTTP); i++ {
		rh, ch := ref.HTTP[i].Headers, cand.HTTP[i].Headers
		names := map[string]bool{}
		for k := range rh {
			names[k] = true
		}
		for k := range ch {
			names[k] = true
		}
		var keys []string
		for k := range names {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			k = http.CanonicalHeaderKey(k)
			if project.ComparedHeader(k, o) || uncomparedHeaders[k] {
				continue
			}
			rv, rok := rh[k]
			cv, cok := ch[k]
			if rok && cok && rv == cv {
				continue
			}
			d := model.Difference{Channel: model.ChanHTTP, Step: ref.StepName(ref.HTTP[i].Step), Index: i, Path: "/headers/" + k, Note: "header not compared (information only)"}
			if rok {
				d.Expected = rv
			}
			if cok {
				d.Actual = cv
			}
			out = append(out, d)
		}
	}
	return out
}

// sessionInfo reports differences in the session settings the drivers
// sent at connection start (time zone, date style, search path). They
// are not compared: drivers differ in what they send by default. They
// are shown, because a setting can change results.
func sessionInfo(ref, cand *model.Case) []model.Difference {
	keys := []string{"TimeZone", "DateStyle", "search_path", "options", "IntervalStyle", "client_encoding"}
	settings := func(c *model.Case) map[string]string {
		out := map[string]string{}
		for _, s := range c.Sessions {
			for _, k := range keys {
				if v, ok := s[k]; ok {
					out[k] = v
				}
			}
		}
		return out
	}
	a, b := settings(ref), settings(cand)
	var out []model.Difference
	for _, k := range keys {
		if a[k] != b[k] {
			out = append(out, model.Difference{Channel: model.ChanSQL, Path: "/session/" + k, Expected: a[k], Actual: b[k],
				Note: "connection start-up setting (information only; the SQL a setting changes is compared)"})
		}
	}
	return out
}

// lenient lists what this case's comparison did not check, or checked
// loosely, so a pass is read for what it is.
func lenient(ref *model.Case, idx *noiseIndex, o project.Options) []string {
	var out []string
	if ref.SQLMode == "writes" {
		out = append(out, "plain reads compared only as a count per step, not by text and bind values (sqlMode: writes)")
	}
	if o.NumbersByValue {
		out = append(out, "numbers compared by value, scale ignored (numbers: value)")
	}
	if !o.CompareStartup {
		out = append(out, "SQL run before the first step not compared (compareStartup: false)")
	}
	counts := map[string]int{}
	unbounded := 0
	for _, e := range idx.entries {
		counts[e.Class]++
		switch e.Class {
		case project.ClassUUID:
		case project.ClassTime:
			if e.Lo == nil {
				unbounded++
			}
		case project.ClassNum, "value":
			if e.Kind != model.NoiseCorrelate {
				unbounded++
			}
		default:
			if e.Kind != model.NoiseCorrelate {
				unbounded++
			}
		}
	}
	if n := len(idx.entries); n > 0 {
		var parts []string
		for _, k := range model.SortedKeys(counts) {
			parts = append(parts, fmt.Sprintf("%d %s", counts[k], k))
		}
		out = append(out, fmt.Sprintf("%d varying positions compared by plausibility, not value (%s)", n, strings.Join(parts, ", ")))
	}
	if unbounded > 0 {
		out = append(out, fmt.Sprintf("%d of them checked only for their kind of value (no window, version or partner to check against)", unbounded))
	}
	if len(ref.Housekeeping) > 0 {
		out = append(out, fmt.Sprintf("%d driver housekeeping statements not compared", len(ref.Housekeeping)))
	}
	return out
}

// Coverage lists the requests a run dispatched and those that match its
// declared operation. A request the oracle did not send (a capture it
// needed was missing) is not dispatched.
func Coverage(c *model.Case) (dispatched, covered []string) {
	op, err := route.Parse(c.Operation)
	seen := map[string]bool{}
	for _, ex := range c.HTTP {
		if strings.HasPrefix(ex.TransportError, "not sent") {
			continue
		}
		path := ex.Path
		if i := strings.IndexAny(path, "?#"); i >= 0 {
			path = path[:i]
		}
		r := ex.Method + " " + path
		if seen[r] {
			continue
		}
		seen[r] = true
		dispatched = append(dispatched, r)
		if err == nil && op.Matches(ex.Method, path) {
			covered = append(covered, r)
		}
	}
	return dispatched, covered
}

// operationError names a case whose declared operation is not what it
// sent: its pass would claim coverage of an operation it never called.
func operationError(ref, cand *model.Case, dispatched, covered []string) string {
	if _, err := route.Parse(cand.Operation); err != nil {
		return "the case's operation cannot be matched against its requests: " + err.Error()
	}
	if len(covered) == 0 {
		return fmt.Sprintf("the case declares operation %s, but no request the candidate sent matches it (sent: %s): it does not cover that operation",
			cand.Operation, strings.Join(dispatched, ", "))
	}
	if _, refCovered := Coverage(ref); len(refCovered) == 0 {
		return fmt.Sprintf("the case declares operation %s, but no request the reference run sent matches it", ref.Operation)
	}
	return ""
}

// CompareArgs are the inputs of a whole comparison.
type CompareArgs struct {
	Suite     string
	Reference string
	Candidate string
	Ref       map[string]*model.Case
	RefOrder  []string
	Cand      map[string]*model.Case
	// Repeat holds the candidate's second run of the cases with generated
	// values (nil: none was made, and the report says so).
	Repeat    map[string]*model.Case
	RepeatDir string
	Noise     *model.Noise
	Options   project.Options
}

// Limits are what the oracle cannot observe in any case; every report
// carries them, so a pass is read against them.
var Limits = []string{
	"in-process state (caches, sessions, pools), logs, metrics, timing and latency: seen only through what they change on a compared channel",
	"database work after the service stops, outbound calls to anything but a declared HTTP stub, non-HTTP protocols, HTTPS, other brokers",
	"connection numbers, prepared-statement names, and whether a statement used the simple or extended protocol (a statement with its values written into its text differs by text)",
	"the kind of a transport failure beyond refused, closed without an answer, or timed out",
	"interleavings other than the one each parallel group took and the ones held schedules fix",
	"work the service schedules more than timeouts.settleQuiet after its last observed activity (the service is stopped)",
}

// Compare compares every reference case.
func Compare(a *CompareArgs) *model.Report {
	rep := &model.Report{Tool: "jago-oracle", Suite: a.Suite, Reference: a.Reference, Candidate: a.Candidate,
		Repeat: a.RepeatDir, Limits: Limits}
	if len(a.RefOrder) == 0 {
		// Nothing was compared. That is not a pass.
		cr := model.CaseReport{Result: model.ResultError, Error: "the reference has no cases"}
		cr.Seal()
		rep.Cases = []model.CaseReport{cr}
		rep.Result = model.ResultError
		rep.Errors = 1
		return rep
	}
	seen := map[string]crossSeen{}
	precision := map[string][]precisionObs{}
	for _, name := range a.RefOrder {
		var n *model.CaseNoise
		if a.Noise != nil {
			n = a.Noise.Cases[name]
		}
		var cr model.CaseReport
		if a.Noise != nil && a.Noise.Errors[name] != "" {
			cr = model.CaseReport{Case: name, Operation: a.Ref[name].Operation, Result: model.ResultError,
				Error: "noise could not be derived for this case: " + a.Noise.Errors[name]}
		} else if a.Noise != nil && n == nil {
			cr = model.CaseReport{Case: name, Operation: a.Ref[name].Operation, Result: model.ResultError,
				Error: "the noise file has no entry for this case"}
		} else {
			var gen []Generated
			var prec []precisionObs
			var repeat *model.Case
			if a.Repeat != nil {
				repeat = a.Repeat[name]
			}
			cr, gen, prec = compareCase(a.Ref[name], a.Cand[name], repeat, n, a.Options)
			precision[name] = prec
			if d := crossCase(seen, name, gen); d != nil && cr.Result == model.ResultPass {
				cr.Differences = append(cr.Differences, *d)
				cr.Result = model.ResultFail
			}
		}
		rep.Cases = append(rep.Cases, cr)
	}
	rep.CandidateIdentity = identities(rep, a)
	diffs, summary := precisionDiffs(precision, a.RefOrder)
	rep.Precision = summary
	for i := range rep.Cases {
		cr := &rep.Cases[i]
		if d, ok := diffs[cr.Case]; ok && cr.Result != model.ResultError {
			segs := strings.SplitN(strings.TrimPrefix(d.Path, "/"), "/", 2)
			d.Index, _ = strconv.Atoi(segs[0])
			if ref := a.Ref[cr.Case]; ref != nil {
				var cand []any
				if c := a.Cand[cr.Case]; c != nil {
					cand = project.Project(c, a.Options)[d.Channel]
				}
				d.Step = stepOfItem(project.Project(ref, a.Options)[d.Channel], cand, d.Index)
			}
			d.Path = ""
			if len(segs) == 2 {
				d.Path = "/" + segs[1]
			}
			cr.Differences = append(cr.Differences, d)
			cr.Result = model.ResultFail
		}
		cr.Seal()
		switch cr.Result {
		case model.ResultPass:
			rep.Passed++
		case model.ResultFail:
			rep.Failed++
		default:
			rep.Errors++
		}
	}
	switch {
	case rep.Errors > 0:
		rep.Result = model.ResultError
	case rep.Failed > 0:
		rep.Result = model.ResultFail
	default:
		rep.Result = model.ResultPass
	}
	return rep
}

// identities records each case's candidate build identity and returns
// the report's: the identity every candidate run gave (the second runs
// included). A case whose run gave none, or another, while some run gave
// one, makes every case an error: the report would otherwise judge two
// builds under one name. No identity anywhere leaves the report without
// one.
func identities(rep *model.Report, a *CompareArgs) string {
	ids := map[string][]string{}
	for i := range rep.Cases {
		cr := &rep.Cases[i]
		c := a.Cand[cr.Case]
		if c != nil {
			cr.CandidateIdentity = c.CandidateIdentity
		}
		ids[cr.CandidateIdentity] = append(ids[cr.CandidateIdentity], cr.Case)
		if r := a.Repeat[cr.Case]; r != nil && r.CandidateIdentity != cr.CandidateIdentity {
			ids[r.CandidateIdentity] = append(ids[r.CandidateIdentity], cr.Case+" (second run)")
		}
	}
	if len(ids) == 0 || (len(ids) == 1 && ids[""] != nil) {
		return ""
	}
	if len(ids) == 1 {
		for id := range ids {
			return id
		}
	}
	// More than one: no case of the replay can be attributed to a build.
	var parts []string
	for _, id := range model.SortedKeys(ids) {
		shown := id
		if shown == "" {
			shown = "(none)"
		}
		parts = append(parts, fmt.Sprintf("%s: %s", shown, strings.Join(ids[id], ", ")))
	}
	msg := "the candidate's build identity differs between runs of this replay (" + strings.Join(parts, "; ") + "): the report cannot be attributed to one build"
	for i := range rep.Cases {
		cr := &rep.Cases[i]
		cr.Result = model.ResultError
		if cr.Error == "" {
			cr.Error = msg
		} else {
			cr.Error += "; " + msg
		}
	}
	return ""
}

type crossSeen struct {
	caseName string
	ref      string
	where    string
}

// crossCase checks that generated UUIDs differ between cases as the
// reference's did: a candidate that returns one constant id in every
// case passes each case alone.
func crossCase(seen map[string]crossSeen, name string, gen []Generated) *model.Difference {
	var found *model.Difference
	for _, g := range gen {
		prev, ok := seen[g.Cand]
		if ok && prev.caseName != name && prev.ref != g.Ref && found == nil {
			found = &model.Difference{Channel: g.Channel, Path: strings.TrimPrefix(g.Path, g.Channel),
				Expected: "a UUID not generated in another case", Actual: g.Cand,
				Note: fmt.Sprintf("case %s generated the same UUID at %s; the reference generated distinct ones", prev.caseName, prev.where)}
		}
		if !ok {
			seen[g.Cand] = crossSeen{caseName: name, ref: g.Ref, where: g.Path}
		}
	}
	return found
}

// bytesMissing names a JSON body one run kept the bytes of and the other
// did not: a recording made before D54 cannot be compared byte for byte
// with one made after, and is recorded again rather than judged on less.
func bytesMissing(ref, cand *model.Case) string {
	kept := func(c *model.Case) []bool {
		var out []bool
		add := func(b model.Body) {
			if b.Kind == "json" {
				out = append(out, b.Raw != "")
			}
		}
		for _, ex := range c.HTTP {
			add(ex.RequestBody)
			add(ex.Body)
		}
		for _, o := range c.Outbound {
			add(o.Body)
		}
		for _, m := range c.Messages {
			add(m.Value)
		}
		return out
	}
	r, k := kept(ref), kept(cand)
	for i := 0; i < len(r) && i < len(k); i++ {
		switch {
		case !r[i] && k[i]:
			return "the reference was recorded before JSON bodies kept their bytes (D54) and the candidate's were: record the reference again"
		case r[i] && !k[i]:
			return "the candidate was recorded without its JSON bodies' bytes (D54) and the reference with them: record it again"
		}
	}
	return ""
}
