// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import (
	"fmt"
)

// Outcome is what the guards of a candidate decide when some of them
// cannot be answered.
type Outcome int

const (
	// Absent: some guard definitely fails, so the candidate is not
	// registered whatever the unanswered guards say.
	Absent Outcome = iota
	// Registered: every guard definitely holds.
	Registered
	// Undecided: no guard definitely fails and at least one cannot be
	// answered: a custom condition with no implementation, a read of a
	// property whose placeholder cannot be resolved, or a guard over
	// beans that depends on an undecided candidate.
	Undecided
)

func (o Outcome) String() string {
	switch o {
	case Absent:
		return "absent"
	case Registered:
		return "registered"
	}
	return "undecided"
}

// OpenTrace records how one candidate fared under EvaluateOpen.
type OpenTrace struct {
	Candidate *Candidate
	Outcome   Outcome
	// Failed is, for an Absent candidate, the guard that definitely
	// failed: the first such guard in order, and when it is a guard of
	// a configuration class the candidate sits behind, the guard inside
	// that class's gate. Nil when the candidate lost to an earlier
	// definition of the same name.
	Failed *Guard
	// Unanswered is, for an Undecided candidate, the first guard that
	// could not be answered, and Why says why.
	Unanswered *Guard
	Why        string
}

// answer is a three-valued guard result.
type answer int8

const (
	no answer = iota
	yes
	unknown
)

func fromBool(b bool) answer {
	if b {
		return yes
	}
	return no
}

// verdict is an answer with the guard behind it: the guard that failed
// for no, the guard that could not be answered for unknown.
type verdict struct {
	a     answer
	guard *Guard
	why   string
}

// openState is what EvaluateOpen knows while it walks the candidates.
type openState struct {
	// certain are the candidates registered whatever the unanswered
	// guards say, possible those registered under some answer (certain
	// ones included), both in registration order.
	certain, possible         []*Candidate
	certainName, possibleName map[string]*Candidate
	// uncertain are the possible candidates that are not certain.
	uncertain []*Candidate
	// touched is set when a query over beans met an uncertain candidate
	// that it could have matched.
	touched bool
	gates   map[string]verdict
	busy    map[string]bool
}

// EvaluateOpen is Evaluate for guards that cannot all be answered. It
// walks the candidates in order as Evaluate does and returns, for each,
// one of three outcomes. A guard that Evaluate would answer is answered
// by the same code. A guard over beans sees the candidates registered
// whatever the unanswered guards say; when an undecided candidate could
// have changed its answer, the guard is answered only if the answer is
// the same however that candidate turns out, and is otherwise
// unanswered. A candidate is Absent as soon as one guard definitely
// fails, whatever the others say.
//
// Where nothing is undecided the outcomes agree with Evaluate's
// registrations. Differences from Evaluate: it never returns an error
// (an unanswerable guard makes the candidate Undecided); it does not
// consult BeanOracle; a read that panics with an error, as an
// Environment does for a placeholder it cannot resolve, is a guard that
// cannot be answered. A condition implementation that reads the beans
// through Context.OfType is answered from the certain ones and is
// unanswered when an undecided candidate could have matched.
func (c *Context) EvaluateOpen(candidates []*Candidate) []OpenTrace {
	o := &openState{
		certainName: map[string]*Candidate{}, possibleName: map[string]*Candidate{},
		gates: map[string]verdict{}, busy: map[string]bool{},
	}
	c.open = o
	defer func() {
		c.open = nil
		c.registered, c.byName = nil, nil
	}()
	traces := make([]OpenTrace, 0, len(candidates))
	for _, cand := range candidates {
		v := c.openGuards(o, cand, cand.Guards)
		t := OpenTrace{Candidate: cand}
		switch v.a {
		case no:
			t.Outcome, t.Failed = Absent, v.guard
		case unknown:
			t.Outcome, t.Unanswered, t.Why = Undecided, v.guard, v.why
		default:
			t.Outcome = Registered
		}
		if v.a != no {
			// A later definition of a name an earlier one holds is
			// dropped; one that an undecided earlier definition may hold
			// is registered only if that one is not.
			switch {
			case o.certainName[cand.Name] != nil:
				t.Outcome, t.Failed, t.Unanswered, t.Why = Absent, nil, nil, ""
			case o.possibleName[cand.Name] != nil && t.Outcome == Registered:
				t.Outcome, t.Unanswered = Undecided, nil
				t.Why = "an undecided earlier candidate of the same name may be registered first"
			}
		}
		switch t.Outcome {
		case Registered:
			o.certain = append(o.certain, cand)
			o.certainName[cand.Name] = cand
			o.possible = append(o.possible, cand)
			o.possibleName[cand.Name] = cand
		case Undecided:
			o.possible = append(o.possible, cand)
			if o.possibleName[cand.Name] == nil {
				o.possibleName[cand.Name] = cand
			}
			o.uncertain = append(o.uncertain, cand)
		}
		traces = append(traces, t)
	}
	return traces
}

