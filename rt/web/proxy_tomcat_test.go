// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"bufio"
	"bytes"
	"encoding/base64"
	stdjson "encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// The proxy recordings (testdata/proxy): raw requests sent to the real
// Java service, Tomcat under Spring Boot's echo profile, directly and
// through the proxy, each behind a tee that kept the bytes the service
// received and the bytes it answered. The recorder failed the recording
// when the two differed, apart from the requests Go's HTTP server answers
// itself (below). Here the proxy is replayed against the direct recording:
// an upstream that receives what the client sends, checks it is the bytes
// Tomcat received, and answers what Tomcat answered; the client must
// receive Tomcat's bytes.

type proxyFixture struct {
	Recorded map[string]string `json:"recorded"`
	Cases    []struct {
		Name    string `json:"name"`
		Request string `json:"request"`
		Direct  struct {
			Received []string `json:"received"`
			Answer   string   `json:"answer"`
			Closed   bool     `json:"closed"`
		} `json:"direct"`
		Proxied struct {
			Received []string `json:"received"`
			Answer   string   `json:"answer"`
		} `json:"proxied"`
		Same bool `json:"same"`
	} `json:"cases"`
}

// goAnswers are the requests Go's HTTP server answers itself, before any
// handler (and so before the proxy): it refuses them or, for OPTIONS *,
// handles them. They are declared residue (README.md): Tomcat's answer
// and Go's are recorded side by side, and Go's is pinned. Each is an
// error to the client either way but "asterisk-options", which Tomcat
// answers 200 with its Allow header.
var goAnswers = map[string]string{
	"asterisk-options":                    "HTTP/1.1 200 OK",
	"host-missing-http11":                 "HTTP/1.1 400 Bad Request: missing required Host header",
	"host-duplicated":                     "HTTP/1.1 400 Bad Request",
	"post-content-length-plus":            "HTTP/1.1 400 Bad Request",
	"post-content-length-list-same":       "HTTP/1.1 400 Bad Request",
	"post-content-length-repeated-differ": "HTTP/1.1 400 Bad Request",
	"post-chunked-identity-list":          "HTTP/1.1 501 Not Implemented",
	"post-gzip-chunked":                   "HTTP/1.1 501 Not Implemented",
	"expect-unknown":                      "HTTP/1.1 417 Expectation Failed",
	"header-name-with-space":              "HTTP/1.1 400 Bad Request: invalid header name",
}

var (
	proxyDate  = regexp.MustCompile(`(?i)\r\nDate: [^\r]*\r\n`)
	proxyClock = regexp.MustCompile(`"timestamp":"[^"]*"`)
)

