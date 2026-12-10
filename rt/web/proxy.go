// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The proxy forwards an unconverted request to the original Java
// service as the client sent it, so that the service answers what it
// would have answered without this process in front of it. It does not
// use httputil.ReverseProxy or http.Transport, and it does not rebuild
// the request from what Go's server parsed (header names are
// canonicalised, their order is lost, a Content-Length is rewritten, a
// Trailer on a request with a Content-Length vanishes): it forwards bytes.
//
//   - The request is the head exactly as it arrived (rawconn.go keeps it:
//     the request line, every header with its case, order, spacing and
//     repeats), then the body framed as the head frames it, byte for byte
//     (Content-Length bytes, or the chunks with their sizes, extensions
//     and trailers). Nothing is added and nothing is removed.
//   - The connection is the client's: the proxy takes it over from the
//     server, speaks to the service on a connection of its own that lives
//     as long as the client's does, and gives the client connection back
//     to the server for the next request, pipelined ones included.
//   - The response is the service's own bytes: every interim head, the
//     final head with its reason phrase (Tomcat sends none), the body as
//     the service framed it (Content-Length, chunked with its trailers,
//     until the connection closes), an upgrade as a tunnel.
//
// A request that reached the proxy by any way that does not give it its
// bytes (a server that was not given web.Listen(l), HTTP/2) is refused by
// name; the proxy never forwards a request it rebuilt.
type proxy struct {
	scheme, host string
}

// newProxy returns the handler that forwards to upstream, a base URL.
func newProxy(upstream string) (*proxy, error) {
	target, err := url.Parse(upstream)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return nil, fmt.Errorf("web: upstream %q is not an absolute URL", upstream)
	}
	if target.Path != "" && target.Path != "/" {
		return nil, fmt.Errorf("web: not implemented: an upstream with a path prefix (%s)", upstream)
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("web: not implemented: an upstream with the scheme %s (%s)", target.Scheme, upstream)
	}
	host := target.Host
	if target.Port() == "" {
		if target.Scheme == "https" {
			host = net.JoinHostPort(target.Hostname(), "443")
		} else {
			host = net.JoinHostPort(target.Hostname(), "80")
		}
	}
	return &proxy{scheme: target.Scheme, host: host}, nil
}

// ProxyRefusedHeader marks the 501 a request gets when it cannot be
// forwarded as received; its value names why.
const ProxyRefusedHeader = "X-Jago-Not-Converted"

func (p *proxy) dial() (net.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second}
	if p.scheme == "https" {
		name, _, _ := net.SplitHostPort(p.host)
		return tls.DialWithDialer(d, "tcp", p.host, &tls.Config{ServerName: name})
	}
	return d.Dial("tcp", p.host)
}

func notReachable(w http.ResponseWriter, err error) {
	http.Error(w, "jago: the Java service that owns this operation is not reachable: "+err.Error(), http.StatusBadGateway)
}

// refuse answers a request the proxy cannot forward as received.
func refuse(w http.ResponseWriter, why string) {
	w.Header().Set(ProxyRefusedHeader, "the proxy")
	http.Error(w, "jago: not implemented: this request cannot be forwarded to the Java service as received: "+why, http.StatusNotImplemented)
}

// upstream is the connection to the Java service of one client
// connection.
type upstream struct {
	conn net.Conn
	br   *bufio.Reader
}

// upstreamFor is the connection to forward the next request on: the
// one this client connection used before, if the service has not closed
// it, else a new one.
func (p *proxy) upstreamFor(rc *rawConn) (*upstream, error) {
	rc.mu.Lock()
	up := rc.up
	rc.up = nil
	rc.mu.Unlock()
	if up != nil {
		// A closed connection reads EOF at once; a live idle one has nothing to say.
		_ = up.conn.SetReadDeadline(time.Now().Add(time.Millisecond))
		_, err := up.br.Peek(1)
		_ = up.conn.SetReadDeadline(time.Time{})
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return up, nil
		}
		up.conn.Close()
	}
	conn, err := p.dial()
	if err != nil {
		return nil, err
	}
	return &upstream{conn: conn, br: bufio.NewReader(conn)}, nil
}

