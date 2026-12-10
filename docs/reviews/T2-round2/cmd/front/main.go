// Command review2-front starts the fixture and rewrites the HTTP response
// so a JDBC-level change is also visible on the response the oracle sees.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

func main() {
	mode := flag.String("mode", "", "plus1s, truncate-sec, or uuid")
	listen := flag.String("listen", "", "port the oracle calls")
	flag.Parse()
	args := flag.Args()
	if *listen == "" || len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: review2-front -mode M -listen PORT -- java ...")
		os.Exit(2)
	}
	if err := proxy(*mode, *listen, args); err != nil {
		fmt.Fprintf(os.Stderr, "review2-front: %v\n", err)
		os.Exit(1)
	}
}

func proxy(mode, listen string, args []string) error {
	upstream, err := freePort()
	if err != nil {
		return err
	}
	cmd := exec.Command(args[0], retarget(args[1:], "--server.port=", upstream)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	if err := waitTCP("127.0.0.1:"+upstream, exited); err != nil {
		return err
	}
	target, err := url.Parse("http://127.0.0.1:" + upstream)
	if err != nil {
		return err
	}
	rp := httputil.NewSingleHostReverseProxy(target)
	rp.ModifyResponse = func(resp *http.Response) error {
		switch mode {
		case "plus1s", "truncate-sec":
			if resp.Request != nil && resp.Request.Method == http.MethodPost && resp.Request.URL.Path == "/transfers" {
				return rewriteBody(resp, func(b []byte) []byte { return rewriteInstants(b, mode) })
			}
		case "uuid":
			if err := rewriteBody(resp, rewriteUUIDs); err != nil {
				return err
			}
			if loc := resp.Header.Get("Location"); loc != "" {
				resp.Header.Set("Location", string(rewriteUUIDs([]byte(loc))))
			}
		}
		return nil
	}
	server := &http.Server{Addr: "127.0.0.1:" + listen, Handler: rp}
	errc := make(chan error, 1)
	go func() { errc <- server.ListenAndServe() }()
	select {
	case <-exited:
		return fmt.Errorf("java exited")
	case err := <-errc:
		return err
	}
}

func retarget(args []string, prefix, port string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i, a := range out {
		if strings.HasPrefix(a, prefix) {
			out[i] = prefix + port
		}
	}
	return out
}

func freePort() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer ln.Close()
	return fmt.Sprint(ln.Addr().(*net.TCPAddr).Port), nil
}

func waitTCP(addr string, exited <-chan struct{}) error {
	deadline := time.Now().Add(180 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil
		}
		select {
		case <-exited:
			return fmt.Errorf("java exited before listening")
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("timed out waiting for %s", addr)
}

func rewriteBody(resp *http.Response, fn func([]byte) []byte) error {
	if resp.Body == nil {
		return nil
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return err
	}
	body = fn(body)
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", fmt.Sprint(len(body)))
	return nil
}

var instantRE = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z`)

func rewriteInstants(in []byte, mode string) []byte {
	return instantRE.ReplaceAllFunc(in, func(m []byte) []byte {
		s := string(m)
		if s == "2026-01-01T00:00:00Z" {
			return m
		}
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return m
		}
		switch mode {
		case "plus1s":
			t = t.Add(time.Second)
		case "truncate-sec":
			t = t.Truncate(time.Second)
		}
		return []byte(t.UTC().Format(time.RFC3339Nano))
	})
}

var uuidRE = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

func rewriteUUIDs(in []byte) []byte {
	repl := loadMap()
	if len(repl) == 0 {
		return in
	}
	return uuidRE.ReplaceAllFunc(in, func(m []byte) []byte {
		if next, ok := repl[strings.ToLower(string(m))]; ok {
			return []byte(next)
		}
		return m
	})
}

func loadMap() map[string]string {
	path := os.Getenv("JAGO_REVIEW2_MAP")
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 {
			out[strings.ToLower(fields[0])] = fields[1]
		}
	}
	return out
}
