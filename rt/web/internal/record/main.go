// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command record drives the recorder application (a real Spring Boot
// service, rt/web/testdata/recorder) and writes the fixtures rt/web and
// rt/json are held to. It boots the application once per profile, sends
// the committed request lists and JSON cases, and records what came
// back. It never edits a recording.
//
// Run it through the cvfile target web-record; rt/web/README.md has the
// commands.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/rt/web/internal/fixture"
)

type args struct {
	lib      string // directory of jars: the recorder and its dependencies
	webDir   string // rt/web/testdata
	jsonDir  string // rt/json/testdata
	profiles string // comma-separated filter, empty for all
	logDir   string
	proxy    bool // record the proxy cases instead
}

func main() {
	a := &args{}
	flag.StringVar(&a.lib, "lib", "", "directory holding recorder.jar and its dependencies (gradle installDist output, install/recorder/lib)")
	flag.StringVar(&a.webDir, "web", "rt/web/testdata", "rt/web testdata directory: requests/, witness.txt, fixtures/")
	flag.StringVar(&a.jsonDir, "json", "rt/json/testdata", "rt/json testdata directory: cases/, fixtures/")
	flag.StringVar(&a.profiles, "profiles", "", "record only these profiles (comma-separated)")
	flag.StringVar(&a.logDir, "log", "", "directory for the application's logs (default: a temporary directory)")
	flag.BoolVar(&a.proxy, "proxy", false, "record the proxy cases (testdata/proxy/cases.txt) against the echo profile instead of the request lists")
	flag.Parse()
	if a.lib == "" {
		fmt.Fprintln(os.Stderr, "record: -lib is required")
		os.Exit(2)
	}
	if err := run(a); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

// jsonCases is one parsed JSON case list.
type jsonCases struct {
	name     string
	profiles []string
	cases    []jsonCase
}

// jsonCase is one input. In the fixture the input is "json" when it is
// valid UTF-8 and "jsonBase64" otherwise.
type jsonCase struct {
	ID   string
	Type string
	JSON string
}

func (c jsonCase) MarshalJSON() ([]byte, error) {
	out := map[string]string{"id": c.ID, "type": c.Type}
	if utf8.ValidString(c.JSON) {
		out["json"] = c.JSON
	} else {
		out["jsonBase64"] = base64.StdEncoding.EncodeToString([]byte(c.JSON))
	}
	return json.Marshal(out)
}

type recordedCase struct {
	Case  jsonCase
	Read  json.RawMessage
	Write json.RawMessage
}

func (c recordedCase) MarshalJSON() ([]byte, error) {
	head, err := json.Marshal(c.Case)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.Write(head[:len(head)-1])
	buf.WriteString(`,"read":`)
	buf.Write(c.Read)
	if len(c.Write) > 0 {
		buf.WriteString(`,"write":`)
		buf.Write(c.Write)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func run(a *args) error {
	if a.proxy {
		ap, err := start(a, "echo")
		if err != nil {
			return err
		}
		defer ap.stop()
		var info map[string]string
		if err := ap.getJSON("/__rec/info", &info); err != nil {
			return err
		}
		version := strings.Split(info["boot"], ".")
		return recordProxy(a, ap, "boot-"+version[0]+"."+version[1])
	}
	lists, err := readLists(filepath.Join(a.webDir, "requests"))
	if err != nil {
		return err
	}
	cases, err := readCases(filepath.Join(a.jsonDir, "cases"))
	if err != nil {
		return err
	}
	witness, err := readWitnessList(filepath.Join(a.webDir, "witness.txt"))
	if err != nil {
		return err
	}
	graphs, err := readGraphs(filepath.Join(a.jsonDir, "graphs.txt"))
	if err != nil {
		return err
	}

	profiles := map[string]bool{}
	for _, l := range lists {
		for _, p := range l.list.Profiles {
			profiles[p] = true
		}
	}
	for _, c := range cases {
		for _, p := range c.profiles {
			profiles[p] = true
		}
	}
	for _, p := range graphs.profiles {
		profiles[p] = true
	}
	var order []string
	for p := range profiles {
		order = append(order, p)
	}
	sort.Strings(order)
	if a.profiles != "" {
		order = strings.Split(a.profiles, ",")
	}

	// A profile that fails does not stop the others; the run fails at
	// the end. A profile marked "# only-boot=<major>" in its properties
	// file configures something only that Boot major has, and is not
	// recorded on another.
	major := bootMajor(a.lib)
	total := 0
	var failed []string
	for _, profile := range order {
		if only := onlyBoot(a, profile); only != "" && major != "" && !onlyHere(only, a.lib) {
			fmt.Printf("%s: not recorded on Boot %s (its properties are Boot %s's)\n", profile, major, only)
			continue
		}
		n, err := recordProfile(a, profile, lists, cases, witness, graphs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "record: profile %s: %v\n", profile, err)
			failed = append(failed, profile)
			continue
		}
		total += n
	}
	fmt.Printf("recorded %d exchanges and cases over %d profiles\n", total, len(order)-len(failed))
	if len(failed) > 0 {
		return fmt.Errorf("profiles not recorded: %s", strings.Join(failed, ", "))
	}
	return nil
}

type namedList struct {
	name string
	list *fixture.List
}

func readLists(dir string) ([]namedList, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []namedList
	for _, p := range paths {
		l, err := fixture.ReadList(p)
		if err != nil {
			return nil, err
		}
		out = append(out, namedList{strings.TrimSuffix(filepath.Base(p), ".txt"), l})
	}
	return out, nil
}

// readCases reads the JSON case lists:
//
//	@@ profiles=default,jackson-a
//	= recorder.json.Scalars       (the type the following inputs are read as)
//	{"str":"x"}                   (one input per line)
//	>> "\u0001 Go-quoted input"
func readCases(dir string) ([]jsonCases, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []jsonCases
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		jc := jsonCases{name: strings.TrimSuffix(filepath.Base(p), ".txt"), profiles: []string{"default"}}
		typ := ""
		for i, line := range strings.Split(string(data), "\n") {
			line = strings.TrimRight(line, "\r")
			where := fmt.Sprintf("%s:%d", filepath.Base(p), i+1)
			switch {
			case strings.TrimSpace(line) == "", strings.HasPrefix(line, "#"):
			case strings.HasPrefix(line, "@@ profiles="):
				jc.profiles = strings.Split(strings.TrimPrefix(line, "@@ profiles="), ",")
			case strings.HasPrefix(line, "= "):
				typ = strings.TrimSpace(line[2:])
			default:
				if typ == "" {
					return nil, fmt.Errorf("%s: input before any \"= type\" line", where)
				}
				text := line
				if strings.HasPrefix(line, ">> ") {
					text, err = strconv.Unquote(strings.TrimSpace(line[3:]))
					if err != nil {
						return nil, fmt.Errorf("%s: %v", where, err)
					}
				}
				jc.cases = append(jc.cases, jsonCase{ID: where, Type: typ, JSON: text})
			}
		}
		out = append(out, jc)
	}
	return out, nil
}

// witnessList is rt/web/testdata/witness.txt: "json <type>" and
// "validate <class>" lines naming what the web tests need described.
type witnessList struct {
	json     []string
	validate []string
}

func readWitnessList(path string) (*witnessList, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	w := &witnessList{}
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kind, rest, _ := strings.Cut(line, " ")
		switch kind {
		case "json":
			w.json = append(w.json, strings.TrimSpace(rest))
		case "validate":
			w.validate = append(w.validate, strings.TrimSpace(rest))
		default:
			return nil, fmt.Errorf("%s:%d: want \"json <type>\" or \"validate <class>\"", path, i+1)
		}
	}
	return w, nil
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func recordProfile(a *args, profile string, lists []namedList, cases []jsonCases, witness *witnessList, graphs *graphList) (int, error) {
	app, err := start(a, profile)
	if err != nil {
		return 0, err
	}
	defer app.stop()

	var info map[string]string
	if err := app.getJSON("/__rec/info", &info); err != nil {
		return 0, err
	}
	info["profile"] = profile
	info["recorder"] = "rt/web/testdata/recorder, driven by rt/web/internal/record"
	version := strings.Split(info["boot"], ".")
	if len(version) < 2 {
		return 0, fmt.Errorf("unexpected Boot version %q", info["boot"])
	}
	line := "boot-" + version[0] + "." + version[1]

	count := 0
	webOut := filepath.Join(a.webDir, "fixtures", line, profile)
	if err := os.MkdirAll(webOut, 0o755); err != nil {
		return 0, err
	}
	for _, l := range lists {
		if !has(l.list.Profiles, profile) {
			continue
		}
		f := &fixture.File{Recorded: info}
		for i := range l.list.Requests {
			req := l.list.Requests[i]
			resp, err := fixture.Send(app.addr, &req)
			if err != nil {
				return 0, err
			}
			f.Exchange = append(f.Exchange, fixture.Exchange{Request: req, Response: *resp})
		}
		if err := fixture.Save(filepath.Join(webOut, l.name+".json"), f); err != nil {
			return 0, err
		}
		count += len(f.Exchange)
	}
	if profile == "listener" {
		if err := listenerProbes(app, filepath.Join(webOut, "probes.txt"), info); err != nil {
			return 0, err
		}
	}
	// The witness dumps the web tests build their routes' codecs and validators from.
	if err := app.postTo("/__rec/json/describe", witness.json, filepath.Join(webOut, "witness-json.json")); err != nil {
		return 0, err
	}
	if err := app.postTo("/__rec/validation/describe", witness.validate, filepath.Join(webOut, "witness-validation.json")); err != nil {
		return 0, err
	}
	if err := app.saveGet("/__rec/mvc/describe", filepath.Join(webOut, "witness-mvc.json")); err != nil {
		return 0, err
	}

	jsonOut := filepath.Join(a.jsonDir, "fixtures", line, profile)
	types := map[string]bool{}
	wrote := false
	for _, c := range cases {
		if !has(c.profiles, profile) {
			continue
		}
		if !wrote {
			if err := os.MkdirAll(jsonOut, 0o755); err != nil {
				return 0, err
			}
			wrote = true
		}
		var recorded []recordedCase
		for _, jc := range c.cases {
			types[jc.Type] = true
			body, _ := json.Marshal(map[string]string{"type": jc.Type, "jsonBase64": base64.StdEncoding.EncodeToString([]byte(jc.JSON))})
			var res struct {
				Read  json.RawMessage `json:"read"`
				Write json.RawMessage `json:"write"`
			}
			if err := app.post("/__rec/json/roundtrip", body, &res); err != nil {
				return 0, fmt.Errorf("%s: %w", jc.ID, err)
			}
			recorded = append(recorded, recordedCase{jc, res.Read, res.Write})
		}
		out := map[string]any{"recorded": info, "cases": recorded}
		if err := fixture.SaveJSON(filepath.Join(jsonOut, c.name+".json"), out); err != nil {
			return 0, err
		}
		count += len(recorded)
	}
	if has(graphs.profiles, profile) && len(graphs.names) > 0 {
		if err := os.MkdirAll(jsonOut, 0o755); err != nil {
			return 0, err
		}
		type recordedGraph struct {
			ID    string          `json:"id"`
			Graph string          `json:"graph"`
			Write json.RawMessage `json:"write"`
		}
		var recorded []recordedGraph
		for i, g := range graphs.names {
			body, _ := json.Marshal(map[string]string{"graph": g})
			var res struct {
				Write json.RawMessage `json:"write"`
			}
			if err := app.post("/__rec/json/write", body, &res); err != nil {
				return 0, fmt.Errorf("graph %s: %w", g, err)
			}
			recorded = append(recorded, recordedGraph{fmt.Sprintf("graphs.txt:%d", i+1), g, res.Write})
		}
		out := map[string]any{"recorded": info, "graphs": recorded}
		if err := fixture.SaveJSON(filepath.Join(jsonOut, "graphs.json"), out); err != nil {
			return 0, err
		}
		// The descriptors the graphs' types need.
		graphTypes := []string{"recorder.json.Cyc", "recorder.json.Node", "java.util.Map<java.lang.String,java.lang.Object>", "java.util.List<java.lang.Object>"}
		if err := app.postTo("/__rec/json/describe", graphTypes, filepath.Join(jsonOut, "witness-json.json")); err != nil {
			return 0, err
		}
		count += len(recorded)
	}
	if wrote {
		var names []string
		for t := range types {
			names = append(names, t)
		}
		sort.Strings(names)
		if err := app.postTo("/__rec/json/describe", names, filepath.Join(jsonOut, "witness-json.json")); err != nil {
			return 0, err
		}
	}
	fmt.Printf("%s %s: %d\n", line, profile, count)
	return count, nil
}

// listenerProbes records what server.port and server.address do. Every
// recorder is started with --server.address=127.0.0.1 and --server.port=P;
// the probes are whether a connection is accepted at that address and
// port, whether an HTTP request is answered there, and whether one is
// accepted on another port of that address and on the host's other
// loopback address. The ports are not recorded (they differ per run), only
// what was found.
func listenerProbes(a *app, file string, info map[string]string) error {
	host, port, err := net.SplitHostPort(a.addr)
	if err != nil {
		return err
	}
	dial := func(addr string) bool {
		c, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err != nil {
			return false
		}
		c.Close()
		return true
	}
	// A port nothing listens on: bind a free one and release it.
	l, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return err
	}
	other := l.Addr().String()
	l.Close()
	resp, err := http.Get("http://" + a.addr + "/__rec/info")
	answered := err == nil && resp.StatusCode == 200
	if err == nil {
		resp.Body.Close()
	}
	type probe struct {
		What      string `json:"what"`
		Connected bool   `json:"connected"`
		Want      bool   `json:"want"`
	}
	probes := []probe{
		{"a connection to the address and port it was given (127.0.0.1)", dial(a.addr), true},
		{"an HTTP request to the address and port it was given", answered, true},
		{"a connection to another port of that address", dial(other), false},
		{"a connection to the other loopback address ([::1]) on that port", dial(net.JoinHostPort("::1", port)), false},
	}
	return fixture.SaveJSON(file, map[string]any{"recorded": info, "probes": probes})
}

