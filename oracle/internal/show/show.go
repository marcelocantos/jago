// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package show prints the oracle's files for people.
package show

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

// Path prints a recording directory, a case file, a noise file or a
// report.
func Path(w io.Writer, p string) error {
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		m, cases, err := model.LoadRecording(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "recording of suite %s on stand %s (%s), %d cases\n\n", m.Suite, m.Stand, m.Created, len(m.Cases))
		for _, name := range m.Cases {
			Case(w, cases[name])
			fmt.Fprintln(w)
		}
		return nil
	}
	var probe map[string]json.RawMessage
	if err := model.ReadJSON(p, &probe); err != nil {
		return err
	}
	switch {
	case probe["case"] != nil:
		var c model.Case
		if err := model.ReadJSON(p, &c); err != nil {
			return err
		}
		Case(w, &c)
	case probe["runs"] != nil:
		var n model.Noise
		if err := model.ReadJSON(p, &n); err != nil {
			return err
		}
		Noise(w, &n)
	case probe["result"] != nil:
		var r model.Report
		if err := model.ReadJSON(p, &r); err != nil {
			return err
		}
		Report(w, &r)
	default:
		return fmt.Errorf("%s: not a recording, noise file or report", filepath.Base(p))
	}
	return nil
}

func compact(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	s := string(b)
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func bodyText(b model.Body) string {
	if b.Kind == "" || b.Kind == "empty" {
		return "(empty)"
	}
	return compact(b.Value)
}

// Case prints one case recording.
func Case(w io.Writer, c *model.Case) {
	fmt.Fprintf(w, "== %s  [%s]  sql mode %s\n", c.Case, c.Operation, c.SQLMode)
	if c.Error != "" {
		fmt.Fprintf(w, "   ERROR: %s\n", c.Error)
	}
	for _, a := range c.Anomalies {
		fmt.Fprintf(w, "   ANOMALY: %s\n", a)
	}
	for _, n := range c.Notes {
		fmt.Fprintf(w, "   NOTE: %s\n", n)
	}
	for i := range c.Steps {
		fmt.Fprintf(w, "-- step %s\n", c.StepName(i))
		for _, ex := range c.HTTP {
			if ex.Step != i {
				continue
			}
			fmt.Fprintf(w, "   http  %s %s %s → %d %s %s\n", ex.Name, ex.Method, ex.Path, ex.Status, ex.Headers["Content-Type"], bodyText(ex.Body))
			if ex.TransportError != "" {
				fmt.Fprintf(w, "         transport: %s\n", ex.TransportError)
			}
		}
		for _, tx := range c.Tx {
			if tx.Step != i {
				continue
			}
			kind := "tx"
			if tx.Implicit {
				kind = "autocommit"
			}
			extra := ""
			if tx.Isolation != "" {
				extra += " " + tx.Isolation
			}
			if tx.ReadOnly {
				extra += " read only"
			}
			fmt.Fprintf(w, "   %s %d (conn %d%s) → %s\n", kind, tx.ID, tx.Conn, extra, tx.Outcome)
			for _, seq := range tx.Statements {
				for _, st := range c.SQL {
					if st.Seq == seq {
						fmt.Fprintf(w, "      %-5s %s %s → %s\n", st.Kind, st.SQL, compact(st.Params), statementResult(st))
					}
				}
			}
		}
		for _, o := range c.Outbound {
			if o.Step == i {
				fmt.Fprintf(w, "   out   %s %s %s %s → %d\n", o.Stub, o.Method, o.Path, bodyText(o.Body), o.Status)
			}
		}
		for _, p := range c.Peer {
			if p.Step == i {
				fmt.Fprintf(w, "   peer  %s at %s fired=%v outcome=%s rows=%s %s\n", p.Name, p.At, p.Fired, p.Outcome, compact(p.Rows), p.Error)
			}
		}
		for _, f := range c.Induced {
			if f.Step == i {
				fmt.Fprintf(w, "   fail  %s fired=%v\n", f.Kind, f.Fired)
			}
		}
	}
	for _, m := range c.Messages {
		key := "null"
		if m.Key != nil {
			key = *m.Key
		}
		fmt.Fprintf(w, "   msg   %s[%d]#%d key=%s %s %s\n", m.Topic, m.Partition, m.Index, key, bodyText(m.Value), compact(m.Headers))
	}
	for _, name := range model.SortedKeys(c.State) {
		t := c.State[name]
		fmt.Fprintf(w, "   state %s: %d rows\n", name, len(t.Rows))
		for _, r := range t.Rows {
			fmt.Fprintf(w, "         %s\n", compact(r))
		}
	}
	fmt.Fprintf(w, "   (%d housekeeping statements not compared)\n", len(c.Housekeeping))
}

func statementResult(st model.Statement) string {
	switch {
	case st.Incomplete:
		return "incomplete"
	case st.Skipped:
		return "skipped"
	case st.Error != "":
		return "ERROR " + st.Error + " " + st.ErrorMessage
	}
	s := strings.Join(st.Tags, "; ")
	if st.Interference != "" {
		s += " [" + st.Interference + "]"
	}
	return s
}

// Noise prints a noise file.
func Noise(w io.Writer, n *model.Noise) {
	fmt.Fprintf(w, "noise of suite %s on stand %s from %d runs\n", n.Suite, n.Stand, n.Runs)
	for _, name := range model.SortedKeys(n.Cases) {
		cn := n.Cases[name]
		fmt.Fprintf(w, "== %s: %d entries\n", name, len(cn.Entries))
		for _, e := range cn.Entries {
			tok := ""
			if e.Token >= 0 {
				tok = fmt.Sprintf(" token %d", e.Token)
			}
			grp := ""
			if e.Group > 0 {
				grp = fmt.Sprintf(" group %d", e.Group)
			}
			extra := ""
			if e.Class != "" {
				extra += " " + e.Class
			}
			if e.Version != "" {
				extra += " v" + e.Version
			}
			if e.Rule != "" && e.LoNs != nil && e.HiNs != nil {
				extra += fmt.Sprintf(" anchor step %d, %s after its start, %s from its first sighting", e.Anchor, time.Duration(*e.LoNs), time.Duration(*e.HiNs))
			} else if e.Lo != nil && e.Hi != nil {
				extra += fmt.Sprintf(" anchor step %d, window offsets %dms..%dms (old rule)", e.Anchor, *e.Lo, *e.Hi)
			}
			if e.Digits > 0 {
				extra += fmt.Sprintf(", %d fractional digits", e.Digits)
			}
			if e.Distinct {
				extra += ", fresh in every run"
			}
			fmt.Fprintf(w, "   %-9s %s%s%s%s%s  e.g. %s\n", e.Kind, e.Channel, e.Path, tok, grp, extra, e.Sample)
		}
	}
	for _, name := range model.SortedKeys(n.Errors) {
		fmt.Fprintf(w, "== %s: ERROR %s\n", name, n.Errors[name])
	}
}

// Report prints a report.
func Report(w io.Writer, r *model.Report) {
	fmt.Fprintf(w, "suite %s\n  reference %s\n  candidate %s\n", r.Suite, r.Reference, r.Candidate)
	if r.CandidateIdentity != "" {
		fmt.Fprintf(w, "  candidate build identity %s (read from the candidate before and after every case)\n", r.CandidateIdentity)
	} else {
		fmt.Fprintf(w, "  candidate build identity: not recorded\n")
	}
	for _, c := range r.Cases {
		fmt.Fprintf(w, "%-5s %s [%s]\n", strings.ToUpper(c.Result), c.Case, c.Operation)
		if len(c.Dispatched) > 0 {
			fmt.Fprintf(w, "      covered: %s (sent: %s)\n", orNone(c.Covered), strings.Join(c.Dispatched, ", "))
		}
		if c.Error != "" {
			fmt.Fprintf(w, "      %s\n", firstLines(c.Error, 6))
		}
		for _, d := range c.Differences {
			more := ""
			if d.More > 0 {
				more = fmt.Sprintf(" (+%d more on this channel)", d.More)
			}
			fmt.Fprintf(w, "      channel %s, item %d, step %s, at %s%s\n", d.Channel, d.Index, d.Step, orRoot(d.Path), more)
			fmt.Fprintf(w, "        expected: %s\n        actual:   %s\n", compact(d.Expected), compact(d.Actual))
			if d.Note != "" {
				fmt.Fprintf(w, "        note:     %s\n", d.Note)
			}
			if d.Detail != nil {
				fmt.Fprintf(w, "        detail:   %s\n", compact(d.Detail))
			}
		}
		if len(c.Lenient) > 0 || len(c.Leniencies) > 0 {
			fmt.Fprintf(w, "      not compared exactly in this case:\n")
		}
		for _, l := range c.Lenient {
			fmt.Fprintf(w, "        - %s\n", l)
		}
		for _, l := range c.Leniencies {
			at := l.Channel + l.Path
			fmt.Fprintf(w, "        - %s %s: %s\n", at, l.What, l.Check)
			if l.Residual != "" {
				fmt.Fprintf(w, "            residual: %s\n", l.Residual)
			}
		}
	}
	if r.Repeat != "" {
		fmt.Fprintf(w, "second candidate run (generated values must vary): %s\n", r.Repeat)
	} else {
		fmt.Fprintf(w, "second candidate run: none; generated values were not checked to vary between candidate runs\n")
	}
	if r.Precision != "" {
		fmt.Fprintf(w, "precision of generated instants: %s\n", r.Precision)
	}
	if len(r.Limits) > 0 {
		fmt.Fprintf(w, "never observed, in any case:\n")
		for _, l := range r.Limits {
			fmt.Fprintf(w, "  - %s\n", l)
		}
	}
	fmt.Fprintf(w, "result: %s (%d passed, %d failed, %d errors)\n", strings.ToUpper(r.Result), r.Passed, r.Failed, r.Errors)
}

func orNone(xs []string) string {
	if len(xs) == 0 {
		return "NONE"
	}
	return strings.Join(xs, ", ")
}

func orRoot(p string) string {
	if p == "" {
		return "(whole item)"
	}
	return p
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = append(lines[:n], "…")
	}
	return strings.Join(lines, "\n      ")
}
