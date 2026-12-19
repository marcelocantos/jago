// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Settings is what the application's configuration says about the
// OpenTelemetry Spring Boot starter's server tracing. It is read only
// through the Source passed to FromSource, which the generated binary
// builds over rt/config's Environment.
type Settings struct {
	// Active is whether the starter's WebMvc6 filter is registered and
	// recording: false when the SDK is disabled or the spring-webmvc
	// instrumentation is switched off.
	Active bool
	// ServiceName and Attributes are the resource.
	ServiceName string
	Attributes  map[string]string

	// TracesExporter is "otlp" or "none".
	TracesExporter string
	// Endpoint is the URL spans are posted to.
	Endpoint    string
	Headers     map[string]string
	Timeout     time.Duration
	Compression string

	// Sampler is the sampler's name, SamplerArg its ratio.
	Sampler    string
	SamplerArg float64
	// TraceContext and Baggage say which propagators read the request.
	TraceContext, Baggage bool

	// Batch span processor.
	ScheduleDelay time.Duration
	MaxQueueSize  int
	MaxBatchSize  int
	ExportTimeout time.Duration
}

const (
	defaultEndpoint = "http://localhost:4318/v1/traces"
	// The starter's defaults: SDK autoconfigure's.
	defaultScheduleDelay = 5 * time.Second
	defaultMaxQueueSize  = 2048
	defaultMaxBatchSize  = 512
	defaultExportTimeout = 30 * time.Second
	defaultOTLPTimeout   = 10 * time.Second
)

// FromSource reads the settings. It returns an error naming the first
// property it does not implement (Refusals), or one whose value is not
// valid.
func FromSource(src Source) (*Settings, error) {
	values := src.Values()
	names := src.Names()
	if refused := Refusals(names, func(name string) (string, bool) { v, ok := values[name]; return v, ok }); len(refused) != 0 {
		return nil, fmt.Errorf("telemetry: not implemented: %s", refused[0])
	}
	// get reads an honoured property under any of its spellings.
	have := map[string]string{}
	for name, v := range values {
		have[canon(name)] = strings.TrimSpace(v)
	}
	get := func(name string) (string, bool) {
		if v, ok := have[canon(name)]; ok {
			return v, true
		}
		return src.Get(name)
	}
	s := &Settings{
		Active: true, Attributes: map[string]string{}, TracesExporter: "otlp", Timeout: defaultOTLPTimeout,
		Sampler: "parentbased_always_on", TraceContext: true, Baggage: true,
		ScheduleDelay: defaultScheduleDelay, MaxQueueSize: defaultMaxQueueSize, MaxBatchSize: defaultMaxBatchSize, ExportTimeout: defaultExportTimeout,
	}
	boolean := func(name string) (value, set bool, err error) {
		v, ok := get(name)
		if !ok || v == "" {
			return false, false, nil
		}
		switch strings.ToLower(v) {
		case "true":
			return true, true, nil
		case "false":
			return false, true, nil
		}
		return false, true, fmt.Errorf("telemetry: %s=%q is not a boolean", name, v)
	}
	if disabled, _, err := boolean("otel.sdk.disabled"); err != nil {
		return nil, err
	} else if disabled {
		s.Active = false
	}
	// ConditionalOnEnabledInstrumentation: the module's own switch, else
	// the common default, else on.
	if on, set, err := boolean("otel.instrumentation.spring-webmvc.enabled"); err != nil {
		return nil, err
	} else if set {
		s.Active = s.Active && on
	} else if on, set, err := boolean("otel.instrumentation.common.default-enabled"); err != nil {
		return nil, err
	} else if set {
		s.Active = s.Active && on
	}

	// The resource: otel.service.name over service.name in
	// otel.resource.attributes over spring.application.name.
	if v, ok := get("otel.resource.attributes"); ok {
		attrs, err := parsePairs("otel.resource.attributes", v, true)
		if err != nil {
			return nil, err
		}
		s.Attributes = attrs
	}
	if v, ok := get("otel.service.name"); ok && v != "" {
		s.ServiceName = v
	} else if v, ok := s.Attributes["service.name"]; ok && v != "" {
		s.ServiceName = v
	} else if v, ok := get("spring.application.name"); ok && v != "" {
		s.ServiceName = v
	} else {
		s.ServiceName = "unknown_service:java"
	}
	delete(s.Attributes, "service.name")

	if v, ok := get("otel.traces.exporter"); ok && v != "" {
		// The SDK reads the list as a set of non-blank names: "none,none"
		// is the one entry none, and exports nothing.
		s.TracesExporter = "otlp"
		if names := exporterSet(v); len(names) == 1 && names[0] == "none" {
			s.TracesExporter = "none"
		}
	}
	// A signal-specific property wins over the general one.
	first := func(names ...string) (string, bool) {
		for _, n := range names {
			if v, ok := get(n); ok && v != "" {
				return v, true
			}
		}
		return "", false
	}
	s.Endpoint = defaultEndpoint
	if v, ok := get("otel.exporter.otlp.traces.endpoint"); ok && v != "" {
		s.Endpoint = v
	} else if v, ok := get("otel.exporter.otlp.endpoint"); ok && v != "" {
		s.Endpoint = strings.TrimSuffix(v, "/") + "/v1/traces"
	}
	if _, err := url.Parse(s.Endpoint); err != nil {
		return nil, fmt.Errorf("telemetry: the OTLP endpoint %q is not a URL: %v", s.Endpoint, err)
	}
	// Both header properties apply; the signal's wins on a clash.
	s.Headers = map[string]string{}
	for _, name := range []string{"otel.exporter.otlp.headers", "otel.exporter.otlp.traces.headers"} {
		if v, ok := get(name); ok {
			h, err := parsePairs(name, v, false)
			if err != nil {
				return nil, err
			}
			for k, val := range h {
				s.Headers[k] = val
			}
		}
	}
	if v, ok := first("otel.exporter.otlp.traces.timeout", "otel.exporter.otlp.timeout"); ok {
		d, err := millis("otel.exporter.otlp.timeout", v)
		if err != nil {
			return nil, err
		}
		s.Timeout = d
	}
	if v, ok := first("otel.exporter.otlp.traces.compression", "otel.exporter.otlp.compression"); ok {
		s.Compression = strings.ToLower(v)
	}

	if v, ok := get("otel.traces.sampler"); ok && v != "" {
		s.Sampler = strings.ToLower(v)
	}
	if v, ok := get("otel.traces.sampler.arg"); ok && v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || f > 1 {
			return nil, fmt.Errorf("telemetry: otel.traces.sampler.arg=%q is not a ratio between 0 and 1", v)
		}
		s.SamplerArg = f
	} else {
		s.SamplerArg = 1
	}
	if v, ok := get("otel.propagators"); ok && v != "" {
		s.TraceContext, s.Baggage = false, false
		for _, p := range strings.Split(strings.ToLower(v), ",") {
			switch strings.TrimSpace(p) {
			case "tracecontext":
				s.TraceContext = true
			case "baggage":
				s.Baggage = true
			}
		}
	}

	for _, p := range []struct {
		name string
		dst  *time.Duration
	}{{"otel.bsp.schedule.delay", &s.ScheduleDelay}, {"otel.bsp.export.timeout", &s.ExportTimeout}} {
		if v, ok := get(p.name); ok && v != "" {
			d, err := millis(p.name, v)
			if err != nil {
				return nil, err
			}
			*p.dst = d
		}
	}
	for _, p := range []struct {
		name string
		dst  *int
	}{{"otel.bsp.max.queue.size", &s.MaxQueueSize}, {"otel.bsp.max.export.batch.size", &s.MaxBatchSize}} {
		if v, ok := get(p.name); ok && v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("telemetry: %s=%q is not a positive integer", p.name, v)
			}
			*p.dst = n
		}
	}
	return s, nil
}

