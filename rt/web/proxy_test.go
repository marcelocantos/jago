// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/web"
)

// rawUpstream is a Java service stand-in that records, byte for byte,
// what it received on each connection (the request head, then the body
// as the head frames it, trailers included) and answers with a scripted
// reply, written raw: a status line, headers and a body of its own
// choosing, including ones Go's HTTP server would never write (an empty
// or odd reason phrase).
type rawUpstream struct {
	ln    net.Listener
	mu    sync.Mutex
	got   [][]byte
	reply func(request []byte, conn net.Conn, br *bufio.Reader)
	// serveAll, when set, serves every request of a connection (a service
	// that keeps the connection alive); got is called with each.
	serveAll func(conn net.Conn, br *bufio.Reader, got func([]byte))
	closed   bool
}

func newRawUpstream(t *testing.T, reply func(request []byte, conn net.Conn, br *bufio.Reader)) *rawUpstream {
	t.Helper()
	return startRawUpstream(t, reply, nil)
}

func startRawUpstream(t *testing.T, reply func(request []byte, conn net.Conn, br *bufio.Reader),
	serveAll func(conn net.Conn, br *bufio.Reader, got func([]byte))) *rawUpstream {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	u := &rawUpstream{ln: ln, reply: reply, serveAll: serveAll}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go u.serve(conn)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return u
}

func (u *rawUpstream) URL() string { return "http://" + u.ln.Addr().String() }

// serve reads requests exactly as received, whatever their framing.
func (u *rawUpstream) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(conn)
	record := func(raw []byte) {
		u.mu.Lock()
		u.got = append(u.got, append([]byte{}, raw...))
		u.mu.Unlock()
	}
	if u.serveAll != nil {
		u.serveAll(conn, br, record)
		return
	}
	raw, err := readOneRequestAnswering(br, conn)
	if err != nil {
		return
	}
	record(raw)
	u.reply(raw, conn, br)
}

func readOneRequest(br *bufio.Reader) ([]byte, error) { return readOneRequestAnswering(br, nil) }

