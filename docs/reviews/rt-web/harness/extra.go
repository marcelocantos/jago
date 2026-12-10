package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	stdjson "encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/docs/reviews/rt-web/fixture"
	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/json"
	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/web"
)

func cmdRecheck(argv []string) error {
	fs := flag.NewFlagSet("recheck", flag.ExitOnError)
	lib := fs.String("lib", "", "stock recorder install lib")
	fixtures := fs.String("fixtures", "rt/web/testdata/fixtures", "committed fixtures")
	out := fs.String("out", filepath.Join(reviewRoot(), "results", "recheck.json"), "report")
	per := fs.Int("per", 6, "exchanges sampled from each fixture file")
	line := fs.String("line", "", "boot-3.5 or boot-4.0")
	fs.Parse(argv)
	if *lib == "" {
		return fmt.Errorf("-lib is required")
	}
	dirs, _ := filepath.Glob(filepath.Join(*fixtures, "boot-*", "default"))
	sort.Strings(dirs)
	var reports []any
	var failed []string
	for _, dir := range dirs {
		bootLine := filepath.Base(filepath.Dir(dir))
		if *line != "" && bootLine != *line {
			continue
		}
		rep, err := recheckLine(*lib, dir, bootLine, *per)
		if err != nil {
			failed = append(failed, bootLine+": "+err.Error())
			continue
		}
		reports = append(reports, rep)
		fmt.Printf("recheck %s: %d compared, %d differ\n", bootLine, rep.Compared, len(rep.Differ))
	}
	if err := writeJSON(*out, reports); err != nil {
		return err
	}
	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "\n"))
	}
	return nil
}

type recheckReport struct {
	Line     string     `json:"line"`
	Boot     string     `json:"boot"`
	Compared int        `json:"compared"`
	Differ   []disagree `json:"differ,omitempty"`
	Errors   []string   `json:"errors,omitempty"`
}

func recheckLine(lib, dir, bootLine string, per int) (*recheckReport, error) {
	app, err := startRecorder(lib, "default")
	if err != nil {
		return nil, err
	}
	defer app.stop()
	var info map[string]string
	if err := app.getJSON("/__rec/info", &info); err != nil {
		return nil, err
	}
	rep := &recheckReport{Line: bootLine, Boot: info["boot"]}
	jackson3 := strings.HasPrefix(info["boot"], "4.")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	for _, file := range files {
		if strings.HasPrefix(filepath.Base(file), "witness-") {
			continue
		}
		f, err := fixture.Load(file)
		if err != nil {
			return nil, err
		}
		n := per
		if n > len(f.Exchange) {
			n = len(f.Exchange)
		}
		// Spread the sample across the file so one category is not one corner.
		step := 1
		if n > 0 && len(f.Exchange) > n {
			step = len(f.Exchange) / n
		}
		for i := 0; i < len(f.Exchange) && rep.Compared < 1<<20; i += step {
			if n <= 0 {
				break
			}
			n--
			e := &f.Exchange[i]
			rep.Compared++
			got, err := fixture.Send(app.addr, &e.Request)
			if err != nil {
				rep.Errors = append(rep.Errors, e.Request.ID+": "+err.Error())
				continue
			}
			if d := diffExchange(e, got, jackson3); d != nil {
				rep.Differ = append(rep.Differ, *d)
			}
		}
	}
	return rep, nil
}

func startRecorder(lib, profile string) (*javaApp, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	logDir := os.TempDir()
	logFile, err := os.Create(filepath.Join(logDir, "recheck-"+profile+".log"))
	if err != nil {
		return nil, err
	}
	argv := []string{
		"-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US",
		"-cp", filepath.Join(lib, "*"), "recorder.App",
		"--server.address=127.0.0.1", "--server.port=" + fmt.Sprint(port),
	}
	if profile != "default" {
		argv = append(argv, "--spring.profiles.active="+profile)
	}
	cmd := exec.Command("java", argv...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ap := &javaApp{cmd: cmd, addr: fmt.Sprintf("127.0.0.1:%d", port), base: fmt.Sprintf("127.0.0.1:%d", port), log: logFile}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + ap.base + "/__rec/info")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return ap, nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	ap.stop()
	tail, _ := os.ReadFile(logFile.Name())
	if len(tail) > 2000 {
		tail = tail[len(tail)-2000:]
	}
	return nil, fmt.Errorf("recorder did not start: %s", tail)
}

