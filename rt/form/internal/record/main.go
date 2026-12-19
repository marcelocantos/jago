// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command record records form posts against the real PetClinic jar:
// each case's request, the response, and what Spring's binder and
// validators made of it (testdata/recorder/.../FormRecorder.java).
//
//	JAVA_HOME=<jdk 21> go run ./rt/form/internal/record -jar spring-petclinic.jar
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/child"
)

// Recorded is one case's file.
type Recorded struct {
	Request struct {
		Method  string      `json:"method"`
		Path    string      `json:"path"`
		Body    *string     `json:"body,omitempty"`
		Headers [][2]string `json:"headers,omitempty"`
	} `json:"request"`
	Status   int    `json:"status"`
	Location string `json:"location,omitempty"`
	// Seen is what the server's binder could see besides the
	// parameters: every header as received and the path variables.
	Seen struct {
		Headers [][2]string       `json:"headers"`
		URIVars map[string]string `json:"uriVars,omitempty"`
	} `json:"seen"`
	Events json.RawMessage `json:"events"`
	Thrown string          `json:"thrown,omitempty"`
}

func main() {
	jar := flag.String("jar", "", "the PetClinic jar")
	out := flag.String("out", "rt/form/testdata/petclinic", "output directory")
	repeats := flag.Int("order-repeats", 40, "times to repeat the order probe")
	flag.Parse()
	if err := run(*jar, *out, *repeats); err != nil {
		log.Fatal(err)
	}
}

