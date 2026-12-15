// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

// MinLead is the minimum observed lead of a related SQL event in every
// reference run before it can tighten the lower bound (D36).
const MinLead = 100 * time.Microsecond

type event struct {
	ref model.EventRef
	at  time.Time
}

// clockFns are SQL that reads a clock. A match only in a WHERE predicate
// is not a producer of a later value: the call did not supply it.
var clockFns = []string{
	"clock_timestamp(",
	"statement_timestamp(",
	"transaction_timestamp(",
	"current_timestamp",
	"timeofday(",
	"now(",
}

// clockProduces reports whether sql reads a clock outside a WHERE
// predicate, so the statement can be the source of a generated instant.
func clockProduces(sql string) bool {
	s := strings.ToLower(sql)
	head := s
	for _, sep := range []string{" where ", "\nwhere ", "\twhere "} {
		if i := strings.Index(s, sep); i >= 0 && i < len(head) {
			head = s[:i]
		}
	}
	for _, fn := range clockFns {
		if strings.Contains(head, fn) {
			return true
		}
	}
	return false
}

// paramHas reports whether the client sent value as a bind parameter.
// That statement did not generate the instant; the client already had it.
func paramHas(st model.Statement, value string) bool {
	if value == "" {
		return false
	}
	for _, p := range st.Params {
		if strings.Contains(p, value) {
			return true
		}
	}
	return false
}

// producesTime reports whether st can be the source of value: a
// successful clock call, and the client did not bind value into it.
func producesTime(st model.Statement, value string) bool {
	if st.Error != "" || st.Skipped || st.Incomplete || len(st.Tags) == 0 {
		return false
	}
	if paramHas(st, value) {
		return false
	}
	return clockProduces(st.SQL)
}

// badStatementTime is set when a statement in the anchor step carries a
// time that is not a real instant. An empty time is untimed, not evidence.
func badStatementTime(c *model.Case, anchor int) string {
	if anchor < 0 || anchor >= len(c.Steps) {
		return ""
	}
	for _, st := range c.SQL {
		if st.Step != anchor || st.At == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339Nano, st.At); err != nil {
			return "a statement time is not a real instant: " + st.At
		}
	}
	return ""
}

// causalEvents contains only a clock call that can be the source of the
// value, in the transaction that first bound it, before that bind.
// Temporal order alone is not a dependency (D47): a locking read that
// merely happened earlier does not bound the instant. The string is set
// when a statement time in the step cannot be read. Ordinals count every
// statement of the step, including one whose time is empty.
// A group step represents multiple requests, so step membership alone
// cannot establish their order or which request generated the value.
func causalEvents(c *model.Case, views project.Views, members []NoisePos, anchor int, value string) ([]event, string) {
	if anchor < 0 || anchor >= len(c.Steps) {
		return nil, ""
	}
	if bad := badStatementTime(c, anchor); bad != "" {
		return nil, bad
	}
	if c.Steps[anchor].Parallel || c.Steps[anchor].Kind == "group" {
		return nil, ""
	}
	items := views[model.ChanSQL]
	binds := map[int]bool{}
	for _, m := range members {
		if m.Channel != model.ChanSQL {
			continue
		}
		item, path, _ := strings.Cut(strings.TrimPrefix(m.Path, "/"), "/")
		if !strings.HasPrefix(path, "params/") {
			continue
		}
		i, err := strconv.Atoi(item)
		if err != nil || i < 0 || i >= len(items) {
			continue
		}
		if got, ok := valueAt(items, m.Path, m.Token); !ok || got != value {
			continue
		}
		if v, ok := items[i].(map[string]any); ok {
			if seq, ok := v[project.StatementSeq].(int); ok {
				binds[seq] = true
			}
		}
	}
	var bind *model.Statement
	for i := range c.SQL {
		st := &c.SQL[i]
		if st.Step == anchor && binds[st.Seq] && (bind == nil || st.Seq < bind.Seq) {
			bind = st
		}
	}
	if bind == nil || bind.Tx <= 0 || bind.Skipped {
		return nil, ""
	}

	var out []event
	ordinal := 0
	for _, st := range c.SQL {
		if st.Step != anchor {
			continue
		}
		produces := producesTime(st, value) && st.Seq < bind.Seq && st.Tx == bind.Tx && st.Conn == bind.Conn
		if produces && st.At == "" {
			return nil, "a statement that can produce this instant has no time"
		}
		if st.At == "" {
			ordinal++
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, st.At)
		if err != nil {
			return nil, "a statement time is not a real instant: " + st.At
		}
		if produces {
			out = append(out, event{model.EventRef{Channel: model.ChanSQL, Step: anchor, Ordinal: ordinal, Text: st.SQL}, at})
		}
		ordinal++
	}
	return out, ""
}

func stepLabel(c *model.Case, step int) string {
	if step < 0 {
		return "start-up"
	}
	return "step " + c.StepName(step)
}

// eventKey identifies an event across runs.
type eventKey struct {
	channel       string
	step, ordinal int
}

func keyOf(r model.EventRef) eventKey { return eventKey{r.Channel, r.Step, r.Ordinal} }

// findEvent returns a run's event at a reference's position, if it is
// the same event (same text).
func findEvent(events []event, ref model.EventRef) (time.Time, bool) {
	for _, e := range events {
		if keyOf(e.ref) == keyOf(ref) {
			return e.at, e.ref.Text == ref.Text
		}
	}
	return time.Time{}, false
}

// precedingEvent finds the latest clock call that came at least MinLead
// before the value in every run, the same call in each. The string is
// set when a run's statement time cannot be read; the caller then has
// no bound it can confirm.
func precedingEvent(runs []*model.Case, views []project.Views, members []NoisePos, anchor int, vals []string) (*model.EventRef, string) {
	if len(vals) != len(runs) || len(runs) == 0 {
		return nil, ""
	}
	instants := make([]time.Time, len(runs))
	for i, v := range vals {
		t, ok := InstantOf(v)
		if !ok {
			return nil, ""
		}
		instants[i] = t
	}
	byRun := make([]map[eventKey]event, len(runs))
	for i, c := range runs {
		evs, bad := causalEvents(c, views[i], members, anchor, vals[i])
		if bad != "" {
			return nil, bad
		}
		byRun[i] = map[eventKey]event{}
		for _, e := range evs {
			byRun[i][keyOf(e.ref)] = e
		}
	}
	var best *model.EventRef
	var bestAt time.Time
	for _, e := range byRun[0] {
		lead := time.Duration(1<<62 - 1)
		ok := true
		for i := range runs {
			o, found := byRun[i][keyOf(e.ref)]
			if !found || o.ref.Text != e.ref.Text {
				ok = false
				break
			}
			d := instants[i].Sub(o.at)
			if d < MinLead {
				ok = false
				break
			}
			lead = min(lead, d)
		}
		if !ok || (best != nil && (e.at.Before(bestAt) || (e.at.Equal(bestAt) && e.ref.Ordinal >= best.Ordinal))) {
			continue
		}
		r := e.ref
		r.LeadNs = lead.Nanoseconds()
		best, bestAt = &r, e.at
	}
	return best, ""
}
