// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

// Mutation is one deliberate change to a copy of the reference and
// whether the comparator noticed it.
type Mutation struct {
	Case    string `json:"case"`
	Channel string `json:"channel"`
	What    string `json:"what"`
	Noticed bool   `json:"noticed"`
	// NA: the channel has nothing this mutation applies to (a drop where
	// the channel holds only a count of zero).
	NA bool `json:"na,omitempty"`
	// On names the channel that reported it.
	On string `json:"on,omitempty"`
}

// SelfCheck mutates each case's recording on each channel that has items,
// in three ways (a changed leaf outside the noise, a dropped item, a
// duplicated item), and checks that comparing the reference with the
// mutant fails on that channel. It also checks the reference compares
// clean against itself. It proves the noise does not swallow a channel.
func SelfCheck(ref map[string]*model.Case, order []string, noise *model.Noise, o project.Options) []Mutation {
	var out []Mutation
	for _, name := range order {
		c := ref[name]
		if c.Error != "" || noise.Cases[name] == nil {
			continue
		}
		n := noise.Cases[name]
		self := CompareCase(c, c, n, o)
		out = append(out, Mutation{Case: name, Channel: "*", What: "identical copy", Noticed: self.Result != model.ResultPass})
		views := project.Project(c, o)
		idx := indexNoise(n)
		for _, ch := range model.Channels {
			items := views[ch]
			if len(items) == 0 {
				continue
			}
			for _, kind := range []string{"leaf", "drop", "duplicate"} {
				m := Mutation{Case: name, Channel: ch, What: kind}
				mutant, what, ok := mutate(c, ch, kind, items, idx)
				if !ok {
					if kind == "drop" {
						m.What, m.NA = "drop: nothing to drop", true
					} else {
						m.What = kind + ": no position outside the noise"
					}
					out = append(out, m)
					continue
				}
				m.What = what
				rep := CompareCase(c, mutant, n, o)
				for _, d := range rep.Differences {
					if d.Channel == ch {
						m.Noticed, m.On = true, ch
						break
					}
				}
				if !m.Noticed && len(rep.Differences) > 0 {
					m.On = rep.Differences[0].Channel
				}
				out = append(out, m)
			}
		}
		if len(c.Workflow) > 0 {
			for _, kind := range []string{"leaf", "drop", "duplicate"} {
				m := Mutation{Case: name, Channel: model.ChanWorkflow, What: kind}
				mutant, what, ok := mutateWorkflow(c, kind)
				if !ok {
					m.What = kind + ": nothing to mutate"
					m.NA = true
					out = append(out, m)
					continue
				}
				m.What = what
				rep := CompareCase(c, mutant, n, o)
				for _, d := range rep.Differences {
					if d.Channel == model.ChanWorkflow {
						m.Noticed, m.On = true, model.ChanWorkflow
						break
					}
				}
				if !m.Noticed && (len(rep.Differences) > 0 || rep.Result == model.ResultError) {
					if len(rep.Differences) > 0 {
						m.On = rep.Differences[0].Channel
					} else {
						m.On = "error"
					}
					m.Noticed = true
				}
				out = append(out, m)
			}
		}
		out = append(out, semantic(name, c, n, o)...)
	}
	return out
}

