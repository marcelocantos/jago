// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"strings"
	"testing"
)

// source is a Source over a flat map of dotted names, like rt/config's
// environment: Sub strips the prefix.
func source(m map[string]string) Source {
	return Source{
		Get: func(k string) (string, bool) { v, ok := m[k]; return v, ok },
		Sub: func(prefix string) map[string]string {
			out := map[string]string{}
			for k, v := range m {
				if rest, ok := strings.CutPrefix(k, prefix+"."); ok {
					out[rest] = v
				}
			}
			return out
		},
	}
}

func TestServiceNamePrecedence(t *testing.T) {
	for _, c := range []struct {
		name string
		in   map[string]string
		want string
	}{
		{"nothing", nil, "unknown_service:java"},
		{"application name", map[string]string{"spring.application.name": "app"}, "app"},
		{"resource attribute over application", map[string]string{"spring.application.name": "app", "otel.resource.attributes": "service.name=res,x=y"}, "res"},
		{"otel.service.name over all", map[string]string{"spring.application.name": "app", "otel.resource.attributes": "service.name=res", "otel.service.name": "svc"}, "svc"},
	} {
		s, err := FromSource(source(c.in))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if s.ServiceName != c.want {
			t.Errorf("%s: service name %q, want %q", c.name, s.ServiceName, c.want)
		}
	}
}

func TestActive(t *testing.T) {
	for _, c := range []struct {
		name string
		in   map[string]string
		want bool
	}{
		{"default", nil, true},
		{"sdk disabled", map[string]string{"otel.sdk.disabled": "true"}, false},
		{"module off", map[string]string{"otel.instrumentation.spring-webmvc.enabled": "false"}, false},
		{"common off", map[string]string{"otel.instrumentation.common.default-enabled": "false"}, false},
		{"module on over common off", map[string]string{"otel.instrumentation.common.default-enabled": "false", "otel.instrumentation.spring-webmvc.enabled": "true"}, true},
		{"relaxed spelling", map[string]string{"otel.instrumentation.spring_webmvc.enabled": "false"}, false},
	} {
		s, err := FromSource(source(c.in))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if s.Active != c.want {
			t.Errorf("%s: active %v, want %v", c.name, s.Active, c.want)
		}
	}
}

func TestEndpoint(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", "http://localhost:4318/v1/traces"},
		{"http://collector:4318", "http://collector:4318/v1/traces"},
	} {
		m := map[string]string{}
		if c.in != "" {
			m["otel.exporter.otlp.endpoint"] = c.in
		}
		s, err := FromSource(source(m))
		if err != nil {
			t.Fatal(err)
		}
		if s.Endpoint != c.want {
			t.Errorf("endpoint %q gave %q, want %q", c.in, s.Endpoint, c.want)
		}
	}
	// The traces-specific URL is used as given and wins.
	s, err := FromSource(source(map[string]string{"otel.exporter.otlp.endpoint": "http://a:1", "otel.exporter.otlp.traces.endpoint": "http://b:2/t"}))
	if err != nil {
		t.Fatal(err)
	}
	if s.Endpoint != "http://b:2/t" {
		t.Errorf("endpoint %q", s.Endpoint)
	}
}

// What the pack does not model is refused by name, never ignored.
func TestRefusals(t *testing.T) {
	for name, value := range map[string]string{
		"otel.traces.sampler":         "jaeger_remote",
		"otel.traces.exporter":        "zipkin",
		"otel.propagators":            "b3",
		"otel.exporter.otlp.protocol": "grpc",
		"otel.instrumentation.http.server.capture-request-headers": "x-a",
		"otel.span.attribute.count.limit":                          "1",
		"otel.experimental.something":                              "1",
	} {
		_, err := FromSource(source(map[string]string{name: value}))
		if err == nil || !strings.Contains(err.Error(), "not implemented") {
			t.Errorf("%s=%s: got %v, want a refusal", name, value, err)
		}
	}
	// Harmless: another signal.
	for _, name := range []string{"otel.metrics.exporter", "otel.logs.exporter", "otel.exporter.otlp.metrics.endpoint"} {
		if _, err := FromSource(source(map[string]string{name: "none"})); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Environment spelling is the same property.
	if _, err := FromSource(source(map[string]string{"OTEL_TRACES_SAMPLER": "jaeger_remote"})); err == nil {
		// Source.Sub only binds "otel."; the real environment relaxes
		// OTEL_* itself, which cmd/jago's try test holds.
		t.Log("flat map does not relax env names (rt/config does)")
	}
}

func TestInvalidValues(t *testing.T) {
	for name, value := range map[string]string{
		"otel.sdk.disabled":        "maybe",
		"otel.resource.attributes": "novalue",
		"otel.traces.sampler.arg":  "x",
	} {
		m := map[string]string{name: value}
		if name == "otel.traces.sampler.arg" {
			m["otel.traces.sampler"] = "traceidratio"
		}
		if _, err := FromSource(source(m)); err == nil {
			t.Errorf("%s=%s was accepted", name, value)
		}
	}
}

func TestCanon(t *testing.T) {
	a, b := canon("otel.traces.sampler.arg"), canon("OTEL_TRACES_SAMPLER_ARG")
	if a != b || a != canon("otel.traces.sampler-arg") {
		t.Errorf("canon: %q %q", a, b)
	}
}

// The SDK reads otel.traces.exporter as a set: "none,none" is the one
// entry none, which exports nothing; none beside another exporter is a
// configuration error on the JVM.
func TestTracesExporterList(t *testing.T) {
	for in, want := range map[string]string{
		"otlp": "otlp", "otlp,otlp": "otlp", "OTLP": "otlp",
		"none": "none", "none,none": "none", " none , none ": "none", "none,": "none",
	} {
		s, err := FromSource(source(map[string]string{"otel.traces.exporter": in}))
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if s.TracesExporter != want {
			t.Errorf("otel.traces.exporter=%q gave %q, want %q", in, s.TracesExporter, want)
		}
	}
	for _, in := range []string{"otlp,none", "none,otlp"} {
		if _, err := FromSource(source(map[string]string{"otel.traces.exporter": in})); err == nil || !strings.Contains(err.Error(), "not implemented") {
			t.Errorf("%q: got %v, want a refusal", in, err)
		}
	}
}
