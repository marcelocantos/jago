// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/rt/telemetry/oracle"
)

const spansGolden = "../../rt/telemetry/testdata/jvm-server-spans.json"

// raw makes a request: the request line, then each header, then a blank
// line and the body. "\n" is CRLF on the wire.
func raw(line string, headers []string, body string) string {
	return line + "\n" + strings.Join(headers, "\n") + "\n\n" + body
}

func rq(name, line string, headers ...string) oracle.Request {
	return oracle.Request{Name: name, Raw: raw(line, headers, "")}
}

const host = "Host: api.example.test:8080"

// otelSpanProfiles are the boots and requests the server-span oracle
// records: every request the contract names (200, 404, a thrown 500, a
// path variable, a query string, an incoming traceparent) and the
// neighbours that decide the rest of the span's fields. The user agent
// names the request in its span.
func otelSpanProfiles() []oracle.Profile {
	ua := func(n string) string { return "User-Agent: jago-oracle/" + n }
	send := func(method, name, path string, headers ...string) oracle.Request {
		return rq(name, method+" "+path+" HTTP/1.1", append([]string{host, ua(name), "Connection: close"}, headers...)...)
	}
	get := func(name, path string, headers ...string) oracle.Request { return send("GET", name, path, headers...) }
	const sampled = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	main := []oracle.Request{
		get("200", "/hello"),
		get("path-variable", "/items/42"),
		get("path-variable-escaped", "/items/a%20b"),
		get("query-string", "/search?q=a%20b&x=1"),
		get("query-empty-400", "/search?"),
		get("404", "/nothing"),
		get("thrown-500", "/boom"),
		get("response-status-exception-418", "/teapot"),
		get("response-entity-503", "/unavailable"),
		get("405", "/echo"),
		{Name: "post", Raw: raw("POST /echo HTTP/1.1", []string{host, ua("post"), "Content-Type: text/plain", "Content-Length: 7", "Connection: close"}, "payload")},
		send("HEAD", "head", "/hello"),
		send("OPTIONS", "options", "/hello"),
		get("traceparent-sampled", "/hello", "traceparent: "+sampled, "tracestate: vendor=x,other=y"),
		get("traceparent-unsampled", "/hello", "traceparent: 00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-00"),
		get("traceparent-invalid", "/hello", "traceparent: garbage"),
		get("baggage-only", "/hello", "baggage: k=v"),
		get("forwarded-for", "/hello", "X-Forwarded-For: 203.0.113.7, 10.0.0.1", "X-Forwarded-For: 192.0.2.1"),
		get("forwarded-for-port", "/hello", "X-Forwarded-For: 203.0.113.7:55"),
		get("forwarded-header", "/hello", "Forwarded: for=198.51.100.9:4711;proto=https;host=front.example.test:9443"),
		get("forwarded-ipv6", "/hello", "X-Forwarded-For: [2001:db8::1]", `Forwarded: for="[2001:db8::2]:1234"`),
		get("forwarded-x-headers", "/hello", "X-Forwarded-Host: xfh.example.test:7000", "X-Forwarded-Proto: https"),
		get("two-user-agents", "/hello", "User-Agent: second"),
		get("early-filter-no-span", "/early"),
		get("guard-filter-401", "/guarded"),
		rq("host-without-port", "GET /hello HTTP/1.1", "Host: h.example.test", ua("host-without-port"), "Connection: close"),
		rq("host-ipv6", "GET /hello HTTP/1.1", "Host: [::1]:8080", ua("host-ipv6"), "Connection: close"),
		rq("http-1.0-no-host", "GET /hello HTTP/1.0", ua("http-1.0-no-host")),
		rq("no-user-agent", "GET /items/7 HTTP/1.1", host, "Connection: close"),
		rq("unknown-method", "PURGE /hello HTTP/1.1", host, ua("unknown-method"), "Connection: close"),
		rq("unknown-method-any-route", "PURGE /any HTTP/1.1", host, ua("unknown-method-any-route"), "Connection: close"),
	}
	only := func(name string, props []string, reqs ...oracle.Request) oracle.Profile {
		return oracle.Profile{Name: name, Properties: props, Requests: reqs}
	}
	return []oracle.Profile{
		{Name: "default", Properties: []string{"--otel.resource.attributes=deployment.environment=test"}, Requests: main},
		only("context-path", []string{"--server.servlet.context-path=/svc"},
			get("200", "/svc/hello"), get("path-variable", "/svc/items/42"), get("404", "/svc/nothing"), get("outside-context", "/other")),
		only("service-name", []string{"--otel.service.name=override-service", "--otel.resource.attributes=a=1,b=two%20words"},
			get("200", "/hello")),
		only("resource-service-name", []string{"--otel.resource.attributes=service.name=from-attributes"}, get("200", "/hello")),
		only("sampler-parentbased-off", []string{"--otel.traces.sampler=parentbased_always_off"},
			get("root", "/hello"), get("sampled-parent", "/hello", "traceparent: "+sampled)),
		only("sampler-always-off", []string{"--otel.traces.sampler=always_off"},
			get("root", "/hello"), get("sampled-parent", "/hello", "traceparent: "+sampled)),
		only("propagators-none", []string{"--otel.propagators=none"}, get("sampled-parent", "/hello", "traceparent: "+sampled)),
		only("propagators-baggage-only", []string{"--otel.propagators=baggage"}, get("sampled-parent", "/hello", "traceparent: "+sampled)),
		only("sdk-disabled", []string{"--otel.sdk.disabled=true"}, get("200", "/hello")),
		only("webmvc-disabled", []string{"--otel.instrumentation.spring-webmvc.enabled=false"}, get("200", "/hello")),
		only("common-disabled", []string{"--otel.instrumentation.common.default-enabled=false"}, get("200", "/hello")),
		only("webmvc-on-common-off", []string{"--otel.instrumentation.common.default-enabled=false", "--otel.instrumentation.spring-webmvc.enabled=true"}, get("200", "/hello")),
	}
}