func proxyNormal(b []byte) string {
	return proxyClock.ReplaceAllString(proxyDate.ReplaceAllString(string(b), "\r\nDate: <date>\r\n"), `"timestamp":"<time>"`)
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// splitRecording cuts what Tomcat received into its requests and what it
// answered into its responses, one answer (with any interim ones before
// it) to each request, by the framing each has.
func splitRecording(t *testing.T, received, answer []byte) (requests, answers [][]byte) {
	t.Helper()
	rr := &countingReader{r: bytes.NewReader(received)}
	rbr := bufio.NewReader(rr)
	var methods []string
	pos := 0
	for {
		req, err := http.ReadRequest(rbr)
		if err != nil {
			break
		}
		_, _ = io.Copy(io.Discard, req.Body)
		end := rr.n - rbr.Buffered()
		requests = append(requests, received[pos:end])
		methods = append(methods, req.Method)
		pos = end
	}
	if len(requests) == 0 {
		return [][]byte{received}, [][]byte{answer}
	}
	ar := &countingReader{r: bytes.NewReader(answer)}
	abr := bufio.NewReader(ar)
	pos = 0
	for i := range requests {
		for {
			resp, err := http.ReadResponse(abr, &http.Request{Method: methods[i]})
			if err != nil {
				// What is left is one answer (a response http cannot read whole).
				if pos < len(answer) {
					answers = append(answers, answer[pos:])
				}
				return requests[:len(answers)], answers
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			end := ar.n - abr.Buffered()
			if resp.StatusCode >= 100 && resp.StatusCode < 200 && resp.StatusCode != 101 {
				continue
			}
			answers = append(answers, answer[pos:end])
			pos = end
			break
		}
	}
	return requests, answers
}

// tomcatReplay is a Java service that answers what Tomcat answered: each
// response once the request it answered has been received.
func tomcatReplay(t *testing.T, received, answer []byte, closes bool) (url string, got, gotNow func() []byte) {
	t.Helper()
	requests, answers := splitRecording(t, received, answer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var recv bytes.Buffer
	var mu sync.Mutex
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
		buf := make([]byte, 32<<10)
		total, next := 0, 0
		for next < len(requests) {
			total += len(requests[next])
			interim := []byte{}
			rest := answers[next]
			if bytes.HasPrefix(rest, []byte("HTTP/1.1 100 ")) {
				i := bytes.Index(rest, []byte("\r\n\r\n")) + 4
				interim, rest = rest[:i], rest[i:]
			}
			sentInterim := len(interim) == 0
			for {
				mu.Lock()
				have := recv.Len()
				mu.Unlock()
				if have >= total {
					break
				}
				n, err := conn.Read(buf)
				mu.Lock()
				recv.Write(buf[:n])
				seen := append([]byte{}, recv.Bytes()...)
				mu.Unlock()
				if !sentInterim && bytes.Contains(seen[total-len(requests[next]):], []byte("\r\n\r\n")) {
					sentInterim = true
					_, _ = conn.Write(interim)
				}
				if err != nil {
					break
				}
			}
			_, _ = conn.Write(rest)
			next++
		}
		if closes {
			return
		}
		// Keep the connection until the client lets go of it.
		_, _ = io.Copy(io.Discard, conn)
	}()
	now := func() []byte {
		mu.Lock()
		defer mu.Unlock()
		return append([]byte{}, recv.Bytes()...)
	}
	return "http://" + ln.Addr().String(), func() []byte {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
		return now()
	}, now
}

// converseWith sends raw bytes and reads until the connection closes or
// goes quiet.
func converseWith(t *testing.T, addr string, raw []byte) []byte {
	t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(addr, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	buf := make([]byte, 64<<10)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		n, err := conn.Read(buf)
		out.Write(buf[:n])
		if err != nil {
			return out.Bytes()
		}
	}
}

// TestProxyAgainstTomcat: for each recorded request, on each recorded
// Tomcat, the proxy hands the service the bytes Tomcat received when the
// request was sent to it directly, and hands the client the bytes Tomcat
// answered.
func TestProxyAgainstTomcat(t *testing.T) {
	files, _ := filepath.Glob("testdata/proxy/fixtures/boot-*/proxy.json")
	if len(files) < 3 {
		t.Fatalf("proxy recordings: %v", files)
	}
	for _, file := range files {
		line := filepath.Base(filepath.Dir(file))
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var f proxyFixture
		if err := stdjson.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		t.Run(line, func(t *testing.T) {
			forwarded, residue := 0, 0
			for _, c := range f.Cases {
				c := c
				t.Run(c.Name, func(t *testing.T) {
					request, _ := base64.StdEncoding.DecodeString(c.Request)
					var received []byte
					for _, r := range c.Direct.Received {
						b, _ := base64.StdEncoding.DecodeString(r)
						received = append(received, b...)
					}
					answer, _ := base64.StdEncoding.DecodeString(c.Direct.Answer)
					proxied, _ := base64.StdEncoding.DecodeString(c.Proxied.Answer)
					url, got, gotNow := tomcatReplay(t, received, answer, c.Direct.Closed)
					srv := proxyApp(t, url)
					out := converseWith(t, srv.URL, request)
					if want, goes := goAnswers[c.Name]; goes {
						// Go's HTTP server answered; nothing reached the service.
						residue++
						if len(c.Proxied.Received) != 0 && len(c.Proxied.Received[0]) != 0 {
							t.Errorf("the recording shows a request that Go's server refuses reaching Tomcat through the proxy")
						}
						if !bytes.HasPrefix(out, []byte(want)) || proxyNormal(out) != proxyNormal(proxied) {
							t.Errorf("Go's server answered\n%q\nthe recording has\n%q (starting %q)", out, proxied, want)
						}
						if rec := gotNow(); len(rec) != 0 {
							t.Errorf("a request Go's server refuses reached the service: %q", rec)
						}
						return
					}
					forwarded++
					if !c.Same {
						t.Errorf("the recording says Tomcat saw or answered something else through the proxy than directly")
					}
					if rec := got(); !bytes.Equal(rec, received) {
						t.Errorf("the service received\n%q\nTomcat received directly\n%q", rec, received)
					}
					if proxyNormal(out) != proxyNormal(answer) {
						t.Errorf("the client received\n%q\nTomcat answered\n%q", out, answer)
					}
				})
			}
			if forwarded < 45 {
				t.Errorf("only %d recorded requests were forwarded", forwarded)
			}
			t.Logf("%s: %d forwarded as received, %d answered by Go's server (declared residue)", line, forwarded, residue)
		})
	}
}