func cmdRefusals(argv []string) error {
	fs := flag.NewFlagSet("refusals", flag.ExitOnError)
	out := fs.String("out", filepath.Join(reviewRoot(), "results", "refusals.json"), "")
	fs.Parse(argv)
	type row struct {
		Name    string `json:"name"`
		Boot    string `json:"boot"`
		Keys    string `json:"keys"`
		Outcome string `json:"outcome"`
		Detail  string `json:"detail"`
	}
	base := web.DefaultErrorProperties()
	props := []struct {
		name, boot string
		kv         map[string]string
		// honoured is true when a changed field is the documented behaviour.
		want func(*web.Config) string
	}{
		{"include-message", "3.5", map[string]string{"server.error.include-message": "always"}, func(c *web.Config) string {
			if c.Error.IncludeMessage == "always" {
				return "honoured"
			}
			return "ignored"
		}},
		{"include-stacktrace", "3.5", map[string]string{"server.error.include-stacktrace": "always"}, nil},
		{"pathmatch", "3.5", map[string]string{"spring.mvc.pathmatch.matching-strategy": "ant_path_matcher"}, nil},
		{"servlet-path", "3.5", map[string]string{"spring.mvc.servlet.path": "/api"}, nil},
		{"favor-parameter", "3.5", map[string]string{"spring.mvc.contentnegotiation.favor-parameter": "true"}, nil},
		{"no-handler", "3.5", map[string]string{"spring.mvc.throw-exception-if-no-handler-found": "true"}, nil},
		{"forward", "3.5", map[string]string{"server.forward-headers-strategy": "native"}, func(c *web.Config) string {
			if c.ForwardHeaders {
				return "honoured"
			}
			return "ignored"
		}},
		{"compression", "3.5", map[string]string{"server.compression.enabled": "true", "server.compression.mime-types": "text/plain,application/json", "server.compression.min-response-size": "32"}, nil},
		{"encoding", "3.5", map[string]string{"server.servlet.encoding.charset": "ISO-8859-1", "server.servlet.encoding.force": "true"}, nil},
		{"tomcat-max", "3.5", map[string]string{"server.tomcat.max-http-form-post-size": "1MB", "server.tomcat.max-swallow-size": "2MB"}, nil},
		{"mvc-format", "3.5", map[string]string{"spring.mvc.format.date": "iso", "spring.mvc.format.date-time": "iso"}, nil},
		{"jackson-dates", "3.5", map[string]string{"spring.jackson.serialization.write-dates-as-timestamps": "true"}, nil},
		{"jackson-inclusion", "3.5", map[string]string{"spring.jackson.default-property-inclusion": "non_null"}, nil},
		{"jackson-zone", "3.5", map[string]string{"spring.jackson.serialization.write-dates-with-zone-id": "true"}, nil},
		{"hidden-method", "3.5", map[string]string{"spring.mvc.hiddenmethod.filter.enabled": "true"}, nil},
		{"async-timeout", "3.5", map[string]string{"spring.mvc.async.request-timeout": "1000"}, nil},
		{"log-resolved", "3.5", map[string]string{"spring.mvc.log-resolved-exception": "true"}, nil},
		{"locale", "3.5", map[string]string{"spring.web.locale": "fr"}, nil},
		{"boot4-ignores-server-error", "4.0", map[string]string{"server.error.include-message": "always"}, func(c *web.Config) string {
			if c.Error.IncludeMessage == base.IncludeMessage {
				return "ignored-as-documented"
			}
			return "applied"
		}},
		{"boot4-spring-web-error", "4.0", map[string]string{"spring.web.error.include-message": "always"}, func(c *web.Config) string {
			if c.Error.IncludeMessage == "always" {
				return "honoured"
			}
			return "ignored"
		}},
		{"boot3-ignores-spring-web-error", "3.5", map[string]string{"spring.web.error.include-message": "always"}, func(c *web.Config) string {
			if c.Error.IncludeMessage == base.IncludeMessage {
				return "ignored-as-documented"
			}
			return "applied"
		}},
		{"context-path", "3.5", map[string]string{"server.servlet.context-path": "/rvapp"}, func(c *web.Config) string {
			if c.ContextPath == "/rvapp" {
				return "honoured"
			}
			return "ignored"
		}},
		{"problemdetails", "3.5", map[string]string{"spring.mvc.problemdetails.enabled": "true"}, func(c *web.Config) string {
			if c.ProblemDetails {
				return "honoured"
			}
			return "ignored"
		}},
	}
	var rows []row
	for _, p := range props {
		keys := make([]string, 0, len(p.kv))
		for k := range p.kv {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		get := func(k string) (string, bool) {
			v, ok := p.kv[k]
			return v, ok
		}
		cfg, err := web.ConfigFromProperties(p.boot, get)
		r := row{Name: p.name, Boot: p.boot, Keys: strings.Join(keys, ", ")}
		switch {
		case err != nil && (strings.Contains(err.Error(), "not implemented") || strings.Contains(err.Error(), keys[0])):
			r.Outcome, r.Detail = "refused-by-name", err.Error()
		case err != nil:
			r.Outcome, r.Detail = "error", err.Error()
		case p.want != nil:
			r.Outcome = p.want(cfg)
			r.Detail = fmt.Sprintf("includeMessage=%s problem=%v context=%q forward=%v", cfg.Error.IncludeMessage, cfg.ProblemDetails, cfg.ContextPath, cfg.ForwardHeaders)
		default:
			same := cfg.Error == base && !cfg.ProblemDetails && cfg.ContextPath == "" && !cfg.ForwardHeaders
			if same {
				r.Outcome = "silent-accept"
			} else {
				r.Outcome = "changed-config"
			}
			r.Detail = fmt.Sprintf("includeMessage=%s problem=%v context=%q forward=%v", cfg.Error.IncludeMessage, cfg.ProblemDetails, cfg.ContextPath, cfg.ForwardHeaders)
		}
		rows = append(rows, r)
		fmt.Printf("refusal %s: %s (%s)\n", r.Name, r.Outcome, r.Detail)
	}
	return writeJSON(*out, rows)
}

func cmdProxy(argv []string) error {
	fs := flag.NewFlagSet("proxy", flag.ExitOnError)
	out := fs.String("out", filepath.Join(reviewRoot(), "results", "proxy.json"), "")
	fs.Parse(argv)
	echo, err := newEcho()
	if err != nil {
		return err
	}
	defer echo.close()
	mapper, err := json.NewMapper(json.BootDefaults(jt.JDK()))
	if err != nil {
		return err
	}
	app, err := web.New(&web.Config{Boot: "3.5", JSON: mapper, Upstream: "http://" + echo.addr})
	if err != nil {
		return err
	}
	app.Handle(&web.Route{Method: "String Review.converted()", Methods: []string{"GET"}, Paths: []string{"/converted"},
		Handler: func(c *web.Ctx) { c.Text("go") }})
	server := httptest.NewServer(app)
	defer server.Close()
	addr := strings.TrimPrefix(server.URL, "http://")

	type one struct {
		Name    string `json:"name"`
		Note    string `json:"note"`
		Match   bool   `json:"match"`
		Detail  string `json:"detail"`
		Request string `json:"request,omitempty"`
		Seen    string `json:"upstreamSaw,omitempty"`
	}
	var rows []one
	add := func(name, note string, match bool, detail, req, seen string) {
		rows = append(rows, one{name, note, match, detail, clip([]byte(req), 800), clip([]byte(seen), 800)})
		fmt.Printf("proxy %s: match=%v %s\n", name, match, detail)
	}

	// Converted route must not reach the upstream.
	echo.reset()
	resp, err := fixture.Send(addr, &fixture.Request{Method: "GET", Path: "/converted"})
	if err != nil {
		return err
	}
	seen0 := echo.snapshot()
	add("converted-stays", "a converted handler is not proxied", len(seen0) == 0 && resp.Status == 200 && string(resp.Body) == "go",
		fmt.Sprintf("status %d body %q upstreamRequests %d", resp.Status, resp.Body, len(seen0)), "", "")

	send := func(name string, raw string) {
		echo.reset()
		got, err := rawExchange(addr, raw)
		if err != nil {
			add(name, "raw exchange failed", false, err.Error(), raw, "")
			return
		}
		snap := echo.snapshot()
		if len(snap) == 0 {
			add(name, "upstream saw nothing", false, "status "+fmt.Sprint(got.status)+" body "+clip(got.body, 200), raw, "")
			return
		}
		seen := snap[0]
		// Compare the request line and the headers the client sent, ignoring
		// hop-by-hop only in the report text, not in the match.
		add(name, "upstream request against what the client wrote", requestAgrees(raw, seen),
			fmt.Sprintf("status %d missing %q", got.status, missingLines(raw, seen)), raw, seen)
	}
	send("get-query-repeated", "GET /miss?a=1&b=2&a=3 HTTP/1.1\r\nHost: recorder.test\r\nX-Custom: z\r\nX-Multi: a\r\nX-Multi: b\r\n\r\n")
	send("encoded-path", "GET /a%2Fb/c?x=%20 HTTP/1.1\r\nHost: recorder.test\r\n\r\n")
	send("post-body", "POST /miss HTTP/1.1\r\nHost: recorder.test\r\nContent-Type: text/plain\r\nContent-Length: 5\r\n\r\nhello")
	send("hop-by-hop", "POST /miss HTTP/1.1\r\nHost: recorder.test\r\nConnection: close\r\nKeep-Alive: timeout=5\r\nTE: trailers\r\nTrailer: X-Trail\r\nUpgrade: websocket\r\nProxy-Authorization: Basic eHl6\r\nX-Custom: keep\r\nContent-Length: 2\r\n\r\nok")
	send("chunked", "POST /miss HTTP/1.1\r\nHost: recorder.test\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n\r\n")
	send("expect-100", "POST /miss HTTP/1.1\r\nHost: recorder.test\r\nExpect: 100-continue\r\nContent-Length: 4\r\n\r\n")
	// The body of a 100-continue request is written only after 100. Send it
	// on the same connection after a short wait by a dedicated exchange.
	add100(addr, echo, add)
	send("upgrade", "GET /miss HTTP/1.1\r\nHost: recorder.test\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n")

	// Upstream response comes back: status, repeated headers, body.
	echo.reply = "HTTP/1.1 299 Odd\r\nX-From: java\r\nSet-Cookie: a=1\r\nSet-Cookie: b=2\r\nContent-Length: 4\r\n\r\njava"
	echo.reset()
	got, err := rawExchange(addr, "GET /miss HTTP/1.1\r\nHost: recorder.test\r\n\r\n")
	if err != nil {
		add("response-passthrough", "upstream response", false, err.Error(), "", "")
	} else {
		ok := got.status == 299 && bytes.Contains(got.head, []byte("X-From: java")) &&
			bytes.Contains(got.head, []byte("Set-Cookie: a=1")) && bytes.Contains(got.head, []byte("Set-Cookie: b=2")) &&
			bytes.Equal(got.body, []byte("java"))
		add("response-passthrough", "status, repeated Set-Cookie and body", ok, fmt.Sprintf("status %d head %q body %q", got.status, clip(got.head, 400), got.body), "", "")
	}
	return writeJSON(*out, rows)
}

func add100(addr string, echo *echoServer, add func(name, note string, match bool, detail, req, seen string)) {
	echo.reset()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		add("expect-100-body", "dial", false, err.Error(), "", "")
		return
	}
	defer conn.Close()
	head := "POST /miss HTTP/1.1\r\nHost: recorder.test\r\nExpect: 100-continue\r\nContent-Length: 4\r\n\r\n"
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.WriteString(conn, head); err != nil {
		add("expect-100-body", "write", false, err.Error(), head, "")
		return
	}
	buf := make([]byte, 256)
	n, err := conn.Read(buf)
	interim := ""
	if err == nil {
		interim = string(buf[:n])
	}
	_, _ = io.WriteString(conn, "body")
	rest := make([]byte, 1024)
	n2, _ := conn.Read(rest)
	seen := ""
	if snap := echo.snapshot(); len(snap) > 0 {
		seen = snap[0]
	}
	match := strings.Contains(seen, "body") && strings.Contains(strings.ToLower(seen), "expect")
	add("expect-100-body", "body follows 100-continue; interim="+clip([]byte(interim), 120)+" rest="+clip(rest[:n2], 120),
		match, fmt.Sprintf("interim %q", interim), head+"body", seen)
}

