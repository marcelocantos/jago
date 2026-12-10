// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package sectest is the test support of rt/security: the request-list
// and recorded-exchange format shared by the recorder driver (which
// sends the requests to real Spring Security) and the pack's tests
// (which replay them against the Go runtime), and a small servlet
// container the tests run the pack in. Both sides send through Run, so
// the bytes on the wire are the same.
//
// It is not part of a generated module.
package sectest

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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Host is the Host header every recorded request carries.
const Host = "recorder.test"

// Request is one entry of a request list. Path, header values and the
// body may hold ${name} references, resolved when the request is sent.
type Request struct {
	ID       string      `json:"id"` // file:line
	Flow     string      `json:"flow,omitempty"`
	Method   string      `json:"method"`
	Path     string      `json:"path"` // raw request target
	Headers  [][2]string `json:"headers,omitempty"`
	Body     string      `json:"body,omitempty"`
	HasBody  bool        `json:"hasBody,omitempty"`
	Captures []Capture   `json:"captures,omitempty"`
	// NoCookies sends the request without the flow's cookies.
	NoCookies bool `json:"noCookies,omitempty"`
	// Boot restricts the request to these Boot majors (empty: all).
	Boot []string `json:"boot,omitempty"`
	// WebBody marks a response whose body and content type come from
	// Spring Boot's error controller negotiating with the Accept header
	// (the web pack's behaviour): a replay compares the status and the
	// other headers only.
	WebBody bool `json:"webBody,omitempty"`
}

// Capture names a value taken from a response for later requests of
// the same flow: Source is json:<field>, cookie:<name> or
// header:<name>.
type Capture struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// Response is what came back, after Normalize.
type Response struct {
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	Body    []byte              `json:"-"`
}

// Exchange is a recorded request and response, and for a
// configuration with a database the statements the request made it
// execute.
type Exchange struct {
	Request  Request  `json:"request"`
	Response Response `json:"response"`
	// SQL is what PostgreSQL logged while the request ran: the
	// application's statements, in order.
	SQL []Statement `json:"sql,omitempty"`
}

// Statement is one statement the database server executed, as its
// statement log shows it.
type Statement struct {
	// Conn numbers the connections of one request in order of first use.
	Conn int `json:"conn"`
	// SQL is the statement text as the server received it.
	SQL string `json:"sql"`
	// Parameters is the server's rendering of the bind values.
	Parameters string `json:"parameters,omitempty"`
	// Simple marks the simple query protocol.
	Simple bool `json:"simple,omitempty"`
}

// Hooks observe a run.
type Hooks struct {
	// Before runs before a request is sent.
	Before func(r *Request) error
	// After runs when its response has arrived; it may add to the exchange.
	After func(e *Exchange) error
}

// File is one fixture file: one configuration under one Boot line.
type File struct {
	Recorded map[string]string `json:"recorded"`
	Exchange []Exchange        `json:"exchanges"`
}

type wireBody struct {
	Text   *string `json:"body,omitempty"`
	Base64 *string `json:"bodyBase64,omitempty"`
}

// MarshalJSON writes the body as text when it is UTF-8 and as base64
// otherwise.
func (r Response) MarshalJSON() ([]byte, error) {
	type plain Response
	var w wireBody
	if utf8.Valid(r.Body) {
		s := string(r.Body)
		w.Text = &s
	} else {
		s := base64.StdEncoding.EncodeToString(r.Body)
		w.Base64 = &s
	}
	return json.Marshal(struct {
		plain
		wireBody
	}{plain(r), w})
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
	switch {
	case v.Text != nil:
		r.Body = []byte(*v.Text)
	case v.Base64 != nil:
		b, err := base64.StdEncoding.DecodeString(*v.Base64)
		if err != nil {
			return err
		}
		r.Body = b
	}
	return nil
}

// List is a parsed request-list file.
type List struct {
	// Boot restricts the whole list to these Boot majors (empty: all).
	Boot     []string
	Requests []Request
}

