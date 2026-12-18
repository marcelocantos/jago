// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package temporaltest holds what rt/temporal's tests and jago build's
// end-to-end Temporal test share: a fresh Temporal dev server per case,
// the history of an execution as the server recorded it, and the
// comparison of a Go run's history with the JVM's after noise
// (docs/design/temporal.md section 7).
package temporaltest

import (
	"bytes"
	"context"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/protobuf/encoding/protojson"
)

// Image is the Temporal CLI image whose `server start-dev` is the
// reference server: CLI 1.11.0, Temporal Server 1.33.0 (MIT). Pinned by
// tag so a re-run talks to the same server.
const Image = "temporalio/temporal:1.11.0"

// Server is one dev server, bound to 127.0.0.1 on a port the OS chose.
type Server struct {
	Target    string // host:port of the frontend
	container string
}

// Start runs a fresh dev server in Docker and waits until its frontend
// answers. Each case gets its own, so histories never share a server.
func Start(ctx context.Context) (*Server, error) {
	out, err := exec.CommandContext(ctx, "docker", "run", "-d", "--rm", "-p", "127.0.0.1::7233", Image,
		"server", "start-dev", "--ip", "0.0.0.0", "--headless", "--log-level", "error").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("temporaltest: docker run %s: %v: %s", Image, err, ee.Stderr)
		}
		return nil, fmt.Errorf("temporaltest: docker run %s: %w", Image, err)
	}
	s := &Server{container: strings.TrimSpace(string(out))}
	port, err := exec.CommandContext(ctx, "docker", "port", s.container, "7233/tcp").Output()
	if err != nil {
		s.Stop()
		return nil, fmt.Errorf("temporaltest: docker port: %w", err)
	}
	s.Target = strings.TrimSpace(strings.SplitN(string(port), "\n", 2)[0])
	deadline := time.Now().Add(60 * time.Second)
	for {
		c, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Logger: quiet{}})
		if err == nil {
			_, err = c.CheckHealth(ctx, &client.CheckHealthRequest{})
			c.Close()
		}
		if err == nil {
			return s, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			logs, _ := exec.Command("docker", "logs", s.container).CombinedOutput()
			s.Stop()
			return nil, fmt.Errorf("temporaltest: dev server at %s not ready: %v\n%s", s.Target, err, logs)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// Stop removes the server.
func (s *Server) Stop() {
	exec.Command("docker", "rm", "-f", s.container).Run()
}

type quiet struct{}

func (quiet) Debug(string, ...any) {}
func (quiet) Info(string, ...any)  {}
func (quiet) Warn(string, ...any)  {}
func (quiet) Error(string, ...any) {}

// History reads an execution's events with the stock Go client: the
// observer, not the implementation under test. Each event is its
// protojson object.
func History(ctx context.Context, target, namespace, workflowID string) ([]map[string]any, error) {
	reader, err := client.DialContext(ctx, client.Options{HostPort: target, Namespace: namespace, Logger: quiet{}})
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var events []map[string]any
	it := reader.GetWorkflowHistory(ctx, workflowID, "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	for it.HasNext() {
		ev, err := it.Next()
		if err != nil {
			return nil, err
		}
		raw, err := protojson.Marshal(ev)
		if err != nil {
			return nil, err
		}
		var m map[string]any
		d := stdjson.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if err := d.Decode(&m); err != nil {
			return nil, err
		}
		events = append(events, m)
	}
	return events, nil
}

// Comparison is a candidate history compared with a reference after the
// noise two reference runs show.
type Comparison struct {
	Events   int
	Compared int      // fields compared exactly
	Noise    []string // fields that differ between the two reference runs
	Diffs    []string // each names the event, the field and both values
}

// Compare holds a candidate history to a reference one. A field is noise
// when the two reference runs disagree on it; every other field of every
// event must be equal, payload bytes included, and the structure (which
// fields exist) must match exactly. Noise keeps its form: an identity is
// pid@host on both sides.
func Compare(ref, control, cand []map[string]any) Comparison {
	a, b, c := flatten(ref), flatten(control), flatten(cand)
	for _, h := range []map[string]string{a, b, c} {
		identitySized(h)
	}
	out := Comparison{Events: len(ref)}
	if keys(a) != keys(b) {
		out.Diffs = append(out.Diffs, fmt.Sprintf("two reference runs differ in structure:\n%s\n%s", keys(a), keys(b)))
		return out
	}
	noise := map[string]bool{}
	for k, v := range a {
		if b[k] != v {
			noise[k] = true
		}
	}
	for _, k := range sortedKeys(a) {
		if _, ok := c[k]; !ok {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: JVM %s, absent from Go", k, a[k]))
		}
	}
	for _, k := range sortedKeys(c) {
		if _, ok := a[k]; !ok {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: Go %s, absent from the JVM", k, c[k]))
		}
	}
	for _, k := range sortedKeys(a) {
		if noise[k] {
			continue
		}
		out.Compared++
		if cv, ok := c[k]; ok && cv != a[k] {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: JVM %s, Go %s", k, a[k], cv))
		}
	}
	identity := regexp.MustCompile(`^"[0-9]+@[^@"]+"$`)
	for k := range noise {
		if strings.HasSuffix(k, ".identity") && (!identity.MatchString(a[k]) || !identity.MatchString(c[k])) {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: identity form differs: JVM %s, Go %s", k, a[k], c[k]))
		}
	}
	out.Noise = sortedKeys(noise)
	sort.Strings(out.Diffs)
	return out
}

// flatten maps each leaf of the events to its JSON text, keyed by event
// index, event type and path.
func flatten(events []map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				walk(path+"."+k, x)
			}
		case []any:
			for i, x := range v {
				walk(fmt.Sprintf("%s[%d]", path, i), x)
			}
		default:
			b, _ := stdjson.Marshal(v)
			out[path] = string(b)
		}
	}
	for i, ev := range events {
		walk(fmt.Sprintf("%d:%v", i, ev["eventType"]), ev)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func keys(m map[string]string) string { return strings.Join(sortedKeys(m), " ") }

// identitySized makes each workflow task's historySizeBytes comparable.
// The size is the protobuf encoding of the events before it, and two
// parts of that follow the run, not the implementation: the length of
// every string holding a process's identity (pid@host, and the sticky
// task queue named after it), and the varint width of every timestamp's
// nanoseconds (765644989 takes five bytes, 221654304 four). The size
// less those is what the implementation decided.
func identitySized(h map[string]string) {
	var ids []string
	for k, v := range h {
		if strings.HasSuffix(k, ".identity") {
			ids = append(ids, strings.Trim(v, `"`))
		}
	}
	for k, v := range h {
		if !strings.HasSuffix(k, ".historySizeBytes") {
			continue
		}
		event := eventIndex(k)
		var size int
		fmt.Sscanf(strings.Trim(v, `"`), "%d", &size)
		for j, x := range h {
			if eventIndex(j) >= event || !strings.HasPrefix(x, `"`) {
				continue
			}
			x = strings.Trim(x, `"`)
			if slices.ContainsFunc(ids, func(id string) bool { return strings.Contains(x, id) }) {
				size -= len(x)
			} else if ts, err := time.Parse(time.RFC3339Nano, x); err == nil && ts.Nanosecond() != 0 {
				size -= varintLen(uint64(ts.Nanosecond()))
			}
		}
		h[k] = fmt.Sprintf("%q (less identities and timestamp widths)", fmt.Sprint(size))
	}
}

func varintLen(v uint64) int {
	n := 1
	for v >= 0x80 {
		v >>= 7
		n++
	}
	return n
}

func eventIndex(key string) int {
	var i int
	fmt.Sscanf(key, "%d:", &i)
	return i
}