// readOneRequestAnswering reads one request: the head, then the body as
// the head frames it, trailers included. With a connection it answers
// "100 Continue" to an Expect, as a service would.
func readOneRequestAnswering(br *bufio.Reader, conn net.Conn) ([]byte, error) {
	var raw bytes.Buffer
	var head []string
	for {
		line, err := br.ReadString('\n')
		raw.WriteString(line)
		if err != nil {
			return nil, err
		}
		if line == "\r\n" {
			break
		}
		head = append(head, strings.TrimRight(line, "\r\n"))
	}
	header := func(name string) string {
		for _, l := range head[1:] {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(k, name) {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	if conn != nil && strings.EqualFold(header("Expect"), "100-continue") {
		_, _ = conn.Write([]byte("HTTP/1.1 100 \r\n\r\n"))
	}
	switch {
	case strings.Contains(strings.ToLower(header("Transfer-Encoding")), "chunked"):
		for {
			line, err := br.ReadString('\n')
			raw.WriteString(line)
			if err != nil {
				return nil, err
			}
			var size int
			fmt.Sscanf(strings.TrimSpace(line), "%x", &size)
			if size == 0 {
				// Trailers, up to the blank line.
				for {
					t, err := br.ReadString('\n')
					raw.WriteString(t)
					if err != nil || t == "\r\n" {
						break
					}
				}
				break
			}
			chunk := make([]byte, size+2)
			if _, err := io.ReadFull(br, chunk); err != nil {
				return nil, err
			}
			raw.Write(chunk)
		}
	case header("Content-Length") != "":
		var n int
		fmt.Sscanf(header("Content-Length"), "%d", &n)
		body := make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			return nil, err
		}
		raw.Write(body)
	}
	return raw.Bytes(), nil
}

func (u *rawUpstream) requests() [][]byte {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([][]byte{}, u.got...)
}

// proxyApp is an App with one converted operation and an upstream,
// served behind web.Listen, as a generated service is.
func proxyApp(t *testing.T, upstream string) *httptest.Server {
	t.Helper()
	mapper, err := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	app, err := web.New(&web.Config{Boot: "3.5", JSON: mapper, Upstream: upstream})
	if err != nil {
		t.Fatal(err)
	}
	app.Handle(&web.Route{Method: "String Api.get()", Methods: []string{"GET"}, Paths: []string{"/converted"},
		Handler: func(c *web.Ctx) { c.Text("go") }})
	app.Handle(&web.Route{Method: "String Api.post()", Methods: []string{"POST"}, Paths: []string{"/converted"},
		Handler: func(c *web.Ctx) { c.Text("posted") }})
	srv := httptest.NewUnstartedServer(app)
	srv.Listener = web.Listen(srv.Listener)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// exchange sends raw bytes to the proxy and returns everything it
// answers until the connection closes (or the deadline).
func exchange(t *testing.T, addr string, request string) string {
	t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(addr, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(conn)
	return string(out)
}

// gzipReply is a response whose body is gzip, with its Content-Encoding.
var gzipReply = func() string {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte("hello hello hello hello"))
	zw.Close()
	return fmt.Sprintf("HTTP/1.1 200 \r\nContent-Encoding: gzip\r\nContent-Length: %d\r\n\r\n%s", buf.Len(), buf.String())
}()

func reply(text string) func([]byte, net.Conn, *bufio.Reader) {
	return func(_ []byte, conn net.Conn, _ *bufio.Reader) { _, _ = io.WriteString(conn, text) }
}

const ok = "HTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"

// TestProxyForwardsWhatTheClientSent holds the proxy to the contract:
// the Java service receives the request exactly as the client sent it
// (every byte of the head and of the body, in the order sent), and the
// client receives the response exactly as the service wrote it. The
// upstream is a raw one that records the bytes it receives.
func TestProxyForwardsWhatTheClientSent(t *testing.T) {
	cases := []struct {
		name    string
		request string // what the client sends, and what the service must receive
		reply   string
		respond string // the exact bytes the client must receive
	}{
		{"no header is added", "GET /miss?a=1&b=2&a=3 HTTP/1.1\r\nHost: app.test\r\nX-Multi: 1\r\nX-Multi: 2\r\nConnection: close\r\n\r\n", ok, ok},
		{"an encoded path and query", "GET /a%2Fb/c;m=1?x=%20&y=%zz&plain HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n", ok, ok},
		{"hop-by-hop headers", "GET /x HTTP/1.1\r\nHost: app.test\r\nProxy-Authorization: Basic eHl6\r\nKeep-Alive: timeout=5\r\nTE: trailers\r\n" +
			"Connection: close, X-Hop\r\nX-Hop: 1\r\nAuthorization: Bearer t\r\nAccept-Encoding: br\r\n\r\n", ok, ok},
		{"header names keep their case and their order", "GET /x HTTP/1.1\r\nhost: app.test\r\nx-lower: 1\r\nX-AAA: 2\r\nte: trailers\r\nX-Zed: 3\r\nX-aaa: 4\r\nConnection: close\r\n\r\n", ok, ok},
		{"repeated headers stay repeated, in order", "GET /x HTTP/1.1\r\nHost: app.test\r\nAccept: a\r\nX-Other: o\r\nAccept: b\r\nX-Multi: 1\r\nX-Multi: 2\r\nConnection: close\r\n\r\n", ok, ok},
		{"the whitespace around a header value stays", "GET /x HTTP/1.1\r\nHost: app.test\r\nX-Pad:    padded   \r\nX-Tab:\tvalue\t\r\nX-Empty:\r\nConnection: close\r\n\r\n", ok, ok},
		{"Content-Length is not rewritten", "POST /p HTTP/1.1\r\nHost: app.test\r\nContent-Length: 0004\r\nConnection: close\r\n\r\nbody", ok, ok},
		{"a declared Trailer on a request with a Content-Length stays", "POST /p HTTP/1.1\r\nHost: app.test\r\nTrailer: X-Trail\r\nContent-Length: 5\r\nConnection: close\r\n\r\nhello", ok, ok},
		{"a Content-Length of zero stays", "POST /p HTTP/1.1\r\nHost: app.test\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", ok, ok},
		{"a POST with neither Content-Length nor body", "POST /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n", ok, ok},
		{"a chunked body with extensions and trailers", "POST /p HTTP/1.1\r\nHost: app.test\r\nTransfer-Encoding: chunked\r\nTrailer: X-Trail\r\nConnection: close\r\n\r\n5;ext=1;a=\"b\"\r\nhello\r\n0006\r\n world\r\n0\r\nX-Trail: v\r\nX-More:   spaced \r\n\r\n", ok, ok},
		{"Transfer-Encoding with a capital and a different case", "POST /p HTTP/1.1\r\nHost: app.test\r\ntransfer-ENCODING: Chunked\r\nConnection: close\r\n\r\n3\r\nabc\r\n0\r\n\r\n", ok, ok},
		{"an HTTP/1.0 request line", "GET /old HTTP/1.0\r\nHost: app.test\r\n\r\n", ok, ok},
		{"an absolute-form target", "GET http://elsewhere.test:8080/abs?q=1 HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n", ok, ok},
		{"a Host with a port, and an empty Host", "GET /x HTTP/1.1\r\nHost: app.test:9090\r\nConnection: close\r\n\r\n", ok, ok},
		{"Expect: 100-continue: the body is sent once the service says continue", "POST /p HTTP/1.1\r\nHost: app.test\r\nExpect: 100-continue\r\nContent-Length: 4\r\nConnection: close\r\n\r\nbody", ok,
			// The interim answer is the service's, as it wrote it.
			"HTTP/1.1 100 \r\n\r\nHTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"},
		{"Expect in another case", "POST /p HTTP/1.1\r\nHost: app.test\r\nexpect: 100-Continue\r\nContent-Length: 4\r\nConnection: close\r\n\r\nbody", ok,
			"HTTP/1.1 100 \r\n\r\nHTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"},
		{"a header the client sends as gzip stays: nothing is decoded", "GET /x HTTP/1.1\r\nHost: app.test\r\nAccept-Encoding: gzip, deflate\r\nConnection: close\r\n\r\n", gzipReply, gzipReply},
		{"the status line is the service's: its reason phrase, and no Date or Content-Type added", "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			"HTTP/1.1 299 Whatever It Says\r\nSet-Cookie: a=1\r\nSet-Cookie: b=2\r\nContent-Length: 4\r\n\r\njava",
			"HTTP/1.1 299 Whatever It Says\r\nSet-Cookie: a=1\r\nSet-Cookie: b=2\r\nContent-Length: 4\r\n\r\njava"},
		{"a chunked response with trailers", "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			"HTTP/1.1 200 \r\nTransfer-Encoding: chunked\r\nTrailer: X-Sum\r\n\r\n5\r\nhello\r\n0\r\nX-Sum: 9\r\n\r\n",
			"HTTP/1.1 200 \r\nTransfer-Encoding: chunked\r\nTrailer: X-Sum\r\n\r\n5\r\nhello\r\n0\r\nX-Sum: 9\r\n\r\n"},
		{"a response whose end is the connection's", "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			"HTTP/1.1 200 \r\nConnection: close\r\n\r\nuntil-close", "HTTP/1.1 200 \r\nConnection: close\r\n\r\nuntil-close"},
		{"HEAD: the length stays, the body is not there", "HEAD /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			"HTTP/1.1 200 \r\nContent-Length: 10\r\n\r\n", "HTTP/1.1 200 \r\nContent-Length: 10\r\n\r\n"},
		{"304 has no body", "GET /x HTTP/1.1\r\nHost: app.test\r\nIf-None-Match: \"a\"\r\nConnection: close\r\n\r\n",
			"HTTP/1.1 304 \r\nETag: \"a\"\r\n\r\n", "HTTP/1.1 304 \r\nETag: \"a\"\r\n\r\n"},
		{"103 then 200", "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			"HTTP/1.1 103 \r\nLink: </a.css>; rel=preload\r\n\r\nHTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok",
			"HTTP/1.1 103 \r\nLink: </a.css>; rel=preload\r\n\r\nHTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			up := newRawUpstream(t, reply(c.reply))
			srv := proxyApp(t, up.URL())
			got := exchange(t, srv.URL, c.request)
			reqs := up.requests()
			if len(reqs) != 1 {
				t.Fatalf("the service received %d requests", len(reqs))
			}
			if string(reqs[0]) != c.request {
				t.Errorf("the service received\n%q\nthe client sent\n%q", reqs[0], c.request)
			}
			if got != c.respond {
				t.Errorf("the client received\n%q\nthe service wrote\n%q", got, c.respond)
			}
		})
	}
}

// TestProxyPipelined: requests sent back to back on one connection are
// each forwarded and answered, in order, whether the proxy or the Go side
// answers them, and over one connection to the service.
func TestProxyPipelined(t *testing.T) {
	var conns atomic.Int32
	up := startRawUpstream(t, nil, func(conn net.Conn, br *bufio.Reader, got func([]byte)) {
		conns.Add(1)
		for {
			raw, err := readOneRequest(br)
			if err != nil {
				return
			}
			got(raw)
			body := "answer-" + strings.SplitN(string(raw), " ", 3)[1]
			fmt.Fprintf(conn, "HTTP/1.1 200 \r\nContent-Length: %d\r\n\r\n%s", len(body), body)
		}
	})
	srv := proxyApp(t, up.URL())
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	requests := "GET /one HTTP/1.1\r\nHost: app.test\r\n\r\n" +
		"POST /two HTTP/1.1\r\nHost: app.test\r\nContent-Length: 3\r\n\r\nabc" +
		"GET /converted HTTP/1.1\r\nHost: app.test\r\n\r\n" +
		"POST /converted HTTP/1.1\r\nHost: app.test\r\nContent-Length: 2\r\n\r\nzz" +
		"POST /three HTTP/1.1\r\nHost: app.test\r\nTransfer-Encoding: chunked\r\n\r\n3\r\nxyz\r\n0\r\n\r\n" +
		"GET /four HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n"
	if _, err := io.WriteString(conn, requests); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	var bodies []string
	for i := 0; i < 6; i++ {
		resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
		if err != nil {
			t.Fatalf("response %d: %v (so far %q)", i+1, err, bodies)
		}
		b, _ := io.ReadAll(resp.Body)
		bodies = append(bodies, string(b))
	}
	if got, want := strings.Join(bodies, ","), "answer-/one,answer-/two,go,posted,answer-/three,answer-/four"; got != want {
		t.Errorf("the answers were %s, want %s", got, want)
	}
	got := up.requests()
	want := []string{
		"GET /one HTTP/1.1\r\nHost: app.test\r\n\r\n",
		"POST /two HTTP/1.1\r\nHost: app.test\r\nContent-Length: 3\r\n\r\nabc",
		"POST /three HTTP/1.1\r\nHost: app.test\r\nTransfer-Encoding: chunked\r\n\r\n3\r\nxyz\r\n0\r\n\r\n",
		"GET /four HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
	}
	if len(got) != len(want) {
		t.Fatalf("the service received %d requests, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if string(got[i]) != want[i] {
			t.Errorf("the service's request %d was\n%q\nwant\n%q", i+1, got[i], want[i])
		}
	}
	if n := conns.Load(); n != 1 {
		t.Errorf("the service saw %d connections for one client connection", n)
	}
}

// TestProxyUpgrade: a WebSocket-style upgrade is a tunnel in both
// directions; the service sees the Connection and Upgrade headers as sent.
func TestProxyUpgrade(t *testing.T) {
	up := newRawUpstream(t, func(request []byte, conn net.Conn, br *bufio.Reader) {
		_, _ = io.WriteString(conn, "HTTP/1.1 101 \r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: abc\r\n\r\n")
		// An echo: whatever arrives is written back upper-cased, until EOF.
		buf := make([]byte, 64)
		for {
			n, err := br.Read(buf)
			if n > 0 {
				_, _ = conn.Write(bytes.ToUpper(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	})
	srv := proxyApp(t, up.URL())
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	const handshake = "GET /chat HTTP/1.1\r\nHost: app.test\r\nConnection: keep-alive, Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: k\r\nSec-WebSocket-Version: 13\r\n\r\n"
	io.WriteString(conn, handshake)
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 101 || resp.Header.Get("Sec-Websocket-Accept") != "abc" || resp.Header.Get("Upgrade") != "websocket" {
		t.Fatalf("the client received %d %v", resp.StatusCode, resp.Header)
	}
	io.WriteString(conn, "ping")
	buf := make([]byte, 4)
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "PING" {
		t.Fatalf("the tunnel answered %q, %v", buf, err)
	}
	io.WriteString(conn, "more")
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "MORE" {
		t.Fatalf("the tunnel answered %q, %v", buf, err)
	}
	if got := string(up.requests()[0]); got != handshake {
		t.Errorf("the service received %q, want %q", got, handshake)
	}
}

// TestProxyRefusesWhatItCannotForward: a request that reaches the
// proxy without its bytes is refused by name; it is not rebuilt.
func TestProxyRefusesWhatItCannotForward(t *testing.T) {
	up := newRawUpstream(t, reply(ok))
	mapper, err := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	app, err := web.New(&web.Config{Boot: "3.5", JSON: mapper, Upstream: up.URL()})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app) // not behind web.Listen
	defer srv.Close()
	got := exchange(t, srv.URL, "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n")
	if !strings.HasPrefix(got, "HTTP/1.1 501 ") || !strings.Contains(got, "X-Jago-Not-Converted: the proxy") || !strings.Contains(got, "web.Listen") {
		t.Errorf("a request that did not arrive through web.Listen was answered %q", got)
	}
	if n := len(up.requests()); n != 0 {
		t.Errorf("the service received %d requests that were not forwarded as received", n)
	}
}

// TestProxyUnreachable answers 502, naming the cause.
func TestProxyUnreachable(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	srv := proxyApp(t, "http://"+addr)
	got := exchange(t, srv.URL, "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n")
	if !strings.HasPrefix(got, "HTTP/1.1 502 Bad Gateway") || !strings.Contains(got, "the Java service that owns this operation is not reachable") {
		t.Errorf("an unreachable service answered %q", got)
	}
}

// TestProxyConvertedStaysInGo: a converted operation is answered here
// and never reaches the service.
func TestProxyConvertedStaysInGo(t *testing.T) {
	up := newRawUpstream(t, reply("HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	srv := proxyApp(t, up.URL())
	got := exchange(t, srv.URL, "GET /converted HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n")
	if !strings.Contains(got, "\r\n\r\ngo") || len(up.requests()) != 0 {
		t.Errorf("a converted operation answered %q and reached the service %d times", got, len(up.requests()))
	}
}
