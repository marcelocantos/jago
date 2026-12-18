// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package webotel_test

import (
	"bufio"
	"context"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/telemetry"
	"github.com/marcelocantos/jago/rt/telemetry/oracle"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
	"github.com/marcelocantos/jago/rt/web/webotel"
)

const recording = "../../telemetry/testdata/jvm-server-spans.json"

// recorder keeps the spans the SDK ends, as the JVM witness's exporter
// does.
type recorder struct {
	mu    sync.Mutex
	spans []oracle.Span
}

func (r *recorder) OnStart(context.Context, sdktrace.ReadWriteSpan) {}
func (r *recorder) OnEnd(s sdktrace.ReadOnlySpan) {
	r.mu.Lock()
	r.spans = append(r.spans, oracle.FromSDK(s))
	r.mu.Unlock()
}
func (r *recorder) Shutdown(context.Context) error   { return nil }
func (r *recorder) ForceFlush(context.Context) error { return nil }

func (r *recorder) take() []oracle.Span {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.spans
	r.spans = nil
	return out
}

// shortCircuit is the witness's filter: it answers one path with a
// status and does not call the chain.
type shortCircuit struct {
	path   string
	status int32
}

func (f shortCircuit) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	if req.GetRequestURI() == f.path {
		res.SetStatus(f.status)
		return
	}
	chain.DoFilter(th, req, res)
}

// witnessApp is testdata/Witness.java's application: the same routes and
// the same two filters, around the starter's.
func witnessApp(t *testing.T, contextPath string, tel *telemetry.Telemetry) *web.App {
	t.Helper()
	cfg, err := web.ConfigFromProperties("4.2", func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Java = webjava.Java()
	if cfg.JSON, err = json.NewMapper(json.BootDefaults(jsontest.JDK())); err != nil {
		t.Fatal(err)
	}
	cfg.ContextPath = contextPath
	// The starter's filter is given first: only its order, not its place
	// in the list, may put it behind the filter at HIGHEST_PRECEDENCE.
	var regs []webjava.Registered
	if reg, ok := webotel.Telemetry(tel); ok {
		regs = append(regs, reg)
	}
	regs = append(regs,
		webjava.Registered{Filter: shortCircuit{contextPath + "/early", 418}, Registration: &webjava.Registration{Order: -2147483648}},
		webjava.Registered{Filter: shortCircuit{contextPath + "/guarded", 401}, Registration: &webjava.Registration{Order: -100}})
	if cfg.Filter, err = webjava.HookRegistered(regs...); err != nil {
		t.Fatal(err)
	}
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	route := func(name string, methods []string, path string, h func(c *web.Ctx)) {
		app.Handle(&web.Route{Method: "example.Witness$Api." + name, Methods: methods, Paths: []string{path}, Handler: h})
	}
	route("hello", []string{"GET"}, "/hello", func(c *web.Ctx) { c.Text("hello") })
	route("item", []string{"GET"}, "/items/{id}", func(c *web.Ctx) { c.Text("item") })
	route("search", []string{"GET"}, "/search", func(c *web.Ctx) {
		// @RequestParam q: required, so a request without it is a 400
		// once the mapping has taken it.
		if c.Request.URL.Query().Get("q") == "" {
			panic(web.NewResponseStatusException(400, "Required parameter 'q' is not present.", nil))
		}
		c.Text("search")
	})
	route("boom", []string{"GET"}, "/boom", func(c *web.Ctx) { panic(java.NewIllegalStateException("boom")) })
	route("teapot", []string{"GET"}, "/teapot", func(c *web.Ctx) { panic(web.NewResponseStatusException(418, "no", nil)) })
	route("unavailable", []string{"GET"}, "/unavailable", func(c *web.Ctx) {
		webjava.Response(c).SetStatus(503)
		c.Text("down")
	})
	route("any", nil, "/any", func(c *web.Ctx) { c.Text("any") })
	route("echo", []string{"POST"}, "/echo", func(c *web.Ctx) { c.Text("echo") })
	return app
}

// send writes the raw request ("\n" is CRLF) and returns the status code
// of the answer.
func send(t *testing.T, addr, raw string) string {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte(strings.ReplaceAll(raw, "\n", "\r\n"))); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(conn).ReadString('\n')
	f := strings.Fields(line)
	if len(f) < 2 {
		t.Fatalf("no status line: %q", line)
	}
	return f[1]
}

// openTelemetry is the SDK of one profile, built from its properties as
// the generated binary builds it, recording instead of exporting.
func openTelemetry(t *testing.T, props []string) (*telemetry.Telemetry, *recorder, string) {
	t.Helper()
	values := map[string]string{"spring.application.name": "oracle-service"}
	contextPath := ""
	for _, p := range props {
		k, v, _ := strings.Cut(strings.TrimPrefix(p, "--"), "=")
		if k == "server.servlet.context-path" {
			contextPath = v
		}
		values[k] = v
	}
	src := telemetry.Source{
		Get: func(k string) (string, bool) { v, ok := values[k]; return v, ok },
		Sub: func(prefix string) map[string]string {
			out := map[string]string{}
			for k, v := range values {
				if rest, ok := strings.CutPrefix(k, prefix+"."); ok {
					out[rest] = v
				}
			}
			return out
		},
	}
	s, err := telemetry.FromSource(src)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	tel, err := telemetry.Open(s, telemetry.Options{SkipExporter: true, Processors: []sdktrace.SpanProcessor{sdktrace.NewSimpleSpanProcessor(spanExporter{rec})}})
	if err != nil {
		t.Fatal(err)
	}
	return tel, rec, contextPath
}

// spanExporter makes the recorder an exporter, so that a SimpleSpanProcessor
// calls it as the witness's does.
type spanExporter struct{ r *recorder }

func (e spanExporter) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	for _, s := range spans {
		e.r.OnEnd(s)
	}
	return nil
}
func (e spanExporter) Shutdown(context.Context) error { return nil }

// TestServerSpansAgainstRecording holds the Go runtime to what the
// OpenTelemetry Spring Boot starter exported for the same requests (the
// recording cmd/jago's TestServerSpansAgainstJVM keeps true to the JVM):
// the span's name, kind, attributes, status, events, the trace it
// continues, the resource and the scope. Every field not compared is in
// oracle.Tolerated, with its reason.
func TestServerSpansAgainstRecording(t *testing.T) {
	golden, err := oracle.Load(recording)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range golden.Profiles {
		t.Run(p.Name, func(t *testing.T) {
			tel, rec, contextPath := openTelemetry(t, p.Properties)
			server := httptest.NewServer(witnessApp(t, contextPath, tel))
			defer server.Close()
			addr := strings.TrimPrefix(server.URL, "http://")
			for _, r := range p.Requests {
				status := send(t, addr, r.Raw)
				got := rec.take()
				if want := strings.Fields(r.Status)[1]; status != want {
					t.Errorf("%s: answered %s, the JVM %s", r.Name, status, want)
				}
				if len(got) != len(r.Spans) {
					t.Errorf("%s: %d spans, the JVM exported %d", r.Name, len(got), len(r.Spans))
					continue
				}
				for i := range got {
					if diffs := oracle.Compare(r.Spans[i], got[i]); len(diffs) != 0 {
						t.Errorf("%s: the span differs from the JVM's:\n  %s", r.Name, strings.Join(diffs, "\n  "))
					}
				}
			}
		})
	}
}
