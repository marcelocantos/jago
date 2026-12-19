// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package telemetry is jago's stand-in for the server tracing of the
// OpenTelemetry Spring Boot starter: the span its WebMvc6 filter
// (opentelemetry-spring-webmvc-6.0's WebMvcTelemetryProducingFilter)
// makes for every request, and the SDK that exports it, configured from
// the same Spring and OpenTelemetry properties.
//
// The package knows nothing of rt/web: Server takes a Request the
// servlet adapter (rt/web/webjava) fills in, and returns the span to end
// with the response's Result. README.md says what is modelled, what is
// refused by name, and what the oracle holds the spans to.
package telemetry

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkresource "go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const (
	// ScopeName and ScopeVersion are the instrumentation scope of the
	// spans, the library the starter's filter lives in. The version is the
	// one the oracle recorded (starter 2.33.0); jago try refuses another.
	ScopeName    = "io.opentelemetry.spring-webmvc-6.0"
	ScopeVersion = "2.33.0-alpha"
	// DistroName and DistroVersion are the starter's own resource
	// attributes.
	DistroName    = "opentelemetry-spring-boot-starter"
	DistroVersion = "2.33.0"
	// FilterOrder is Ordered.HIGHEST_PRECEDENCE + 1, the order of
	// WebMvcTelemetryProducingFilter: after every filter that is at
	// HIGHEST_PRECEDENCE (Boot's CharacterEncodingFilter) and before
	// Spring Security's chain (-100).
	FilterOrder int32 = -2147483647
)

// Options are for tests: they replace what Settings would build.
type Options struct {
	// Processors are added to the tracer provider after the configured
	// exporter's. Tests record spans with one.
	Processors []sdktrace.SpanProcessor
	// SkipExporter leaves out the configured exporter.
	SkipExporter bool
}

// Telemetry is the OpenTelemetry SDK of the application and the server
// tracing built on it.
type Telemetry struct {
	settings *Settings
	provider *sdktrace.TracerProvider
	tracer   trace.Tracer
	prop     propagation.TextMapPropagator
}

// Open builds the SDK the starter would: the resource, the sampler, the
// span exporter in a batch processor and the propagators.
func Open(s *Settings, opt Options) (*Telemetry, error) {
	t := &Telemetry{settings: s}
	if !s.Active {
		return t, nil
	}
	res, err := resource(s)
	if err != nil {
		return nil, err
	}
	sampler, err := sampler(s)
	if err != nil {
		return nil, err
	}
	options := []sdktrace.TracerProviderOption{sdktrace.WithResource(res), sdktrace.WithSampler(sampler)}
	if s.TracesExporter == "otlp" && !opt.SkipExporter {
		exporter, err := otlptracehttp.New(context.Background(), exporterOptions(s)...)
		if err != nil {
			return nil, fmt.Errorf("telemetry: the OTLP exporter: %w", err)
		}
		options = append(options, sdktrace.WithBatcher(exporter,
			sdktrace.WithBatchTimeout(s.ScheduleDelay), sdktrace.WithMaxQueueSize(s.MaxQueueSize),
			sdktrace.WithMaxExportBatchSize(s.MaxBatchSize), sdktrace.WithExportTimeout(s.ExportTimeout)))
	}
	for _, p := range opt.Processors {
		options = append(options, sdktrace.WithSpanProcessor(p))
	}
	t.provider = sdktrace.NewTracerProvider(options...)
	t.tracer = t.provider.Tracer(ScopeName, trace.WithInstrumentationVersion(ScopeVersion))
	var props []propagation.TextMapPropagator
	if s.TraceContext {
		props = append(props, propagation.TraceContext{})
	}
	if s.Baggage {
		props = append(props, propagation.Baggage{})
	}
	t.prop = propagation.NewCompositeTextMapPropagator(props...)
	return t, nil
}

// Active reports whether the filter makes spans.
func (t *Telemetry) Active() bool { return t != nil && t.provider != nil }

// Shutdown sends what is queued and stops the exporter, as the starter
// does when the application context closes.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	if !t.Active() {
		return nil
	}
	return t.provider.Shutdown(ctx)
}

// ForceFlush sends every ended span now.
func (t *Telemetry) ForceFlush(ctx context.Context) error {
	if !t.Active() {
		return nil
	}
	return t.provider.ForceFlush(ctx)
}

func exporterOptions(s *Settings) []otlptracehttp.Option {
	u, _ := url.Parse(s.Endpoint)
	opts := []otlptracehttp.Option{otlptracehttp.WithEndpointURL(s.Endpoint), otlptracehttp.WithTimeout(s.Timeout)}
	if len(s.Headers) != 0 {
		opts = append(opts, otlptracehttp.WithHeaders(s.Headers))
	}
	if s.Compression == "gzip" {
		opts = append(opts, otlptracehttp.WithCompression(otlptracehttp.GzipCompression))
	}
	if u != nil && u.Scheme == "http" {
		opts = append(opts, otlptracehttp.WithInsecure())
	}
	return opts
}

func resource(s *Settings) (*sdkresource.Resource, error) {
	attrs := []attribute.KeyValue{
		attribute.String("service.name", s.ServiceName),
		attribute.String("service.instance.id", instanceID()),
		attribute.String("telemetry.distro.name", DistroName),
		attribute.String("telemetry.distro.version", DistroVersion),
	}
	for k, v := range s.Attributes {
		attrs = append(attrs, attribute.String(k, v))
	}
	// The Go SDK's own identity, the host and the OS; service.instance.id
	// is generated as the Java SDK generates one.
	r, err := sdkresource.New(context.Background(),
		sdkresource.WithTelemetrySDK(), sdkresource.WithHost(), sdkresource.WithOSType(),
		sdkresource.WithAttributes(attrs...))
	if err != nil {
		return nil, fmt.Errorf("telemetry: the resource: %w", err)
	}
	return r, nil
}

func sampler(s *Settings) (sdktrace.Sampler, error) {
	switch s.Sampler {
	case "always_on":
		return sdktrace.AlwaysSample(), nil
	case "always_off":
		return sdktrace.NeverSample(), nil
	case "traceidratio":
		return sdktrace.TraceIDRatioBased(s.SamplerArg), nil
	case "parentbased_always_on":
		return sdktrace.ParentBased(sdktrace.AlwaysSample()), nil
	case "parentbased_always_off":
		return sdktrace.ParentBased(sdktrace.NeverSample()), nil
	case "parentbased_traceidratio":
		return sdktrace.ParentBased(sdktrace.TraceIDRatioBased(s.SamplerArg)), nil
	}
	return nil, fmt.Errorf("telemetry: not implemented: otel.traces.sampler=%s", s.Sampler)
}

// instanceID is a random UUID, as SDK autoconfigure's service.instance.id
// resource provider makes one.
func instanceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