// runOtelWitness boots the starter's application under one profile and
// returns the spans it exported for each request.
func runOtelWitness(t *testing.T, fixture springFixture, classes string, p oracle.Profile) []oracle.Request {
	t.Helper()
	dir := t.TempDir()
	reqs := filepath.Join(dir, "requests")
	if err := os.MkdirAll(reqs, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, r := range p.Requests {
		if err := os.WriteFile(filepath.Join(reqs, fmt.Sprintf("%03d-%s", i, r.Name)), []byte(r.Raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cp, _ := fixture.classpath()
	args := []string{"-cp", classes + string(os.PathListSeparator) + cp, "example.Witness", reqs,
		"--otel.traces.exporter=none", "--spring.autoconfigure.exclude=" +
			"org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration," +
			"org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration," +
			"org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration," +
			"org.springframework.boot.hibernate.autoconfigure.HibernateJpaAutoConfiguration"}
	args = append(args, p.Properties...)
	cmd := child.Test(t, "java", args...)
	cmd.Dir = dir
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var out []oracle.Request
	var pending []oracle.Span
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 1<<20), 16<<20)
	var log strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "SPAN "):
			var s oracle.Span
			if err := json.Unmarshal([]byte(line[5:]), &s); err != nil {
				t.Fatalf("%s: %v\n%s", p.Name, err, line)
			}
			pending = append(pending, s)
		case strings.HasPrefix(line, "REQ "):
			fields := strings.SplitN(line, " ", 4)
			i := len(out)
			if i >= len(p.Requests) {
				t.Fatalf("%s: more answers than requests", p.Name)
			}
			r := p.Requests[i]
			r.Status = strings.TrimSpace(strings.TrimPrefix(line, "REQ "+fields[1]+" "))
			r.Spans = append([]oracle.Span{}, pending...)
			pending = nil
			out = append(out, r)
		default:
			log.WriteString(line + "\n")
		}
	}
	if err := cmd.Wait(); err != nil || len(out) != len(p.Requests) {
		t.Fatalf("%s: JVM witness: %v, %d of %d requests answered\n%s\n%s", p.Name, err, len(out), len(p.Requests), log.String(), stderr.String())
	}
	if len(pending) != 0 {
		t.Fatalf("%s: spans after the last answer: %d", p.Name, len(pending))
	}
	return out
}