// semantic applies the mutations a lenient comparator once let through:
// every generated instant replaced by one constant, a predicate removed
// from a read, a number's scale changed, and a dropped message judged
// under a noise file that switched the message channel off. Each must be
// reported (a failure, or for the last an error); none may pass.
func semantic(name string, c *model.Case, n *model.CaseNoise, o project.Options) []Mutation {
	var out []Mutation
	try := func(what string, mutant *model.Case, noise *model.CaseNoise, ok bool) {
		m := Mutation{Case: name, Channel: "semantic", What: what}
		if !ok {
			m.NA = true
			m.What = what + ": not applicable to this case"
			out = append(out, m)
			return
		}
		rep := CompareCase(c, mutant, noise, o)
		m.Noticed = rep.Result != model.ResultPass
		if len(rep.Differences) > 0 {
			m.On = rep.Differences[0].Channel
		} else if rep.Result == model.ResultError {
			m.On = "error"
		}
		out = append(out, m)
	}
	mutant, ok := constantClock(c, n)
	try("every generated instant replaced by 2020-01-01T00:00:00Z", mutant, n, ok)
	// A shift of a second is caught only where some instant was seen less
	// than a second after it was generated; on a starved machine the
	// service can take longer than that between reading its clock and
	// sending the value, and then the shift is inside the stated residual
	// (D23), not a miss.
	if tail, known := shortestTail(c, n, o); known && tail >= time.Second {
		out = append(out, Mutation{Case: name, Channel: "semantic", NA: true,
			What: fmt.Sprintf("every generated instant one second later: not applicable, every instant of this run was first seen at least %s after it was generated (the window's stated residual)", tail)})
	} else {
		mutant, ok = rewriteClock(c, n, func(t time.Time) string { return t.Add(time.Second).UTC().Format(time.RFC3339Nano) })
		try("every generated instant one second later", mutant, n, ok)
	}
	// Truncation is judged by the replay-wide precision test.
	if mutant, ok = rewriteClock(c, n, func(t time.Time) string { return t.Truncate(time.Second).UTC().Format(time.RFC3339) }); ok && hasDigits(n) {
		// Judged by the replay-wide precision test, on this case alone.
		rep := Compare(&CompareArgs{Ref: map[string]*model.Case{name: c}, RefOrder: []string{name},
			Cand: map[string]*model.Case{name: mutant}, Noise: &model.Noise{Cases: map[string]*model.CaseNoise{name: n}}, Options: o})
		m := Mutation{Case: name, Channel: "semantic", What: "every generated instant truncated to a whole second", Noticed: rep.Result != model.ResultPass}
		if m.Noticed && len(rep.Cases[0].Differences) > 0 {
			m.On = rep.Cases[0].Differences[0].Channel
		}
		out = append(out, m)
	} else {
		out = append(out, Mutation{Case: name, Channel: "semantic", What: "every generated instant truncated to a whole second: not applicable to this case", NA: true})
	}
	if RepeatCases(&model.Noise{Cases: map[string]*model.CaseNoise{name: n}}, []string{name}) != nil {
		rep := CompareCaseRepeat(c, c, c, n, o)
		m := Mutation{Case: name, Channel: "semantic", What: "a second candidate run that repeats every generated value", Noticed: rep.Result != model.ResultPass}
		if len(rep.Differences) > 0 {
			m.On = rep.Differences[0].Channel
		}
		out = append(out, m)
	} else {
		out = append(out, Mutation{Case: name, Channel: "semantic", What: "a second candidate run that repeats every generated value: not applicable to this case", NA: true})
	}
	mutant, ok = dropPredicate(c)
	try("a predicate removed from a read", mutant, n, ok)
	mutant, ok = changeScale(c)
	try("a number's scale changed (30.00 → 30)", mutant, n, ok)
	if len(c.Messages) > 0 {
		legacy := &model.CaseNoise{Entries: append(append([]model.NoiseEntry(nil), n.Entries...),
			model.NoiseEntry{Channel: model.ChanMessage, Path: "", Token: -1, Kind: model.NoiseUnstable})}
		cp := deepCopy(c)
		cp.Messages = cp.Messages[:len(cp.Messages)-1]
		try("the last message dropped, judged with a noise file that marks the message channel unstable", cp, legacy, true)
	} else {
		try("the last message dropped under an unstable-noise file", nil, nil, false)
	}
	return out
}