type rawResp struct {
	status int
	head   []byte
	body   []byte
}

func rawExchange(addr, raw string) (*rawResp, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, raw); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(conn)
	if err != nil && !errors.Is(err, io.EOF) && len(data) == 0 {
		return nil, err
	}
	return parseRaw(data)
}

func parseRaw(data []byte) (*rawResp, error) {
	i := bytes.Index(data, []byte("\r\n\r\n"))
	if i < 0 {
		return nil, fmt.Errorf("no header end in %q", clip(data, 200))
	}
	head := data[:i]
	body := data[i+4:]
	line, _, _ := bytes.Cut(head, []byte("\r\n"))
	fields := bytes.Fields(line)
	status := 0
	if len(fields) >= 2 {
		fmt.Sscanf(string(fields[1]), "%d", &status)
	}
	return &rawResp{status: status, head: head, body: body}, nil
}

// requestAgrees reports whether the upstream saw the client's request
// line and every header line. Go's ReverseProxy may rewrite the line
// or drop hop-by-hop headers; those differences fail the match.
func requestAgrees(sent, seen string) bool {
	sent = strings.ReplaceAll(sent, "\r\n", "\n")
	seen = strings.ReplaceAll(seen, "\r\n", "\n")
	sHead, sBody, _ := strings.Cut(sent, "\n\n")
	zHead, zBody, _ := strings.Cut(seen, "\n\n")
	sLines := strings.Split(sHead, "\n")
	zLines := strings.Split(zHead, "\n")
	if len(sLines) == 0 || sLines[0] != zLines[0] {
		return false
	}
	for _, line := range sLines[1:] {
		if line == "" {
			continue
		}
		if !containsLine(zLines, line) {
			return false
		}
	}
	// A 100-continue request has no body in the first write.
	if strings.Contains(strings.ToLower(sHead), "expect: 100-continue") {
		return true
	}
	return sBody == zBody || strings.HasPrefix(zBody, sBody)
}

