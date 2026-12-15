// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"regexp"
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

// clockCall matches a clock function at a word boundary, with any space
// before the parenthesis (`NOW ()`). current_timestamp is a keyword and
// may omit the parenthesis. Literals and comments are masked first.
var clockCallRE = regexp.MustCompile(`(?:^|[^a-z0-9_])(?:clock_timestamp|statement_timestamp|transaction_timestamp|timeofday|now)\s*\(|(?:^|[^a-z0-9_])current_timestamp(?:[^a-z0-9_]|$)`)

// clockProduces reports whether sql can hand a clock reading back to the
// client. An UPDATE or INSERT that sets a column to now() and returns no
// row does not: the application never saw that reading. A call only in a
// WHERE predicate, a string literal, or an identifier does not either.
func clockProduces(sql string) bool {
	main := mainStatement(maskSQL(sql))
	verb, _ := firstWord(main)
	switch verb {
	case "select", "values", "table":
		// The list the client receives. A call in FROM, JOIN ON, a
		// subquery, or WHERE, including WHERE(, does not.
		return clockCall(cutDepth0(main, " from ", " where ", " where(", " group ", " having ", " window ", " order ", " limit ", " offset ", " fetch ", " union ", " intersect ", " except ", " for "))
	case "insert", "update", "delete":
		if !depth0Has(main, " returning ") {
			return false
		}
		if clockCall(returningText(main)) {
			return true
		}
		// RETURNING can hand back a column the SET or VALUES list filled
		// from the clock. A call that appears only in WHERE did not.
		return clockCall(cutDepth0(main, " where ", " where(", " returning "))
	default:
		return false
	}
}

func clockCall(s string) bool { return clockCallRE.MatchString(s) }

// maskSQL lowercases sql and blanks comments, string literals and quoted
// identifiers, so a clock function inside one of those is not a call.
// Whitespace becomes spaces.
func maskSQL(sql string) string {
	s := strings.ToLower(sql)
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		switch s[i] {
		case '\'':
			i = maskQuote(s, i, &b, '\'', escapeString(s, i))
		case '"':
			i = maskQuote(s, i, &b, '"', false)
		case '-':
			if i+1 < len(s) && s[i+1] == '-' {
				for i < len(s) && s[i] != '\n' {
					b.WriteByte(' ')
					i++
				}
				continue
			}
			b.WriteByte(s[i])
			i++
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				b.WriteString("  ")
				i += 2
				for i < len(s) {
					if s[i] == '*' && i+1 < len(s) && s[i+1] == '/' {
						b.WriteString("  ")
						i += 2
						break
					}
					if s[i] == '\n' {
						b.WriteByte(' ')
					} else {
						b.WriteByte(' ')
					}
					i++
				}
				continue
			}
			b.WriteByte(s[i])
			i++
		case '$':
			if tag, ok := dollarTag(s[i:]); ok {
				closer := "$" + tag + "$"
				b.WriteByte(' ')
				i++
				for n := 0; n < len(tag)+1 && i < len(s); n++ {
					b.WriteByte(' ')
					i++
				}
				if j := strings.Index(s[i:], closer); j >= 0 {
					for n := 0; n < j+len(closer); n++ {
						b.WriteByte(' ')
					}
					i += j + len(closer)
					continue
				}
				for ; i < len(s); i++ {
					b.WriteByte(' ')
				}
				continue
			}
			b.WriteByte(s[i])
			i++
		case '\n', '\t', '\r':
			b.WriteByte(' ')
			i++
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// escapeString reports whether the quote at i opens an E'...' literal,
// whose backslash escapes a quote. A standard string does not.
func escapeString(s string, i int) bool {
	if i < 1 || s[i-1] != 'e' {
		return false
	}
	return i == 1 || !isSQLWord(s[i-2])
}

func maskQuote(s string, i int, b *strings.Builder, q byte, escape bool) int {
	b.WriteByte(' ')
	i++
	for i < len(s) {
		if escape && s[i] == '\\' && i+1 < len(s) {
			b.WriteByte(' ')
			b.WriteByte(' ')
			i += 2
			continue
		}
		if s[i] == q {
			b.WriteByte(' ')
			i++
			if i < len(s) && s[i] == q {
				b.WriteByte(' ')
				i++
				continue
			}
			return i
		}
		b.WriteByte(' ')
		i++
	}
	return i
}

func dollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	j := 1
	for j < len(s) && (s[j] == '_' || (s[j] >= 'a' && s[j] <= 'z') || (s[j] >= '0' && s[j] <= '9')) {
		j++
	}
	if j < len(s) && s[j] == '$' {
		return s[1:j], true
	}
	return "", false
}

// mainStatement drops a leading WITH list. The clock call that matters is
// the one in the statement whose rows the client reads.
func mainStatement(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "with ") {
		return s
	}
	i := skipSpace(s, len("with"))
	if strings.HasPrefix(s[i:], "recursive") && wordEnd(s, i+len("recursive")) {
		i = skipSpace(s, i+len("recursive"))
	}
	for {
		i = skipSpace(s, i)
		i = skipName(s, i)
		i = skipSpace(s, i)
		if i < len(s) && s[i] == '(' {
			i = skipParens(s, i)
			i = skipSpace(s, i)
		}
		if strings.HasPrefix(s[i:], "as") && wordEnd(s, i+2) {
			i = skipSpace(s, i+2)
			// AS [NOT] MATERIALIZED ( ... )
			j := i
			if strings.HasPrefix(s[j:], "not") && wordEnd(s, j+3) {
				j = skipSpace(s, j+3)
			}
			if strings.HasPrefix(s[j:], "materialized") && wordEnd(s, j+len("materialized")) {
				i = skipSpace(s, j+len("materialized"))
			}
		}
		if i < len(s) && s[i] == '(' {
			i = skipParens(s, i)
		}
		i = skipSpace(s, i)
		if i < len(s) && s[i] == ',' {
			i++
			continue
		}
		return strings.TrimSpace(s[i:])
	}
}

func wordEnd(s string, i int) bool {
	return i >= len(s) || !isSQLWord(s[i])
}

func isSQLWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
}

func skipSpace(s string, i int) int {
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return i
}

func skipName(s string, i int) int {
	if i < len(s) && s[i] == '"' {
		i++
		for i < len(s) && s[i] != '"' {
			i++
		}
		if i < len(s) {
			i++
		}
		return i
	}
	for i < len(s) && isSQLWord(s[i]) {
		i++
	}
	return i
}

func skipParens(s string, i int) int {
	if i >= len(s) || s[i] != '(' {
		return i
	}
	depth := 0
	for ; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return i
}

func firstWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && isSQLWord(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

func cutDepth0(s string, stops ...string) string {
	depth := 0
	end := len(s)
	for i := 0; i < len(s) && i < end; i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
		if depth != 0 {
			continue
		}
		for _, stop := range stops {
			if strings.HasPrefix(s[i:], stop) {
				end = i
			}
		}
	}
	return s[:end]
}

func depth0Has(s, phrase string) bool { return indexDepth0(s, phrase) >= 0 }

func indexDepth0(s, phrase string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
		if depth == 0 && strings.HasPrefix(s[i:], phrase) {
			return i
		}
	}
	return -1
}

func returningText(s string) string {
	i := indexDepth0(s, " returning ")
	if i < 0 {
		return ""
	}
	return s[i+len(" returning "):]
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
// Temporal order alone is not a dependency (D49): a locking read that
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
