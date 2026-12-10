//go:build ignore

// Package web audit, copied into the frozen worktree's rt/web without
// this build line and run as `go test -run TestRound2PropertyAudit`.
// It is not part of the module: go build ./... never compiles it.
package web

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

func TestRound2PropertyAudit(t *testing.T) {
	out := os.Getenv("REVIEW_OUT")
	if out == "" {
		out = "/tmp/jago-review-web-r2g-props.json"
	}
	report := map[string]any{}
	for _, line := range []string{"3.5", "4.0"} {
		names := make([]string, 0, len(bindable[line]))
		for n := range bindable[line] {
			names = append(names, n)
		}
		sort.Strings(names)
		counts := map[string]int{}
		var unclassified []string
		var shadowed []string
		byClass := map[string][]string{}
		for _, name := range names {
			class, why := classify(line, name)
			counts[class.String()]++
			byClass[class.String()] = append(byClass[class.String()], name)
			if why == "unclassified" {
				unclassified = append(unclassified, name)
			}
			if s := shadowedRule(line, name); s != "" {
				shadowed = append(shadowed, name+": "+s)
			}
		}
		sample := pick(names, 60)
		sampleRows := make([]map[string]string, 0, len(sample))
		for _, name := range sample {
			class, why := classify(line, name)
			sampleRows = append(sampleRows, map[string]string{
				"name": name, "class": class.String(), "why": why,
				"default": bindable[line][name].def, "deprecated": bindable[line][name].deprecation,
			})
		}
		honoured := pick(byClass["honoured"], 15)
		harmless := pick(byClass["harmless"], 15)
		refused := pick(byClass["refused"], 15)
		report[line] = map[string]any{
			"bindable":     len(names),
			"counts":       counts,
			"unclassified": unclassified,
			"shadowed":     shadowed,
			"sample60":     sampleRows,
			"honoured15":   honoured,
			"harmless15":   harmless,
			"refused15":    refused,
		}
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", out)
}

// pick is the review's stated sample: sorted names, index floor(k*(n-1)/(want-1)),
// skipping ahead when rounding collides.
func pick(names []string, want int) []string {
	if len(names) == 0 {
		return nil
	}
	if len(names) <= want {
		return append([]string(nil), names...)
	}
	out := make([]string, 0, want)
	used := map[int]bool{}
	for k := 0; k < want; k++ {
		i := k * (len(names) - 1) / (want - 1)
		for used[i] {
			i++
		}
		if i >= len(names) {
			break
		}
		used[i] = true
		out = append(out, names[i])
	}
	return out
}

// shadowedRule reports a later, longer rule of a different class that
// the first match hides. A longer rule that loses is an ordering bug.
func shadowedRule(line, name string) string {
	var winner *propRule
	for i := range propertyRules {
		r := &propertyRules[i]
		if !r.appliesTo(line) || !ruleMatches(r, name) {
			continue
		}
		if winner == nil {
			winner = r
			continue
		}
		if len(r.match) > len(winner.match) && r.class != winner.class {
			return winner.match + "=" + winner.class.String() + " hides " + r.match + "=" + r.class.String()
		}
	}
	return ""
}

func ruleMatches(r *propRule, name string) bool {
	if r.match == name {
		return true
	}
	if strings.HasSuffix(r.match, ".") && strings.HasPrefix(name, r.match) {
		return true
	}
	if !strings.HasSuffix(r.match, ".") && strings.HasSuffix(r.match, "-") && strings.HasPrefix(name, r.match) {
		return true
	}
	return false
}