func missingLines(sent, seen string) []string {
	sent = strings.ReplaceAll(sent, "\r\n", "\n")
	seen = strings.ReplaceAll(seen, "\r\n", "\n")
	sHead, _, _ := strings.Cut(sent, "\n\n")
	zHead, _, _ := strings.Cut(seen, "\n\n")
	zLines := strings.Split(zHead, "\n")
	var miss []string
	for _, line := range strings.Split(sHead, "\n") {
		if line != "" && !containsLine(zLines, line) {
			miss = append(miss, line)
		}
	}
	return miss
}

func containsLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}

type echoServer struct {
	ln    net.Listener
	addr  string
	reply string
	mu    sync.Mutex
	raw   []string
}

func newEcho() (*echoServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	e := &echoServer{ln: ln, addr: ln.Addr().String(), reply: "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok"}
	go e.serve()
	return e, nil
}

func (e *echoServer) serve() {
	for {
		c, err := e.ln.Accept()
		if err != nil {
			return
		}
		go e.one(c)
	}
}

func (e *echoServer) one(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	br := bufio.NewReader(c)
	var buf bytes.Buffer
	for {
		line, err := br.ReadString('\n')
		buf.WriteString(line)
		if err != nil || line == "\r\n" || line == "\n" {
			break
		}
	}
	head := buf.String()
	// Read a declared body so the comparison includes it.
	if n := contentLength(head); n > 0 && n < 1<<20 {
		body := make([]byte, n)
		_, _ = io.ReadFull(br, body)
		buf.Write(body)
	} else if strings.Contains(strings.ToLower(head), "transfer-encoding: chunked") {
		for {
			line, err := br.ReadString('\n')
			buf.WriteString(line)
			if err != nil {
				break
			}
			size := strings.TrimSpace(strings.TrimSuffix(line, "\r\n"))
			if i := strings.IndexByte(size, ';'); i >= 0 {
				size = size[:i]
			}
			var sz int
			fmt.Sscanf(size, "%x", &sz)
			if sz == 0 {
				// trailers until blank line
				for {
					t, err := br.ReadString('\n')
					buf.WriteString(t)
					if err != nil || t == "\r\n" || t == "\n" {
						break
					}
				}
				break
			}
			chunk := make([]byte, sz+2)
			_, _ = io.ReadFull(br, chunk)
			buf.Write(chunk)
		}
	}
	reply := e.reply
	if strings.Contains(strings.ToLower(head), "expect: 100-continue") {
		_, _ = io.WriteString(c, "HTTP/1.1 100 Continue\r\n\r\n")
		rest, _ := io.ReadAll(br)
		buf.Write(rest)
	}
	e.mu.Lock()
	e.raw = append(e.raw, buf.String())
	e.mu.Unlock()
	_, _ = io.WriteString(c, reply)
}

