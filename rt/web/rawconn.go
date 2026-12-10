// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Go's HTTP server parses a request before any handler sees it:
// header names are canonicalised, their order is lost, a repeated
// header is merged into a list, whitespace around a value is trimmed, a
// Content-Length is rewritten, Transfer-Encoding and Trailer are moved
// out of the header map. A reverse proxy built on the parsed request
// cannot forward what the client sent. Listen wraps the listener so that
// the bytes of every request head are kept as they arrive, and the proxy
// (proxy.go) forwards those bytes, the body after them as the head frames
// it, and takes the connection over for the answer.
//
// What the wrapper does is read the byte stream beside the server: it
// finds where each request head ends, frames the body that follows it
// (Content-Length, or chunks and trailers) with the parser the server
// itself uses on the head, and keeps the head. When a request is proxied
// its head, byte for byte, is the head the service receives.

// Listen returns a listener whose connections keep the heads of the
// requests read from them, so that a request this package proxies to the
// Java service (Config.Upstream) is forwarded as the client sent it. Serve
// an *http.Server on it:
//
//	srv := &http.Server{Handler: app}
//	srv.Serve(web.Listen(ln))
//
// It wraps a plain-text listener: TLS is not terminated by this pack
// (server.ssl.* is refused), and a request that reaches the proxy over a
// connection that was not accepted through Listen is refused by name
// instead of being rebuilt from what Go parsed.
func Listen(l net.Listener) net.Listener { return rawListener{l} }

type rawListener struct{ net.Listener }

func (l rawListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &rawConn{Conn: c}, nil
}

// rawAddr is the local address of a rawConn: the server stores it in the
// request's context (http.LocalAddrContextKey), where the proxy finds the
// connection.
type rawAddr struct {
	net.Addr
	conn *rawConn
}

// rawConnOf is the wrapped connection a request arrived on, or nil.
func rawConnOf(r *http.Request) *rawConn {
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(rawAddr); ok {
		return a.conn
	}
	return nil
}

// rawConn is a client connection that keeps the heads read from it.
type rawConn struct {
	net.Conn

	mu    sync.Mutex
	sc    scanner
	heads []*rawHead
	// desync is set when what the scanner found is not what the server
	// parsed: a request is then not forwarded.
	desync string

	// up is the connection to the Java service this client connection
	// uses, kept for the next proxied request while the service allows.
	up *upstream
}

func (c *rawConn) LocalAddr() net.Addr { return rawAddr{c.Conn.LocalAddr(), c} }

func (c *rawConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.mu.Lock()
		c.heads = append(c.heads, c.sc.feed(p[:n])...)
		c.mu.Unlock()
	}
	return n, err
}

func (c *rawConn) Close() error {
	c.mu.Lock()
	up := c.up
	c.up = nil
	c.mu.Unlock()
	if up != nil {
		up.conn.Close()
	}
	return c.Conn.Close()
}

// next is the head of the request the server has just parsed: heads are
// taken in the order the requests arrive, which is the order the server
// serves them, and the one taken must be the request line the server
// parsed.
func (c *rawConn) next(r *http.Request) (*rawHead, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.desync != "" {
		return nil, errors.New(c.desync)
	}
	if len(c.heads) == 0 {
		c.desync = "the connection has no request head the server has not already served"
		return nil, errors.New(c.desync)
	}
	h := c.heads[0]
	c.heads = c.heads[1:]
	if h.method != r.Method || h.target != r.RequestURI || h.proto != r.Proto {
		c.desync = fmt.Sprintf("the request line the server parsed (%s %s %s) is not the one on the wire (%s %s %s)", r.Method, r.RequestURI, r.Proto, h.method, h.target, h.proto)
		return nil, errors.New(c.desync)
	}
	return h, nil
}

// stop ends the scanning of a connection that is no longer HTTP (an
// upgrade, a tunnel).
func (c *rawConn) stop() {
	c.mu.Lock()
	c.sc.state = scanLost
	c.heads = nil
	c.mu.Unlock()
}

// ---- the scanner

// framing says how a request's body is delimited.
type framing int

const (
	framingNone framing = iota
	framingLength
	framingChunked
)

// rawHead is a request head as it arrived, with what its framing and the
// proxy need.
type rawHead struct {
	raw           []byte
	method        string
	target, proto string
	framing       framing
	length        int64
	// closeAfter is set when the request ends the connection: HTTP/1.0
	// without keep-alive, or Connection: close.
	closeAfter bool
	// expect100 is set for Expect: 100-continue.
	expect100 bool
}

type scanState int

const (
	scanHead   scanState = iota // reading a head
	scanLength                  // skipping a Content-Length body
	scanChunk                   // in a chunked body
	scanLost                    // not tracking (not HTTP, or too big)
	scanTunnel                  // after an upgrade
)

// maxScannedHead bounds the head the scanner keeps; the server refuses
// far less (its MaxHeaderBytes, 1MB by default).
const maxScannedHead = 4 << 20

type chunkState int

