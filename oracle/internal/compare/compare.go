// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/project"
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

func (b *binder) bind(g int, ref, cand, where string) string {
	if b.hasGroup[g] {
		if b.val[g] != cand {
			return fmt.Sprintf("must equal the value generated at %s (%s): the reference uses one value at both", b.at[g], b.val[g])
		}
		return ""
	}
	if g2, ok := b.group[cand]; ok && g2 != g && b.refVal[g2] != ref {
		return fmt.Sprintf("the same value appears at %s, where the reference had a different generated value", b.at[g2])
	}
	b.hasGroup[g] = true
	b.val[g] = cand
	b.at[g] = where
	b.refVal[g] = ref
	b.group[cand] = g
	return ""
}

type noiseIndex struct {
	byPath   map[string][]model.NoiseEntry // channel + path
	unstable map[string][]string           // channel → paths
}

func indexNoise(n *model.CaseNoise) *noiseIndex {
	idx := &noiseIndex{byPath: map[string][]model.NoiseEntry{}, unstable: map[string][]string{}}
	if n == nil {
		return idx
	}
	for _, e := range n.Entries {
		if e.Kind == model.NoiseUnstable {
			idx.unstable[e.Channel] = append(idx.unstable[e.Channel], e.Path)
			continue
		}
		k := e.Channel + "\x00" + e.Path
		idx.byPath[k] = append(idx.byPath[k], e)
	}
	return idx
}

func (n *noiseIndex) isUnstable(ch, path string) bool {
	for _, u := range n.unstable[ch] {
		if project.Under(path, u) {
			return true
		}
	}
	return false
}

// CompareCase compares one case of a candidate with the reference.
func CompareCase(ref, cand *model.Case, noise *model.CaseNoise, o project.Options) model.CaseReport {
	rep := model.CaseReport{Case: ref.Case, Operation: ref.Operation}
	switch {
	case ref.Error != "":
		rep.Result = model.ResultError
		rep.Error = "the reference recording of this case is an error: " + ref.Error
		return rep
	case cand == nil:
		rep.Result = model.ResultError
		rep.Error = "the candidate has no recording of this case"
		return rep
	case cand.Error != "":
		rep.Result = model.ResultError
		rep.Error = "the candidate run could not be judged: " + cand.Error
		return rep
	case len(ref.Anomalies) > 0:
		rep.Result = model.ResultError
		rep.Error = "the reference SQL record has anomalies: " + strings.Join(ref.Anomalies, "; ")
		return rep
	case len(cand.Anomalies) > 0:
		rep.Result = model.ResultError
		rep.Error = "the candidate SQL record has anomalies: " + strings.Join(cand.Anomalies, "; ")
		return rep
	}
	idx := indexNoise(noise)
	rv, cv := project.Project(ref, o), project.Project(cand, o)
	b := newBinder()
	for _, ch := range model.Channels {
		var diffs []diff
		project.Walk(nil, any(rv[ch]), any(cv[ch]), func(path []string, a, c any, p project.Presence, shape bool) {
			ps := project.PathString(path)
			if idx.isUnstable(ch, ps) {
				return
			}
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
			if note, ok := leafMatches(b, idx.byPath[ch+"\x00"+ps], a, c, ch+ps); !ok {
				diffs = append(diffs, diff{path: path, expected: a, actual: c, note: note})
			}
		})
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
	rep.Info = headerInfo(ref, cand, o)
	rep.Result = model.ResultPass
	if len(rep.Differences) > 0 {
		rep.Result = model.ResultFail
	}
	return rep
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

// leafMatches compares one leaf under the noise entries for its path.
func leafMatches(b *binder, entries []model.NoiseEntry, a, c any, where string) (string, bool) {
	if len(entries) == 0 {
		if project.LeafEqual(a, c) {
			return "", true
		}
		return "", false
	}
	as, aok := project.LeafString(a)
	cs, cok := project.LeafString(c)
	for _, e := range entries {
		if e.Token >= 0 {
			continue
		}
		if e.Kind == model.NoiseMask {
			return "", true
		}
		if !aok || !cok {
			return "a correlated value is not a scalar", false
		}
		if msg := b.bind(e.Group, project.NormalizeLeaf(as), project.NormalizeLeaf(cs), where); msg != "" {
			return msg, false
		}
		return "", true
	}
	// Token-level noise.
	if !aok || !cok {
		return "", project.LeafEqual(a, c)
	}
	at, ct := project.Tokenize(as), project.Tokenize(cs)
	if len(at) != len(ct) {
		return "", false
	}
	byToken := map[int]model.NoiseEntry{}
	for _, e := range entries {
		byToken[e.Token] = e
	}
	for i := range at {
		e, noisy := byToken[i]
		if !noisy {
			if at[i].Text != ct[i].Text {
				return "", false
			}
			continue
		}
		if at[i].Class != ct[i].Class {
			return fmt.Sprintf("a generated %s became a %s", at[i].Class, ct[i].Class), false
		}
		if e.Kind == model.NoiseCorrelate {
			if msg := b.bind(e.Group, project.NormalizeToken(at[i]), project.NormalizeToken(ct[i]), fmt.Sprintf("%s#%d", where, i)); msg != "" {
				return msg, false
			}
		}
	}
	return "", true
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
	contract := map[string]bool{}
	for _, h := range o.ContractHeaders {
		contract[h] = true
	}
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
			if contract[k] || uncomparedHeaders[k] {
				continue
			}
			rv, rok := rh[k]
			cv, cok := ch[k]
			if rok && cok && rv == cv {
				continue
			}
			d := model.Difference{Channel: model.ChanHTTP, Step: ref.StepName(ref.HTTP[i].Step), Index: i, Path: "/headers/" + k, Note: "header outside the contract set (information only)"}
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

// CompareArgs are the inputs of a whole comparison.
type CompareArgs struct {
	Suite     string
	Reference string
	Candidate string
	Ref       map[string]*model.Case
	RefOrder  []string
	Cand      map[string]*model.Case
	Noise     *model.Noise
	Options   project.Options
}

// Compare compares every reference case.
func Compare(a *CompareArgs) *model.Report {
	rep := &model.Report{Tool: "jago-oracle", Suite: a.Suite, Reference: a.Reference, Candidate: a.Candidate}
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
			cr = CompareCase(a.Ref[name], a.Cand[name], n, a.Options)
		}
		switch cr.Result {
		case model.ResultPass:
			rep.Passed++
		case model.ResultFail:
			rep.Failed++
		default:
			rep.Errors++
		}
		rep.Cases = append(rep.Cases, cr)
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
