// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"fmt"
	"strings"
)

// Event is one part of a template as Thymeleaf's own parser reports it,
// with the source it writes back: "text", "other" (a comment or
// declaration), "standalone" (a void or minimized element), "open",
// "close" and "unmatched" (a close tag that closes nothing). The view
// recorder (internal/witness) dumps them from the running application.
type Event struct{ Kind, Text string }

// CheckEvents compares how this package read a template with how
// Thymeleaf read it. A template they read differently is refused from
// then on: its output could not be trusted.
func (e *Engine) CheckEvents(name string, thymeleaf []Event) error {
	t, ok := e.templates[name]
	if !ok {
		return fmt.Errorf("no template %q", name)
	}
	if t.nodes == nil {
		return fmt.Errorf("%s: not read", name)
	}
	ours := joinText(events(nil, t.nodes))
	theirs := joinText(thymeleaf)
	line := 1
	for i := range max(len(ours), len(theirs)) {
		var a, b Event
		if i < len(ours) {
			a = ours[i]
		}
		if i < len(theirs) {
			b = theirs[i]
		}
		if a != b {
			err := fmt.Errorf("%s:%d: unsupported: Thymeleaf reads this differently: %s %q, here %s %q",
				name, line, b.Kind, b.Text, a.Kind, a.Text)
			t.errs = append(t.errs, err)
			return err
		}
		line += strings.Count(a.Text, "\n")
	}
	return nil
}

func events(out []Event, nodes []*node) []Event {
	for _, n := range nodes {
		switch {
		case n.kind == nText && n.inline != nil:
			// Thymeleaf's parser makes an element of each [[...]].
			for _, p := range n.inline {
				if p.e == nil {
					out = append(out, Event{"text", p.text})
					continue
				}
				out = append(out, Event{"open", `<th:blockth:text="` + p.src + `">`}, Event{"close", "</th:block>"})
			}
		case n.kind == nText:
			out = append(out, Event{"text", n.text})
		case n.kind == nOther && n.unmatched:
			out = append(out, Event{"unmatched", n.text})
		case n.kind == nOther:
			out = append(out, Event{"other", n.text})
		case n.void || n.selfClose:
			out = append(out, Event{"standalone", n.rawOpen})
		default:
			out = append(out, Event{"open", n.rawOpen})
			out = events(out, n.children)
			out = append(out, Event{"close", n.closeRaw})
		}
	}
	return out
}

// joinText merges neighbouring texts and drops empty ones: where a
// parser splits a run of text is not a difference in what it read.
func joinText(in []Event) []Event {
	var out []Event
	for _, e := range in {
		if e.Kind == "text" && e.Text == "" {
			continue
		}
		if n := len(out); n > 0 && e.Kind == "text" && out[n-1].Kind == "text" {
			out[n-1].Text += e.Text
			continue
		}
		out = append(out, e)
	}
	return out
}