func contentLength(head string) int {
	for _, line := range strings.Split(head, "\n") {
		if v, ok := strings.CutPrefix(strings.ToLower(strings.TrimRight(line, "\r")), "content-length:"); ok {
			var n int
			fmt.Sscanf(strings.TrimSpace(v), "%d", &n)
			return n
		}
	}
	return 0
}

func (e *echoServer) reset() {
	e.mu.Lock()
	e.raw = nil
	e.mu.Unlock()
}

func (e *echoServer) snapshot() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.raw...)
}

func (e *echoServer) close() { e.ln.Close() }

func cmdTomcat(argv []string) error {
	fs := flag.NewFlagSet("tomcat", flag.ExitOnError)
	lib := fs.String("lib", "", "a Boot application's lib (review or stock recorder)")
	mainClass := fs.String("main", "recorder.App", "main class")
	out := fs.String("out", filepath.Join(reviewRoot(), "results", "tomcat.json"), "")
	fs.Parse(argv)
	if *lib == "" {
		return fmt.Errorf("-lib is required")
	}
	app, err := startClass(*lib, *mainClass)
	if err != nil {
		return err
	}
	defer app.stop()
	mapper, err := json.NewMapper(json.BootDefaults(jt.JDK()))
	if err != nil {
		return err
	}
	goApp, err := web.New(&web.Config{Boot: "3.5", JSON: mapper})
	if err != nil {
		return err
	}
	gs := httptest.NewServer(goApp)
	defer gs.Close()
	gaddr := strings.TrimPrefix(gs.URL, "http://")

	raws := []struct{ name, raw string }{
		{"bad-percent", "GET /% HTTP/1.1\r\nHost: recorder.test\r\n\r\n"},
		{"bad-percent-path", "GET /a%2 HTTP/1.1\r\nHost: recorder.test\r\n\r\n"},
		{"encoded-slash", "GET /a%2Fb HTTP/1.1\r\nHost: recorder.test\r\n\r\n"},
		{"backslash", "GET /a\\b HTTP/1.1\r\nHost: recorder.test\r\n\r\n"},
		{"nul", "GET /a%00b HTTP/1.1\r\nHost: recorder.test\r\n\r\n"},
		{"fragment", "GET /a#b HTTP/1.1\r\nHost: recorder.test\r\n\r\n"},
		{"trace", "TRACE / HTTP/1.1\r\nHost: recorder.test\r\n\r\n"},
		{"no-version", "GET /\r\nHost: recorder.test\r\n\r\n"},
		{"huge-header", "GET / HTTP/1.1\r\nHost: recorder.test\r\nX-Big: " + strings.Repeat("a", 9000) + "\r\n\r\n"},
	}
	type row struct {
		Name         string `json:"name"`
		SpringStatus int    `json:"springStatus"`
		GoStatus     int    `json:"goStatus"`
		SpringBody   string `json:"springBody"`
		GoBody       string `json:"goBody"`
		SpringErr    string `json:"springErr,omitempty"`
		GoErr        string `json:"goErr,omitempty"`
		SameStatus   bool   `json:"sameStatus"`
	}
	var rows []row
	for _, r := range raws {
		s, serr := rawExchange(app.addr, r.raw)
		g, gerr := rawExchange(gaddr, r.raw)
		row := row{Name: r.name}
		if serr != nil {
			row.SpringErr = serr.Error()
		} else {
			row.SpringStatus = s.status
			row.SpringBody = clip(s.body, 300)
		}
		if gerr != nil {
			row.GoErr = gerr.Error()
		} else {
			row.GoStatus = g.status
			row.GoBody = clip(g.body, 300)
		}
		row.SameStatus = serr == nil && gerr == nil && s.status == g.status
		rows = append(rows, row)
		fmt.Printf("tomcat %s: spring %d go %d\n", r.name, row.SpringStatus, row.GoStatus)
	}
	return writeJSON(*out, rows)
}

func startClass(lib, class string) (*javaApp, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	logFile, err := os.Create(filepath.Join(os.TempDir(), "tomcat-"+class+".log"))
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("java",
		"-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US",
		"-cp", filepath.Join(lib, "*"), class,
		"--server.address=127.0.0.1", "--server.port="+fmt.Sprint(port))
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ap := &javaApp{cmd: cmd, addr: fmt.Sprintf("127.0.0.1:%d", port), base: fmt.Sprintf("127.0.0.1:%d", port), log: logFile}
	deadline := time.Now().Add(90 * time.Second)
	path := "/__rec/info"
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + ap.base + path)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return ap, nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	ap.stop()
	return nil, fmt.Errorf("%s did not start; see %s", class, logFile.Name())
}

