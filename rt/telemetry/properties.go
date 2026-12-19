// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"fmt"
	"sort"
	"strings"
)

// Settings are default-deny, like rt/web's properties. The OpenTelemetry
// Spring Boot starter reads every property under "otel." through the one
// Spring environment (SDK autoconfigure's ConfigProperties over it), so a
// name under that prefix is in exactly one of three sets:
//
//   - honoured: this pack implements it and the oracle (testdata,
//     TestServerSpansAgainstJVM) holds the effect to the JVM;
//   - harmless: it cannot change a server span, for the one-line reason
//     given (it configures another signal or the timing of an export);
//   - refused: anything else. Setting it stops the application from
//     starting, naming it, and jago try names it before a build.
//
// Names are compared in canonical form (canon), because Spring relaxes
// them: otel.traces.sampler.arg, OTEL_TRACES_SAMPLER_ARG and
// otel.traces.sampler-arg are one property.
type propClass int

const (
	classHonoured propClass = iota + 1
	classHarmless
	classRefused
)

type propRule struct {
	// name is the canonical name, or a canonical prefix when it ends in "*".
	name  string
	class propClass
	why   string
}

// canon is the canonical form of a property name: lower case with dots,
// dashes and underscores removed.
func canon(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch r {
		case '.', '-', '_':
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var propRules = []propRule{
	{"otelsdkdisabled", classHonoured, "SdkEnabled: a disabled SDK is a no-op OpenTelemetry, so no span is made"},
	{"otelservicename", classHonoured, "the service.name of the resource"},
	{"otelresourceattributes", classHonoured, "the resource's attributes"},
	{"oteltracesexporter", classHonoured, "otlp (the default) and none"},
	{"oteltracessampler", classHonoured, "always_on, always_off, traceidratio and the parentbased_ forms"},
	{"oteltracessamplerarg", classHonoured, "the ratio of traceidratio and parentbased_traceidratio"},
	{"otelpropagators", classHonoured, "tracecontext, baggage and none"},
	{"otelexporterotlpendpoint", classHonoured, "the base URL of the OTLP/HTTP export"},
	{"otelexporterotlptracesendpoint", classHonoured, "the OTLP/HTTP export URL of spans"},
	{"otelexporterotlpprotocol", classHonoured, "http/protobuf only"},
	{"otelexporterotlptracesprotocol", classHonoured, "http/protobuf only"},
	{"otelexporterotlpheaders", classHonoured, "headers of the OTLP export"},
	{"otelexporterotlptracesheaders", classHonoured, "headers of the OTLP export of spans"},
	{"otelexporterotlptimeout", classHonoured, "timeout of the OTLP export"},
	{"otelexporterotlptracestimeout", classHonoured, "timeout of the OTLP export of spans"},
	{"otelexporterotlpcompression", classHonoured, "gzip or none"},
	{"otelexporterotlptracescompression", classHonoured, "gzip or none"},
	{"otelinstrumentationspringwebmvcenabled", classHonoured, "ConditionalOnEnabledInstrumentation(spring-webmvc): switches the filter off"},
	{"otelinstrumentationcommondefaultenabled", classHonoured, "the default of every instrumentation's enabled switch"},
	{"otelbspscheduledelay", classHonoured, "batch span processor: how often a batch is sent"},
	{"otelbspmaxqueuesize", classHonoured, "batch span processor: the queue's size"},
	{"otelbspmaxexportbatchsize", classHonoured, "batch span processor: the batch's size"},
	{"otelbspexporttimeout", classHonoured, "batch span processor: the export's timeout"},

	{"otelmetricsexporter", classHarmless, "configures metrics, not spans"},
	{"otellogsexporter", classHarmless, "configures logs, not spans"},
	{"otelmetric*", classHarmless, "configures metrics, not spans"},
	{"otelblrp*", classHarmless, "configures the log record processor, not spans"},
	{"otellogs*", classHarmless, "configures logs, not spans"},
	{"otelexporterotlpmetrics*", classHarmless, "configures the metrics export, not spans"},
	{"otelexporterotlplogs*", classHarmless, "configures the logs export, not spans"},
}

// Judge says how this package treats one property: whether it is honoured
// or harmless (ok), and otherwise why it is refused. Value checks of an
// honoured property are Check's.
func Judge(name string) (ok bool, why string) {
	c := canon(name)
	for _, r := range propRules {
		match := r.name == c
		if strings.HasSuffix(r.name, "*") {
			match = strings.HasPrefix(c, strings.TrimSuffix(r.name, "*"))
		}
		if match {
			return r.class != classRefused, r.why
		}
	}
	return false, "the pack does not model it, and it can change what a server span says"
}

// Source is where the settings come from: rt/config's Environment.Get and
// Sub ("otel" binds every name below it, from every source, the
// environment's among them).
type Source struct {
	Get func(key string) (string, bool)
	// Sub binds a prefix: the names below it, as their sources spell
	// them, with their values.
	Sub func(prefix string) map[string]string
}

// Values is every property below "otel" the source has, keyed in the
// dotted spelling "otel." + name, with its value.
func (s Source) Values() map[string]string {
	out := map[string]string{}
	if s.Sub != nil {
		for name, v := range s.Sub("otel") {
			out["otel."+name] = v
		}
	}
	return out
}

// Names lists the names Values has, sorted.
func (s Source) Names() []string {
	var out []string
	for name := range s.Values() {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Refusals lists, by name, each property of the source that this pack
// does not honour, and each honoured one set to a value it does not
// implement. It is the one rule the generated binary refuses at startup
// by and jago try names before a build by.
func Refusals(names []string, value func(name string) (string, bool)) []string {
	var out []string
	for _, name := range names {
		ok, why := Judge(name)
		if !ok {
			out = append(out, fmt.Sprintf("%s is set: %s", name, why))
			continue
		}
		if v, set := value(name); set {
			if msg := checkValue(canon(name), strings.TrimSpace(v)); msg != "" {
				out = append(out, name+"="+v+": "+msg)
			}
		}
	}
	return out
}

// checkValue says why an honoured property's value is not implemented.
func checkValue(name, v string) string {
	lower := strings.ToLower(v)
	switch name {
	case "oteltracesexporter":
		names := exporterSet(lower)
		for _, e := range names {
			if e != "otlp" && e != "none" {
				return "only the otlp and none span exporters are implemented"
			}
		}
		if len(names) > 1 {
			// otel.traces.exporter is a set: none beside another exporter
			// is the SDK's ConfigurationException, and the application
			// does not start.
			return "none beside another exporter is a configuration error on the JVM"
		}
	case "oteltracessampler":
		switch lower {
		case "", "always_on", "always_off", "traceidratio", "parentbased_always_on", "parentbased_always_off", "parentbased_traceidratio":
		default:
			return "this sampler is not implemented"
		}
	case "otelpropagators":
		for _, p := range strings.Split(lower, ",") {
			if p = strings.TrimSpace(p); p != "tracecontext" && p != "baggage" && p != "none" && p != "" {
				return "only the tracecontext and baggage propagators are implemented"
			}
		}
	case "otelexporterotlpprotocol", "otelexporterotlptracesprotocol":
		if lower != "" && lower != "http/protobuf" {
			return "only http/protobuf is implemented"
		}
	case "otelexporterotlpcompression", "otelexporterotlptracescompression":
		if lower != "" && lower != "gzip" && lower != "none" {
			return "only gzip and none are implemented"
		}
	}
	return ""
}
