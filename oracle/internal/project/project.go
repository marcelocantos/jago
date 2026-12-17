// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package project turns a case recording into the comparable view of each
// channel: a list of items, each a JSON-shaped tree. Noise derivation and
// comparison both work on these views, so a noise path means the same
// position in both.
package project

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// Options are the parts of the suite that shape the views and the
// comparison.
type Options struct {
	ContractHeaders []string // canonical names
	// AllResponseHeaders compares every response header but the
	// IgnoredHeaders (responseHeaders: all); otherwise only the contract
	// set.
	AllResponseHeaders bool
	IgnoredHeaders     []string // canonical names
	OutboundHeaders    []string // canonical names; X-* are always included
	// NumbersByValue compares numbers by value only (the suite's
	// numbers: value opt-out); otherwise by exact text and scale.
	NumbersByValue bool
	// CompareStartup includes SQL run before the first step.
	CompareStartup bool
	// ClockTolerance widens generated-instant windows, in milliseconds.
	ClockToleranceMs int64
}

// OptionsFor derives the options from a suite.
func OptionsFor(s *suite.Suite) Options {
	return Options{
		ContractHeaders:    s.ContractHeaderSet(),
		AllResponseHeaders: s.ResponseHeaders != suite.ResponseHeadersContract,
		IgnoredHeaders:     s.IgnoredResponseHeaders(),
		OutboundHeaders:    s.OutboundHeaderSet(),
		NumbersByValue:     s.Numbers == suite.NumbersValue,
		CompareStartup:     s.CompareStartup == nil || *s.CompareStartup,
		ClockToleranceMs:   time.Duration(s.Timeouts.ClockTolerance).Milliseconds(),
	}
}

// Reclassify applies the current statement classification to a
// recording, whichever version of the oracle made it, so the reference
// and the candidate are always judged by one rule. A statement now set
// aside moves to the housekeeping list. A statement once set aside and
// now compared cannot be judged if it ran outside a recorded
// transaction (the proxy did not group housekeeping into autocommit
// transactions): that is an anomaly, and the case must be recorded again.
func Reclassify(c *model.Case) {
	var sqls, hk []model.Statement
	for _, st := range c.SQL {
		st.Kind = string(pgwire.Classify(st.SQL, first(st.Tags)))
		if pgwire.Kind(st.Kind) == pgwire.KindHousekeeping {
			hk = append(hk, st)
		} else {
			sqls = append(sqls, st)
		}
	}
	for _, st := range c.Housekeeping {
		st.Kind = string(pgwire.Classify(st.SQL, first(st.Tags)))
		if pgwire.Kind(st.Kind) == pgwire.KindHousekeeping {
			hk = append(hk, st)
			continue
		}
		if st.Tx == 0 {
			c.Anomalies = append(c.Anomalies, fmt.Sprintf("statement %d (%q) was set aside as housekeeping when this case was recorded and is compared now, but its transaction was not recorded: record the case again", st.Seq, st.SQL))
		}
		sqls = append(sqls, st)
	}
	sort.SliceStable(sqls, func(i, j int) bool { return sqls[i].Seq < sqls[j].Seq })
	sort.SliceStable(hk, func(i, j int) bool { return hk[i].Seq < hk[j].Seq })
	if sqls == nil {
		sqls = []model.Statement{}
	}
	c.SQL, c.Housekeeping = sqls, hk
}

func first(s []string) string {
	if len(s) > 0 {
		return s[0]
	}
	return ""
}

// StartupStep labels SQL run before the first step.
const StartupStep = "startup"

// StepLabel names the startup pseudo-step and each request in SQL and transaction views.
func StepLabel(c *model.Case, i int) string {
	if i < 0 {
		return StartupStep
	}
	return c.StepName(i)
}

// stepRange lists the steps a view covers: the startup pseudo-step (-1)
// when compared, then every step.
func stepRange(c *model.Case, o Options) []int {
	var out []int
	if o.CompareStartup {
		out = append(out, -1)
	}
	for i := range c.Steps {
		out = append(out, i)
	}
	return out
}

// Views maps channel name to its list of items.
type Views map[string][]any

// Project builds every channel's view of a case.
func Project(c *model.Case, o Options) Views {
	return Views{
		model.ChanHTTP:     httpView(c, o),
		model.ChanSQL:      sqlView(c, o),
		model.ChanTx:       txView(c, o),
		model.ChanMessage:  messageView(c),
		model.ChanOutbound: outboundView(c, o),
		model.ChanState:    stateView(c),
		model.ChanPeer:     peerView(c),
	}
}