func run(jar, out string, repeats int) error {
	home := os.Getenv("JAVA_HOME")
	if jar == "" || home == "" {
		return errors.New("-jar and JAVA_HOME are needed")
	}
	jar, err := filepath.Abs(jar)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(jar)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "jago-formrec-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	app, classes, events := filepath.Join(work, "app"), filepath.Join(work, "classes"), filepath.Join(work, "events")
	for _, d := range []string{classes, events} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	java, javac := filepath.Join(home, "bin", "java"), filepath.Join(home, "bin", "javac")
	if err := command(java, "-Djarmode=tools", "-jar", jar, "extract", "--destination", app); err != nil {
		return err
	}
	appJar := filepath.Join(app, filepath.Base(jar))
	classpath := appJar + string(os.PathListSeparator) + filepath.Join(app, "lib", "*")
	if err := command(javac, "-proc:none", "-parameters", "-d", classes, "-cp", classpath,
		"internal/witness/mvc/jago/witness/MvcDump.java",
		"internal/witness/validation/jago/witness/ValidationDump.java",
		"rt/form/testdata/recorder/jago/witness/FormRecorder.java"); err != nil {
		return err
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	logFile, err := os.Create(filepath.Join(work, "app.log"))
	if err != nil {
		return err
	}
	defer logFile.Close()
	// The default locale is pinned: it decides the bundle a locale
	// without one falls back to.
	cmd := child.Command("nice", java, "-Duser.language=en", "-Duser.country=AU", "-Xmx512m",
		"-cp", classes+string(os.PathListSeparator)+classpath,
		"org.springframework.samples.petclinic.PetClinicApplication",
		"--server.port="+fmt.Sprint(port), "--server.address=127.0.0.1",
		"--spring.main.sources=jago.witness.FormRecorder")
	cmd.Env = append(os.Environ(), "FORMREC_OUT="+events)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer func() {
		cmd.Kill()
		<-exited
		exited <- nil
	}()
	fail := func(err error) error {
		tail, _ := os.ReadFile(logFile.Name())
		if len(tail) > 6000 {
			tail = tail[len(tail)-6000:]
		}
		return fmt.Errorf("%w\n%s", err, tail)
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	schema := filepath.Join(events, "schema.json")
	for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		if _, err := os.Stat(schema); err == nil {
			break
		}
		select {
		case <-exited:
			exited <- nil
			return fail(errors.New("the application exited"))
		default:
		}
		if time.Since(start) > 3*time.Minute {
			return fail(errors.New("the application did not start in 3 minutes"))
		}
	}

	dir := filepath.Join(out, "recorded")
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	send := func(c testCase, id string) (*Recorded, []byte, error) {
		var body io.Reader
		if c.Body != nil {
			body = strings.NewReader(*c.Body)
		}
		req, err := http.NewRequest(c.Method, base+c.Path, body)
		if err != nil {
			return nil, nil, err
		}
		if c.Body != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.Header.Set("Accept", "text/html")
		req.Header.Set("X-Case", id)
		for _, h := range c.Headers {
			// Not Header.Add: the server binds header names as sent.
			req.Header[h[0]] = append(req.Header[h[0]], h[1])
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		page, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, nil, err
		}
		r := &Recorded{Status: resp.StatusCode, Location: strings.TrimPrefix(resp.Header.Get("Location"), base)}
		r.Request.Method, r.Request.Path, r.Request.Body, r.Request.Headers = c.Method, c.Path, c.Body, c.Headers
		// The filter writes its file after the response is sent.
		file := filepath.Join(events, id+".events.json")
		var ev []byte
		for start := time.Now(); ; time.Sleep(2 * time.Millisecond) {
			ev, err = os.ReadFile(file)
			if err == nil && json.Valid(ev) {
				break
			}
			if time.Since(start) > 10*time.Second {
				return nil, nil, fmt.Errorf("%s: no events file", id)
			}
		}
		os.Remove(file)
		var e struct {
			Headers [][2]string       `json:"headers"`
			URIVars map[string]string `json:"uriVars"`
			Events  json.RawMessage   `json:"events"`
			Thrown  string            `json:"thrown"`
		}
		if err := json.Unmarshal(ev, &e); err != nil {
			return nil, nil, err
		}
		r.Events, r.Thrown = e.Events, e.Thrown
		r.Seen.Headers, r.Seen.URIVars = e.Headers, e.URIVars
		return r, page, nil
	}

	today := time.Now()
	seen := map[string]bool{}
	for _, c := range cases(today) {
		if seen[c.Name] {
			return fmt.Errorf("case %s is named twice", c.Name)
		}
		seen[c.Name] = true
		r, page, err := send(c, c.Name)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", c.Name, err))
		}
		if err := writeJSON(filepath.Join(dir, c.Name+".json"), r); err != nil {
			return err
		}
		if r.Status == 200 {
			if err := os.WriteFile(filepath.Join(dir, c.Name+".html"), page, 0o644); err != nil {
				return err
			}
		}
	}

	// The same request many times: does the JVM list its errors in the
	// same order each time?
	probe := testCase{Method: "POST", Path: "/owners/new"}
	blank := with(owner, "firstName", "", "lastName", "", "address", "", "city", "", "telephone", "")
	probe.Body = &blank
	orders := map[string]int{}
	for i := 0; i < repeats; i++ {
		r, _, err := send(probe, "order")
		if err != nil {
			return fail(err)
		}
		var evs []struct {
			Event          string
			BindingResults []struct {
				Errors []struct{ Field, Code string }
			}
		}
		if err := json.Unmarshal(r.Events, &evs); err != nil {
			return err
		}
		for _, e := range evs {
			if e.Event == "enter" {
				var o []string
				for _, fe := range e.BindingResults[0].Errors {
					o = append(o, fe.Field+":"+fe.Code)
				}
				orders[strings.Join(o, " ")]++
			}
		}
	}
	var lines []string
	for o, n := range orders {
		lines = append(lines, fmt.Sprintf("%d x %s", n, o))
	}
	sort.Strings(lines)

	raw, err := os.ReadFile(schema)
	if err != nil {
		return err
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", " "); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "schema.json"), pretty.Bytes(), 0o644); err != nil {
		return err
	}
	meta := map[string]any{
		"jar":         filepath.Base(jar),
		"jarSHA256":   fmt.Sprintf("%x", sha256.Sum256(data)),
		"today":       today.Format("2006-01-02"),
		"locale":      "en_AU",
		"cases":       len(seen),
		"errorOrders": lines,
	}
	log.Printf("%d cases recorded; %d distinct error orders in %d repeats", len(seen), len(orders), repeats)
	return writeJSON(filepath.Join(out, "meta.json"), meta)
}

func writeJSON(path string, v any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

func command(name string, args ...string) error {
	out, err := child.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", name, err, out)
	}
	return nil
}