func cmdJSON(argv []string) error {
	fs := flag.NewFlagSet("json", flag.ExitOnError)
	root := fs.String("root", reviewRoot(), "")
	out := fs.String("out", "", "")
	fs.Parse(argv)
	dest := *out
	if dest == "" {
		dest = filepath.Join(*root, "results", "json.json")
	}
	dirs, _ := filepath.Glob(filepath.Join(*root, "jsonfix", "boot-*", "*"))
	sort.Strings(dirs)
	var all []any
	for _, dir := range dirs {
		rep, err := jsonDir(dir)
		if err != nil {
			all = append(all, map[string]string{"dir": dir, "error": err.Error()})
			continue
		}
		all = append(all, rep)
		fmt.Printf("json %s: %d cases, %d differ, %d refused\n", rep.Profile, rep.Total, len(rep.Differ), rep.Refused)
	}
	return writeJSON(dest, all)
}

type jsonDiff struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Input  string `json:"input"`
	Kind   string `json:"kind"`
	Spring string `json:"spring"`
	Go     string `json:"go"`
}

type jsonReport struct {
	Profile string     `json:"profile"`
	Total   int        `json:"total"`
	Refused int        `json:"refused"`
	Build   string     `json:"build,omitempty"`
	Differ  []jsonDiff `json:"differ,omitempty"`
	Wording []string   `json:"jackson3Wording,omitempty"`
}

func jsonDir(dir string) (*jsonReport, error) {
	rep := &jsonReport{Profile: filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)}
	dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
	if err != nil {
		return nil, err
	}
	built, err := witness.Build(dump, jt.JDK(), accessors())
	if err != nil {
		rep.Build = err.Error()
		if strings.Contains(err.Error(), "not implemented") {
			rep.Refused++
		}
		return rep, nil
	}
	mapper, err := json.NewMapper(built.Config)
	if err != nil {
		rep.Build = err.Error()
		return rep, nil
	}
	jackson3 := built.Config.Jackson == 3
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, file := range files {
		if filepath.Base(file) == "witness-json.json" {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var f struct {
			Cases []struct {
				ID         string             `json:"id"`
				Type       string             `json:"type"`
				JSON       *string            `json:"json"`
				JSONBase64 *string            `json:"jsonBase64"`
				Read       stdjson.RawMessage `json:"read"`
				Write      stdjson.RawMessage `json:"write"`
			} `json:"cases"`
		}
		if err := stdjson.Unmarshal(data, &f); err != nil {
			return nil, err
		}
		for i := range f.Cases {
			c := &f.Cases[i]
			rep.Total++
			in := []byte{}
			if c.JSON != nil {
				in = []byte(*c.JSON)
			} else if c.JSONBase64 != nil {
				in, _ = base64.StdEncoding.DecodeString(*c.JSONBase64)
			}
			d, refused, wording := compareJSONCase(mapper, built, c.ID, c.Type, in, c.Read, c.Write, jackson3)
			if refused {
				rep.Refused++
			}
			if wording {
				rep.Wording = append(rep.Wording, c.ID)
			}
			if d != nil {
				rep.Differ = append(rep.Differ, *d)
			}
		}
	}
	return rep, nil
}