// serve forwards the request whose head is raw. The ResponseWriter is
// the server's, taken over.
func (p *proxy) serve(w http.ResponseWriter, in *http.Request, rc *rawConn, raw *rawHead) {
	up, err := p.upstreamFor(rc)
	if err != nil {
		notReachable(w, err)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		up.conn.Close()
		refuse(w, "the connection cannot be taken over (HTTP/2)")
		return
	}
	client, cbuf, err := hj.Hijack()
	if err != nil {
		up.conn.Close()
		refuse(w, "the connection cannot be taken over: "+err.Error())
		return
	}
	srv, _ := in.Context().Value(http.ServerContextKey).(*http.Server)
	keep := p.exchange(client, cbuf.Reader, up, raw, in.Method == http.MethodHead)
	if keep && srv != nil {
		// The connection goes back to the server, with what it has read
		// ahead (a pipelined request), for its next request.
		leftover, _ := cbuf.Reader.Peek(cbuf.Reader.Buffered())
		rc.mu.Lock()
		rc.up = up
		rc.mu.Unlock()
		resume(srv, &resumedConn{rawConn: rc, prefix: append([]byte{}, leftover...)})
		return
	}
	up.conn.Close()
	client.Close()
}

// exchange forwards one request and its answer, and reports whether the
// client connection and the service's can carry another.
func (p *proxy) exchange(client net.Conn, cr *bufio.Reader, up *upstream, raw *rawHead, head bool) (keep bool) {
	if _, err := up.conn.Write(raw.raw); err != nil {
		badGateway(client, err)
		return false
	}
	// bodyLeft is set when the request's body was not (all) forwarded: the
	// two connections then disagree about where the next request begins.
	bodyLeft := raw.framing != framingNone
	var resp *rawResponse
	if raw.expect100 {
		// Hold the body until the service says to send it (or a second
		// has gone by, as a client does).
		_ = up.conn.SetReadDeadline(time.Now().Add(time.Second))
		r, err := readRawResponse(up.br)
		_ = up.conn.SetReadDeadline(time.Time{})
		switch {
		case err != nil:
		case r.status == http.StatusContinue:
			if _, err := client.Write(r.head); err != nil {
				return false
			}
		default:
			resp = r
		}
	}
	if resp == nil {
		// A failure to send is not final: the service may have answered
		// (and closed) without reading the body.
		bodyLeft = sendBody(up.conn, cr, raw) != nil
	}
	for resp == nil {
		r, err := readRawResponse(up.br)
		if err != nil {
			badGateway(client, err)
			return false
		}
		if r.status >= 100 && r.status < 200 && r.status != http.StatusSwitchingProtocols {
			// An interim answer goes to the client as it comes.
			if _, err := client.Write(r.head); err != nil {
				return false
			}
			continue
		}
		resp = r
	}
	if _, err := client.Write(resp.head); err != nil {
		return false
	}
	if resp.status == http.StatusSwitchingProtocols {
		// Not HTTP any more: a tunnel until either side closes.
		if rc, ok := client.(interface{ stop() }); ok {
			rc.stop()
		}
		tunnel(client, cr, up.conn, up.br)
		return false
	}
	bodyless := head || !statusAllowsBody(resp.status)
	closed := resp.closes
	if !bodyless {
		switch {
		case resp.chunked:
			if err := copyChunked(client, up.br); err != nil {
				return false
			}
		case resp.length >= 0:
			if _, err := io.CopyN(client, up.br, resp.length); err != nil {
				return false
			}
		default:
			// The service's connection closing ends the body.
			_, _ = io.Copy(client, up.br)
			closed = true
		}
	}
	// The client's connection ends with the response when either side
	// said so, or when the request's body is not all accounted for.
	return !closed && !raw.closeAfter && !bodyLeft
}

// badGateway answers a client whose request the proxy could not carry,
// before any of the service's answer was sent.
func badGateway(client net.Conn, err error) {
	body := "jago: the Java service that owns this operation is not reachable: " + err.Error()
	fmt.Fprintf(client, "HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain; charset=utf-8\r\nConnection: close\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
}

// sendBody writes the request body, framed as the head framed it, from
// the client's connection to the service's.
func sendBody(dst net.Conn, src *bufio.Reader, raw *rawHead) error {
	switch raw.framing {
	case framingLength:
		_, err := io.CopyN(dst, src, raw.length)
		return err
	case framingChunked:
		return copyChunked(dst, src)
	}
	return nil
}

func isUpgrade(h http.Header) bool {
	if h.Get("Upgrade") == "" {
		return false
	}
	for _, v := range h.Values("Connection") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), "upgrade") {
				return true
			}
		}
	}
	return false
}

// rawResponse is a response head as the service wrote it, with what
// the framing of its body needs.
type rawResponse struct {
	head    []byte // status line, headers and the blank line, exactly as received
	status  int
	headers http.Header
	chunked bool
	length  int64 // -1 when there is no Content-Length
	// closes is set when the head says the connection ends with this
	// response (Connection: close, or HTTP/1.0 without keep-alive).
	closes bool
}

