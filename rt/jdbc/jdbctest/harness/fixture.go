// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Value is the recorded form of a value: its Java class name and a
// canonical text, or its items. The recorder's Enc.java writes it for
// Java values; Encode writes it for Go values.
type Value struct {
	Type    string     `json:"type"`
	Class   string     `json:"class,omitempty"`
	Value   *string    `json:"value,omitempty"`
	Text    string     `json:"text,omitempty"`
	Items   []Value    `json:"items,omitempty"`
	Entries [][2]Value `json:"entries,omitempty"`
}

// Exception is a recorded throwable.
type Exception struct {
	Class        string     `json:"class"`
	Message      *string    `json:"message"`
	SQLState     *string    `json:"sql_state,omitempty"`
	UpdateCounts *Value     `json:"update_counts,omitempty"`
	Cause        *Exception `json:"cause,omitempty"`
}

// Step is one recorded step of a scenario.
type Step struct {
	Name      string     `json:"name"`
	Value     *Value     `json:"value,omitempty"`
	Exception *Exception `json:"exception,omitempty"`
	// Peer is what a second connection saw: the first column of each
	// row.
	Peer      []string `json:"peer,omitempty"`
	PeerError string   `json:"peer_error,omitempty"`
}

// Fixture is everything recorded for one scenario.
type Fixture struct {
	Scenario   string              `json:"scenario"`
	Steps      []Step              `json:"steps"`
	Tables     map[string][]string `json:"tables"`
	Transcript *Transcript         `json:"transcript"`
}

// FixtureDir is the fixture directory of a pack ("jdbc" or "tx") for a
// Spring Boot line ("3.5").
// The txjpa pack (the transaction scenarios under
// JpaTransactionManager) keeps its fixtures in rt/tx.
func FixtureDir(pack, bootLine string) string {
	if pack == "txjpa" {
		return filepath.Join(filepath.Dir(filepath.Dir(TestdataDir())), "tx", "testdata", "fixtures-jpa", "boot-"+bootLine)
	}
	return filepath.Join(filepath.Dir(filepath.Dir(TestdataDir())), pack, "testdata", "fixtures", "boot-"+bootLine)
}

// FixturePath is where the fixture of a scenario ("jdbc/update-args")
// lives.
func FixturePath(scenario, bootLine string) (string, error) {
	pack, name, ok := strings.Cut(scenario, "/")
	if !ok || (pack != "jdbc" && pack != "tx" && pack != "txjpa") {
		return "", fmt.Errorf("jdbctest: scenario %q must be named jdbc/..., tx/... or txjpa/...", scenario)
	}
	return filepath.Join(FixtureDir(pack, bootLine), name+".json"), nil
}

// ReadFixture loads a recorded fixture.
func ReadFixture(scenario, bootLine string) (*Fixture, error) {
	path, err := FixturePath(scenario, bootLine)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := &Fixture{}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// Recorded lists the scenarios of a pack that have a fixture.
func Recorded(pack, bootLine string) ([]string, error) {
	entries, err := os.ReadDir(FixtureDir(pack, bootLine))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			names = append(names, pack+"/"+name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// Texts that differ between two runs of the same implementation and are
// masked on both sides before comparing: a pool wait in milliseconds,
// a transaction deadline, the identity hash in the default toString of
// a byte array, and the process and transaction numbers in the
// server's description of a deadlock.
var noise = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`request timed out after \d+ms`), "request timed out after <N>ms"},
	{regexp.MustCompile(`deadline was .*$`), "deadline was <T>"},
	{regexp.MustCompile(`\[B@[0-9a-f]+`), "[B@<hash>"},
	// List.of(a, b) is ImmutableCollections$List12 in the JDK and
	// $ListN in rt/java, which has no List12 (reported to its maker;
	// rt/jdbc only prints the class name of a list it was given).
	{regexp.MustCompile(`ImmutableCollections\$List(12|N)\b`), "ImmutableCollections$List<12|N>"},
	{regexp.MustCompile(`\(List(12|N)\)`), "(List<12|N>)"},
	// A byte array's default toString parsed as a number: how much of
	// it Java's BigInteger quotes depends on the length of the hash.
	{regexp.MustCompile(`For input string: "\[B?"`), `For input string: "[B@<hash> prefix"`},
	// The server's account of a deadlock names the backend processes
	// and transaction ids involved.
	{regexp.MustCompile(`Process \d+ waits for (\w+) on transaction \d+; blocked by process \d+\.`),
		"Process <P> waits for $1 on transaction <X>; blocked by process <P>."},
}

