// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package stub runs the outbound HTTP services an application calls. Each
// stub answers from the suite's canned routes and records every request.
package stub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// Call is one request a stub received.
type Call struct {
	Seq       int64
	Stub      string
	Step      int
	At        time.Time
	Method    string
	Path      string
	Query     string
	Headers   http.Header
	Body      []byte
	Status    int
	Unmatched bool
}

// Recorder collects calls across stubs in one global order.
type Recorder struct {
	mu    sync.Mutex
	seq   int64
	calls []Call
	last  time.Time
	// Step reports the step running when a call arrives.
	Step func() int
}

// Calls returns the calls so far, in arrival order.
func (r *Recorder) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}

// Last is when the latest call arrived.
func (r *Recorder) Last() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

// Server is one stub.
type Server struct {
	name   string
	port   int
	rec    *Recorder
	routes []suite.Route

	mu     sync.Mutex
	hits   map[int]int
	ln     net.Listener
	srv    *http.Server
	down   bool
	closed bool
}

// StartArgs configures a stub.
type StartArgs struct {
	Name     string
	Port     int // 0 picks a free port
	Routes   []suite.Route
	Down     bool
	Recorder *Recorder
}

// Start creates a stub. A stub that is down has a port but refuses
// connections.
func Start(a *StartArgs) (*Server, error) {
	s := &Server{name: a.Name, port: a.Port, rec: a.Recorder, routes: a.Routes, hits: map[int]int{}}
	if s.port == 0 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		s.port = ln.Addr().(*net.TCPAddr).Port
		if a.Down {
			ln.Close()
		} else {
			s.serve(ln)
		}
	} else if !a.Down {
		if err := s.listen(); err != nil {
			return nil, err
		}
	}
	s.down = a.Down
	return s, nil
}

// URL is the stub's base URL.
func (s *Server) URL() string { return fmt.Sprintf("http://127.0.0.1:%d", s.port) }

func (s *Server) listen() error {
	var ln net.Listener
	var err error
	// The port was ours a moment ago; retry briefly if the kernel has not
	// let go of it.
	for range 50 {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.port))
		if err == nil {
			s.serve(ln)
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
}

func (s *Server) serve(ln net.Listener) {
	s.ln = ln
	s.srv = &http.Server{Handler: http.HandlerFunc(s.handle), ReadHeaderTimeout: 10 * time.Second}
	srv := s.srv
	go srv.Serve(ln)
}

// SetDown stops or resumes accepting connections.
func (s *Server) SetDown(down bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || down == s.down {
		return nil
	}
	s.down = down
	if down {
		if s.srv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			s.srv.Shutdown(ctx)
			cancel()
			s.srv, s.ln = nil, nil
		}
		return nil
	}
	return s.listen()
}

// Close stops the stub.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.srv != nil {
		s.srv.Close()
	}
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	idx := -1
	for i, rt := range s.routes {
		if rt.Method != "" && !strings.EqualFold(rt.Method, r.Method) {
			continue
		}
		if strings.HasSuffix(rt.Path, "*") {
			if !strings.HasPrefix(r.URL.Path, strings.TrimSuffix(rt.Path, "*")) {
				continue
			}
		} else if rt.Path != r.URL.Path {
			continue
		}
		idx = i
		break
	}
	var answer suite.Route
	if idx >= 0 {
		n := s.hits[idx]
		s.hits[idx] = n + 1
		answer = s.routes[idx]
		if n > 0 && len(answer.Then) > 0 {
			answer = answer.Then[min(n-1, len(answer.Then)-1)]
		}
	}
	s.mu.Unlock()

	status := answer.Status
	if idx < 0 {
		status = http.StatusNotFound
	} else if status == 0 {
		status = http.StatusOK
	}
	rec := s.rec
	rec.mu.Lock()
	rec.seq++
	step := -1
	if rec.Step != nil {
		step = rec.Step()
	}
	rec.calls = append(rec.calls, Call{
		Seq: rec.seq, Stub: s.name, Step: step, At: time.Now(),
		Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
		Headers: r.Header.Clone(), Body: body, Status: status, Unmatched: idx < 0,
	})
	rec.last = time.Now()
	rec.mu.Unlock()

	if answer.Delay > 0 {
		time.Sleep(time.Duration(answer.Delay))
	}
	if idx < 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"error":"no stub route for %s %s"}`, r.Method, r.URL.Path)
		return
	}
	for k, v := range answer.Headers {
		w.Header().Set(k, v)
	}
	var out []byte
	switch {
	case answer.JSON != nil:
		out, _ = json.Marshal(answer.JSON)
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/json")
		}
	case answer.Body != nil:
		out = []byte(*answer.Body)
	}
	w.WriteHeader(status)
	w.Write(out)
}
