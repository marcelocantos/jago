// Command review-front is the stand process for review probes that need to
// sit in front of the fixture: it starts the JVM and rewrites either the
// HTTP responses or the outbound risk calls.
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
	mode := flag.String("mode", "", "header, numbers, clock, or outbound")
	listen := flag.String("listen", "", "port the oracle calls (header, numbers, clock)")
	stub := flag.String("stub", "", "risk stub base URL (outbound)")
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "review-front: java command missing")
		os.Exit(2)
	}
	switch *mode {
	case "header", "numbers", "clock", "prime":
		if err := proxyApp(*mode, *listen, args); err != nil {
			fmt.Fprintf(os.Stderr, "review-front: %v\n", err)
			os.Exit(1)
		}
	case "outbound":
		if err := duplicateOutbound(*stub, args); err != nil {
			fmt.Fprintf(os.Stderr, "review-front: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "review-front: unknown mode %q\n", *mode)
		os.Exit(2)
	}
}

func proxyApp(mode, listen string, args []string) error {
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
	if mode == "prime" {
		// One authenticated read, so a connection-init statement runs before
		// the oracle's ready check and is not part of the case.
		req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+upstream+"/accounts", nil)
		if err != nil {
			return err
		}
		req.SetBasicAuth("alice", "alice-pw")
		req.Header.Set("X-Tenant-Id", "t1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("prime read status %d", resp.StatusCode)
		}
	}
	target, err := url.Parse("http://127.0.0.1:" + upstream)
	if err != nil {
		return err
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ModifyResponse = func(resp *http.Response) error {
		switch mode {
		case "header":
			resp.Header.Set("Cache-Control", "private, max-age=86400")
		case "numbers":
			return rewriteBody(resp, rewriteWholeNumbers)
		case "clock":
			return rewriteBody(resp, rewriteInstants)
		}
		return nil
	}
	server := &http.Server{Addr: "127.0.0.1:" + listen, Handler: proxy}
	errc := make(chan error, 1)
	go func() { errc <- server.ListenAndServe() }()
	select {
	case <-exited:
		return fmt.Errorf("java exited")
	case err := <-errc:
		return err
	}
}

func duplicateOutbound(stub string, args []string) error {
	port, err := freePort()
	if err != nil {
		return err
	}
	base := "http://127.0.0.1:" + port
	cmd := exec.Command(args[0], replaceArg(args[1:], "--ledger.risk-url=", base)...)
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
	stub = strings.TrimRight(stub, "/")
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		var first *http.Response
		var firstBody []byte
		for i := 0; i < 2; i++ {
			req, err := http.NewRequest(r.Method, stub+r.URL.RequestURI(), bytes.NewReader(body))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			for k, vs := range r.Header {
				if strings.EqualFold(k, "Host") || strings.EqualFold(k, "Content-Length") {
					continue
				}
				for _, v := range vs {
					req.Header.Add(k, v)
				}
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				fmt.Fprintf(os.Stderr, "review-front: stub call %d: %v\n", i+1, err)
				if i == 0 {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
				break
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if i == 0 {
				first = resp
				firstBody = b
			}
		}
		if first == nil {
			http.Error(w, "no stub response", http.StatusBadGateway)
			return
		}
		for k, vs := range first.Header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(first.StatusCode)
		_, _ = w.Write(firstBody)
		fmt.Fprintf(os.Stderr, "review-front: forwarded %s %s to the stub twice\n", r.Method, r.URL.Path)
	})
	server := &http.Server{Addr: "127.0.0.1:" + port, Handler: mux}
	errc := make(chan error, 1)
	go func() { errc <- server.ListenAndServe() }()
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
		return fmt.Errorf("java exited")
	case err := <-errc:
		return err
	}
}

func retarget(args []string, prefix, port string) []string {
	return replaceArg(args, prefix, port)
}

func replaceArg(args []string, prefix, value string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i, a := range out {
		if strings.HasPrefix(a, prefix) {
			out[i] = prefix + value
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
	deadline := time.Now().Add(120 * time.Second)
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

// rewriteWholeNumbers turns a JSON number whose fraction is all zeros into
// an integer token. 30.00 becomes 30. 12.50 stays 12.50. Text inside
// strings is left as it is.
func rewriteWholeNumbers(in []byte) []byte {
	var out []byte
	inString := false
	escape := false
	for i := 0; i < len(in); {
		c := in[i]
		if inString {
			out = append(out, c)
			if escape {
				escape = false
			} else if c == '\\' {
				escape = true
			} else if c == '"' {
				inString = false
			}
			i++
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			i++
			continue
		}
		if c == '-' || (c >= '0' && c <= '9') {
			j := i
			if in[j] == '-' {
				j++
			}
			intStart := j
			for j < len(in) && in[j] >= '0' && in[j] <= '9' {
				j++
			}
			intPart := in[intStart:j]
			if j < len(in) && in[j] == '.' {
				k := j + 1
				for k < len(in) && in[k] >= '0' && in[k] <= '9' {
					k++
				}
				frac := in[j+1 : k]
				if k < len(in) && (in[k] == 'e' || in[k] == 'E') {
					k++
					if k < len(in) && (in[k] == '+' || in[k] == '-') {
						k++
					}
					for k < len(in) && in[k] >= '0' && in[k] <= '9' {
						k++
					}
					out = append(out, in[i:k]...)
					i = k
					continue
				}
				whole := len(frac) > 0 && len(intPart) > 0
				for _, d := range frac {
					if d != '0' {
						whole = false
					}
				}
				if whole {
					if in[i] == '-' {
						out = append(out, '-')
					}
					out = append(out, intPart...)
					i = k
					continue
				}
				out = append(out, in[i:k]...)
				i = k
				continue
			}
			out = append(out, in[i:j]...)
			i = j
			continue
		}
		out = append(out, c)
		i++
	}
	return out
}

var instantRE = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z`)

func rewriteInstants(in []byte) []byte {
	return instantRE.ReplaceAllFunc(in, func(m []byte) []byte {
		if string(m) == "2026-01-01T00:00:00Z" {
			return m
		}
		return []byte("2020-01-01T00:00:00Z")
	})
}