func body(b model.Body) any {
	switch b.Kind {
	case "", "empty":
		return map[string]any{"kind": "empty"}
	}
	out := map[string]any{"kind": b.Kind, "value": b.Value}
	if b.Kind == "json" && b.Raw != "" {
		// The bytes around the values (D54): whitespace, keys and their
		// order, escapes. A recording without them is refused when judged.
		layout, err := JSONLayout(b.Raw)
		if err != nil {
			layout = "unreadable JSON: " + err.Error()
		}
		out["layout"] = layout
	}
	return out
}

func httpView(c *model.Case, o Options) []any {
	items := []any{}
	for _, ex := range c.HTTP {
		h := map[string]any{}
		for name, v := range ex.Headers {
			if ComparedHeader(name, o) {
				h[name] = v
			}
		}
		items = append(items, map[string]any{
			"step":        c.StepName(ex.Step),
			"request":     ex.Name,
			"method":      ex.Method,
			"path":        ex.Path,
			"requestBody": body(ex.RequestBody),
			"status":      json.Number(fmt.Sprint(ex.Status)),
			"headers":     h,
			"body":        body(ex.Body),
			"transport":   ex.TransportError,
			Seen:          ex.Received,
		})
	}
	return items
}

// ComparedHeader reports whether a response header (canonical name) is
// compared on the HTTP channel.
func ComparedHeader(name string, o Options) bool {
	if slices.Contains(o.ContractHeaders, name) {
		return true
	}
	return o.AllResponseHeaders && !slices.Contains(o.IgnoredHeaders, name)
}

// compared reports whether a statement is compared in writes mode.
func compared(st model.Statement) bool {
	switch pgwire.Kind(st.Kind) {
	case pgwire.KindWrite, pgwire.KindLock, pgwire.KindDDL, pgwire.KindSession:
		return true
	case pgwire.KindTx:
		return false
	}
	return st.Error != ""
}

func result(st model.Statement) string {
	switch {
	case st.Incomplete:
		return "incomplete"
	case st.Skipped:
		return "skipped"
	case st.Error != "":
		return "error " + st.Error
	}
	return strings.Join(st.Tags, "; ")
}

// StatementSeq identifies the recorded SQL statement behind a view item.
const StatementSeq = "~statementSeq"

func stmtItem(c *model.Case, st model.Statement, tx string) map[string]any {
	params := make([]any, len(st.Params))
	for i, p := range st.Params {
		params[i] = p
	}
	m := map[string]any{
		"step":       StepLabel(c, st.Step),
		StatementSeq: st.Seq,
		"tx":         tx,
		"kind":       st.Kind,
		"sql":        st.SQL,
		"params":     params,
		"result":     result(st),
		Seen:         st.At,
	}
	if st.Interference != "" {
		m["interference"] = st.Interference
	}
	return m
}

// txGroup is a transaction with the statements the channel compares.
type txGroup struct {
	tx    model.Tx
	stmts []model.Statement
}

// stepTxs groups a step's statements by transaction, in begin order; a
// parallel step's transactions are sorted by content instead.
func stepTxs(c *model.Case, step int, keep func(model.Statement) bool) []txGroup {
	bySeq := map[int]model.Statement{}
	for _, st := range c.SQL {
		bySeq[st.Seq] = st
	}
	var out []txGroup
	for _, tx := range c.Tx {
		if tx.Step != step {
			continue
		}
		g := txGroup{tx: tx}
		for _, seq := range tx.Statements {
			if st, ok := bySeq[seq]; ok && keep(st) {
				g.stmts = append(g.stmts, st)
			}
		}
		if len(g.stmts) > 0 {
			out = append(out, g)
		}
	}
	if step >= 0 && step < len(c.Steps) && c.Steps[step].Parallel {
		sort.SliceStable(out, func(i, j int) bool {
			return SortKey(groupKey(out[i])) < SortKey(groupKey(out[j]))
		})
	}
	return out
}

func groupKey(g txGroup) any {
	var parts []any
	parts = append(parts, g.tx.Outcome)
	for _, st := range g.stmts {
		parts = append(parts, st.SQL, st.Params, result(st))
	}
	return parts
}

func sqlView(c *model.Case, o Options) []any {
	items := []any{}
	exact := c.SQLMode == suite.SQLExact
	keep := compared
	if exact {
		keep = func(st model.Statement) bool { return pgwire.Kind(st.Kind) != pgwire.KindTx }
	}
	for _, i := range stepRange(c, o) {
		for k, g := range stepTxs(c, i, keep) {
			label := fmt.Sprintf("tx%d", k+1)
			if g.tx.Implicit {
				label = fmt.Sprintf("tx%d (autocommit)", k+1)
			}
			for _, st := range g.stmts {
				items = append(items, stmtItem(c, st, label))
			}
		}
		if !exact {
			reads := 0
			for _, st := range c.SQL {
				if st.Step == i && pgwire.Kind(st.Kind) == pgwire.KindRead && st.Error == "" {
					reads++
				}
			}
			if i >= 0 || reads > 0 { // start-up reads appear only when there are some
				items = append(items, map[string]any{"step": StepLabel(c, i), "reads": json.Number(fmt.Sprint(reads))})
			}
		}
	}
	return items
}