func compareJSONCase(mapper *json.Mapper, built *witness.Built, id, typ string, in, readRaw, writeRaw []byte, jackson3 bool) (d *jsonDiff, refused, wording bool) {
	t := built.Types[typ]
	if t == nil {
		return &jsonDiff{ID: id, Type: typ, Input: clip(in, 200), Kind: "missing-type", Spring: "", Go: "type not in witness"}, false, false
	}
	var read struct {
		OK           bool    `json:"ok"`
		Exception    string  `json:"exception"`
		Message      string  `json:"message"`
		Cause        *string `json:"cause"`
		CauseMessage *string `json:"causeMessage"`
	}
	_ = stdjson.Unmarshal(readRaw, &read)
	v, err := mapper.Read(t, in)
	var unsupported *witness.Unsupported
	if errors.As(err, &unsupported) {
		return nil, true, false
	}
	if errors.Is(err, json.ErrEncoding) {
		return nil, true, false
	}
	var jerr *json.Error
	fail := func(kind, spring, goText string) *jsonDiff {
		return &jsonDiff{ID: id, Type: typ, Input: clip(in, 200), Kind: kind, Spring: clip([]byte(spring), 500), Go: clip([]byte(goText), 500)}
	}
	switch {
	case err != nil && !errors.As(err, &jerr):
		return fail("unexpected", string(readRaw), err.Error()), false, false
	case err != nil && read.OK:
		return fail("spring-reads", "ok", jerr.Class+": "+jerr.Error()), false, false
	case err == nil && !read.OK:
		return fail("spring-rejects", deref(read.CauseMessage), "read ok"), false, false
	case err != nil:
		wantSpring := "org.springframework.http.converter.HttpMessageNotReadableException"
		if jerr.Definition() {
			wantSpring = "org.springframework.http.converter.HttpMessageConversionException"
		}
		classOK := read.Cause == nil || jackson2Exception(*read.Cause) == jerr.Class
		msgOK := jerr.Definition() || "JSON parse error: "+jerr.Original == read.Message
		causeOK := read.CauseMessage == nil || jerr.Error() == *read.CauseMessage
		springOK := read.Exception == wantSpring
		if classOK && msgOK && causeOK && springOK {
			return nil, false, false
		}
		if jackson3 && classOK && springOK {
			return nil, false, true
		}
		return fail("error-text", fmt.Sprintf("ex=%s cause=%s msg=%s causeMsg=%s", read.Exception, deref(read.Cause), read.Message, deref(read.CauseMessage)),
			fmt.Sprintf("class=%s spring=%s original=%s msg=%s", jerr.Class, wantSpring, jerr.Original, jerr.Error())), false, false
	}
	if len(writeRaw) == 0 || string(writeRaw) == "null" {
		return nil, false, false
	}
	var write struct {
		OK      bool   `json:"ok"`
		Text    string `json:"text"`
		Message string `json:"message"`
	}
	_ = stdjson.Unmarshal(writeRaw, &write)
	if !write.OK {
		if v == nil {
			return nil, false, false
		}
		if _, werr := mapper.Write(t, v); werr == nil {
			return fail("write-should-fail", write.Message, "wrote"), false, false
		}
		return nil, false, false
	}
	out, werr := mapper.Write(t, v)
	if werr != nil {
		if errors.As(werr, &unsupported) {
			return nil, true, false
		}
		return fail("write", write.Text, werr.Error()), false, false
	}
	if string(out) != write.Text {
		return fail("write-text", write.Text, string(out)), false, false
	}
	return nil, false, false
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func jackson2Exception(class string) string {
	switch class {
	case "tools.jackson.core.exc.StreamReadException":
		return json.ClassParse
	case "tools.jackson.core.exc.UnexpectedEndOfInputException":
		return json.ClassEOF
	case "tools.jackson.databind.DatabindException":
		return json.ClassMapping
	}
	if rest, ok := strings.CutPrefix(class, "tools.jackson."); ok {
		return "com.fasterxml.jackson." + rest
	}
	return class
}

func cmdCycle(argv []string) error {
	fs := flag.NewFlagSet("cycle", flag.ExitOnError)
	dir := fs.String("dir", "", "fixture profile directory with witness dumps")
	boot := fs.String("boot", "3.5", "")
	fs.Parse(argv)
	if *dir == "" {
		return fmt.Errorf("-dir is required")
	}
	app, err := buildProfile(*dir, *boot)
	if err != nil {
		fmt.Println("build:", err)
		return err
	}
	server := httptest.NewServer(app.app)
	defer server.Close()
	addr := strings.TrimPrefix(server.URL, "http://")
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + addr + "/rv/json/cycle")
	if err != nil {
		fmt.Println("cycle request:", err)
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
	fmt.Printf("cycle status %d body %s\n", resp.StatusCode, clip(body, 300))
	return nil
}

func cmdProbe(argv []string) error {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	out := fs.String("out", filepath.Join(reviewRoot(), "results", "probe.json"), "")
	fs.Parse(argv)
	if _, err := jdk.Home(); err != nil {
		return err
	}
	pm, err := packs.LoadModel()
	if err != nil {
		return err
	}
	// Members of the web packs whose simple name never appears in the
	// maker's probe sources. A hit is not proof the probe calls it
	// (the name can occur as a substring); a miss is a member the
	// probe source does not mention.
	probeSrc := map[string]bool{}
	files, _ := filepath.Glob("rt/web/testdata/modelprobe/probe/*.java")
	var src bytes.Buffer
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		src.Write(b)
	}
	text := src.String()
	type miss struct {
		Class, Member string
	}
	var missing []miss
	packsWant := map[string]bool{"spring-web": true, "jackson": true, "validation": true}
	for name, mt := range pm.Types {
		if !packsWant[pm.Pack[name]] {
			continue
		}
		for key := range mt.Members {
			key = strings.TrimPrefix(key, "lambda:")
			simple, _, _ := strings.Cut(key, "(")
			simple = simple[strings.LastIndex(simple, ".")+1:]
			simple = simple[strings.LastIndex(simple, "/")+1:]
			if simple == "" || strings.Contains(text, simple) {
				probeSrc[name+"."+simple] = true
				continue
			}
			missing = append(missing, miss{name, key})
		}
	}
	sort.Slice(missing, func(i, j int) bool {
		if missing[i].Class == missing[j].Class {
			return missing[i].Member < missing[j].Member
		}
		return missing[i].Class < missing[j].Class
	})

	lines := []struct {
		name string
		arts [][3]string
	}{
		{"spring-6.2", [][3]string{
			{"org.springframework", "spring-web", "6.2.19"}, {"org.springframework", "spring-webmvc", "6.2.19"},
			{"org.springframework", "spring-core", "6.2.19"}, {"org.springframework", "spring-beans", "6.2.19"},
			{"org.springframework", "spring-context", "6.2.19"}, {"org.springframework", "spring-jcl", "6.2.19"},
			{"jakarta.validation", "jakarta.validation-api", "3.0.2"}, {"org.apache.tomcat.embed", "tomcat-embed-core", "10.1.55"},
			{"com.fasterxml.jackson.core", "jackson-annotations", "2.21"}, {"com.fasterxml.jackson.core", "jackson-databind", "2.21.4"},
			{"com.fasterxml.jackson.core", "jackson-core", "2.21.4"},
		}},
		{"spring-7.0", [][3]string{
			{"org.springframework", "spring-web", "7.0.3"}, {"org.springframework", "spring-webmvc", "7.0.3"},
			{"org.springframework", "spring-core", "7.0.3"}, {"org.springframework", "spring-beans", "7.0.3"},
			{"org.springframework", "spring-context", "7.0.3"}, {"commons-logging", "commons-logging", "1.3.5"},
			{"org.jspecify", "jspecify", "1.0.0"},
			{"jakarta.validation", "jakarta.validation-api", "3.1.1"}, {"org.apache.tomcat.embed", "tomcat-embed-core", "11.0.15"},
			{"com.fasterxml.jackson.core", "jackson-annotations", "2.20"}, {"tools.jackson.core", "jackson-databind", "3.0.4"},
			{"tools.jackson.core", "jackson-core", "3.0.4"},
		}},
	}
	home, _ := os.UserHomeDir()
	type lineResult struct {
		Line        string   `json:"line"`
		Diagnostics []string `json:"diagnostics,omitempty"`
		Build       []string `json:"build,omitempty"`
		Error       string   `json:"error,omitempty"`
	}
	var results []lineResult
	for _, l := range lines {
		lr := lineResult{Line: l.name}
		var cp []string
		for _, a := range l.arts {
			pattern := filepath.Join(home, ".gradle/caches/modules-2/files-2.1", a[0], a[1], a[2]+"*", "*", a[1]+"-"+a[2]+"*.jar")
			found, _ := filepath.Glob(pattern)
			var jars []string
			for _, f := range found {
				if !strings.Contains(f, "-sources") && !strings.Contains(f, "-javadoc") {
					jars = append(jars, f)
				}
			}
			if len(jars) == 0 {
				lr.Error = "missing " + a[1] + ":" + a[2]
				break
			}
			sort.Strings(jars)
			cp = append(cp, jars[0])
		}
		if lr.Error != "" {
			results = append(results, lr)
			continue
		}
		work, err := os.MkdirTemp("", "jago-review-probe-")
		if err != nil {
			return err
		}
		srcDir := filepath.Join(work, "src", "reviewprobe")
		if err := os.MkdirAll(srcDir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(srcDir, "Extra.java"), []byte(extraProbeJava), 0o644); err != nil {
			return err
		}
		sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{filepath.Join(work, "src")}, Classpath: cp, OutDir: filepath.Join(work, "trees"), WorkDir: filepath.Join(work, "javac"), Release: "17"})
		if err != nil {
			lr.Error = err.Error()
			results = append(results, lr)
			continue
		}
		if len(sum.Unresolved) > 0 {
			lr.Error = fmt.Sprintf("%d unresolved", len(sum.Unresolved))
		}
		units, err := frontend.Load(filepath.Join(work, "trees"))
		if err != nil {
			lr.Error = err.Error()
			results = append(results, lr)
			continue
		}
		appj, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
		if err != nil {
			lr.Error = err.Error()
			results = append(results, lr)
			continue
		}
		m := model.Build(appj, units)
		args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Classes: []string{"reviewprobe/Extra"}}
		res, err := translate.Translate(args)
		if err != nil {
			lr.Error = err.Error()
			results = append(results, lr)
			continue
		}
		for _, d := range res.Diagnostics {
			lr.Diagnostics = append(lr.Diagnostics, d.String())
		}
		if len(res.Diagnostics) == 0 {
			wd, _ := os.Getwd()
			diags, err := translate.CheckBuild(args, res, wd, work)
			if err != nil {
				lr.Error = err.Error()
			}
			for _, d := range diags {
				lr.Build = append(lr.Build, d.String())
			}
		}
		results = append(results, lr)
		fmt.Printf("probe %s: diagnostics %d build %d err %s\n", l.name, len(lr.Diagnostics), len(lr.Build), lr.Error)
		os.RemoveAll(work)
	}
	return writeJSON(*out, map[string]any{"unmentionedMembers": missing, "translate": results})
}

