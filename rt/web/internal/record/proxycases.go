// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/internal/fixture"
)

// The proxy recordings: raw requests sent to the real Java service
// (Tomcat, the recorder's "echo" profile) once directly and once through
// the proxy, each behind a tee that keeps the bytes the service
// received and the bytes it answered. What Tomcat saw and said through
// the proxy must be what it saw and said directly; the fixture keeps
// both, and rt/web's TestProxyAgainstTomcat replays the proxy against
// the direct answers.

type proxyCase struct {
	Name string
	Raw  []byte
}

func readProxyCases(path string) ([]proxyCase, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []proxyCase
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case line == "", strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "== "):
			out = append(out, proxyCase{Name: strings.TrimSpace(line[3:])})
		case strings.HasPrefix(line, ">> "):
			if len(out) == 0 {
				return nil, fmt.Errorf("%s:%d: a request before any case", path, i+1)
			}
			s, err := strconv.Unquote(strings.TrimSpace(line[3:]))
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, i+1, err)
			}
			out[len(out)-1].Raw = append(out[len(out)-1].Raw, s...)
		default:
			return nil, fmt.Errorf("%s:%d: unexpected %q", path, i+1, line)
		}
	}
	return out, nil
}

// tee forwards connections to a target and keeps the bytes each side sent.
type tee struct {
	ln       net.Listener
	target   string
	mu       sync.Mutex
	received [][]byte // per connection: what the target received
	closed   []bool   // per connection: the target closed it
}

func newTee(target string) (*tee, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	t := &tee{ln: ln, target: target}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go t.serve(c)
		}
	}()
	return t, nil
}

func (t *tee) addr() string { return t.ln.Addr().String() }
func (t *tee) stop()        { t.ln.Close() }

func (t *tee) reset() {
	t.mu.Lock()
	t.received, t.closed = nil, nil
	t.mu.Unlock()
}

func (t *tee) serve(client net.Conn) {
	defer client.Close()
	server, err := net.Dial("tcp", t.target)
	if err != nil {
		return
	}
	defer server.Close()
	t.mu.Lock()
	idx := len(t.received)
	t.received = append(t.received, nil)
	t.closed = append(t.closed, false)
	t.mu.Unlock()
	done := make(chan struct{}, 2)
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := client.Read(buf)
			if n > 0 {
				t.mu.Lock()
				t.received[idx] = append(t.received[idx], buf[:n]...)
				t.mu.Unlock()
				if _, werr := server.Write(buf[:n]); werr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, server)
		t.mu.Lock()
		t.closed[idx] = true
		t.mu.Unlock()
		done <- struct{}{}
	}()
	<-done
}

// converse sends the bytes and reads what comes back until the
// connection closes or goes quiet.
func converse(addr string, raw []byte) (answer []byte, closed bool, err error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, false, err
	}
	defer conn.Close()
	_, _ = conn.Write(raw)
	buf := make([]byte, 64<<10)
	var out bytes.Buffer
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(time.Now().Add(900 * time.Millisecond))
		n, err := conn.Read(buf)
		out.Write(buf[:n])
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return out.Bytes(), false, nil
			}
			return out.Bytes(), true, nil
		}
	}
	return out.Bytes(), false, nil
}

type proxySide struct {
	Received []string `json:"received"` // base64, per connection to the service
	Answer   string   `json:"answer"`   // base64
	Closed   bool     `json:"closed"`   // the connection closed (rather than went quiet)
}

type proxyRecorded struct {
	Name    string    `json:"name"`
	Request string    `json:"request"` // base64
	Direct  proxySide `json:"direct"`
	Proxied proxySide `json:"proxied"`
	// Same: the service received and answered the same bytes through
	// the proxy as directly (the clock in a Date header aside).
	Same bool `json:"same"`
}

var (
	dateLine = regexp.MustCompile(`(?i)\r\nDate: [^\r]*\r\n`)
	// Boot's error body carries the clock.
	errorClock = regexp.MustCompile(`"timestamp":"[^"]*"`)
)

func normalise(b []byte) []byte {
	b = dateLine.ReplaceAll(b, []byte("\r\nDate: <date>\r\n"))
	return errorClock.ReplaceAll(b, []byte(`"timestamp":"<time>"`))
}

func b64s(list [][]byte) []string {
	out := make([]string, len(list))
	for i, b := range list {
		out[i] = base64.StdEncoding.EncodeToString(b)
	}
	return out
}

// recordProxy runs the cases against the booted recorder and saves them.
func recordProxy(a *args, ap *app, line string) error {
	cases, err := readProxyCases(filepath.Join(a.webDir, "proxy", "cases.txt"))
	if err != nil {
		return err
	}
	t, err := newTee(ap.addr)
	if err != nil {
		return err
	}
	defer t.stop()
	// The proxy under test: web.New with an upstream, served behind web.Listen.
	mapper, err := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		return err
	}
	pt, err := newTee(ap.addr)
	if err != nil {
		return err
	}
	defer pt.stop()
	app, err := web.New(&web.Config{Boot: strings.TrimPrefix(line, "boot-"), JSON: mapper, Upstream: "http://" + pt.addr()})
	if err != nil {
		return err
	}
	pl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: app}
	go srv.Serve(web.Listen(pl))
	defer srv.Close()

	var out []proxyRecorded
	diffs := 0
	for _, c := range cases {
		t.reset()
		pt.reset()
		dAnswer, dClosed, err := converse(t.addr(), c.Raw)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
		pAnswer, pClosed, err := converse(pl.Addr().String(), c.Raw)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
		time.Sleep(50 * time.Millisecond)
		t.mu.Lock()
		dRecv := append([][]byte{}, t.received...)
		t.mu.Unlock()
		pt.mu.Lock()
		pRecv := append([][]byte{}, pt.received...)
		pt.mu.Unlock()
		rec := proxyRecorded{
			Name: c.Name, Request: base64.StdEncoding.EncodeToString(c.Raw),
			Direct:  proxySide{Received: b64s(dRecv), Answer: base64.StdEncoding.EncodeToString(dAnswer), Closed: dClosed},
			Proxied: proxySide{Received: b64s(pRecv), Answer: base64.StdEncoding.EncodeToString(pAnswer), Closed: pClosed},
		}
		rec.Same = len(dRecv) == len(pRecv)
		for i := range dRecv {
			if i < len(pRecv) && !bytes.Equal(dRecv[i], pRecv[i]) {
				rec.Same = false
			}
		}
		rec.Same = rec.Same && bytes.Equal(normalise(dAnswer), normalise(pAnswer))
		if !rec.Same {
			diffs++
		}
		out = append(out, rec)
	}
	dir := filepath.Join(a.webDir, "proxy", "fixtures", line)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file := map[string]any{"recorded": map[string]string{"line": line, "recorder": "rt/web/testdata/recorder, profile echo, driven by rt/web/internal/record -proxy"}, "cases": out}
	if err := fixture.SaveJSON(filepath.Join(dir, "proxy.json"), file); err != nil {
		return err
	}
	fmt.Printf("%s proxy: %d cases, %d answered differently through the proxy than directly\n", line, len(out), diffs)
	return nil
}