// TestServerSpansAgainstJVM records the spans the public OpenTelemetry
// Spring Boot starter exports for each request of otelSpanProfiles and
// holds the checked-in recording to them. JAGO_RECORD_OTEL=1 rewrites
// the recording; rt/web/webotel's TestServerSpansAgainstRecording holds
// the Go runtime to it.
func TestServerSpansAgainstJVM(t *testing.T) {
	fixture, _ := publicStarterFixture(t, "JAGO_OTEL_FIXTURE_CLASSPATH", "opentelemetry-")
	source, err := os.ReadFile("../../rt/telemetry/testdata/Witness.java")
	if err != nil {
		t.Fatal(err)
	}
	classes := filepath.Join(t.TempDir(), "classes")
	fixture.compile(t, classes, map[string]string{"example/Witness.java": string(source)})

	profiles := otelSpanProfiles()
	got := make([]oracle.Profile, len(profiles))
	for i, p := range profiles {
		i, p := i, p
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()
			got[i] = p
			got[i].Requests = runOtelWitness(t, fixture, classes, p)
		})
	}
	// Parallel subtests finish after this function returns its body, so
	// the comparison runs in a cleanup.
	t.Cleanup(func() {
		if t.Failed() {
			return
		}
		recorded := &oracle.Golden{Starter: "2.33.0", Boot: "4.2", Profiles: got}
		for _, p := range recorded.Profiles {
			for ri := range p.Requests {
				for si := range p.Requests[ri].Spans {
					scrub(&p.Requests[ri].Spans[si])
				}
			}
		}
		if os.Getenv("JAGO_RECORD_OTEL") != "" {
			if err := recorded.Save(spansGolden); err != nil {
				t.Error(err)
			}
			return
		}
		want, err := oracle.Load(spansGolden)
		if err != nil {
			t.Errorf("%v: record it with JAGO_RECORD_OTEL=1", err)
			return
		}
		if len(want.Profiles) != len(recorded.Profiles) {
			t.Errorf("recording has %d profiles, the JVM run %d", len(want.Profiles), len(recorded.Profiles))
			return
		}
		for pi, p := range recorded.Profiles {
			w := want.Profiles[pi]
			if w.Name != p.Name || len(w.Requests) != len(p.Requests) {
				t.Errorf("profile %s differs from the recording in shape", p.Name)
				continue
			}
			for ri, r := range p.Requests {
				wr := w.Requests[ri]
				if wr.Raw != r.Raw || wr.Status != r.Status || len(wr.Spans) != len(r.Spans) {
					t.Errorf("%s/%s: recorded status %q with %d spans, the JVM answered %q with %d", p.Name, r.Name, wr.Status, len(wr.Spans), r.Status, len(r.Spans))
					continue
				}
				for si := range r.Spans {
					if diffs := oracle.Compare(wr.Spans[si], r.Spans[si]); len(diffs) != 0 {
						t.Errorf("%s/%s: the JVM no longer matches its recording:\n  %s", p.Name, r.Name, strings.Join(diffs, "\n  "))
					}
				}
			}
		}
	})
}

// scrub drops what a recording must not carry: the process's command
// line and paths.
func scrub(s *oracle.Span) {
	for _, k := range []string{"process.command_args", "process.executable.path", "process.pid", "host.name", "os.description"} {
		delete(s.Resource, k)
	}
}
