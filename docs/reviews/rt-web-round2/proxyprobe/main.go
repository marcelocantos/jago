//go:build jagoreview

// Command proxyprobe sends the round-2 proxy cases through rt/web's proxy
// to a raw upstream and records both directions' bytes.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	rtjson "github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/web"
)

func main() {
	out := "docs/reviews/rt-web-round2/results/proxy.json"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	results := runAll()
	if err := os.MkdirAll(parent(out), 0o755); err != nil {
		fatal(err)
	}
	enc, _ := json.MarshalIndent(results, "", "  ")
	if err := os.WriteFile(out, append(enc, '\n'), 0o644); err != nil {
		fatal(err)
	}
	bad := 0
	for _, r := range results {
		fmt.Printf("%s %s %s\n", r.Kind, r.ID, r.Note)
		if r.Kind == "mismatch" || r.Kind == "hang" {
			bad++
		}
	}
	fmt.Printf("proxyprobe: %d cases, %d findings\n", len(results), bad)
}

func parent(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return "."
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "proxyprobe:", err)
	os.Exit(2)
}

type result struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Note     string `json:"note"`
	Upstream string `json:"upstream,omitempty"`
	Client   string `json:"client,omitempty"`
}

func runAll() []result {
	var out []result
	out = append(out, caseEcho("P01", "header order, case, duplicates, hop-by-hop",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nX-b: 2\r\nX-a: 1\r\nX-a: 3\r\n"+
			"Connection: close\r\nKeep-Alive: timeout=5\r\nTE: trailers\r\nTrailer: X-Trail\r\n"+
			"Proxy-Authorization: Basic eHl6\r\nUpgrade: websocket\r\nAccept-Encoding: gzip\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"))
	out = append(out, caseEcho("P01b", "header value whitespace and padded content-length",
		"POST /p HTTP/1.1\r\nHost: app.test\r\nX-Pad:  value  \r\nContent-Length: 0004\r\nConnection: close\r\n\r\nbody",
		"HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	out = append(out, caseEcho("P02", "Host is the client's, not the upstream address",
		"GET /p HTTP/1.1\r\nHost: app.test:9\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	out = append(out, caseEcho("P03a", "client-sent X-Forwarded-* forwarded, none added",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nX-Forwarded-For: 203.0.113.5\r\nX-Forwarded-Proto: https\r\nX-Forwarded-Host: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	out = append(out, caseEcho("P03b", "no X-Forwarded-* is added when the client sent none",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	out = append(out, caseEcho("P04", "chunked request with two trailers",
		"POST /p HTTP/1.1\r\nHost: app.test\r\nTransfer-Encoding: chunked\r\nTrailer: X-A, X-B\r\nConnection: close\r\n\r\n"+
			"4\r\nbody\r\n0\r\nX-A: 1\r\nX-B: 2\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"))
	out = append(out, caseEcho("P05", "chunked response with trailers",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nTransfer-Encoding: chunked\r\nTrailer: X-Sum\r\n\r\n4\r\nbody\r\n0\r\nX-Sum: 9\r\n\r\n"))
	out = append(out, caseMode("P06a", "100-continue then 200", "100-then-200", "", 0,
		"POST /p HTTP/1.1\r\nHost: app.test\r\nExpect: 100-continue\r\nContent-Length: 4\r\nConnection: close\r\n\r\nbody"))
	out = append(out, caseMode("P06b", "417 instead of 100, body must not be required", "417", "", 0,
		"POST /p HTTP/1.1\r\nHost: app.test\r\nExpect: 100-continue\r\nContent-Length: 4\r\nConnection: close\r\n\r\nbody"))
	out = append(out, caseWS())
	out = append(out, caseEcho("P08", "response closed by the upstream, no content-length",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nConnection: close\r\n\r\nuntil-close"))
	out = append(out, caseMode("P09", "upstream stalls after the request", "stall", "", 0,
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n"))
	out = append(out, caseMode("P10", "upstream resets after 100 of 1000 bytes", "reset", "", 0,
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n"))
	out = append(out, caseStream())
	out = append(out, caseEcho("P12", "HEAD",
		"HEAD /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 10\r\n\r\n"))
	out = append(out, caseEcho("P13a", "103 then 200",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 103 Early Hints\r\nLink: </a>; rel=preload\r\n\r\nHTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok"))
	out = append(out, caseEcho("P13b", "204 and 304 and 299",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 299 Whatever It Says\r\nX-Custom: yes\r\nContent-Length: 4\r\n\r\njava"))
	out = append(out, caseEcho("P13c", "204 with a body the upstream should not have sent",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 204 \r\nX-Custom: yes\r\nContent-Length: 4\r\n\r\nbody"))
	out = append(out, caseEcho("P13d", "304",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 304 \r\nETag: \"a\"\r\n\r\n"))
	out = append(out, caseEcho("P14", "HTTP/1.0 response",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.0 200 OK\r\nContent-Length: 2\r\n\r\nok"))
	out = append(out, caseEcho("P15", "absolute-form request target",
		"GET http://app.test/p?x=1 HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	out = append(out, caseEcho("P16", "HTTP/1.0 request",
		"GET /old HTTP/1.0\r\nHost: app.test\r\n\r\n",
		"HTTP/1.1 200 \r\nContent-Length: 0\r\n\r\n"))
	out = append(out, caseEcho("P17", "response header case and order stay",
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n",
		"HTTP/1.1 200 \r\nx-lower: V\r\nX-B: 2\r\nX-A: 1\r\nContent-Length: 1\r\n\r\nZ"))
	out = append(out, casePipeline())
	out = append(out, caseMode("P19", "slow response body is not held back", "slow-body", "", 0,
		"GET /p HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n"))
	return out
}

func caseEcho(id, note, request, reply string) result {
	return caseMode(id, note, "echo", reply, 0, request)
}

func caseMode(id, note, mode, reply string, hold time.Duration, request string) result {
	up := newUpstream(mode, reply, hold)
	defer up.ln.Close()
	addr, stop := startApp("http://" + up.ln.Addr().String())
	defer stop()
	client, err := exchange(addr, request, 3*time.Second)
	raw := up.last()
	r := result{ID: id, Note: note, Upstream: show(raw), Client: show([]byte(client))}
	if err != nil && client == "" {
		r.Kind = "hang"
		r.Note = note + "; client got nothing: " + err.Error()
		return judge(r, request, reply, mode)
	}
	return judge(r, request, reply, mode)
}

func judge(r result, request, reply, mode string) result {
	up := r.Upstream
	cl := r.Client
	switch r.ID {
	case "P01":
		// Order and canonical names are the declared residue. Added or dropped headers are not.
		for _, need := range []string{"Proxy-Authorization: Basic eHl6", "Keep-Alive: timeout=5", "Te: trailers", "Trailer: X-Trail", "Upgrade: websocket", "Accept-Encoding: gzip", "X-A: 1", "X-A: 3", "X-B: 2", "Connection: close", "Host: app.test"} {
			if !strings.Contains(up, need) {
				r.Kind, r.Note = "mismatch", "upstream missing "+need
				return r
			}
		}
		if strings.Contains(up, "User-Agent") || strings.Contains(up, "X-Forwarded-For") {
			r.Kind, r.Note = "mismatch", "upstream gained a header the client did not send"
			return r
		}
		if !strings.Contains(cl, "ok") || strings.Contains(cl, "Date:") || strings.Contains(cl, "Content-Type:") {
			r.Kind, r.Note = "mismatch", "response was rewritten"
			return r
		}
		r.Kind, r.Note = "residue", "hop-by-hop forwarded; names canonical and sorted (declared residue)"
	case "P01b":
		// Padded length and interior spacing are not in the declared residue.
		if strings.Contains(up, "Content-Length: 0004") && strings.Contains(up, "X-Pad:  value") {
			r.Kind = "ok"
			r.Note = "padded length and spacing forwarded as sent"
			return r
		}
		r.Kind = "mismatch"
		r.Note = "request bytes were normalised (padded Content-Length or header spacing)"
	case "P02":
		if strings.Contains(up, "Host: app.test:9") {
			r.Kind, r.Note = "ok", "Host forwarded as sent"
		} else {
			r.Kind, r.Note = "mismatch", "Host was rewritten"
		}
	case "P03a":
		ok := strings.Contains(up, "X-Forwarded-For: 203.0.113.5") && strings.Contains(up, "X-Forwarded-Proto: https") && strings.Contains(up, "X-Forwarded-Host: app.test")
		if ok {
			r.Kind, r.Note = "ok", "client X-Forwarded-* forwarded"
		} else {
			r.Kind, r.Note = "mismatch", "a client X-Forwarded-* header was dropped"
		}
	case "P03b":
		if strings.Contains(up, "X-Forwarded-") || strings.Contains(up, "Forwarded:") {
			r.Kind, r.Note = "mismatch", "proxy added a forwarding header"
		} else {
			r.Kind, r.Note = "ok", "no forwarding header added"
		}
	case "P04":
		if strings.Contains(up, "X-A: 1") && strings.Contains(up, "X-B: 2") && strings.Contains(up, "body") {
			r.Kind, r.Note = "ok", "chunked body and both trailers forwarded"
		} else {
			r.Kind, r.Note = "mismatch", "chunked request or trailers changed"
		}
	case "P05":
		if cl == reply || strings.Contains(cl, "X-Sum: 9") && strings.Contains(cl, "body") {
			r.Kind, r.Note = "ok", "chunked response and trailer returned as written"
		} else {
			r.Kind, r.Note = "mismatch", "chunked response was rewritten"
		}
	case "P06a":
		if strings.Contains(up, "body") && strings.Contains(cl, "100") && strings.Contains(cl, "ok") {
			r.Kind, r.Note = "ok", "body held until 100, then forwarded; both statuses returned"
		} else {
			r.Kind, r.Note = "mismatch", "100-continue path did not forward the body or the statuses"
		}
	case "P06b":
		bodySent := strings.HasSuffix(up, "body") || strings.Contains(up, "\r\n\r\nbody")
		if strings.Contains(cl, "417") && !bodySent {
			r.Kind, r.Note = "ok", "417 returned and the body was not sent"
		} else if strings.Contains(cl, "417") && bodySent {
			r.Kind, r.Note = "mismatch", "body was sent despite 417"
		} else {
			r.Kind, r.Note = "mismatch", "417 was not returned: "+oneLine(cl)
		}
	case "P08":
		if strings.Contains(cl, "until-close") && !strings.Contains(cl, "Content-Length:") {
			r.Kind, r.Note = "ok", "close-delimited body returned with the service headers"
		} else {
			r.Kind, r.Note = "mismatch", "close-delimited response changed"
		}
	case "P09":
		if cl == "" || strings.Contains(r.Note, "timeout") || strings.Contains(r.Note, "deadline") {
			r.Kind = "hang"
			r.Note = "a stalled upstream produces no response and no error within 3s (no proxy read deadline)"
		} else {
			r.Kind, r.Note = "ok", "stalled upstream surfaced an error: "+oneLine(cl)
		}
	case "P10":
		if strings.Contains(cl, "AAA") || strings.Contains(cl, strings.Repeat("A", 20)) {
			if strings.Contains(cl, strings.Repeat("A", 1000)) {
				r.Kind, r.Note = "mismatch", "reset body was padded out to Content-Length"
			} else {
				r.Kind, r.Note = "ok", "partial body returned and the connection ended"
			}
		} else if strings.Contains(cl, "502") || strings.Contains(cl, "Bad Gateway") {
			r.Kind, r.Note = "mismatch", "reset after a started body became a 502 instead of the partial response"
		} else {
			r.Kind, r.Note = "mismatch", "reset response was "+oneLine(cl)
		}
	case "P12":
		if strings.Contains(cl, "Content-Length: 10") && !strings.Contains(cl, "\r\n\r\n") || strings.HasSuffix(cl, "\r\n\r\n") {
			r.Kind, r.Note = "ok", "HEAD forwarded, no body"
		} else if strings.Contains(cl, "Content-Length: 10") && len(cl) < len("HTTP/1.1 200 \r\nContent-Length: 10\r\n\r\n")+2 {
			r.Kind, r.Note = "ok", "HEAD forwarded, no body"
		} else {
			r.Kind, r.Note = "mismatch", "HEAD response was "+oneLine(cl)
		}
	case "P13a":
		if strings.Contains(cl, "103") && strings.Contains(cl, "Early Hints") && strings.Contains(cl, "ok") {
			r.Kind, r.Note = "ok", "103 forwarded, then 200"
		} else {
			r.Kind, r.Note = "mismatch", "103/200 became "+oneLine(cl)
		}
	case "P13b":
		if strings.Contains(cl, "299 Whatever It Says") && strings.Contains(cl, "java") && !strings.Contains(cl, "Date:") {
			r.Kind, r.Note = "ok", "reason phrase and body preserved"
		} else {
			r.Kind, r.Note = "mismatch", "299 response was rewritten"
		}
	case "P13c":
		// 204 must not carry the body to the client. Dropping it is what the code does.
		if strings.Contains(cl, "204") && !strings.Contains(cl, "body") {
			r.Kind, r.Note = "ok", "204 forwarded without the illegal body"
		} else {
			r.Kind, r.Note = "mismatch", "204 handling was "+oneLine(cl)
		}
	case "P13d":
		if strings.Contains(cl, "304") && strings.Contains(cl, "ETag:") {
			r.Kind, r.Note = "ok", "304 forwarded"
		} else {
			r.Kind, r.Note = "mismatch", "304 was "+oneLine(cl)
		}
	case "P14":
		if strings.HasPrefix(cl, "HTTP/1.0 200 OK") && strings.Contains(cl, "ok") {
			r.Kind, r.Note = "ok", "HTTP/1.0 status line preserved"
		} else {
			r.Kind, r.Note = "mismatch", "HTTP/1.0 response became "+oneLine(cl)
		}
	case "P15":
		if strings.Contains(up, "GET http://app.test/p?x=1 HTTP/1.1") {
			r.Kind, r.Note = "ok", "absolute-form target forwarded byte for byte"
		} else if strings.Contains(up, "GET /p?x=1 ") {
			r.Kind, r.Note = "mismatch", "absolute-form target was rewritten to origin-form"
		} else {
			r.Kind, r.Note = "mismatch", "target became "+oneLine(up)
		}
	case "P16":
		if strings.Contains(up, "GET /old HTTP/1.0") {
			r.Kind, r.Note = "ok", "HTTP/1.0 request line forwarded"
		} else {
			r.Kind, r.Note = "mismatch", "HTTP/1.0 request became "+oneLine(up)
		}
	case "P17":
		if strings.Contains(cl, "x-lower: V") && strings.Index(cl, "X-B:") < strings.Index(cl, "X-A:") && strings.Contains(cl, "Z") {
			r.Kind, r.Note = "ok", "response header case and order preserved"
		} else {
			r.Kind, r.Note = "mismatch", "response headers were rewritten: "+oneLine(cl)
		}
	case "P19":
		if strings.Contains(cl, "abcdefgh") {
			r.Kind, r.Note = "ok", "slow body arrived whole"
		} else {
			r.Kind, r.Note = "mismatch", "slow body was "+oneLine(cl)
		}
	default:
		if r.Kind == "" {
			r.Kind = "ok"
		}
	}
	return r
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\n", "\\n")
	if len(s) > 240 {
		return s[:240] + "…"
	}
	return s
}

func show(b []byte) string {
	if len(b) > 4000 {
		return fmt.Sprintf("%s…(%d bytes)", string(b[:500]), len(b))
	}
	return string(b)
}

func caseWS() result {
	up := newUpstream("ws", "", 0)
	defer up.ln.Close()
	addr, stop := startApp("http://" + up.ln.Addr().String())
	defer stop()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return result{ID: "P07", Kind: "mismatch", Note: err.Error()}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	_, _ = io.WriteString(conn, "GET /chat HTTP/1.1\r\nHost: app.test\r\nConnection: keep-alive, Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: k\r\nSec-WebSocket-Version: 13\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil {
		return result{ID: "P07", Kind: "mismatch", Note: "upgrade response: " + err.Error(), Upstream: show(up.last())}
	}
	if resp.StatusCode != 101 {
		return result{ID: "P07", Kind: "mismatch", Note: fmt.Sprintf("status %d", resp.StatusCode), Upstream: show(up.last())}
	}
	_, _ = io.WriteString(conn, "ping")
	buf := make([]byte, 4)
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "PING" {
		return result{ID: "P07", Kind: "mismatch", Note: fmt.Sprintf("first frame %q %v", buf, err)}
	}
	_, _ = io.WriteString(conn, "Zy")
	buf = buf[:2]
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "ZY" {
		return result{ID: "P07", Kind: "mismatch", Note: fmt.Sprintf("second frame %q %v", buf, err)}
	}
	upRaw := show(up.last())
	if !strings.Contains(upRaw, "Upgrade: websocket") || !strings.Contains(upRaw, "Connection: keep-alive, Upgrade") {
		return result{ID: "P07", Kind: "mismatch", Note: "upgrade headers not forwarded as sent", Upstream: upRaw}
	}
	return result{ID: "P07", Kind: "ok", Note: "101 and both directions", Upstream: upRaw}
}

func caseStream() result {
	up := newUpstream("echo", "HTTP/1.1 200 \r\nContent-Length: 4\r\n\r\nping", 0)
	defer up.ln.Close()
	// Replace serve behaviour: record the time the head arrives relative to the body.
	// The default echo reads the whole Content-Length before we can observe streaming,
	// so this case uses chunked transfer and a side channel.
	addr, stop := startApp("http://" + up.ln.Addr().String())
	defer stop()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return result{ID: "P11", Kind: "mismatch", Note: err.Error()}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	_, _ = io.WriteString(conn, "POST /big HTTP/1.1\r\nHost: app.test\r\nTransfer-Encoding: chunked\r\nConnection: close\r\n\r\n")
	chunk := strings.Repeat("B", 1024*64)
	_, _ = io.WriteString(conn, fmt.Sprintf("%x\r\n%s\r\n", len(chunk), chunk))
	time.Sleep(300 * time.Millisecond)
	early := up.count()
	rest := strings.Repeat("C", 1024*256)
	_, _ = io.WriteString(conn, fmt.Sprintf("%x\r\n%s\r\n0\r\n\r\n", len(rest), rest))
	client, _ := io.ReadAll(conn)
	late := up.last()
	note := fmt.Sprintf("upstream had a request before the rest of the body: %v; upstream bytes %d; client bytes %d", early > 0, len(late), len(client))
	kind := "ok"
	if early == 0 {
		kind = "mismatch"
		note = "request was buffered: the upstream saw nothing until the body finished. " + note
	}
	if !strings.Contains(string(client), "ping") {
		kind = "mismatch"
		note += "; response missing"
	}
	return result{ID: "P11", Kind: kind, Note: note, Client: show(client)}
}

func casePipeline() result {
	up := newUpstream("echo", "HTTP/1.1 200 \r\nContent-Length: 1\r\n\r\nZ", 0)
	defer up.ln.Close()
	addr, stop := startApp("http://" + up.ln.Addr().String())
	defer stop()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return result{ID: "P18", Kind: "mismatch", Note: err.Error()}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	_, _ = io.WriteString(conn, "GET /one HTTP/1.1\r\nHost: app.test\r\n\r\nGET /two HTTP/1.1\r\nHost: app.test\r\nConnection: close\r\n\r\n")
	buf, _ := io.ReadAll(conn)
	n := up.count()
	if n >= 2 && strings.Count(string(buf), "200") >= 2 {
		return result{ID: "P18", Kind: "ok", Note: fmt.Sprintf("both pipelined requests forwarded (%d)", n), Client: show(buf)}
	}
	return result{ID: "P18", Kind: "mismatch", Note: fmt.Sprintf("pipelined: upstream saw %d, client %s", n, oneLine(string(buf)))}
}

type upstream struct {
	ln    net.Listener
	mu    sync.Mutex
	got   [][]byte
	mode  string
	reply string
	hold  time.Duration
}

func newUpstream(mode, reply string, hold time.Duration) *upstream {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(err)
	}
	u := &upstream{ln: ln, mode: mode, reply: reply, hold: hold}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go u.serve(c)
		}
	}()
	return u
}

func (u *upstream) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	br := bufio.NewReader(conn)
	head, err := readHead(br)
	u.mu.Lock()
	u.got = append(u.got, append([]byte(nil), head...))
	idx := len(u.got) - 1
	u.mu.Unlock()
	var body []byte
	var err2 error
	if !strings.Contains(strings.ToLower(string(head)), "expect: 100-continue") {
		body, err2 = readBody(br, head)
	}
	u.mu.Lock()
	u.got[idx] = append(u.got[idx], body...)
	u.mu.Unlock()
	if err != nil || (err2 != nil && len(head) == 0) {
		return
	}
	if u.hold > 0 {
		time.Sleep(u.hold)
	}
	switch u.mode {
	case "stall":
		time.Sleep(6 * time.Second)
	case "reset":
		_, _ = io.WriteString(conn, "HTTP/1.1 200 \r\nContent-Length: 1000\r\n\r\n")
		_, _ = io.WriteString(conn, strings.Repeat("A", 100))
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetLinger(0)
			_ = tc.Close()
		}
	case "slow-body":
		_, _ = io.WriteString(conn, "HTTP/1.1 200 \r\nContent-Length: 8\r\n\r\n")
		_, _ = io.WriteString(conn, "abcd")
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(conn, "efgh")
	case "ws":
		_, _ = io.WriteString(conn, "HTTP/1.1 101 \r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: abc\r\n\r\n")
		buf := make([]byte, 32)
		for {
			n, err := br.Read(buf)
			if n > 0 {
				_, _ = conn.Write(bytes.ToUpper(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	case "100-then-200":
		_, _ = io.WriteString(conn, "HTTP/1.1 100 \r\n\r\n")
		rest := make([]byte, 4)
		_, _ = io.ReadFull(br, rest)
		u.mu.Lock()
		u.got[len(u.got)-1] = append(u.got[len(u.got)-1], rest...)
		u.mu.Unlock()
		_, _ = io.WriteString(conn, "HTTP/1.1 200 \r\nContent-Length: 2\r\n\r\nok")
	case "417":
		_, _ = io.WriteString(conn, "HTTP/1.1 417 \r\nContent-Length: 2\r\n\r\nno")
	default:
		_, _ = io.WriteString(conn, u.reply)
	}
}

func readHead(br *bufio.Reader) ([]byte, error) {
	var raw bytes.Buffer
	for {
		line, err := br.ReadString('\n')
		raw.WriteString(line)
		if err != nil {
			return raw.Bytes(), err
		}
		if line == "\r\n" || line == "\n" {
			return raw.Bytes(), nil
		}
	}
}

func readBody(br *bufio.Reader, head []byte) ([]byte, error) {
	var raw bytes.Buffer
	lines := strings.Split(strings.TrimRight(string(head), "\r\n"), "\r\n")
	header := func(name string) string {
		for _, l := range lines[1:] {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(k), name) {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	if te := strings.ToLower(header("Transfer-Encoding")); strings.Contains(te, "chunked") {
		for {
			line, err := br.ReadString('\n')
			raw.WriteString(line)
			if err != nil {
				return raw.Bytes(), err
			}
			size := strings.TrimSpace(line)
			if i := strings.IndexByte(size, ';'); i >= 0 {
				size = size[:i]
			}
			var n int64
			fmt.Sscanf(size, "%x", &n)
			if n == 0 {
				for {
					t, err := br.ReadString('\n')
					raw.WriteString(t)
					if err != nil || t == "\r\n" || t == "\n" {
						return raw.Bytes(), err
					}
				}
			}
			buf := make([]byte, n+2)
			_, err = io.ReadFull(br, buf)
			raw.Write(buf)
			if err != nil {
				return raw.Bytes(), err
			}
		}
	}
	if cl := header("Content-Length"); cl != "" {
		var n int
		fmt.Sscanf(cl, "%d", &n)
		if n > 0 && n < 20_000_000 {
			buf := make([]byte, n)
			_, err := io.ReadFull(br, buf)
			raw.Write(buf)
			return raw.Bytes(), err
		}
	}
	return raw.Bytes(), nil
}

func (u *upstream) last() []byte {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.got) == 0 {
		return nil
	}
	return append([]byte(nil), u.got[len(u.got)-1]...)
}

func (u *upstream) count() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.got)
}

func startApp(upstreamURL string) (string, func()) {
	mapper, err := rtjson.NewMapper(rtjson.BootDefaults(jsontest.JDK()))
	if err != nil {
		fatal(err)
	}
	app, err := web.New(&web.Config{Boot: "3.5", JSON: mapper, Upstream: upstreamURL})
	if err != nil {
		fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(err)
	}
	srv := &http.Server{Handler: app}
	go func() { _ = srv.Serve(ln) }()
	return ln.Addr().String(), func() { _ = srv.Close() }
}

func exchange(addr, request string, wait time.Duration) (string, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(wait))
	if _, err := io.WriteString(conn, request); err != nil {
		return "", err
	}
	out, err := io.ReadAll(conn)
	return string(out), err
}
