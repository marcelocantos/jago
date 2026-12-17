// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgval"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// vars holds values captured from earlier responses.
type vars struct {
	mu sync.Mutex
	m  map[string]any
}

func (v *vars) get(k string) (any, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	x, ok := v.m[k]
	return x, ok
}

func (v *vars) set(k string, x any) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.m[k] = x
}

var varRE = regexp.MustCompile(`\$\{([A-Za-z0-9_.-]+)\}`)

// MissingCapture is a request that names a value no earlier response
// provided.
type MissingCapture struct{ Name string }

func (m *MissingCapture) Error() string { return fmt.Sprintf("no captured value %q", m.Name) }

// expandString substitutes captured values into a string. An unknown name
// is an error.
func (v *vars) expandString(s string) (string, error) {
	var firstErr error
	out := varRE.ReplaceAllStringFunc(s, func(m string) string {
		key := m[2 : len(m)-1]
		x, ok := v.get(key)
		if !ok {
			if firstErr == nil {
				firstErr = &MissingCapture{Name: key}
			}
			return ""
		}
		return scalarString(x)
	})
	return out, firstErr
}

// expandValue substitutes into a JSON-shaped value. A string that is
// exactly one placeholder takes the captured value with its type.
func (v *vars) expandValue(x any) (any, error) {
	switch t := x.(type) {
	case string:
		if m := varRE.FindStringSubmatch(t); m != nil && m[0] == t {
			val, ok := v.get(m[1])
			if !ok {
				return nil, &MissingCapture{Name: m[1]}
			}
			return val, nil
		}
		return v.expandString(t)
	case map[string]any:
		out := map[string]any{}
		for k, e := range t {
			ev, err := v.expandValue(e)
			if err != nil {
				return nil, err
			}
			out[k] = ev
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			ev, err := v.expandValue(e)
			if err != nil {
				return nil, err
			}
			out[i] = ev
		}
		return out, nil
	}
	return x, nil
}

func scalarString(x any) string {
	switch t := x.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case nil:
		return "null"
	}
	return fmt.Sprint(x)
}

// bodyOf classifies a payload.
func bodyOf(b []byte, contentType string) model.Body {
	if len(b) == 0 {
		return model.Body{Kind: "empty"}
	}
	if (strings.Contains(strings.ToLower(contentType), "json") || json.Valid(b)) && utf8.Valid(b) {
		if v, err := pgval.DecodeJSON(b); err == nil {
			return model.Body{Kind: "json", Value: v, Raw: string(b)}
		}
	}
	if utf8.Valid(b) {
		return model.Body{Kind: "text", Value: string(b)}
	}
	return model.Body{Kind: "base64", Value: base64.StdEncoding.EncodeToString(b)}
}

func flatHeaders(h http.Header) map[string]string {
	if len(h) == 0 {
		return nil
	}
	out := map[string]string{}
	for k, vs := range h {
		out[http.CanonicalHeaderKey(k)] = strings.Join(vs, ", ")
	}
	return out
}

// driver sends the suite's requests to one implementation.
type driver struct {
	base     string
	client   *http.Client
	defaults suite.Defaults
	vars     *vars
	timeout  time.Duration
}

