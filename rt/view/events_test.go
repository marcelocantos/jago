// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// recordedEvents is testdata/petclinic/views/events.json: every
// template as Thymeleaf's parser read it inside the application.
func recordedEvents(t *testing.T) map[string][]Event {
	t.Helper()
	data, err := os.ReadFile(viewsRecorded + "/events.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string][][2]string
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	out := map[string][]Event{}
	for name, events := range raw {
		for _, e := range events {
			out[name] = append(out[name], Event{e[0], e[1]})
		}
	}
	return out
}

func TestParseMatchesThymeleaf(t *testing.T) {
	e := petclinic(t)
	recorded := recordedEvents(t)
	if len(recorded) != 12 {
		t.Fatalf("events for %d templates, want 12", len(recorded))
	}
	for _, name := range e.Templates() {
		if err := e.CheckEvents(name, recorded[name]); err != nil {
			t.Error(err)
		}
	}
}

// A template read differently is named with the line and refused.
func TestParseDifferenceRefusesTheTemplate(t *testing.T) {
	e := petclinic(t)
	events := slices.Clone(recordedEvents(t)["welcome"])
	i := slices.IndexFunc(events, func(ev Event) bool { return ev.Kind == "close" })
	events[i].Kind = "synthetic"
	err := e.CheckEvents("welcome", events)
	if err == nil || !strings.HasPrefix(err.Error(), "welcome:") || !strings.Contains(err.Error(), "differently") {
		t.Fatalf("got %v", err)
	}
	var b bytes.Buffer
	if err := e.Render(&b, "welcome", nil, RequestContext{Locale: "en"}); err == nil || b.Len() != 0 {
		t.Fatalf("rendered a template read differently: %v", err)
	}
}
