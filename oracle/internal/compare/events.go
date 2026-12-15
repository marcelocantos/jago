// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

// MinLead is how far ahead of a generated instant an event must lie in
// every reference run to bound the candidate's instant from below (D36).
// An event the value causally follows (the statement whose answer the
// service waited for before reading its clock) leads by the round trip
// at least; the margin keeps out events that only happened to come
// first.
const MinLead = 100 * time.Microsecond

// event is one thing the service did that the oracle timed: a statement
// the proxy received (transaction control included) or a call a stub
// received.
type event struct {
	ref model.EventRef
	at  time.Time
}

// events lists a run's timed events in order, each named by step,
// channel and its position among that step's events on the channel.
// Steps that ran requests in parallel are left out: the order of their
// events is not fixed.
func events(c *model.Case) []event {
	parallel := func(step int) bool { return step >= 0 && step < len(c.Steps) && c.Steps[step].Parallel }
	var out []event
	ord := map[[2]int]int{}
	for _, st := range c.SQL {
		if parallel(st.Step) || st.At == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, st.At)
		if err != nil {
			continue
		}
		k := [2]int{0, st.Step}
		out = append(out, event{model.EventRef{Channel: model.ChanSQL, Step: st.Step, Ordinal: ord[k], Text: st.SQL}, at})
		ord[k]++
	}
	for _, call := range c.Outbound {
		if parallel(call.Step) || call.At == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, call.At)
		if err != nil {
			continue
		}
		k := [2]int{1, call.Step}
		out = append(out, event{model.EventRef{Channel: model.ChanOutbound, Step: call.Step, Ordinal: ord[k], Text: call.Method + " " + call.Path}, at})
		ord[k]++
	}
	return out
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
func findEvent(c *model.Case, ref model.EventRef) (time.Time, bool) {
	for _, e := range events(c) {
		if keyOf(e.ref) == keyOf(ref) {
			return e.at, e.ref.Text == ref.Text
		}
	}
	return time.Time{}, false
}

// precedingEvent finds the latest event of the anchor step (of any step
// for a value anchored to the whole case) that came at least MinLead
// before the value in every run, the same event in each.
func precedingEvent(runs []*model.Case, anchor int, vals []string) *model.EventRef {
	if len(vals) != len(runs) || len(runs) == 0 {
		return nil
	}
	instants := make([]time.Time, len(runs))
	for i, v := range vals {
		t, ok := InstantOf(v)
		if !ok {
			return nil
		}
		instants[i] = t
	}
	byRun := make([]map[eventKey]event, len(runs))
	for i, c := range runs {
		byRun[i] = map[eventKey]event{}
		for _, e := range events(c) {
			byRun[i][keyOf(e.ref)] = e
		}
	}
	var best *model.EventRef
	var bestAt time.Time
	for _, e := range events(runs[0]) {
		if anchor >= 0 && e.ref.Step != anchor {
			continue
		}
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
		if !ok || (best != nil && !e.at.After(bestAt)) {
			continue
		}
		r := e.ref
		r.LeadNs = lead.Nanoseconds()
		best, bestAt = &r, e.at
	}
	return best
}