// noteType records that a query asked for the beans of a type.
func (o *openState) noteType(typ string) {
	for _, u := range o.uncertain {
		for _, t := range u.Types {
			if t == typ {
				o.touched = true
				return
			}
		}
	}
}

func (c *Context) setBeans(list []*Candidate, byName map[string]*Candidate) {
	c.registered, c.byName = list, byName
}

// openGuards ANDs guards in order: the first that definitely fails
// decides; otherwise the first that cannot be answered does.
func (c *Context) openGuards(o *openState, cand *Candidate, guards []Guard) verdict {
	out := verdict{a: yes}
	for i := range guards {
		g := &guards[i]
		v := c.openGuard(o, cand, g)
		switch v.a {
		case no:
			return v
		case unknown:
			if out.a == yes {
				out = v
			}
		}
	}
	return out
}

func (c *Context) openGuard(o *openState, cand *Candidate, g *Guard) verdict {
	switch g.Kind {
	case OnGate:
		v := c.openGate(o, cand, g.Gate)
		if v.guard == nil {
			v.guard = g
		}
		return v
	case OnBean, OnMissingBean, OnSingleCandidate:
		a := c.openBean(o, g)
		if a == unknown {
			return verdict{a: unknown, guard: g, why: "a guard over beans depends on a candidate that is undecided"}
		}
		return verdict{a: a, guard: g}
	}
	a, why := c.openEval(o, cand, g)
	return verdict{a: a, guard: g, why: why}
}

// openEval answers a guard that does not look at the beans with the
// same evaluation Evaluate uses.
func (c *Context) openEval(o *openState, cand *Candidate, g *Guard) (a answer, why string) {
	defer func() {
		if r := recover(); r != nil {
			if err, ok := r.(error); ok {
				a, why = unknown, err.Error()
				return
			}
			panic(r)
		}
	}()
	c.setBeans(o.certain, o.certainName)
	o.touched = false
	v, err := c.eval(cand, g)
	if err != nil {
		if oe, ok := err.(*OpaqueError); ok {
			return unknown, fmt.Sprintf("condition %s has no implementation (%s)", oe.Guard.Class, oe.Guard.Why)
		}
		return unknown, err.Error()
	}
	if g.Kind == Custom && o.touched {
		return unknown, fmt.Sprintf("condition %s reads beans that an undecided candidate may provide", g.Class)
	}
	return fromBool(v), ""
}

// openBean answers a guard over beans. The guards that ask whether a
// bean is present are monotone: more registered beans can only turn
// on-bean on and on-missing-bean off. on-single-candidate is not.
func (c *Context) openBean(o *openState, g *Guard) answer {
	o.touched = false
	for _, n := range g.BeanNames {
		if o.possibleName[n] != nil && o.certainName[n] == nil {
			o.touched = true
		}
	}
	c.setBeans(o.certain, o.certainName)
	v := c.beanGuard(g)
	if !o.touched {
		return fromBool(v)
	}
	switch g.Kind {
	case OnBean:
		if v {
			return yes
		}
		c.setBeans(o.possible, o.possibleName)
		if !c.beanGuard(g) {
			return no
		}
	case OnMissingBean:
		if !v {
			return no
		}
		c.setBeans(o.possible, o.possibleName)
		if c.beanGuard(g) {
			return yes
		}
	}
	return unknown
}

// openGate is gate for three answers: the class's own guards must hold
// and, if anything imports it, at least one importer's gate.
func (c *Context) openGate(o *openState, cand *Candidate, name string) verdict {
	if v, ok := o.gates[name]; ok {
		return v
	}
	g := c.Gates[name]
	if g == nil {
		return verdict{a: unknown, why: fmt.Sprintf("gate %s is not defined", name)}
	}
	if o.busy[name] {
		return verdict{a: no} // an import cycle cannot admit itself
	}
	o.busy[name] = true
	defer delete(o.busy, name)
	imported := verdict{a: yes}
	if len(g.Importers) > 0 {
		imported = verdict{a: no}
		for _, imp := range g.Importers {
			v := c.openGate(o, cand, imp)
			if v.a == yes {
				imported = verdict{a: yes}
				break
			}
			if v.a == unknown {
				imported = v
			} else if imported.a == no && imported.guard == nil {
				imported = v
			}
		}
	}
	var out verdict
	switch {
	case imported.a == no:
		out = imported
	default:
		own := c.openGuards(o, cand, g.Guards)
		switch {
		case own.a == no:
			out = own
		case own.a == unknown:
			out = own
		default:
			out = imported
		}
	}
	o.gates[name] = out
	return out
}
