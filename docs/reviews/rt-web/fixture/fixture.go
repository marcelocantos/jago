// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package fixture is the request-list and recorded-exchange format
// shared by the recorder driver (which sends the requests to real
// Spring) and the pack's tests (which replay them against the Go
// runtime). Both go through Send, so the bytes on the wire are the same.
package fixture

// Copied from rt/web/internal/fixture so this review can send the same bytes. The pack's internal package is not importable from docs/reviews.

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Host is the Host header every recorded request carries, so that
// absolute URLs Spring builds from the request are stable.
const Host = "recorder.test"

// Request is one entry of a request list.
type Request struct {
	ID      string            `json:"id"` // file:line
	Method  string            `json:"method"`
	Path    string            `json:"path"` // raw request target
	Headers [][2]string       `json:"headers,omitempty"`
	Body    []byte            `json:"-"`
	HasBody bool              `json:"-"`
	Options map[string]string `json:"options,omitempty"`
}

// Response is what came back.
type Response struct {
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	Body    []byte              `json:"-"`
}

// Exchange is a recorded request and response.
type Exchange struct {
	Request  Request  `json:"request"`
	Response Response `json:"response"`
}

// File is one fixture file.
type File struct {
	Recorded map[string]string `json:"recorded"`
	Exchange []Exchange        `json:"exchanges"`
}

type wireBody struct {
	Body       *string `json:"body,omitempty"`
	BodyBase64 *string `json:"bodyBase64,omitempty"`
}

func encodeBody(b []byte, present bool) wireBody {
	if !present {
		return wireBody{}
	}
	if utf8.Valid(b) {
		s := string(b)
		return wireBody{Body: &s}
	}
	s := base64.StdEncoding.EncodeToString(b)
	return wireBody{BodyBase64: &s}
}

func (w wireBody) decode() ([]byte, bool, error) {
	switch {
	case w.Body != nil:
		return []byte(*w.Body), true, nil
	case w.BodyBase64 != nil:
		b, err := base64.StdEncoding.DecodeString(*w.BodyBase64)
		return b, true, err
	}
	return nil, false, nil
}

// MarshalJSON writes the body as text when it is UTF-8 and as base64 otherwise.
func (r Request) MarshalJSON() ([]byte, error) {
	type plain Request
	return json.Marshal(struct {
		plain
		wireBody
	}{plain(r), encodeBody(r.Body, r.HasBody)})
}

func (r *Request) UnmarshalJSON(data []byte) error {
	type plain Request
	var v struct {
		plain
		wireBody
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*r = Request(v.plain)
	var err error
	r.Body, r.HasBody, err = v.wireBody.decode()
	return err
}

func (r Response) MarshalJSON() ([]byte, error) {
	type plain Response
	return json.Marshal(struct {
		plain
		wireBody
	}{plain(r), encodeBody(r.Body, true)})
}

func (r *Response) UnmarshalJSON(data []byte) error {
	type plain Response
	var v struct {
		plain
		wireBody
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*r = Response(v.plain)
	var err error
	r.Body, _, err = v.wireBody.decode()
	return err
}

// List is a parsed request-list file.
type List struct {
	// Profiles are the recorder profiles the list is recorded under.
	Profiles []string
	Requests []Request
}

// ParseList reads a request list. The format is line-based; blocks are
// separated by blank lines:
//
//	# comment
//	@@ profiles=default,errors          (file level, before the first request)
//	POST /bind/body/person              (method and raw request target)
//	Content-Type: application/json      (headers)
//	@ unordered=errors                  (comparison options, see the README)
//	> {"name":"x"}                      (body line; several are joined with \n)
//	>> "\u0001 a Go-quoted body"        (body given as a Go string literal)
func ParseList(name string, data []byte) (*List, error) {
	l := &List{Profiles: []string{"default"}}
	var cur *Request
	flush := func() {
		if cur != nil {
			l.Requests = append(l.Requests, *cur)
			cur = nil
		}
	}
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		where := fmt.Sprintf("%s:%d", name, i+1)
		switch {
		case strings.TrimSpace(line) == "":
			flush()
		case strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "@@ "):
			k, v, _ := strings.Cut(strings.TrimSpace(line[3:]), "=")
			if k != "profiles" {
				return nil, fmt.Errorf("%s: unknown file option %q", where, k)
			}
			l.Profiles = strings.Split(v, ",")
		case cur == nil:
			method, path, ok := strings.Cut(line, " ")
			if !ok || strings.ToUpper(method) != method {
				return nil, fmt.Errorf("%s: want \"METHOD target\", got %q", where, line)
			}
			cur = &Request{ID: where, Method: method, Path: path}
		case strings.HasPrefix(line, "@ "):
			k, v, _ := strings.Cut(strings.TrimSpace(line[2:]), "=")
			if cur.Options == nil {
				cur.Options = map[string]string{}
			}
			cur.Options[k] = v
		case strings.HasPrefix(line, ">> "):
			s, err := strconv.Unquote(strings.TrimSpace(line[3:]))
			if err != nil {
				return nil, fmt.Errorf("%s: body literal: %v", where, err)
			}
			cur.Body = append(cur.Body, s...)
			cur.HasBody = true
		case line == ">" || strings.HasPrefix(line, "> "):
			if cur.HasBody {
				cur.Body = append(cur.Body, '\n')
			}
			cur.Body = append(cur.Body, strings.TrimPrefix(strings.TrimPrefix(line, ">"), " ")...)
			cur.HasBody = true
		default:
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				return nil, fmt.Errorf("%s: want a header, got %q", where, line)
			}
			cur.Headers = append(cur.Headers, [2]string{k, strings.TrimPrefix(v, " ")})
		}
	}
	flush()
	return l, nil
}

// ReadList reads and parses one request-list file.
func ReadList(path string) (*List, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseList(baseName(path), data)
}

func baseName(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

// Send writes the request to addr over a fresh connection, exactly as
// listed, and reads the response.
func Send(addr string, r *Request) (*Response, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n", r.Method, r.Path, Host)
	hasLength := false
	for _, h := range r.Headers {
		fmt.Fprintf(&buf, "%s: %s\r\n", h[0], h[1])
		if strings.EqualFold(h[0], "Content-Length") || strings.EqualFold(h[0], "Transfer-Encoding") {
			hasLength = true
		}
	}
	if r.HasBody && !hasLength {
		fmt.Fprintf(&buf, "Content-Length: %d\r\n", len(r.Body))
	}
	buf.WriteString("\r\n")
	buf.Write(r.Body)
	if _, err := conn.Write(buf.Bytes()); err != nil {
		return nil, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: r.Method})
	if err != nil {
		return nil, fmt.Errorf("%s: %s %s: %w", r.ID, r.Method, r.Path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: reading body: %w", r.ID, err)
	}
	out := &Response{Status: resp.StatusCode, Headers: map[string][]string{}, Body: body}
	for k, v := range resp.Header {
		if volatile[k] {
			continue
		}
		out.Headers[k] = v
	}
	return out, nil
}

// volatile headers are never recorded: they describe the connection or the clock.
var volatile = map[string]bool{"Date": true, "Connection": true, "Keep-Alive": true}

// Load reads a fixture file.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := &File{}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// Save writes a fixture file with stable formatting.
func Save(path string, f *File) error {
	return SaveJSON(path, f)
}

// SaveJSON writes v as indented JSON without HTML escaping.
func SaveJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// SortedKeys returns the keys of m in order.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
