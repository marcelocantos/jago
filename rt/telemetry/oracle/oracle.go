// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package oracle holds what the JVM did, and the comparison of what this
// runtime does with it. The JVM is the OpenTelemetry Spring Boot starter
// (testdata/Witness.java) serving requests under each Profile and
// exporting every span it ends; testdata/jvm-server-spans.json is that
// recording. A span is compared field by field, and a field that is not
// compared is in Tolerated with its reason: nothing else may differ.
package oracle

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Golden is the recording.
type Golden struct {
	// Starter is the starter's version, Boot the Spring Boot line it ran
	// under.
	Starter  string    `json:"starter"`
	Boot     string    `json:"boot"`
	Profiles []Profile `json:"profiles"`
}

// Profile is one boot of the application: its Spring properties and the
// requests sent to it in order.
type Profile struct {
	Name       string    `json:"name"`
	Properties []string  `json:"properties,omitempty"`
	Requests   []Request `json:"requests"`
}

// Request is one raw request ("\n" stands for CRLF), the status line the
// JVM answered it with and the spans the starter ended while serving it
// (none for a request that never reached its filter).
type Request struct {
	Name   string `json:"name"`
	Raw    string `json:"raw"`
	Status string `json:"status"`
	Spans  []Span `json:"spans"`
}

// Span is an exported span. Attribute values are "TYPE:value", the JVM's
// AttributeKey type and the value's string form.
type Span struct {
	Name              string            `json:"name"`
	Kind              string            `json:"kind"`
	Trace             string            `json:"trace"`
	Parent            string            `json:"parent"`
	ParentRemote      bool              `json:"parentRemote"`
	Sampled           bool              `json:"sampled"`
	Tracestate        string            `json:"tracestate"`
	Status            string            `json:"status"`
	StatusDescription string            `json:"statusDescription"`
	Attributes        map[string]string `json:"attributes"`
	Resource          map[string]string `json:"resource"`
	Scope             string            `json:"scope"`
	ScopeVersion      string            `json:"scopeVersion"`
	Duration          int64             `json:"duration"`
	Events            []Event           `json:"events"`
}

// Event is a span event.
type Event struct {
	Name       string            `json:"name"`
	Attributes map[string]string `json:"attributes"`
}

// Load reads a recording.
func Load(path string) (*Golden, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g Golden
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &g, nil
}