// app is one running recorder.
type app struct {
	cmd  *child.Cmd
	addr string
	// base is the address and the profile's context path: where the
	// recording endpoints are.
	base string
	log  *os.File
}

// bootMajor reads the Spring Boot major version off the recorder's
// spring-boot jar.
func bootMajor(lib string) string {
	major, _ := bootVersion(lib)
	return major
}

// bootVersion is the major and the "major.minor" of the Boot jar.
func bootVersion(lib string) (major, minor string) {
	jars, _ := filepath.Glob(filepath.Join(lib, "spring-boot-[0-9]*.jar"))
	if len(jars) == 0 {
		return "", ""
	}
	version := strings.TrimPrefix(filepath.Base(jars[0]), "spring-boot-")
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return parts[0], parts[0]
	}
	return parts[0], parts[0] + "." + parts[1]
}

// onlyHere reports whether a profile's only-boot marker admits the line of
// lib: "4" is the major, "4.1" exactly that line, "4.1+" every line from 4.1 on.
func onlyHere(marker, lib string) bool {
	major, minor := bootVersion(lib)
	if from, ok := strings.CutSuffix(marker, "+"); ok {
		var fm, fn, m, n int
		fmt.Sscanf(from, "%d.%d", &fm, &fn)
		fmt.Sscanf(minor, "%d.%d", &m, &n)
		return m > fm || m == fm && n >= fn
	}
	if strings.Contains(marker, ".") {
		return marker == minor
	}
	return marker == major
}