// ParseList reads a request list. The format is line-based; requests
// are separated by blank lines:
//
//	# comment
//	@@ boot=3,4                      (file level: only these Boot majors)
//	== login-then-post               (start a flow: the requests that follow share
//	                                  cookies and captured values, until the next ==)
//	==                               (end the flow; outside a flow every request is alone)
//	POST /items?x=${csrf}            (method and raw request target)
//	Authorization: ${basic:user:password}
//	X-CSRF-TOKEN: ${csrf}
//	@ capture csrf=json:token        (keep a value of the response: json:<field>,
//	                                  cookie:<name> or header:<name>)
//	@ nocookies                      (do not send the flow's cookies)
//	@ boot=3                         (only these Boot majors)
//	@ webbody                        (the body is Boot's error page negotiated from
//	                                  Accept: compare status and other headers only)
//	> a body line                    (several are joined with \n)
//	>> "a Go-quoted body"
//
// ${basic:user:password} is the Basic credentials for the pair,
// ${b64:text} its base64, ${q:"go-quoted"} raw bytes (any byte, not
// only UTF-8), ${basicq:"go-quoted"} Basic credentials of raw bytes,
// ${xor:"go-quoted"} a CSRF token masked so that it unmasks to those
// bytes, ${name} a captured value.
func ParseList(name string, data []byte) (*List, error) {
	l := &List{}
	var cur *Request
	flow := ""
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
			if k != "boot" {
				return nil, fmt.Errorf("%s: unknown file option %q", where, k)
			}
			l.Boot = strings.Split(v, ",")
		case strings.HasPrefix(line, "=="):
			flush()
			flow = strings.TrimSpace(line[2:])
		case cur == nil:
			method, path, ok := strings.Cut(line, " ")
			if !ok || strings.Contains(method, ":") {
				return nil, fmt.Errorf("%s: want \"METHOD target\", got %q", where, line)
			}
			cur = &Request{ID: where, Flow: flow, Method: method, Path: path}
		case strings.HasPrefix(line, "@ "):
			opt := strings.TrimSpace(line[2:])
			switch {
			case opt == "nocookies":
				cur.NoCookies = true
			case opt == "webbody":
				cur.WebBody = true
			case strings.HasPrefix(opt, "boot="):
				cur.Boot = strings.Split(opt[5:], ",")
			case strings.HasPrefix(opt, "capture "):
				n, src, ok := strings.Cut(strings.TrimSpace(opt[8:]), "=")
				if !ok {
					return nil, fmt.Errorf("%s: want \"capture name=source\"", where)
				}
				cur.Captures = append(cur.Captures, Capture{Name: n, Source: src})
			default:
				return nil, fmt.Errorf("%s: unknown option %q", where, opt)
			}
		case strings.HasPrefix(line, ">> "):
			s, err := strconv.Unquote(strings.TrimSpace(line[3:]))
			if err != nil {
				return nil, fmt.Errorf("%s: body literal: %v", where, err)
			}
			cur.Body += s
			cur.HasBody = true
		case line == ">" || strings.HasPrefix(line, "> "):
			if cur.HasBody {
				cur.Body += "\n"
			}
			cur.Body += strings.TrimPrefix(strings.TrimPrefix(line, ">"), " ")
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
	name := path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		name = path[i+1:]
	}
	return ParseList(name, data)
}

