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
	"net/http/httputil"
	"net/textproto"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The proxy forwards an unconverted request to the original Java
// service as the client sent it, so that the service answers what it
// would have answered without this process in front of it. It does not
// use httputil.ReverseProxy or http.Transport, which add and drop
// headers (Accept-Encoding: gzip, User-Agent, Content-Length: 0 on a
// body-less POST; Connection, Keep-Alive, Trailer, Upgrade and
// Proxy-Authorization are hop-by-hop to them) and rewrite the status
// line. It writes the request on a connection of its own:
//
//   - the request line as received (target byte for byte, HTTP version),
//     Host as received, every header the client sent with its values,
//     the body framed as the client framed it (Content-Length, or chunked
//     with its trailers), and nothing else;
//   - the response as the service wrote it: its status line with its own
//     reason phrase (Tomcat sends none), its headers without a Date or
//     Content-Type the service did not send, the body byte for byte
//     (compressed or not: nothing asks for or removes a content coding),
//     chunked bodies with their trailers, an upgrade (WebSocket) as a
//     tunnel in both directions.
//
// What Go's HTTP server decides before this code runs is residue
// (README.md, "Declared residue"): header names arrive in canonical form
// ("te" is "Te"), their order is the alphabetical order of the names,
// and a POST that sent no Content-Length and no body reaches the service
// without one.
type proxy struct {
	scheme, host string
}

// newProxy returns the handler that forwards to upstream, a base URL.
func newProxy(upstream string) (http.Handler, error) {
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

// requestHead is the request as the client framed it.
func requestHead(in *http.Request) []byte {
	var b strings.Builder
	target := in.RequestURI
	if target == "" {
		target = in.URL.RequestURI()
	}
	fmt.Fprintf(&b, "%s %s %s\r\n", in.Method, target, in.Proto)
	if in.Host != "" {
		fmt.Fprintf(&b, "Host: %s\r\n", in.Host)
	}
	names := make([]string, 0, len(in.Header))
	for k := range in.Header {
		switch k {
		case "Host", "Content-Length", "Transfer-Encoding", "Trailer":
			continue
		}
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		for _, v := range in.Header[k] {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	switch {
	case len(in.TransferEncoding) > 0:
		b.WriteString("Transfer-Encoding: " + strings.Join(in.TransferEncoding, ", ") + "\r\n")
	case in.ContentLength > 0 || in.Header.Get("Content-Length") != "":
		fmt.Fprintf(&b, "Content-Length: %d\r\n", in.ContentLength)
	}
	if len(in.Trailer) > 0 {
		keys := make([]string, 0, len(in.Trailer))
		for k := range in.Trailer {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("Trailer: " + strings.Join(keys, ", ") + "\r\n")
	}
	b.WriteString("\r\n")
	return []byte(b.String())
}

// sendBody writes the request body framed as the client framed it.
func sendBody(conn net.Conn, in *http.Request) error {
	if in.Body == nil || in.Body == http.NoBody {
		return nil
	}
	if len(in.TransferEncoding) > 0 {
		cw := httputil.NewChunkedWriter(conn)
		if _, err := io.Copy(cw, in.Body); err != nil {
			return err
		}
		if err := cw.Close(); err != nil {
			return err
		}
		// The trailers the client declared are filled in once the body has been read.
		return writeTrailers(conn, in.Trailer)
	}
	if in.ContentLength > 0 {
		_, err := io.CopyN(conn, in.Body, in.ContentLength)
		return err
	}
	return nil
}

func writeTrailers(w io.Writer, trailer http.Header) error {
	var b strings.Builder
	keys := make([]string, 0, len(trailer))
	for k := range trailer {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range trailer[k] {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	b.WriteString("\r\n")
	_, err := io.WriteString(w, b.String())
	return err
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
}

// readRawResponse reads a response head from br without interpreting it
// beyond what framing needs.
func readRawResponse(br *bufio.Reader) (*rawResponse, error) {
	r := &rawResponse{headers: http.Header{}, length: -1}
	var head bytes.Buffer
	first := true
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
			r.status = code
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
	return r, nil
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
		n, err := strconv.ParseInt(size, 16, 64)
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

func (p *proxy) ServeHTTP(w http.ResponseWriter, in *http.Request) {
	conn, err := p.dial()
	if err != nil {
		notReachable(w, err)
		return
	}
	defer conn.Close()
	if _, err := conn.Write(requestHead(in)); err != nil {
		notReachable(w, err)
		return
	}
	br := bufio.NewReader(conn)

	var interim [][]byte
	var resp *rawResponse
	if strings.EqualFold(strings.TrimSpace(in.Header.Get("Expect")), "100-continue") {
		// Hold the body back until the service says to send it (or a
		// second has gone by, as a client does): the client's own
		// "100 Continue" is the Go server's, sent when the body is first
		// read.
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		if r, err := readRawResponse(br); err == nil && r.status != http.StatusContinue {
			resp = r
		}
		_ = conn.SetReadDeadline(time.Time{})
	}
	if resp == nil {
		// A failure to send is not final: the service may have answered
		// (and closed) without reading the body.
		_ = sendBody(conn, in)
	}
	for resp == nil {
		r, err := readRawResponse(br)
		if err != nil {
			notReachable(w, err)
			return
		}
		if r.status >= 100 && r.status < 200 && r.status != http.StatusSwitchingProtocols {
			if r.status != http.StatusContinue {
				interim = append(interim, r.head)
			}
			continue
		}
		resp = r
	}

	bodyless := in.Method == http.MethodHead || !statusAllowsBody(resp.status)
	hj, ok := w.(http.Hijacker)
	if !ok {
		p.copyThroughWriter(w, resp, br, bodyless)
		return
	}
	client, cbuf, err := hj.Hijack()
	if err != nil {
		p.copyThroughWriter(w, resp, br, bodyless)
		return
	}
	defer client.Close()
	for _, h := range interim {
		_, _ = client.Write(h)
	}
	_, _ = client.Write(resp.head)
	if resp.status == http.StatusSwitchingProtocols && isUpgrade(in.Header) {
		tunnel(client, cbuf.Reader, conn, br)
		return
	}
	if bodyless {
		return
	}
	switch {
	case resp.chunked:
		_ = copyChunked(client, br)
	case resp.length >= 0:
		_, _ = io.CopyN(client, br, resp.length)
	default:
		// The service's connection closing ends the body.
		_, _ = io.Copy(client, br)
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

// copyThroughWriter answers through the ResponseWriter when the
// connection cannot be taken over (HTTP/2, a test recorder): the status
// line then has Go's reason phrase, and the body is the decoded one.
func (p *proxy) copyThroughWriter(w http.ResponseWriter, resp *rawResponse, br *bufio.Reader, bodyless bool) {
	h := w.Header()
	for k, v := range resp.headers {
		if k == "Transfer-Encoding" {
			continue
		}
		h[k] = v
	}
	if _, ok := h["Date"]; !ok {
		h["Date"] = nil
	}
	if _, ok := h["Content-Type"]; !ok {
		h["Content-Type"] = nil
	}
	w.WriteHeader(resp.status)
	if bodyless {
		return
	}
	switch {
	case resp.chunked:
		_, _ = io.Copy(w, httputil.NewChunkedReader(br))
	case resp.length >= 0:
		_, _ = io.CopyN(w, br, resp.length)
	default:
		_, _ = io.Copy(w, br)
	}
}