const (
	chSize chunkState = iota // the chunk-size line
	chSizeLF
	chData
	chDataCR
	chDataLF
	chTrailer // a trailer line, or the blank one that ends them
)

type scanner struct {
	state  scanState
	head   []byte
	remain int64
	// chunked body
	ch       chunkState
	size     int64
	sawDigit bool
	inExt    bool
	line     int // bytes in the current trailer line, excluding CR
	cr       bool
	// lineLen is the length of the head line being read, excluding CR.
	lineLen int
}

// feed consumes bytes read from the client and returns the heads that
// became complete.
func (s *scanner) feed(p []byte) (done []*rawHead) {
	for len(p) > 0 {
		switch s.state {
		case scanLost, scanTunnel:
			return done
		case scanLength:
			n := int64(len(p))
			if n > s.remain {
				n = s.remain
			}
			s.remain -= n
			p = p[n:]
			if s.remain == 0 {
				s.state = scanHead
			}
		case scanChunk:
			p = s.feedChunk(p)
		default:
			// A head: up to the blank line.
			i := s.headEnd(p)
			if i < 0 {
				s.head = append(s.head, p...)
				if len(s.head) > maxScannedHead {
					s.state = scanLost
				}
				return done
			}
			s.head = append(s.head, p[:i]...)
			p = p[i:]
			h := parseHead(s.head)
			s.head, s.lineLen = nil, 0
			if h == nil {
				s.state = scanLost
				return done
			}
			done = append(done, h)
			switch h.framing {
			case framingLength:
				s.state, s.remain = scanLength, h.length
			case framingChunked:
				s.state, s.ch, s.size, s.sawDigit, s.inExt = scanChunk, chSize, 0, false, false
			}
		}
	}
	return done
}

// headEnd finds where the head ends in p: the position after the blank
// line (a line holding nothing but its terminator), or -1.
func (s *scanner) headEnd(p []byte) int {
	for i, c := range p {
		switch c {
		case '\n':
			blank := s.lineLen == 0
			s.lineLen = 0
			if blank {
				return i + 1
			}
		case '\r':
		default:
			s.lineLen++
		}
	}
	return -1
}

// feedChunk advances over the chunked body in p and returns the rest.
func (s *scanner) feedChunk(p []byte) []byte {
	for len(p) > 0 && s.state == scanChunk {
		c := p[0]
		switch s.ch {
		case chSize:
			p = p[1:]
			switch {
			case c == '\r':
				s.ch = chSizeLF
			case c == '\n':
				s.endSizeLine()
			case c == ';':
				s.inExt = true
			case s.inExt:
			case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
				v, _ := strconv.ParseInt(string(c), 16, 8)
				s.size = s.size*16 + v
				s.sawDigit = true
				if s.size > 1<<60 {
					s.state = scanLost
				}
			case c == ' ' || c == '\t':
			default:
				s.state = scanLost
			}
		case chSizeLF:
			p = p[1:]
			if c != '\n' {
				s.state = scanLost
				return p
			}
			s.endSizeLine()
		case chData:
			n := s.size
			if int64(len(p)) < n {
				n = int64(len(p))
			}
			s.size -= n
			p = p[n:]
			if s.size == 0 {
				s.ch = chDataCR
			}
		case chDataCR:
			p = p[1:]
			if c != '\r' {
				s.state = scanLost
				return p
			}
			s.ch = chDataLF
		case chDataLF:
			p = p[1:]
			if c != '\n' {
				s.state = scanLost
				return p
			}
			s.ch, s.size, s.sawDigit, s.inExt = chSize, 0, false, false
		case chTrailer:
			p = p[1:]
			switch {
			case c == '\r':
				s.cr = true
			case c == '\n':
				if s.line == 0 {
					// The blank line: the request is over.
					s.state = scanHead
					s.cr = false
					return p
				}
				s.line, s.cr = 0, false
			default:
				s.line++
			}
		}
	}
	return p
}

func (s *scanner) endSizeLine() {
	if !s.sawDigit {
		s.state = scanLost
		return
	}
	if s.size == 0 {
		s.ch, s.line, s.cr = chTrailer, 0, false
		return
	}
	s.ch = chData
}

// parseHead reads a complete head with the parser the server uses and
// keeps what the proxy needs; nil when it does not parse (the server
// answers it itself, and nothing is proxied).
func parseHead(raw []byte) *rawHead {
	req, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		return nil
	}
	h := &rawHead{raw: raw, method: req.Method, target: req.RequestURI, proto: req.Proto}
	switch {
	case len(req.TransferEncoding) > 0 && req.TransferEncoding[0] == "chunked":
		h.framing = framingChunked
	case req.ContentLength > 0:
		h.framing, h.length = framingLength, req.ContentLength
	}
	h.closeAfter = req.Close
	for _, v := range req.Header.Values("Expect") {
		if strings.EqualFold(strings.TrimSpace(v), "100-continue") {
			h.expect100 = true
		}
	}
	return h
}