// A pg_terminate_backend / pg_cancel_backend parameter is a backend
// process id. The server assigns a new one every run, and the
// transcript already says which connection died afterwards.
var backendPIDParam = regexp.MustCompile(`(\$\d+) = '\d+'`)

func mask(s *string) *string {
	if s == nil {
		return nil
	}
	out := *s
	for _, n := range noise {
		out = n.re.ReplaceAllString(out, n.repl)
	}
	return &out
}

// normalise prepares a recorded value for comparison: the concrete
// class of a list, set or other collection is not compared (a scenario
// may build one with List.of where its twin uses an ArrayList); the
// class of a map is. The texts masked in exception messages are masked
// in values too.
func normalise(v *Value) *Value {
	if v == nil {
		return nil
	}
	c := *v
	if c.Type == "list" || c.Type == "set" || c.Type == "collection" {
		c.Class = ""
	}
	// A scenario may record the text of an exception as a value.
	c.Value = mask(v.Value)
	if c.Items != nil {
		c.Items = make([]Value, len(v.Items))
		for i := range v.Items {
			c.Items[i] = *normalise(&v.Items[i])
		}
	}
	if c.Entries != nil {
		c.Entries = make([][2]Value, len(v.Entries))
		for i := range v.Entries {
			c.Entries[i] = [2]Value{*normalise(&v.Entries[i][0]), *normalise(&v.Entries[i][1])}
		}
	}
	return &c
}

func maskException(e *Exception) *Exception {
	if e == nil {
		return nil
	}
	c := *e
	c.Message = mask(e.Message)
	c.UpdateCounts = normalise(e.UpdateCounts)
	c.Cause = maskException(e.Cause)
	return &c
}

// Diff compares what the packs did with what Spring did and returns one
// line per difference, empty when they agree. Statement transcripts
// compare the SQL text, the parameters as the server rendered them, the
// errors the server raised and which connection each arrived on.
func Diff(want, got *Fixture) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	for i := 0; i < len(want.Steps) || i < len(got.Steps); i++ {
		if i >= len(got.Steps) {
			add("step %d %q: recorded from Spring, missing here", i, want.Steps[i].Name)
			continue
		}
		if i >= len(want.Steps) {
			add("step %d %q: not in the recording", i, got.Steps[i].Name)
			continue
		}
		w, g := want.Steps[i], got.Steps[i]
		w.Exception, g.Exception = maskException(w.Exception), maskException(g.Exception)
		w.Value, g.Value = normalise(w.Value), normalise(g.Value)
		wj, gj := compact(w), compact(g)
		if wj != gj {
			add("step %d %q:\n    spring: %s\n    go:     %s", i, w.Name, wj, gj)
		}
	}

	for _, table := range Tables {
		w, g := want.Tables[table], got.Tables[table]
		if compact(w) != compact(g) {
			add("table %s:\n    spring: %s\n    go:     %s", table, compact(w), compact(g))
		}
	}

	we, ge := want.Transcript.Entries, got.Transcript.Entries
	for i := 0; i < len(we) || i < len(ge); i++ {
		var w, g Entry
		if i < len(we) {
			w = we[i]
		}
		if i < len(ge) {
			g = ge[i]
		}
		w.Raw, g.Raw = "", ""
		if strings.Contains(w.SQL, "pg_terminate_backend") || strings.Contains(w.SQL, "pg_cancel_backend") ||
			strings.Contains(g.SQL, "pg_terminate_backend") || strings.Contains(g.SQL, "pg_cancel_backend") {
			w.Parameters = backendPIDParam.ReplaceAllString(w.Parameters, "$1 = '<pid>'")
			g.Parameters = backendPIDParam.ReplaceAllString(g.Parameters, "$1 = '<pid>'")
		}
		if w != g {
			add("transcript entry %d:\n    spring: %s\n    go:     %s", i, compact(w), compact(g))
		}
	}
	return diffs
}

func compact(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(data)
}
