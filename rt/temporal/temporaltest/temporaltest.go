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
	"sort"
	"strings"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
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
	SetAside []string // fields not compared, by SetAside's rule
	Diffs    []string // each names the event, the field and both values
}

// SetAside reports a field that names the implementation, not its
// behaviour, and is not compared (docs/design/temporal.md section 7): a
// failure's stack trace. The JVM's lists the application's frame and
// then its own reflection and Temporal worker frames; a Go worker has
// neither, and rt/java keeps no frames, so it writes none. Present or
// absent, it is listed in Comparison.SetAside.
func SetAside(key string) bool { return strings.HasSuffix(key, ".stackTrace") }

// Compare holds a candidate history to a reference one. A field is noise
// when the two reference runs disagree on it; every other field of every
// event must be equal, payload bytes included, and the structure (which
// fields exist) must match exactly. Noise keeps its form: an identity is
// pid@host on both sides.
func Compare(ref, control, cand []map[string]any) Comparison {
	a, b, c := flatten(ref), flatten(control), flatten(cand)
	out := Comparison{Events: len(ref)}
	aside := map[string]bool{}
	for i, h := range []map[string]string{a, b, c} {
		historySized([][]map[string]any{ref, control, cand}[i], h)
		for k := range h {
			if SetAside(k) {
				aside[k] = true
				delete(h, k)
			}
		}
	}
	out.SetAside = sortedKeys(aside)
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
// index, event type and path. An empty object or list is a leaf.
func flatten(events []map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			// An empty message is a leaf: the server records its
			// presence, and the history size counts it.
			if len(v) == 0 {
				out[path] = "{}"
			}
			for k, x := range v {
				walk(path+"."+k, x)
			}
		case []any:
			if len(v) == 0 {
				out[path] = "[]"
			}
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

// historySized makes each workflow task's historySizeBytes comparable.
// The size is the protobuf encoding of the events before it, and parts
// of that follow the run, not the implementation: every string holding
// a process's identity (pid@host, and the sticky task queue named after
// it), every timestamp's nanoseconds (765644989 takes five varint bytes,
// 221654304 four), and the set-aside fields (SetAside), with the length
// prefixes of every message around them. Each earlier event is encoded
// as recorded and again with those parts fixed (identities as one
// spelling, nanoseconds 1, set-aside fields cleared); the size is
// corrected by the difference, so it is compared exactly.
func historySized(events []map[string]any, h map[string]string) {
	var ids []string
	for k, v := range h {
		if strings.HasSuffix(k, ".identity") {
			ids = append(ids, strings.Trim(v, `"`))
		}
	}
	// delta[i] is what events before i weigh beyond their normal form.
	delta := make([]int, len(events)+1)
	for i, ev := range events {
		raw, norm := eventSizes(ev, ids)
		delta[i+1] = delta[i] + raw - norm
	}
	for k, v := range h {
		if !strings.HasSuffix(k, ".historySizeBytes") {
			continue
		}
		event := eventIndex(k)
		var size int
		fmt.Sscanf(strings.Trim(v, `"`), "%d", &size)
		if event < len(delta) {
			size -= delta[event]
		}
		h[k] = fmt.Sprintf("%q (normalised)", fmt.Sprint(size))
	}
}

// eventSizes returns an event's encoded size, framing included, as
// recorded and normalised. An event that does not decode weighs the
// same both ways, so its fields still decide.
func eventSizes(ev map[string]any, ids []string) (raw, norm int) {
	data, err := stdjson.Marshal(ev)
	if err != nil {
		return 0, 0
	}
	var pb historypb.HistoryEvent
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(data, &pb); err != nil {
		return 0, 0
	}
	framed := func(m proto.Message) int { n := proto.Size(m); return 1 + varintLen(uint64(n)) + n }
	raw = framed(&pb)
	normalise(pb.ProtoReflect(), ids)
	return raw, framed(&pb)
}

func normalise(m protoreflect.Message, ids []string) {
	if ts, ok := m.Interface().(*timestamppb.Timestamp); ok {
		if ts.Nanos != 0 {
			ts.Nanos = 1
		}
		return
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.JSONName() == "stackTrace" && fd.Kind() == protoreflect.StringKind:
			m.Clear(fd)
		case fd.Kind() == protoreflect.StringKind && !fd.IsList() && !fd.IsMap():
			x := v.String()
			for _, id := range ids {
				x = strings.ReplaceAll(x, id, "pid@host")
			}
			m.Set(fd, protoreflect.ValueOfString(x))
		case fd.Kind() == protoreflect.MessageKind && fd.IsList():
			l := v.List()
			for i := 0; i < l.Len(); i++ {
				normalise(l.Get(i).Message(), ids)
			}
		case fd.Kind() == protoreflect.MessageKind && fd.IsMap():
			v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
				if fd.MapValue().Kind() == protoreflect.MessageKind {
					normalise(mv.Message(), ids)
				}
				return true
			})
		case fd.Kind() == protoreflect.MessageKind:
			normalise(v.Message(), ids)
		}
		return true
	})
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