var (
	insertRE = regexp.MustCompile(`(?i)^\s*(?:with\b.*?\)\s*)?insert\s+into\s+([^\s(]+)`)
	updateRE = regexp.MustCompile(`(?i)^\s*(?:with\b.*?\)\s*)?update\s+(?:only\s+)?([^\s]+)`)
	deleteRE = regexp.MustCompile(`(?i)^\s*(?:with\b.*?\)\s*)?delete\s+from\s+(?:only\s+)?([^\s]+)`)
	mergeRE  = regexp.MustCompile(`(?i)^\s*merge\s+into\s+([^\s]+)`)
	fromRE   = regexp.MustCompile(`(?i)\bfrom\s+([^\s,()]+)`)
)

// Effect summarises a statement as verb and table, for the transaction
// view.
func Effect(st model.Statement) string {
	for _, p := range []struct {
		verb string
		re   *regexp.Regexp
	}{{"INSERT", insertRE}, {"UPDATE", updateRE}, {"DELETE", deleteRE}, {"MERGE", mergeRE}} {
		if m := p.re.FindStringSubmatch(st.SQL); m != nil {
			return p.verb + " " + strings.ToLower(strings.Trim(m[1], `"`))
		}
	}
	if pgwire.Kind(st.Kind) == pgwire.KindLock || pgwire.Kind(st.Kind) == pgwire.KindRead {
		verb := "READ"
		if pgwire.Kind(st.Kind) == pgwire.KindLock {
			verb = "LOCK"
		}
		if m := fromRE.FindStringSubmatch(st.SQL); m != nil {
			return verb + " " + strings.ToLower(strings.Trim(m[1], `"`))
		}
		return verb
	}
	return strings.ToUpper(strings.Fields(st.SQL + " ?")[0])
}

// ExplicitTxStarts counts each explicit transaction's first write or
// row lock, grouped by the step that opened the transaction. These
// counts are a lower bound during a run. Finishing a statement or
// receiving more statements cannot remove a start already observed.
func ExplicitTxStarts(c *model.Case, step int) map[string]int {
	out := map[string]int{}
	for _, g := range stepTxs(c, step, func(st model.Statement) bool {
		kind := pgwire.Classify(st.SQL, "")
		return kind == pgwire.KindWrite || kind == pgwire.KindLock
	}) {
		if !g.tx.Implicit {
			st := g.stmts[0]
			st.Kind = string(pgwire.Classify(st.SQL, ""))
			out[Effect(st)]++
		}
	}
	return out
}

// ExtraTxStart names a first effect whose observed count already
// exceeds the whole reference step, regardless of transaction order.
func ExtraTxStart(want, got map[string]int) string {
	for _, effect := range model.SortedKeys(got) {
		if got[effect] > want[effect] {
			return effect
		}
	}
	return ""
}

func txView(c *model.Case, o Options) []any {
	items := []any{}
	exact := c.SQLMode == suite.SQLExact
	keep := compared
	if exact {
		keep = func(st model.Statement) bool { return pgwire.Kind(st.Kind) != pgwire.KindTx }
	}
	for _, i := range stepRange(c, o) {
		for _, g := range stepTxs(c, i, keep) {
			effects := []any{}
			for _, st := range g.stmts {
				e := Effect(st)
				if st.Error != "" {
					e += " (error " + st.Error + ")"
				}
				effects = append(effects, e)
			}
			items = append(items, map[string]any{
				"step":      StepLabel(c, i),
				"implicit":  g.tx.Implicit,
				"isolation": g.tx.Isolation,
				"readOnly":  g.tx.ReadOnly,
				"outcome":   g.tx.Outcome,
				"effects":   effects,
			})
		}
	}
	for _, f := range c.Induced {
		items = append(items, map[string]any{"step": c.StepName(f.Step), "induced": f.Kind, "fired": f.Fired})
	}
	return items
}

func messageView(c *model.Case) []any {
	items := []any{}
	for _, m := range c.Messages {
		var key any
		if m.Key != nil {
			key = *m.Key
		}
		hs := []any{}
		for _, h := range m.Headers {
			hs = append(hs, []any{h.Key, h.Value})
		}
		items = append(items, map[string]any{
			"topic":     m.Topic,
			"partition": json.Number(fmt.Sprint(m.Partition)),
			"key":       key,
			"timestamp": m.Timestamp,
			"value":     body(m.Value),
			"headers":   hs,
			Seen:        m.Seen,
		})
	}
	if c.Parallel() {
		// Requests ran concurrently, so the order of records within a
		// partition is not fixed; compare as a multiset per partition.
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i].(map[string]any), items[j].(map[string]any)
			if a["topic"] != b["topic"] {
				return a["topic"].(string) < b["topic"].(string)
			}
			pa, _ := a["partition"].(json.Number).Int64()
			pb, _ := b["partition"].(json.Number).Int64()
			if pa != pb {
				return pa < pb
			}
			return SortKey(a) < SortKey(b)
		})
	}
	return items
}

