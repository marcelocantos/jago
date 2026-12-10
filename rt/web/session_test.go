// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/web"
)

// sessionApp is an App with two routes: /new creates a session, /peek
// reports whether the request's session is still there.
func sessionApp(t *testing.T, boot string, props map[string]string, now func() time.Time) *httptest.Server {
	t.Helper()
	cfg, err := web.ConfigFromProperties(boot, func(k string) (string, bool) { v, ok := props[k]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	cfg.JSON, err = json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Now = now
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	app.Handle(&web.Route{Method: "S.create()", Methods: []string{"GET"}, Paths: []string{"/new"}, Handler: func(c *web.Ctx) {
		req, _ := c.Servlet()
		s := req.GetSession(true)
		c.Text("max=" + itoa(int(s.GetMaxInactiveInterval())))
	}})
	app.Handle(&web.Route{Method: "S.peek()", Methods: []string{"GET"}, Paths: []string{"/peek"}, Handler: func(c *web.Ctx) {
		req, _ := c.Servlet()
		if req.GetSession(false) == nil {
			c.Text("none")
		} else {
			c.Text("have")
		}
	}})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	return srv
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func get(t *testing.T, srv *httptest.Server, path string, cookie string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+path, nil)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 512)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp, sb.String()
}

// TestSessionCookieExpires: Max-Age and Expires follow the clock, in
// the order each Tomcat writes them (the date is not what a recording
// can compare: it is the clock plus Max-Age, which this checks).
func TestSessionCookieExpires(t *testing.T) {
	clock := time.Date(2026, 12, 10, 13, 0, 7, 0, time.UTC)
	for boot, want := range map[string]string{
		"3.5": "JSESSIONID=ID; Max-Age=3600; Expires=Thu, 10 Dec 2026 14:00:07 GMT; Path=/; HttpOnly",
		"4.0": "JSESSIONID=ID; Expires=Thu, 10 Dec 2026 14:00:07 GMT; Max-Age=3600; Path=/; HttpOnly",
	} {
		srv := sessionApp(t, boot, map[string]string{"server.servlet.session.cookie.max-age": "1h"}, func() time.Time { return clock })
		resp, _ := get(t, srv, "/new", "")
		got := resp.Header.Get("Set-Cookie")
		id := strings.TrimPrefix(strings.SplitN(got, ";", 2)[0], "JSESSIONID=")
		if strings.ReplaceAll(got, id, "ID") != want {
			t.Errorf("Boot %s: Set-Cookie %q, want %q", boot, got, want)
		}
	}
}

// TestSessionExpiry: Tomcat's StandardSession.isValid expires a session
// that has been idle for its whole interval; Boot rounds
// server.servlet.session.timeout to whole minutes, at least one. The
// interval itself is recorded (session-timeout, session-timeout-short);
// the expiry is Tomcat's source, not a recording, and is tested here.
func TestSessionExpiry(t *testing.T) {
	clock := time.Date(2026, 12, 10, 13, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	srv := sessionApp(t, "3.5", map[string]string{"server.servlet.session.timeout": "30s"}, now)
	resp, body := get(t, srv, "/new", "")
	if body != "max=60" {
		t.Fatalf("a timeout of 30s is one minute: %q", body)
	}
	cookie := strings.SplitN(resp.Header.Get("Set-Cookie"), ";", 2)[0]
	clock = clock.Add(59 * time.Second)
	if _, body := get(t, srv, "/peek", cookie); body != "have" {
		t.Errorf("59 seconds idle: %q", body)
	}
	// That access renewed it.
	clock = clock.Add(59 * time.Second)
	if _, body := get(t, srv, "/peek", cookie); body != "have" {
		t.Errorf("59 seconds after an access: %q", body)
	}
	clock = clock.Add(60 * time.Second)
	if _, body := get(t, srv, "/peek", cookie); body != "none" {
		t.Errorf("a minute idle: %q", body)
	}
}

// TestSessionRefusals: what is not implemented is refused by name.
func TestSessionRefusals(t *testing.T) {
	for _, c := range []struct{ name, value string }{
		{"server.servlet.session.cookie.same-site", "lax"},
		{"server.servlet.session.tracking-modes", "url"},
		{"server.servlet.session.persistent", "true"},
		{"server.servlet.session.store-dir", "/tmp/x"},
		{"server.servlet.session.timeout", "0"},
		{"server.servlet.session.cookie.max-age", "0"},
		{"server.servlet.session.cookie.secure", "maybe"},
	} {
		_, err := web.ConfigFromProperties("3.5", func(k string) (string, bool) {
			if k == c.name {
				return c.value, true
			}
			return "", false
		})
		if err == nil || !strings.Contains(err.Error(), c.name) {
			t.Errorf("%s=%s should be refused by name: %v", c.name, c.value, err)
		}
	}
}

// TestErrorTimestampFollowsTheBootLine: Boot's error body carries a
// java.util.Date the application's mapper writes, +00:00 under Jackson 2
// and Z under Jackson 3 (recorded on every line); a mapper
// configuration that does not say which Jackson it is, on a Boot 4 line,
// is that line's. A mapper that says Jackson 2 keeps its own form.
func TestErrorTimestampFollowsTheBootLine(t *testing.T) {
	for _, c := range []struct {
		boot    string
		jackson int
		suffix  string
	}{
		{"3.5", 0, "+00:00"}, {"4.0", 0, "Z"}, {"4.1", 0, "Z"}, {"4.2", 0, "Z"},
		{"4.0", 3, "Z"}, {"4.0", 2, "+00:00"}, {"3.5", 2, "+00:00"},
	} {
		cfg, err := web.ConfigFromProperties(c.boot, func(string) (string, bool) { return "", false })
		if err != nil {
			t.Fatal(err)
		}
		jc := json.BootDefaults(jsontest.JDK())
		jc.Jackson = c.jackson
		cfg.JSON, err = json.NewMapper(jc)
		if err != nil {
			t.Fatal(err)
		}
		app, err := web.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(app)
		_, body := get(t, srv, "/missing", "")
		srv.Close()
		i := strings.Index(body, `"timestamp":"`)
		if i < 0 {
			t.Fatalf("Boot %s: no timestamp in %s", c.boot, body)
		}
		ts := body[i+len(`"timestamp":"`):]
		ts = ts[:strings.IndexByte(ts, '"')]
		if !strings.HasSuffix(ts, c.suffix) {
			t.Errorf("Boot %s with Jackson %d: timestamp %s, want the form ...%s", c.boot, c.jackson, ts, c.suffix)
		}
	}
}
