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
	"sort"
	"strings"
	"sync"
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
	ln     net.Listener
	mu     sync.Mutex
	got    [][]byte
	reply  func(request []byte, conn net.Conn, br *bufio.Reader)
	closed bool
}

func newRawUpstream(t *testing.T, reply func(request []byte, conn net.Conn, br *bufio.Reader)) *rawUpstream {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	u := &rawUpstream{ln: ln, reply: reply}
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

// serve reads one request exactly as received, whatever its framing.
func (u *rawUpstream) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(conn)
	var raw bytes.Buffer
	var head []string
	for {
		line, err := br.ReadString('\n')
		raw.WriteString(line)
		if err != nil {
			return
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
	// Answer the interim "100 Continue" a client waits for, as a service would.
	if strings.EqualFold(header("Expect"), "100-continue") {
		_, _ = conn.Write([]byte("HTTP/1.1 100 \r\n\r\n"))
	}
	switch {
	case strings.Contains(strings.ToLower(header("Transfer-Encoding")), "chunked"):
		for {
			line, err := br.ReadString('\n')
			raw.WriteString(line)
			if err != nil {
				return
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
				return
			}
			raw.Write(chunk)
		}
	case header("Content-Length") != "":
		var n int
		fmt.Sscanf(header("Content-Length"), "%d", &n)
		body := make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			return
		}
		raw.Write(body)
	}
	u.mu.Lock()
	u.got = append(u.got, append([]byte{}, raw.Bytes()...))
	u.mu.Unlock()
	u.reply(raw.Bytes(), conn, br)
}

func (u *rawUpstream) requests() [][]byte {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([][]byte{}, u.got...)
}

// proxyApp is an App with one converted operation and an upstream.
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
	srv := httptest.NewServer(app)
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

func splitRequest(raw []byte) (request string, headers []string, body string) {
	head, rest, _ := strings.Cut(string(raw), "\r\n\r\n")
	all := strings.Split(head, "\r\n")
	hs := append([]string{}, all[1:]...)
	sort.Strings(hs)
	return all[0], hs, rest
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

// TestProxyForwardsWhatTheClientSent holds the proxy to the contract:
// the Java service receives the request as the client sent it, and the
// client receives the response as the service wrote it. The upstream is
// a raw one that records bytes. The header lines the service receives
// are compared as a set with the header lines the client sent (Go's
// server and a Java one agree on what a header is; the order and the
// capitalisation of names are the declared residue below).
func TestProxyForwardsWhatTheClientSent(t *testing.T) {
	const ok = "HTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"
	cases := []struct {
		name    string
		request string
		// The request line and header lines the service must receive;
		// "" means the same as the client sent (without Host, which is checked too).
		want    []string
		body    string
		reply   string
		respond string // the exact bytes the client must receive
	}{
		{
			name:    "no header is added: no Accept-Encoding, no User-Agent, no X-Forwarded-For",
			request: "GET /miss?a=1&b=2&a=3 HTTP/1.1\r\nHost: app.test\r\nX-Multi: 1\r\nX-Multi: 2\r\nConnection: close\r\n\r\n",
			want:    []string{"GET /miss?a=1&b=2&a=3 HTTP/1.1", "Host: app.test", "X-Multi: 1", "X-Multi: 2", "Connection: close"},
			reply:   ok, respond: ok,
		},
		{
			name:    "an encoded path and query are forwarded byte for byte",
			request: "GET /a%2Fb/c;m=1?x=%20&y=%zz&plain HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			want:    []string{"GET /a%2Fb/c;m=1?x=%20&y=%zz&plain HTTP/1.1", "Host: app.test", "Connection: close"},
			reply:   ok, respond: ok,
		},
		{
			name: "Proxy-Authorization, Keep-Alive, TE, Upgrade-less hop-by-hop headers are forwarded",
			request: "GET /x HTTP/1.1\r\nHost: app.test\r\nProxy-Authorization: Basic eHl6\r\nKeep-Alive: timeout=5\r\nTE: trailers\r\n" +
				"Connection: close, X-Hop\r\nX-Hop: 1\r\nAuthorization: Bearer t\r\nAccept-Encoding: br\r\n\r\n",
			// Go's server canonicalises names: te is Te (residue: header name case).
			want: []string{"GET /x HTTP/1.1", "Host: app.test", "Proxy-Authorization: Basic eHl6", "Keep-Alive: timeout=5", "Te: trailers",
				"Connection: close, X-Hop", "X-Hop: 1", "Authorization: Bearer t", "Accept-Encoding: br"},
			reply: ok, respond: ok,
		},
		{
			name:    "a header the client sends as gzip stays: nothing is decoded",
			request: "GET /x HTTP/1.1\r\nHost: app.test\r\nAccept-Encoding: gzip, deflate\r\nConnection: close\r\n\r\n",
			want:    []string{"GET /x HTTP/1.1", "Host: app.test", "Accept-Encoding: gzip, deflate", "Connection: close"},
			// A gzip-encoded body returns as it is.
			reply:   gzipReply,
			respond: gzipReply,
		},
		{
			name:    "a body with Content-Length",
			request: "POST /p HTTP/1.1\r\nHost: app.test\r\nContent-Type: text/plain\r\nContent-Length: 5\r\nConnection: close\r\n\r\nhello",
			want:    []string{"POST /p HTTP/1.1", "Host: app.test", "Content-Type: text/plain", "Content-Length: 5", "Connection: close"},
			body:    "hello", reply: ok, respond: ok,
		},
		{
			name:    "a chunked body with trailers",
			request: "POST /p HTTP/1.1\r\nHost: app.test\r\nTransfer-Encoding: chunked\r\nTrailer: X-Trail\r\nConnection: close\r\n\r\n5\r\nhello\r\n0\r\nX-Trail: v\r\n\r\n",
			want:    []string{"POST /p HTTP/1.1", "Host: app.test", "Transfer-Encoding: chunked", "Trailer: X-Trail", "Connection: close"},
			body:    "5\r\nhello\r\n0\r\nX-Trail: v\r\n\r\n", reply: ok, respond: ok,
		},
		{
			name:    "an HTTP/1.0 request line is forwarded as sent",
			request: "GET /old HTTP/1.0\r\nHost: app.test\r\n\r\n",
			want:    []string{"GET /old HTTP/1.0", "Host: app.test"},
			reply:   ok, respond: ok,
		},
		{
			name:    "Expect: 100-continue: the body is sent once the service says continue",
			request: "POST /p HTTP/1.1\r\nHost: app.test\r\nExpect: 100-continue\r\nContent-Length: 4\r\nConnection: close\r\n\r\nbody",
			want:    []string{"POST /p HTTP/1.1", "Host: app.test", "Expect: 100-continue", "Content-Length: 4", "Connection: close"},
			body:    "body", reply: ok,
			// The interim answer is the Go server's, sent when the body is read; the final one the service's.
			respond: "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok",
		},
		{
			name:    "the status line is the service's: its reason phrase, none, and no Date or Content-Type added",
			request: "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			want:    []string{"GET /x HTTP/1.1", "Host: app.test", "Connection: close"},
			reply:   "HTTP/1.1 299 Whatever It Says\r\nSet-Cookie: a=1\r\nSet-Cookie: b=2\r\nContent-Length: 4\r\n\r\njava",
			respond: "HTTP/1.1 299 Whatever It Says\r\nSet-Cookie: a=1\r\nSet-Cookie: b=2\r\nContent-Length: 4\r\n\r\njava",
		},
		{
			name:    "a chunked response with trailers",
			request: "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			want:    []string{"GET /x HTTP/1.1", "Host: app.test", "Connection: close"},
			reply:   "HTTP/1.1 200 \r\nTransfer-Encoding: chunked\r\nTrailer: X-Sum\r\n\r\n5\r\nhello\r\n0\r\nX-Sum: 9\r\n\r\n",
			respond: "HTTP/1.1 200 \r\nTransfer-Encoding: chunked\r\nTrailer: X-Sum\r\n\r\n5\r\nhello\r\n0\r\nX-Sum: 9\r\n\r\n",
		},
		{
			name:    "a response whose end is the connection's",
			request: "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			want:    []string{"GET /x HTTP/1.1", "Host: app.test", "Connection: close"},
			reply:   "HTTP/1.1 200 \r\nConnection: close\r\n\r\nuntil-close",
			respond: "HTTP/1.1 200 \r\nConnection: close\r\n\r\nuntil-close",
		},
		{
			name:    "HEAD: the length stays, the body is not there",
			request: "HEAD /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
			want:    []string{"HEAD /x HTTP/1.1", "Host: app.test", "Connection: close"},
			reply:   "HTTP/1.1 200 \r\nContent-Length: 10\r\n\r\n",
			respond: "HTTP/1.1 200 \r\nContent-Length: 10\r\n\r\n",
		},
		{
			name:    "304 has no body",
			request: "GET /x HTTP/1.1\r\nHost: app.test\r\nIf-None-Match: \"a\"\r\nConnection: close\r\n\r\n",
			want:    []string{"GET /x HTTP/1.1", "Host: app.test", "If-None-Match: \"a\"", "Connection: close"},
			reply:   "HTTP/1.1 304 \r\nETag: \"a\"\r\n\r\n",
			respond: "HTTP/1.1 304 \r\nETag: \"a\"\r\n\r\n",
		},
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
			line, headers, body := splitRequest(reqs[0])
			var wantHeaders []string
			for _, l := range c.want[1:] {
				wantHeaders = append(wantHeaders, l)
			}
			sort.Strings(wantHeaders)
			if line != c.want[0] {
				t.Errorf("the service received the request line %q, the client sent %q", line, c.want[0])
			}
			if strings.Join(headers, "\n") != strings.Join(wantHeaders, "\n") {
				t.Errorf("the service received headers\n  %s\nthe client sent\n  %s", strings.Join(headers, "\n  "), strings.Join(wantHeaders, "\n  "))
			}
			if body != c.body {
				t.Errorf("the service received the body %q, the client sent %q", body, c.body)
			}
			if got != c.respond {
				t.Errorf("the client received\n%q\nthe service wrote\n%q", got, c.respond)
			}
		})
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
	io.WriteString(conn, "GET /chat HTTP/1.1\r\nHost: app.test\r\nConnection: keep-alive, Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: k\r\nSec-WebSocket-Version: 13\r\n\r\n")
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
	_, headers, _ := splitRequest(up.requests()[0])
	want := []string{"Connection: keep-alive, Upgrade", "Host: app.test", "Sec-Websocket-Key: k", "Sec-Websocket-Version: 13", "Upgrade: websocket"}
	sort.Strings(want)
	if strings.Join(headers, "|") != strings.Join(want, "|") {
		t.Errorf("the service received %q, want %q", headers, want)
	}
}

// TestProxyDeclaredResidue pins what the proxy cannot reproduce, as
// README.md's "Declared residue" says: Go's server parses the request
// before the handler, so header names reach the service in canonical
// form, ordered by name, and a POST with no Content-Length and no body
// is forwarded as it came (without one).
func TestProxyDeclaredResidue(t *testing.T) {
	up := newRawUpstream(t, reply("HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	srv := proxyApp(t, up.URL())
	exchange(t, srv.URL, "GET /x HTTP/1.1\r\nhost: app.test\r\nx-lower: 1\r\nX-AAA: 2\r\nte: trailers\r\nConnection: close\r\n\r\n")
	raw := string(up.requests()[0])
	want := "GET /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\nTe: trailers\r\nX-Aaa: 2\r\nX-Lower: 1\r\n\r\n"
	if raw != want {
		t.Errorf("the service received\n%q\nthe documented residue is\n%q", raw, want)
	}
	exchange(t, srv.URL, "POST /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n")
	if raw := string(up.requests()[1]); raw != "POST /x HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n" {
		t.Errorf("a POST with no body reached the service as %q", raw)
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