func outboundView(c *model.Case, o Options) []any {
	items := []any{}
	keep := map[string]bool{}
	for _, h := range o.OutboundHeaders {
		keep[h] = true
	}
	for _, call := range c.Outbound {
		h := map[string]any{}
		for k, v := range call.Headers {
			if keep[k] || strings.HasPrefix(k, "X-") {
				h[k] = v
			}
		}
		items = append(items, map[string]any{
			"step":      c.StepName(call.Step),
			"stub":      call.Stub,
			"method":    call.Method,
			"path":      call.Path,
			"query":     call.Query,
			"headers":   h,
			"body":      body(call.Body),
			"answered":  json.Number(fmt.Sprint(call.Status)),
			"unmatched": call.Unmatched,
			Seen:        call.At,
		})
	}
	// Calls made during a parallel step have no fixed order. Calls are
	// recorded in arrival order, so steps are already ascending.
	stepIdx := func(it any) int { return stepIndex(c, it.(map[string]any)["step"].(string)) }
	sort.SliceStable(items, func(i, j int) bool {
		si, sj := stepIdx(items[i]), stepIdx(items[j])
		if si != sj {
			return si < sj
		}
		if si < 0 || !c.Steps[si].Parallel {
			return false
		}
		return SortKey(items[i]) < SortKey(items[j])
	})
	return items
}

func stepIndex(c *model.Case, name string) int {
	for i := range c.Steps {
		if c.StepName(i) == name {
			return i
		}
	}
	return -1
}

func stateView(c *model.Case) []any {
	items := []any{}
	for _, name := range model.SortedKeys(c.State) {
		t := c.State[name]
		cols := make([]any, len(t.Columns))
		for i, col := range t.Columns {
			cols[i] = col
		}
		items = append(items, map[string]any{"table": name, "columns": cols, "rows": json.Number(fmt.Sprint(len(t.Rows)))})
		var rows []any
		for _, r := range t.Rows {
			row := map[string]any{}
			for k, v := range r {
				row[k] = v
			}
			rows = append(rows, map[string]any{"table": name, "row": row, Seen: c.Dumped})
		}
		// Row order is not part of the contract, and a generated key
		// would make primary-key order vary; sort by content with
		// generated-looking values blanked.
		sort.SliceStable(rows, func(i, j int) bool { return SortKey(rows[i]) < SortKey(rows[j]) })
		items = append(items, rows...)
	}
	return items
}

func peerView(c *model.Case) []any {
	items := []any{}
	obs := append([]model.PeerObservation(nil), c.Peer...)
	sort.SliceStable(obs, func(i, j int) bool {
		if obs[i].Step != obs[j].Step {
			return obs[i].Step < obs[j].Step
		}
		return obs[i].Name < obs[j].Name
	})
	for _, o := range obs {
		rows := []any{}
		for _, r := range o.Rows {
			row := make([]any, len(r))
			for i, v := range r {
				row[i] = v
			}
			rows = append(rows, row)
		}
		cols := []any{}
		for _, col := range o.Columns {
			cols = append(cols, col)
		}
		items = append(items, map[string]any{
			"step":    c.StepName(o.Step),
			"name":    o.Name,
			"at":      o.At,
			"fired":   o.Fired,
			"outcome": o.Outcome,
			"columns": cols,
			"rows":    rows,
			"error":   o.Error,
			Seen:      o.Time,
		})
	}
	return items
}

// generatedRE matches values that differ from run to run by nature: UUIDs,
// timestamps and long digit runs (epoch times).
var generatedRE = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|` + timestampPattern + `|\d{10,}`)

// Blank replaces generated-looking substrings with "~".
func Blank(s string) string { return generatedRE.ReplaceAllString(s, "~") }

// SortKey is a deterministic key for ordering items whose order is not
// fixed: their JSON with generated-looking values blanked, then the
// full JSON to break ties.
func SortKey(v any) string {
	if m, ok := v.(map[string]any); ok {
		cp := make(map[string]any, len(m))
		for k, x := range m {
			if !Hidden(k) {
				cp[k] = x
			}
		}
		v = cp
	}
	b, _ := json.Marshal(v)
	return Blank(string(b)) + "\x00" + string(b)
}