// onlyBoot is the "# only-boot=<major>" marker of a profile's
// properties file, "" when it has none.
func onlyBoot(a *args, profile string) string {
	data, err := os.ReadFile(filepath.Join(a.webDir, "recorder/src/main/resources/application-"+profile+".properties"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "# only-boot="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// contextPath reads server.servlet.context-path from a profile's
// properties, without its trailing slash.
func contextPath(a *args, profile string) string {
	data, err := os.ReadFile(filepath.Join(a.webDir, "recorder/src/main/resources/application-"+profile+".properties"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "server.servlet.context-path="); ok {
			return strings.TrimRight(v, "/")
		}
	}
	return ""
}

func start(a *args, profile string) (*app, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	logDir := a.logDir
	if logDir == "" {
		logDir = os.TempDir()
	}
	logFile, err := os.Create(filepath.Join(logDir, "recorder-"+profile+".log"))
	if err != nil {
		return nil, err
	}
	argv := []string{
		// The JVM's own defaults leak into a few behaviours (message
		// language, Date.toString); pin them so a recording does not
		// depend on the machine.
		"-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US",
		"-cp", filepath.Join(a.lib, "*"), "recorder.App",
		"--server.address=127.0.0.1", "--server.port=" + strconv.Itoa(port),
	}
	if profile != "default" {
		argv = append(argv, "--spring.profiles.active="+profile)
	}
	cmd := child.Command("java", argv...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ap := &app{cmd: cmd, addr: "127.0.0.1:" + strconv.Itoa(port), log: logFile}
	ap.base = ap.addr + contextPath(a, profile)
	// A recorder that exits during its start is a start that failed: do
	// not wait for it.
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	// A busy machine starts a JVM slowly: Boot has taken well over a minute.
	deadline := time.Now().Add(5 * time.Minute)
	for {
		resp, err := http.Get("http://" + ap.base + "/__rec/info")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return ap, nil
			}
		}
		select {
		case <-exited:
			ap.log.Close()
			return nil, fmt.Errorf("the recorder exited during its start; see %s", logFile.Name())
		default:
		}
		if time.Now().After(deadline) {
			ap.stop()
			return nil, fmt.Errorf("the recorder did not start; see %s", logFile.Name())
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (a *app) stop() {
	_ = a.cmd.Kill()
	a.log.Close()
}

func (a *app) getJSON(path string, v any) error {
	resp, err := http.Get("http://" + a.base + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(v)
}

func (a *app) post(path string, body []byte, v any) error {
	resp, err := http.Post("http://"+a.base+path, "text/plain", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s: %s", path, resp.Status, data)
	}
	return json.Unmarshal(data, v)
}

// postTo posts list as JSON and saves the response body verbatim.
func (a *app) postTo(path string, list []string, file string) error {
	if list == nil {
		list = []string{}
	}
	body, _ := json.Marshal(list)
	resp, err := http.Post("http://"+a.base+path, "text/plain", bytes.NewReader(body))
	if err != nil {
		return err
	}
	return save(path, resp, file)
}

func (a *app) saveGet(path, file string) error {
	resp, err := http.Get("http://" + a.base + path)
	if err != nil {
		return err
	}
	return save(path, resp, file)
}

func save(path string, resp *http.Response, file string) error {
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s: %s", path, resp.Status, data)
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

// graphList is rt/json/testdata/graphs.txt: the names of the object
// graphs the recorder builds itself (they cannot come from JSON) and
// writes, to record how Jackson fails or succeeds.
type graphList struct {
	profiles []string
	names    []string
}

func readGraphs(path string) (*graphList, error) {
	g := &graphList{profiles: []string{"default"}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &graphList{}, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "", strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "@@ profiles="):
			g.profiles = strings.Split(strings.TrimPrefix(line, "@@ profiles="), ",")
		default:
			g.names = append(g.names, line)
		}
	}
	return g, nil
}