var instantRE = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}(?::?\d{2})?)`)

// constantClock replaces every instant the noise says was generated with
// one constant, wherever it appears in the recording.
func constantClock(c *model.Case, n *model.CaseNoise) (*model.Case, bool) {
	generated := map[string]bool{}
	for _, e := range n.Entries {
		if e.Class == project.ClassTime {
			generated[e.Sample] = true
		}
	}
	if len(generated) == 0 {
		return nil, false
	}
	b, _ := json.Marshal(c)
	out := instantRE.ReplaceAllStringFunc(string(b), func(m string) string {
		if generated[project.NormalizeLeaf(m)] {
			return "2020-01-01T00:00:00Z"
		}
		return m
	})
	if out == string(b) {
		return nil, false
	}
	var cp model.Case
	dec := json.NewDecoder(strings.NewReader(out))
	dec.UseNumber()
	if err := dec.Decode(&cp); err != nil {
		return nil, false
	}
	return &cp, true
}

// shortestTail is, over the generated instants of a run bounded by their
// first sighting, the least time between a value and that sighting.
func shortestTail(c *model.Case, n *model.CaseNoise, o project.Options) (time.Duration, bool) {
	views := project.Project(c, o)
	cc := &caseCheck{idx: indexNoise(n)}
	best, known := time.Duration(0), false
	for i, e := range n.Entries {
		if e.Class != project.ClassTime || e.Rule != RuleSeen {
			continue
		}
		v, ok := valueAt(views[e.Channel], e.Path, e.Token)
		if !ok {
			continue
		}
		t, ok := InstantOf(v)
		seen, _, ok2 := FirstSeen(views, cc.members(i))
		if !ok || !ok2 {
			continue
		}
		if d := seen.Sub(t); !known || d < best {
			best, known = d, true
		}
	}
	return best, known
}

// rewriteClock rewrites every instant the noise says was generated,
// wherever it appears in the recording.
func rewriteClock(c *model.Case, n *model.CaseNoise, f func(time.Time) string) (*model.Case, bool) {
	generated := map[string]bool{}
	for _, e := range n.Entries {
		if e.Class == project.ClassTime {
			generated[e.Sample] = true
		}
	}
	if len(generated) == 0 {
		return nil, false
	}
	b, _ := json.Marshal(c)
	out := instantRE.ReplaceAllStringFunc(string(b), func(m string) string {
		norm := project.NormalizeLeaf(m)
		if !generated[norm] {
			return m
		}
		t, ok := InstantOf(norm)
		if !ok {
			return m
		}
		return f(t)
	})
	if out == string(b) {
		return nil, false
	}
	var cp model.Case
	dec := json.NewDecoder(strings.NewReader(out))
	dec.UseNumber()
	if err := dec.Decode(&cp); err != nil {
		return nil, false
	}
	// The oracle's own timings are not the service's clock.
	cp.Steps, cp.HTTP, cp.Started, cp.Dumped = c.Steps, rehttp(cp.HTTP, c.HTTP), c.Started, c.Dumped
	for i := range cp.SQL {
		if i < len(c.SQL) {
			cp.SQL[i].At = c.SQL[i].At
		}
	}
	for i := range cp.Messages {
		if i < len(c.Messages) {
			cp.Messages[i].Seen = c.Messages[i].Seen
		}
	}
	for i := range cp.Outbound {
		if i < len(c.Outbound) {
			cp.Outbound[i].At = c.Outbound[i].At
		}
	}
	for i := range cp.Peer {
		if i < len(c.Peer) {
			cp.Peer[i].Time = c.Peer[i].Time
		}
	}
	return &cp, true
}

func rehttp(mut, orig []model.Exchange) []model.Exchange {
	for i := range mut {
		if i < len(orig) {
			mut[i].Sent, mut[i].Received = orig[i].Sent, orig[i].Received
		}
	}
	return mut
}

// hasDigits reports whether truncating every generated instant of the
// case to whole seconds would reach the precision test's significance:
// a case whose only instant has millisecond digits cannot (10^-3).
func hasDigits(n *model.CaseNoise) bool {
	var obs []precisionObs
	groups := map[int]bool{}
	for _, e := range n.Entries {
		if e.Class != project.ClassTime || e.Digits == 0 {
			continue
		}
		if e.Group > 0 {
			if groups[e.Group] {
				continue
			}
			groups[e.Group] = true
		}
		obs = append(obs, precisionObs{refDigits: e.Digits, digits: 0})
	}
	p, _, _ := precisionTest(obs)
	return len(obs) > 0 && p <= PrecisionAlpha
}

var andRE = regexp.MustCompile(`(?i)\s+AND\s+[A-Za-z_."]+\s*=\s*\$\d+`)

// dropPredicate removes one "AND column = $n" from the first plain read
// that has one, keeping its bind values: the read a tenant check lives in.
func dropPredicate(c *model.Case) (*model.Case, bool) {
	cp := deepCopy(c)
	for i := range cp.SQL {
		st := &cp.SQL[i]
		if st.Kind != "read" && st.Kind != "lock" {
			continue
		}
		if loc := andRE.FindStringIndex(st.SQL); loc != nil {
			st.SQL = st.SQL[:loc[0]] + st.SQL[loc[1]:]
			return cp, true
		}
		if m := regexp.MustCompile(`(?i)WHERE\s+[A-Za-z_."]+\s*=\s*\$\d+\s+AND\s+`).FindStringIndex(st.SQL); m != nil {
			st.SQL = st.SQL[:m[0]] + "WHERE " + st.SQL[m[1]:]
			return cp, true
		}
	}
	return nil, false
}

var scaledRE = regexp.MustCompile(`^-?\d+\.\d*0$`)

// changeScale drops the trailing zeros of the first JSON number or
// numeric bind value that has them.
func changeScale(c *model.Case) (*model.Case, bool) {
	cp := deepCopy(c)
	for i := range cp.HTTP {
		if changeNumber(&cp.HTTP[i].Body.Value) {
			return cp, true
		}
	}
	for i := range cp.SQL {
		for k, p := range cp.SQL[i].Params {
			if v, ok := strings.CutPrefix(p, "num:"); ok && scaledRE.MatchString(v) {
				cp.SQL[i].Params[k] = "num:" + strings.TrimSuffix(strings.TrimRight(v, "0"), ".")
				return cp, true
			}
		}
	}
	return nil, false
}

func changeNumber(v *any) bool {
	switch t := (*v).(type) {
	case json.Number:
		if scaledRE.MatchString(t.String()) {
			*v = json.Number(strings.TrimSuffix(strings.TrimRight(t.String(), "0"), "."))
			return true
		}
	case map[string]any:
		for _, k := range model.SortedKeys(t) {
			x := t[k]
			if changeNumber(&x) {
				t[k] = x
				return true
			}
		}
	case []any:
		for i := range t {
			if changeNumber(&t[i]) {
				return true
			}
		}
	}
	return false
}

// mutate returns a deep copy of c changed on one channel. The change is
// made on the recording, not the view, so it goes through projection like
// a real candidate would.
func mutate(c *model.Case, ch, kind string, items []any, idx *noiseIndex) (*model.Case, string, bool) {
	cp := deepCopy(c)
	switch kind {
	case "drop", "duplicate":
		return structural(cp, ch, kind)
	}
	// Find a leaf outside the noise in the view, then change the record
	// field it came from.
	var target []string
	project.Walk(nil, any(items), any(items), func(path []string, a, _ any, p project.Presence, shape bool) {
		if target != nil {
			return
		}
		ps := project.PathString(path)
		if len(idx.byPath[ch+"\x00"+ps]) > 0 {
			return
		}
		if _, ok := project.LeafString(a); !ok {
			if _, isBool := a.(bool); !isBool {
				return
			}
		}
		if mutable(ch, path) {
			target = path
		}
	})
	if target == nil {
		if ch == model.ChanSQL && len(cp.Steps) > 0 {
			// Only read counts on this channel: change one.
			addRead(cp)
			return cp, "sql read count +1", true
		}
		return nil, "", false
	}
	what, ok := applyLeaf(cp, ch, target, items)
	return cp, what, ok
}

// mutable picks view fields that map back to one record field.
func mutable(ch string, path []string) bool {
	if len(path) < 2 {
		return false
	}
	f := path[1]
	switch ch {
	case model.ChanHTTP:
		return f == "status" || (f == "body" && len(path) > 3)
	case model.ChanSQL:
		return f == "params" && len(path) == 3
	case model.ChanTx:
		return f == "outcome"
	case model.ChanMessage:
		return f == "key" || (f == "value" && len(path) > 3)
	case model.ChanOutbound:
		return f == "path" || (f == "body" && len(path) > 3)
	case model.ChanState:
		return f == "row" && len(path) == 3
	case model.ChanPeer:
		return f == "rows" && len(path) == 4
	}
	return false
}

func applyLeaf(c *model.Case, ch string, path []string, items []any) (string, bool) {
	i, _ := strconv.Atoi(path[0])
	item := items[i].(map[string]any)
	switch ch {
	case model.ChanHTTP:
		ex := &c.HTTP[i]
		if path[1] == "status" {
			ex.Status++
			return fmt.Sprintf("http item %d status +1", i), true
		}
		return fmt.Sprintf("http item %d body %s", i, project.PathString(path[3:])), changeIn(&ex.Body.Value, path[3:])
	case model.ChanSQL:
		// Find the statement by sequence through its view fields.
		p, _ := strconv.Atoi(path[2])
		for k := range c.SQL {
			st := &c.SQL[k]
			if st.SQL == item["sql"] && project.StepLabel(c, st.Step) == item["step"] && p < len(st.Params) && fmt.Sprint(st.Params) == fmt.Sprint(item["params"]) {
				st.Params[p] += "~mutated"
				return fmt.Sprintf("sql item %d param %d", i, p), true
			}
		}
	case model.ChanTx:
		for k := range c.Tx {
			tx := &c.Tx[k]
			if project.StepLabel(c, tx.Step) == item["step"] && tx.Outcome == item["outcome"] && tx.Implicit == item["implicit"] {
				if tx.Outcome == "commit" {
					tx.Outcome = "rollback"
				} else {
					tx.Outcome = "commit"
				}
				return fmt.Sprintf("tx item %d outcome flipped", i), true
			}
		}
	case model.ChanMessage:
		for k := range c.Messages {
			m := &c.Messages[k]
			if sameMessage(m, item) {
				if path[1] == "key" && m.Key != nil {
					s := *m.Key + "~mutated"
					m.Key = &s
					return fmt.Sprintf("message item %d key", i), true
				}
				return fmt.Sprintf("message item %d value %s", i, project.PathString(path[3:])), changeIn(&m.Value.Value, path[3:])
			}
		}
	case model.ChanOutbound:
		for k := range c.Outbound {
			o := &c.Outbound[k]
			if o.Path == item["path"] && c.StepName(o.Step) == item["step"] {
				if path[1] == "path" {
					o.Path += "~mutated"
					return fmt.Sprintf("outbound item %d path", i), true
				}
				return fmt.Sprintf("outbound item %d body %s", i, project.PathString(path[3:])), changeIn(&o.Body.Value, path[3:])
			}
		}
	case model.ChanState:
		table := item["table"].(string)
		row := item["row"].(map[string]any)
		col := path[2]
		for _, r := range c.State[table].Rows {
			if fmt.Sprint(stringMap(r)) == fmt.Sprint(row) {
				r[col] += "~mutated"
				return fmt.Sprintf("state %s row column %s", table, col), true
			}
		}
	case model.ChanPeer:
		r, _ := strconv.Atoi(path[2])
		col, _ := strconv.Atoi(path[3])
		for k := range c.Peer {
			p := &c.Peer[k]
			if p.Name == item["name"] && c.StepName(p.Step) == item["step"] && r < len(p.Rows) && col < len(p.Rows[r]) {
				p.Rows[r][col] += "~mutated"
				return fmt.Sprintf("peer %s row %d column %d", p.Name, r, col), true
			}
		}
	}
	return "", false
}

func stringMap(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func sameMessage(m *model.Message, item map[string]any) bool {
	if m.Topic != item["topic"] {
		return false
	}
	var key any
	if m.Key != nil {
		key = *m.Key
	}
	b1, _ := json.Marshal(m.Value.Value)
	b2, _ := json.Marshal(item["value"].(map[string]any)["value"])
	return key == item["key"] && string(b1) == string(b2)
}

// changeIn changes the scalar at path inside a JSON-shaped value.
func changeIn(v *any, path []string) bool {
	if len(path) == 0 {
		switch t := (*v).(type) {
		case string:
			*v = t + "~mutated"
		case json.Number:
			*v = json.Number(strings.TrimSuffix(t.String(), ".0") + "1")
		case bool:
			*v = !t
		case nil:
			*v = "mutated"
		default:
			return false
		}
		return true
	}
	switch t := (*v).(type) {
	case map[string]any:
		x, ok := t[path[0]]
		if !ok {
			return false
		}
		if !changeIn(&x, path[1:]) {
			return false
		}
		t[path[0]] = x
		return true
	case []any:
		i, err := strconv.Atoi(path[0])
		if err != nil || i >= len(t) {
			return false
		}
		return changeIn(&t[i], path[1:])
	}
	return false
}

// structural drops or duplicates the last record item of a channel.
func structural(c *model.Case, ch, kind string) (*model.Case, string, bool) {
	dup := kind == "duplicate"
	what := fmt.Sprintf("%s the last %s item", kind, ch)
	switch ch {
	case model.ChanHTTP:
		c.HTTP = dropOrDup(c.HTTP, dup)
	case model.ChanSQL, model.ChanTx:
		// Drop or repeat the last write statement (else the last read)
		// inside a transaction; with none, add a read.
		for _, kinds := range [][]string{{"write", "lock"}, {"read"}} {
			for k := len(c.SQL) - 1; k >= 0; k-- {
				st := c.SQL[k]
				if !contains(kinds, st.Kind) {
					continue
				}
				for t := range c.Tx {
					tx := &c.Tx[t]
					for j, seq := range tx.Statements {
						if seq != st.Seq {
							continue
						}
						if dup {
							cpy := st
							cpy.Seq = 1 << 29
							c.SQL = append(c.SQL, cpy)
							tx.Statements = append(tx.Statements[:j+1], append([]int{cpy.Seq}, tx.Statements[j+1:]...)...)
						} else {
							tx.Statements = append(tx.Statements[:j], tx.Statements[j+1:]...)
							c.SQL = append(c.SQL[:k], c.SQL[k+1:]...)
						}
						return c, what + " (statement " + st.SQL + ")", true
					}
				}
			}
		}
		if ch == model.ChanTx && len(c.Induced) > 0 {
			c.Induced = dropOrDup(c.Induced, dup)
			return c, what + " (induced)", true
		}
		if dup && len(c.Steps) > 0 {
			addRead(c)
			return c, "add a read the reference does not make", true
		}
		return nil, "", false
	case model.ChanMessage:
		c.Messages = dropOrDup(c.Messages, dup)
	case model.ChanOutbound:
		c.Outbound = dropOrDup(c.Outbound, dup)
	case model.ChanState:
		for _, name := range model.SortedKeys(c.State) {
			t := c.State[name]
			if len(t.Rows) == 0 {
				continue
			}
			if dup {
				t.Rows = append(t.Rows, t.Rows[len(t.Rows)-1])
			} else {
				t.Rows = t.Rows[:len(t.Rows)-1]
			}
			return c, what + " (table " + name + ")", true
		}
		return nil, "", false
	case model.ChanPeer:
		for k := range c.Peer {
			if len(c.Peer[k].Rows) > 0 {
				rows := c.Peer[k].Rows
				if dup {
					c.Peer[k].Rows = append(rows, rows[len(rows)-1])
				} else {
					c.Peer[k].Rows = rows[:len(rows)-1]
				}
				return c, what + " (a row of " + c.Peer[k].Name + ")", true
			}
		}
		c.Peer = dropOrDup(c.Peer, dup)
	}
	return c, what, true
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// addRead gives the first step an extra autocommit read.
func addRead(c *model.Case) {
	seq := 1 << 29
	id := 1 << 29
	c.SQL = append(c.SQL, model.Statement{Seq: seq, Step: 0, Tx: id, Kind: "read", SQL: "SELECT 1 FROM mutation", Tags: []string{"SELECT 1"}})
	c.Tx = append(c.Tx, model.Tx{ID: id, Step: 0, Implicit: true, Outcome: "commit", Statements: []int{seq}})
}

func dropOrDup[T any](s []T, dup bool) []T {
	if len(s) == 0 {
		return s
	}
	if dup {
		return append(s, s[len(s)-1])
	}
	return s[:len(s)-1]
}

// mutateWorkflow changes a copy of the case on the workflow channel:
// a behavioural leaf, a dropped execution, or a duplicated one.
func mutateWorkflow(c *model.Case, kind string) (*model.Case, string, bool) {
	cp := deepCopy(c)
	if len(cp.Workflow) == 0 {
		return nil, "", false
	}
	switch kind {
	case "drop":
		cp.Workflow = cp.Workflow[:len(cp.Workflow)-1]
		return cp, "drop the last workflow execution", true
	case "duplicate":
		cp.Workflow = append(cp.Workflow, cp.Workflow[len(cp.Workflow)-1])
		return cp, "duplicate the last workflow execution", true
	}
	e := &cp.Workflow[0]
	for i, ev := range e.Events {
		attrs, _ := ev["workflowExecutionStartedEventAttributes"].(map[string]any)
		if attrs == nil {
			continue
		}
		q, _ := attrs["taskQueue"].(map[string]any)
		if q == nil {
			continue
		}
		name, _ := q["name"].(string)
		if name == "" {
			continue
		}
		q["name"] = name + "~mutated"
		return cp, fmt.Sprintf("workflow execution 0 event %d taskQueue.name", i), true
	}
	return nil, "", false
}

func deepCopy(c *model.Case) *model.Case {
	b, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	var out model.Case
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		panic(err)
	}
	return &out
}