// Save writes a recording.
func (g *Golden) Save(path string) error {
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Tolerated is every field of a span that Compare does not hold to the
// JVM, with the reason. A difference in any other field is a failure.
var Tolerated = []struct{ Field, Reason string }{
	{"duration", "wall-clock time of the run"},
	{"trace (new trace)", "a span with no remote parent starts a trace with a random id, on both sides; only its shape is compared"},
	{"span id", "random on both sides, and the JVM recording does not keep it"},
	{"attributes[network.peer.port]", "the client's ephemeral port; compared as a positive integer"},
	{"events[exception].attributes[exception.stacktrace]", "the JVM's frames (Tomcat, Spring, the application) have no counterpart; compared as present"},
	{"resource[host.*, os.*, process.*]", "properties of the machine and the JVM process the recording was made on"},
	{"resource[telemetry.sdk.language, telemetry.sdk.version]", "the SDK is the Go one, by design"},
	{"resource[service.instance.id]", "a random UUID on both sides; compared as a UUID"},
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// carriedResource are the resource attributes compared.
func carriedResource(k string) bool {
	switch {
	case k == "service.name", k == "telemetry.distro.name", k == "telemetry.distro.version", k == "telemetry.sdk.name":
		return true
	case strings.HasPrefix(k, "host."), strings.HasPrefix(k, "os."), strings.HasPrefix(k, "process."),
		k == "telemetry.sdk.language", k == "telemetry.sdk.version", k == "service.instance.id":
		return false
	}
	// What otel.resource.attributes set.
	return true
}

// Compare lists every way got differs from the JVM's want, none when the
// span matches. want is what the JVM exported, got what this runtime
// did.
func Compare(want, got Span) []string {
	var d []string
	diff := func(field string, w, g any) {
		if fmt.Sprint(w) != fmt.Sprint(g) {
			d = append(d, fmt.Sprintf("%s: JVM %v, here %v", field, w, g))
		}
	}
	diff("name", want.Name, got.Name)
	diff("kind", want.Kind, got.Kind)
	diff("status", want.Status, got.Status)
	diff("statusDescription", want.StatusDescription, got.StatusDescription)
	diff("scope", want.Scope, got.Scope)
	diff("scopeVersion", want.ScopeVersion, got.ScopeVersion)
	diff("sampled", want.Sampled, got.Sampled)
	diff("parentRemote", want.ParentRemote, got.ParentRemote)
	if want.ParentRemote {
		// An incoming trace continues: the same trace, the sender's span
		// as parent, the sender's tracestate.
		diff("trace", want.Trace, got.Trace)
		diff("parent", want.Parent, got.Parent)
	} else if got.Parent != "0000000000000000" || len(got.Trace) != 32 || strings.Trim(got.Trace, "0") == "" {
		d = append(d, fmt.Sprintf("a root span has parent %q and trace %q", got.Parent, got.Trace))
	}
	diff("tracestate", want.Tracestate, got.Tracestate)

	d = append(d, compareMaps("attributes", want.Attributes, got.Attributes, func(k, w, g string) string {
		if k == "network.peer.port" {
			if !strings.HasPrefix(g, "LONG:") || strings.TrimPrefix(g, "LONG:") == "0" {
				return fmt.Sprintf("%s: JVM %s, here %s (want a port)", k, w, g)
			}
			return ""
		}
		return ""
	})...)
	wantRes, gotRes := map[string]string{}, map[string]string{}
	for k, v := range want.Resource {
		if carriedResource(k) {
			wantRes[k] = v
		}
	}
	for k, v := range got.Resource {
		if carriedResource(k) {
			gotRes[k] = v
		}
	}
	d = append(d, compareMaps("resource", wantRes, gotRes, nil)...)
	if id := got.Resource["service.instance.id"]; !uuid.MatchString(strings.TrimPrefix(id, "STRING:")) {
		d = append(d, fmt.Sprintf("resource[service.instance.id]: %q is not a UUID", id))
	}

	if len(want.Events) != len(got.Events) {
		d = append(d, fmt.Sprintf("events: JVM %d, here %d", len(want.Events), len(got.Events)))
	} else {
		for i := range want.Events {
			diff(fmt.Sprintf("events[%d].name", i), want.Events[i].Name, got.Events[i].Name)
			d = append(d, compareMaps(fmt.Sprintf("events[%d].attributes", i), want.Events[i].Attributes, got.Events[i].Attributes,
				func(k, w, g string) string {
					if k == "exception.stacktrace" {
						if strings.TrimPrefix(g, "STRING:") == "" {
							return k + ": no stack trace"
						}
						return "tolerated"
					}
					return ""
				})...)
		}
	}
	return d
}

// compareMaps compares two attribute maps. special may take over a key:
// "" means compare it exactly, "tolerated" accept it, anything else is
// the difference.
func compareMaps(field string, want, got map[string]string, special func(k, w, g string) string) []string {
	var d []string
	keys := map[string]bool{}
	for k := range want {
		keys[k] = true
	}
	for k := range got {
		keys[k] = true
	}
	var sorted []string
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		w, wok := want[k]
		g, gok := got[k]
		switch {
		case wok && !gok:
			d = append(d, fmt.Sprintf("%s[%s]: JVM %s, missing here", field, k, w))
			continue
		case !wok && gok:
			d = append(d, fmt.Sprintf("%s[%s]: not in the JVM's span, here %s", field, k, g))
			continue
		}
		if special != nil {
			if msg := special(k, w, g); msg == "tolerated" || msg == "" && k == "network.peer.port" {
				continue
			} else if msg != "" {
				d = append(d, field+"["+msg+"]")
				continue
			}
		}
		if w != g {
			d = append(d, fmt.Sprintf("%s[%s]: JVM %s, here %s", field, k, w, g))
		}
	}
	return d
}

// FromSDK converts an ended span of the Go SDK to the recording's form.
func FromSDK(s sdktrace.ReadOnlySpan) Span {
	typed := func(kvs []attribute.KeyValue) map[string]string {
		m := map[string]string{}
		for _, kv := range kvs {
			switch kv.Value.Type() {
			case attribute.STRING:
				m[string(kv.Key)] = "STRING:" + kv.Value.AsString()
			case attribute.INT64:
				m[string(kv.Key)] = fmt.Sprintf("LONG:%d", kv.Value.AsInt64())
			case attribute.BOOL:
				m[string(kv.Key)] = fmt.Sprintf("BOOLEAN:%v", kv.Value.AsBool())
			default:
				m[string(kv.Key)] = kv.Value.Emit()
			}
		}
		return m
	}
	status := map[int]string{0: "UNSET", 1: "ERROR", 2: "OK"}[int(s.Status().Code)]
	out := Span{
		Name: s.Name(), Kind: strings.ToUpper(s.SpanKind().String()),
		Trace: s.SpanContext().TraceID().String(), Parent: s.Parent().SpanID().String(),
		ParentRemote: s.Parent().IsRemote(), Sampled: s.SpanContext().IsSampled(),
		Status: status, StatusDescription: s.Status().Description,
		Attributes: typed(s.Attributes()), Resource: typed(s.Resource().Attributes()),
		Scope: s.InstrumentationScope().Name, ScopeVersion: s.InstrumentationScope().Version,
		Duration: s.EndTime().Sub(s.StartTime()).Nanoseconds(),
	}
	// The JVM prints a span with no parent as the all-zero id.
	if !s.Parent().SpanID().IsValid() {
		out.Parent = "0000000000000000"
	}
	var ts []string
	for _, kv := range strings.Split(s.SpanContext().TraceState().String(), ",") {
		if kv != "" {
			ts = append(ts, kv)
		}
	}
	out.Tracestate = strings.Join(ts, ",")
	for _, e := range s.Events() {
		out.Events = append(out.Events, Event{Name: e.Name, Attributes: typed(e.Attributes)})
	}
	return out
}