// readRawResponse reads a response head from br without interpreting it
// beyond what framing needs.
func readRawResponse(br *bufio.Reader) (*rawResponse, error) {
	r := &rawResponse{headers: http.Header{}, length: -1}
	var head bytes.Buffer
	first := true
	proto := ""
	for {
		line, err := br.ReadString('\n')
		head.WriteString(line)
		if err != nil {
			return nil, err
		}
		text := strings.TrimRight(line, "\r\n")
		if first {
			first = false
			fields := strings.Fields(text)
			if len(fields) < 2 || !strings.HasPrefix(fields[0], "HTTP/") {
				return nil, fmt.Errorf("not an HTTP response: %q", text)
			}
			code, err := strconv.Atoi(fields[1])
			if err != nil {
				return nil, fmt.Errorf("not an HTTP response: %q", text)
			}
			r.status, proto = code, fields[0]
			continue
		}
		if text == "" {
			break
		}
		if k, v, ok := strings.Cut(text, ":"); ok {
			r.headers.Add(textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(k)), strings.TrimSpace(v))
		}
	}
	r.head = head.Bytes()
	for _, v := range r.headers.Values("Transfer-Encoding") {
		for _, tok := range strings.Split(v, ",") {
			r.chunked = strings.EqualFold(strings.TrimSpace(tok), "chunked")
		}
	}
	if cl := r.headers.Get("Content-Length"); cl != "" && !r.chunked {
		if n, err := strconv.ParseInt(cl, 10, 64); err == nil && n >= 0 {
			r.length = n
		}
	}
	for _, v := range r.headers.Values("Connection") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), "close") {
				r.closes = true
			}
		}
	}
	if proto == "HTTP/1.0" && !hasToken(r.headers, "Connection", "keep-alive") {
		r.closes = true
	}
	return r, nil
}

func hasToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), token) {
				return true
			}
		}
	}
	return false
}

// copyChunked copies a chunked body, trailers and all, as it was framed.
func copyChunked(dst io.Writer, br *bufio.Reader) error {
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return err
		}
		if _, err := io.WriteString(dst, line); err != nil {
			return err
		}
		size, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		n, err := strconv.ParseInt(strings.TrimSpace(size), 16, 64)
		if err != nil {
			return fmt.Errorf("bad chunk size %q", size)
		}
		if n == 0 {
			// Trailers, then the blank line.
			for {
				t, err := br.ReadString('\n')
				if err != nil {
					return err
				}
				if _, err := io.WriteString(dst, t); err != nil {
					return err
				}
				if t == "\r\n" || t == "\n" {
					return nil
				}
			}
		}
		if _, err := io.CopyN(dst, br, n+2); err != nil {
			return err
		}
	}
}

// tunnel copies between the client and the service after a 101.
func tunnel(client net.Conn, clientBuffered io.Reader, service net.Conn, serviceBuffered io.Reader) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(service, clientBuffered)
		_, _ = io.Copy(service, client)
		if c, ok := service.(interface{ CloseWrite() error }); ok {
			_ = c.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, serviceBuffered)
		_, _ = io.Copy(client, service)
		if c, ok := client.(interface{ CloseWrite() error }); ok {
			_ = c.CloseWrite()
		}
		done <- struct{}{}
	}()
	<-done
	<-done
}

// ---- giving the connection back to the server

// resumedConn is a client connection returned to the server with the
// bytes already read from it ahead of the request it carried.
type resumedConn struct {
	*rawConn
	prefix []byte
}

func (c *resumedConn) Read(p []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(p, c.prefix)
		c.prefix = c.prefix[n:]
		return n, nil
	}
	return c.rawConn.Read(p)
}

// oneConn is a listener of one connection.
type oneConn struct{ conn net.Conn }

func (l *oneConn) Accept() (net.Conn, error) {
	if c := l.conn; c != nil {
		l.conn = nil
		return c, nil
	}
	return nil, net.ErrClosed
}

func (l *oneConn) Close() error   { return nil }
func (l *oneConn) Addr() net.Addr { return rawAddrOf(l) }

func rawAddrOf(*oneConn) net.Addr { return &net.TCPAddr{} }

// resume has the server serve the next requests of a connection it
// handed over. The server is the one that accepted the connection, with
// its own handler, timeouts and shutdown.
func resume(srv *http.Server, conn *resumedConn) {
	l := &oneConn{conn: conn}
	// Serve returns when the listener has no second connection to give;
	// the connection's own goroutine goes on.
	go func() { _ = srv.Serve(l) }()
}