// millis parses a duration property given in milliseconds, as SDK
// autoconfigure reads one without a unit. A number with a unit suffix
// (ms, s, m, h, d) is accepted as it is there.
func millis(name, v string) (time.Duration, error) {
	units := []struct {
		suffix string
		unit   time.Duration
	}{{"ms", time.Millisecond}, {"s", time.Second}, {"m", time.Minute}, {"h", time.Hour}, {"d", 24 * time.Hour}}
	unit := time.Millisecond
	for _, u := range units {
		if strings.HasSuffix(v, u.suffix) {
			unit, v = u.unit, strings.TrimSuffix(v, u.suffix)
			break
		}
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("telemetry: %s is not a duration: %v", name, err)
	}
	return time.Duration(n) * unit, nil
}

// parsePairs parses "k1=v1,k2=v2". Resource attributes are
// percent-decoded (the W3C baggage form SDK autoconfigure reads); header
// values are taken as they are.
func parsePairs(name, v string, decode bool) (map[string]string, error) {
	out := map[string]string{}
	for _, pair := range strings.Split(v, ",") {
		if strings.TrimSpace(pair) == "" {
			continue
		}
		k, val, ok := strings.Cut(pair, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, fmt.Errorf("telemetry: %s: %q is not key=value", name, pair)
		}
		val = strings.TrimSpace(val)
		if decode {
			d, err := url.PathUnescape(val)
			if err != nil {
				return nil, fmt.Errorf("telemetry: %s: %q is not percent-encoded: %v", name, val, err)
			}
			val = d
		}
		out[k] = val
	}
	return out, nil
}

// exporterSet is the distinct, non-blank, lower-cased names of an
// exporter list, in order.
func exporterSet(v string) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range strings.Split(strings.ToLower(v), ",") {
		if e = strings.TrimSpace(e); e != "" && !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out
}