// For returns the requests of the list that apply to a Boot major.
func (l *List) For(major string) []Request {
	if len(l.Boot) > 0 && !contains(l.Boot, major) {
		return nil
	}
	var out []Request
	for _, r := range l.Requests {
		if len(r.Boot) == 0 || contains(r.Boot, major) {
			out = append(out, r)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// session is the state of one flow: its cookies and captured values.
type session struct {
	cookies [][2]string
	values  map[string]string
}

func (s *session) setCookie(name, value string, remove bool) {
	for i, c := range s.cookies {
		if c[0] == name {
			if remove {
				s.cookies = append(s.cookies[:i], s.cookies[i+1:]...)
			} else {
				s.cookies[i][1] = value
			}
			return
		}
	}
	if !remove {
		s.cookies = append(s.cookies, [2]string{name, value})
	}
}

var refPattern = regexp.MustCompile(`\$\{([^}]*)\}`)

func (s *session) expand(text string) (string, error) {
	var err error
	out := refPattern.ReplaceAllStringFunc(text, func(m string) string {
		name := m[2 : len(m)-1]
		if rest, ok := strings.CutPrefix(name, "basic:"); ok {
			return "Basic " + base64.StdEncoding.EncodeToString([]byte(rest))
		}
		if rest, ok := strings.CutPrefix(name, "b64:"); ok {
			return base64.StdEncoding.EncodeToString([]byte(rest))
		}
		// Raw bytes, written as a Go-quoted string: ${q:"\xc4\x80"}.
		if rest, ok := strings.CutPrefix(name, "q:"); ok {
			raw, e := strconv.Unquote(rest)
			if e != nil {
				err = fmt.Errorf("${q:...}: %v", e)
			}
			return raw
		}
		// Basic credentials of raw bytes: ${basicq:"r\xff:x"}.
		if rest, ok := strings.CutPrefix(name, "basicq:"); ok {
			raw, e := strconv.Unquote(rest)
			if e != nil {
				err = fmt.Errorf("${basicq:...}: %v", e)
			}
			return "Basic " + base64.StdEncoding.EncodeToString([]byte(raw))
		}
		// A CSRF token masked as XorCsrfTokenRequestAttributeHandler masks
		// one, with a fixed mask (0x01 bytes) so that it is the same every
		// run: ${xor:"<the bytes the unmasking must give>"}.
		if rest, ok := strings.CutPrefix(name, "xor:"); ok {
			raw, e := strconv.Unquote(rest)
			if e != nil {
				err = fmt.Errorf("${xor:...}: %v", e)
			}
			masked := make([]byte, 0, 2*len(raw))
			for range raw {
				masked = append(masked, 1)
			}
			for i := 0; i < len(raw); i++ {
				masked = append(masked, raw[i]^1)
			}
			return base64.URLEncoding.EncodeToString(masked)
		}
		v, ok := s.values[name]
		if !ok {
			err = fmt.Errorf("no captured value %q", name)
		}
		return v
	})
	return out, err
}

// Run sends the requests to addr in order, each over a fresh
// connection, keeping cookies and captured values within a flow, and
// returns the normalized responses.
func Run(addr string, requests []Request) ([]Exchange, error) {
	return RunWith(addr, requests, nil)
}

// RunWith is Run with hooks around each request.
func RunWith(addr string, requests []Request, hooks *Hooks) ([]Exchange, error) {
	var out []Exchange
	flows := map[string]*session{}
	for i := range requests {
		r := &requests[i]
		s := &session{values: map[string]string{}}
		if r.Flow != "" {
			if flows[r.Flow] == nil {
				flows[r.Flow] = s
			}
			s = flows[r.Flow]
		}
		if hooks != nil && hooks.Before != nil {
			if err := hooks.Before(r); err != nil {
				return nil, fmt.Errorf("%s: %w", r.ID, err)
			}
		}
		resp, err := send(addr, r, s)
		if err != nil {
			return nil, fmt.Errorf("%s: %s %s: %w", r.ID, r.Method, r.Path, err)
		}
		e := Exchange{Request: *r, Response: *resp}
		if hooks != nil && hooks.After != nil {
			if err := hooks.After(&e); err != nil {
				return nil, fmt.Errorf("%s: %w", r.ID, err)
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func send(addr string, r *Request, s *session) (*Response, error) {
	path, err := s.expand(r.Path)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n", r.Method, path, Host)
	hasLength := false
	for _, h := range r.Headers {
		v, err := s.expand(h[1])
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&buf, "%s: %s\r\n", h[0], v)
		if strings.EqualFold(h[0], "Content-Length") || strings.EqualFold(h[0], "Transfer-Encoding") {
			hasLength = true
		}
	}
	if !r.NoCookies && len(s.cookies) > 0 {
		parts := make([]string, len(s.cookies))
		for i, c := range s.cookies {
			parts[i] = c[0] + "=" + c[1]
		}
		fmt.Fprintf(&buf, "Cookie: %s\r\n", strings.Join(parts, "; "))
	}
	body, err := s.expand(r.Body)
	if err != nil {
		return nil, err
	}
	if r.HasBody && !hasLength {
		fmt.Fprintf(&buf, "Content-Length: %d\r\n", len(body))
	}
	buf.WriteString("\r\n")
	buf.WriteString(body)
	if _, err := conn.Write(buf.Bytes()); err != nil {
		return nil, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: r.Method})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading body: %w", err)
	}

	for _, c := range resp.Cookies() {
		s.setCookie(c.Name, c.Value, c.MaxAge < 0 || c.Value == "")
	}
	for _, c := range r.Captures {
		kind, arg, _ := strings.Cut(c.Source, ":")
		switch kind {
		case "json":
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, fmt.Errorf("capture %s: body is not a JSON object: %q", c.Name, raw)
			}
			v, ok := m[arg].(string)
			if !ok {
				return nil, fmt.Errorf("capture %s: no string field %q in %q", c.Name, arg, raw)
			}
			s.values[c.Name] = v
		case "cookie":
			found := false
			for _, ck := range resp.Cookies() {
				if ck.Name == arg {
					s.values[c.Name] = ck.Value
					found = true
				}
			}
			if !found {
				return nil, fmt.Errorf("capture %s: the response sets no cookie %q", c.Name, arg)
			}
		case "header":
			v := resp.Header.Get(arg)
			if v == "" {
				return nil, fmt.Errorf("capture %s: the response has no header %q", c.Name, arg)
			}
			s.values[c.Name] = v
		default:
			return nil, fmt.Errorf("capture %s: unknown source %q", c.Name, c.Source)
		}
	}

	out := &Response{Status: resp.StatusCode, Headers: map[string][]string{}, Body: []byte(Normalize(string(raw)))}
	for k, vs := range resp.Header {
		if volatile[k] {
			continue
		}
		for _, v := range vs {
			out.Headers[k] = append(out.Headers[k], Normalize(v))
		}
	}
	return out, nil
}

// volatile headers are never recorded: they describe the connection or
// the clock.
var volatile = map[string]bool{"Date": true, "Connection": true, "Keep-Alive": true}

var normalizers = []struct {
	re   *regexp.Regexp
	with string
}{
	// A servlet session id as Tomcat makes them.
	{regexp.MustCompile(`\b[0-9A-F]{32}\b`), "<session-id>"},
	// A raw CSRF token (a UUID).
	{regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`), "<uuid>"},
	// The timestamp of Boot's error body.
	{regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}\+00:00`), "<timestamp>"},
	// The same under Spring Boot 4, which writes an Instant.
	{regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?Z`), "<instant>"},
}

// The date on Boot's HTML error page.
var whitelabelDate = regexp.MustCompile(`<div id='created'>[^<]*</div>`)

var maskedToken = regexp.MustCompile(`"token":"([A-Za-z0-9_-]{40,})"`)

// Normalize replaces the values that differ from run to run by a
// description of their shape, so recordings are stable and a replay
// can be compared with them: session ids, CSRF tokens, timestamps.
func Normalize(s string) string {
	for _, n := range normalizers {
		s = n.re.ReplaceAllString(s, n.with)
	}
	s = whitelabelDate.ReplaceAllString(s, "<div id='created'><date></div>")
	return maskedToken.ReplaceAllStringFunc(s, func(m string) string {
		v := maskedToken.FindStringSubmatch(m)[1]
		return fmt.Sprintf(`"token":"<masked-token:%d>"`, len(v))
	})
}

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
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(f); err != nil {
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

// ReadChains reads a recorded <configuration>.chains.txt: the chains
// Spring Security built, in the order it built them, each the simple
// class names of its filters.
func ReadChains(path string) ([][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	chains := [][]string{}
	for _, row := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if row != "" {
			chains = append(chains, strings.Fields(row))
		}
	}
	return chains, nil
}
