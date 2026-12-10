// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package fixture is the request-list and recorded-exchange format
// shared by the recorder driver (which sends the requests to real
// Spring) and the pack's tests (which replay them against the Go
// runtime). Both go through Send, so the bytes on the wire are the same.
package fixture

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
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
	// Aborted is set when the server closed the connection before the
	// body was complete (a chunked body without its last chunk): Body is
	// what arrived.
	Aborted bool `json:"aborted,omitempty"`
	// Framing says how the body was delimited on the wire: "chunked",
	// "length" (a Content-Length, whose value is ContentLength), or "close"
	// (the end of the connection). Recordings made before it was kept have
	// none.
	Framing       string `json:"framing,omitempty"`
	ContentLength int64  `json:"contentLength,omitempty"`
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

// Generated text. A request list may carry ${repeat:<char>:<n>} in a
// request target, a header value or an option; the fixture keeps it as
// written (so a request of megabytes stays a line) and Send expands it.
// The option body-repeat=<char>:<n> appends n copies of the character to
// the body lines. The option raw=<Go-quoted text> sends exactly those bytes
// (a request line without a version, say) and, when what comes back is
// not an HTTP response, records the bytes as the body with status 0.

var repeatPattern = regexp.MustCompile(`\$\{repeat:(.):(\d+)\}`)

// Expand replaces ${repeat:c:n} by n copies of c.
func Expand(s string) string {
	return repeatPattern.ReplaceAllStringFunc(s, func(m string) string {
		parts := repeatPattern.FindStringSubmatch(m)
		n, _ := strconv.Atoi(parts[2])
		return strings.Repeat(parts[1], n)
	})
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
	body := r.Body
	if rep, ok := r.Options["body-repeat"]; ok {
		c, n, _ := strings.Cut(rep, ":")
		count, _ := strconv.Atoi(n)
		body = append(append([]byte{}, r.Body...), strings.Repeat(c, count)...)
	}
	if raw, ok := r.Options["raw"]; ok {
		text, err := strconv.Unquote(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: raw: %v", r.ID, err)
		}
		return sendRaw(conn, r, []byte(text))
	}
	fmt.Fprintf(&buf, "%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n", r.Method, Expand(r.Path), Host)
	hasLength := false
	for _, h := range r.Headers {
		fmt.Fprintf(&buf, "%s: %s\r\n", h[0], Expand(h[1]))
		if strings.EqualFold(h[0], "Content-Length") || strings.EqualFold(h[0], "Transfer-Encoding") {
			hasLength = true
		}
	}
	if (r.HasBody || len(body) > 0) && !hasLength {
		fmt.Fprintf(&buf, "Content-Length: %d\r\n", len(body))
	}
	buf.WriteString("\r\n")
	buf.Write(body)
	// A server that answers without reading a long body may close on us:
	// what it answered is still the answer.
	_, _ = conn.Write(buf.Bytes())
	return readResponse(conn, r)
}

// sendRaw writes exactly the given bytes.
func sendRaw(conn net.Conn, r *Request, data []byte) (*Response, error) {
	if _, err := conn.Write(data); err != nil {
		return nil, err
	}
	return readResponse(conn, r)
}

func readResponse(conn net.Conn, r *Request) (*Response, error) {
	var seen bytes.Buffer
	resp, err := http.ReadResponse(bufio.NewReader(io.TeeReader(conn, &seen)), &http.Request{Method: r.Method})
	if err != nil {
		if _, ok := r.Options["raw"]; ok {
			// Not an HTTP response (HTTP/0.9 has none): keep the bytes.
			rest, _ := io.ReadAll(conn)
			return &Response{Status: 0, Headers: map[string][]string{}, Body: append(seen.Bytes(), rest...)}, nil
		}
		return nil, fmt.Errorf("%s: %s %s: %w", r.ID, r.Method, r.Path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	aborted := false
	if err != nil {
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("%s: reading body: %w", r.ID, err)
		}
		aborted = true
	}
	out := &Response{Status: resp.StatusCode, Headers: map[string][]string{}, Body: body, Aborted: aborted}
	switch {
	case len(resp.TransferEncoding) > 0 && resp.TransferEncoding[0] == "chunked":
		out.Framing = "chunked"
	case resp.ContentLength >= 0:
		out.Framing, out.ContentLength = "length", resp.ContentLength
	default:
		out.Framing = "close"
	}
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