func newDriver(base string, d suite.Defaults, timeout time.Duration) *driver {
	tr := &http.Transport{MaxIdleConnsPerHost: 16, DisableCompression: true}
	return &driver{
		base: base,
		client: &http.Client{
			Transport: tr,
			Timeout:   timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		defaults: d,
		vars:     &vars{m: map[string]any{}},
		timeout:  timeout,
	}
}

func (d *driver) close() { d.client.CloseIdleConnections() }

// do performs one request. A failure to build the request is returned as
// an error (the case cannot be judged); a failure of the implementation
// to answer is recorded in the exchange.
func (d *driver) do(ctx context.Context, r *suite.Request, step int, group string) (model.Exchange, error) {
	ex := model.Exchange{Step: step, Name: r.Name, Group: group, Method: strings.ToUpper(r.Method)}
	path, err := d.vars.expandString(r.Path)
	if err != nil {
		return ex, fmt.Errorf("request %s: %w", r.Name, err)
	}
	ex.Path = path
	var body []byte
	headers := map[string]string{}
	for k, v := range d.defaults.Headers {
		headers[http.CanonicalHeaderKey(k)] = v
	}
	for k, v := range r.Headers {
		headers[http.CanonicalHeaderKey(k)] = v
	}
	switch {
	case r.JSON != nil:
		v, err := d.vars.expandValue(normalizeYAML(r.JSON))
		if err != nil {
			return ex, fmt.Errorf("request %s: %w", r.Name, err)
		}
		body, err = json.Marshal(v)
		if err != nil {
			return ex, err
		}
		if _, ok := headers["Content-Type"]; !ok {
			headers["Content-Type"] = "application/json"
		}
	case r.Body != nil:
		s, err := d.vars.expandString(*r.Body)
		if err != nil {
			return ex, fmt.Errorf("request %s: %w", r.Name, err)
		}
		body = []byte(s)
	}
	for k, v := range headers {
		s, err := d.vars.expandString(v)
		if err != nil {
			return ex, fmt.Errorf("request %s header %s: %w", r.Name, k, err)
		}
		if s == "" {
			delete(headers, k) // an empty value removes a default
			continue
		}
		headers[k] = s
	}
	auth := d.defaults.Auth
	if r.Auth != nil {
		auth = r.Auth
	}
	if auth != nil && !auth.None {
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(auth.User+":"+auth.Password))
	}
	ex.RequestHeaders = headers
	ex.RequestBody = bodyOf(body, headers["Content-Type"])

	req, err := http.NewRequestWithContext(ctx, ex.Method, d.base+path, bytes.NewReader(body))
	if err != nil {
		return ex, fmt.Errorf("request %s: %w", r.Name, err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	ex.Sent = stamp(time.Now())
	resp, err := d.client.Do(req)
	if err != nil {
		ex.Received = stamp(time.Now())
		ex.TransportError = transportError(err)
		return ex, nil
	}
	rb, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	ex.Received = stamp(time.Now())
	if err != nil {
		ex.TransportError = transportError(err)
	}
	ex.Status = resp.StatusCode
	ex.Headers = flatHeaders(resp.Header)
	ex.Body = bodyOf(rb, resp.Header.Get("Content-Type"))
	if len(rb) > 0 {
		ex.BodySHA256 = fmt.Sprintf("%x", sha256.Sum256(rb))
	}
	for name, src := range r.Capture {
		v, err := capture(ex, src)
		if err != nil {
			// Recorded, not fatal: the comparison will show why.
			ex.CaptureError = strings.TrimSpace(ex.CaptureError + " " + name + ": " + err.Error())
			continue
		}
		d.vars.set(name, v)
	}
	return ex, nil
}

// transportError keeps the kind of failure and drops addresses and ports,
// which differ between runs.
func transportError(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "connection refused"):
		return "connection refused"
	case strings.Contains(s, "connection reset"), strings.Contains(s, "EOF"):
		return "connection closed without an answer"
	case strings.Contains(s, "Client.Timeout"), strings.Contains(s, "deadline exceeded"):
		return "timed out"
	}
	return "transport error"
}

func capture(ex model.Exchange, src string) (any, error) {
	switch {
	case strings.HasPrefix(src, "header."):
		v, ok := ex.Headers[http.CanonicalHeaderKey(strings.TrimPrefix(src, "header."))]
		if !ok {
			return nil, fmt.Errorf("no header %s", src)
		}
		return v, nil
	case src == "body":
		return ex.Body.Value, nil
	case strings.HasPrefix(src, "body."):
		if ex.Body.Kind != "json" {
			return nil, fmt.Errorf("body is not JSON")
		}
		cur := ex.Body.Value
		for _, part := range strings.Split(strings.TrimPrefix(src, "body."), ".") {
			switch t := cur.(type) {
			case map[string]any:
				v, ok := t[part]
				if !ok {
					return nil, fmt.Errorf("no field %s", part)
				}
				cur = v
			case []any:
				i, err := strconv.Atoi(part)
				if err != nil || i < 0 || i >= len(t) {
					return nil, fmt.Errorf("no element %s", part)
				}
				cur = t[i]
			default:
				return nil, fmt.Errorf("cannot descend into %s", part)
			}
		}
		return cur, nil
	}
	return nil, fmt.Errorf("capture source %q: use body.<path> or header.<Name>", src)
}

// normalizeYAML turns YAML-decoded values (map[string]interface{} with
// any keys, ints) into JSON-encodable ones.
func normalizeYAML(x any) any {
	switch t := x.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, v := range t {
			out[k] = normalizeYAML(v)
		}
		return out
	case map[any]any:
		out := map[string]any{}
		for k, v := range t {
			out[fmt.Sprint(k)] = normalizeYAML(v)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, v := range t {
			out[i] = normalizeYAML(v)
		}
		return out
	}
	return x
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