const extraProbeJava = `package reviewprobe;

import jakarta.servlet.http.Cookie;
import jakarta.servlet.http.HttpServletRequest;
import java.net.URI;
import java.util.List;
import java.util.Map;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.util.UriComponentsBuilder;

/** A dozen framework members, chosen because the maker's probe source
 *  does not call them. The translator must accept each or name it. */
public class Extra {
    static ResponseEntity<String> entity(URI uri) {
        return ResponseEntity.status(HttpStatus.CREATED)
                .contentType(MediaType.APPLICATION_JSON)
                .cacheControl(CacheControl.noStore())
                .location(uri)
                .build();
    }

    static HttpHeaders headers(MediaType mt) {
        HttpHeaders h = new HttpHeaders();
        h.setContentType(mt);
        h.setBearerAuth("token");
        h.setBasicAuth("user", "pw");
        MediaType got = h.getContentType();
        h.setContentLength(3);
        return h;
    }

    static boolean media() {
        MediaType a = MediaType.parseMediaType("text/plain;charset=UTF-8");
        return a.includes(MediaType.TEXT_PLAIN) && a.isCompatibleWith(MediaType.ALL);
    }

    static URI uri() {
        return UriComponentsBuilder.fromUriString("http://recorder.test/a")
                .queryParam("q", "1")
                .build(true)
                .toUri();
    }

    static String request(HttpServletRequest r) {
        Cookie[] cookies = r.getCookies();
        int n = cookies == null ? 0 : cookies.length;
        return r.getMethod() + n + r.getRequestURI();
    }

    static Map<String, Object> props() {
        ProblemDetail p = ProblemDetail.forStatus(418);
        p.setProperty("k", "v");
        return p.getProperties();
    }

    static List<String> vary(HttpHeaders h) {
        h.add("Vary", "Accept");
        return h.getVary();
    }
}
`
