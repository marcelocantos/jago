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
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/marcelocantos/jago/docs/reviews/rt-web/fixture"
)

func cmdRecord(argv []string) error {
	fs := flag.NewFlagSet("record", flag.ExitOnError)
	lib := fs.String("lib", "", "installDist lib directory")
	root := fs.String("root", reviewRoot(), "review directory")
	profiles := fs.String("profiles", "", "comma-separated profile filter")
	logDir := fs.String("log", "", "log directory")
	fs.Parse(argv)
	if *lib == "" {
		return fmt.Errorf("-lib is required")
	}
	return record(*lib, *root, *profiles, *logDir)
}

type jsonCase struct {
	ID, Type, JSON string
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

type namedList struct {
	name string
	list *fixture.List
}

type caseFile struct {
	name     string
	profiles []string
	cases    []jsonCase
}

func record(lib, root, only, logDir string) error {
	lists, err := readLists(filepath.Join(root, "requests"))
	if err != nil {
		return err
	}
	cases, err := readCases(filepath.Join(root, "cases"))
	if err != nil {
		return err
	}
	jsonNames, validate, err := readWitness(filepath.Join(root, "witness.txt"))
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
	var order []string
	for p := range profiles {
		order = append(order, p)
	}
	sort.Strings(order)
	if only != "" {
		order = strings.Split(only, ",")
	}
	major := bootMajor(lib)
	var failed []string
	total := 0
	for _, profile := range order {
		n, err := recordProfile(lib, root, logDir, major, profile, lists, cases, jsonNames, validate)
		if err != nil {
			fmt.Fprintf(os.Stderr, "record: profile %s: %v\n", profile, err)
			failed = append(failed, profile)
			continue
		}
		total += n
	}
	fmt.Printf("recorded %d exchanges and cases\n", total)
	if len(failed) > 0 {
		return fmt.Errorf("profiles not recorded: %s", strings.Join(failed, ", "))
	}
	return nil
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

func readCases(dir string) ([]caseFile, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []caseFile
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		jc := caseFile{name: strings.TrimSuffix(filepath.Base(p), ".txt"), profiles: []string{"default"}}
		typ := ""
		for i, line := range strings.Split(string(data), "\n") {
			line = strings.TrimRight(line, "\r")
			switch {
			case strings.TrimSpace(line) == "", strings.HasPrefix(line, "#"):
			case strings.HasPrefix(line, "@@ profiles="):
				jc.profiles = strings.Split(strings.TrimPrefix(line, "@@ profiles="), ",")
			case strings.HasPrefix(line, "= "):
				typ = strings.TrimSpace(line[2:])
			default:
				if typ == "" {
					return nil, fmt.Errorf("%s:%d: input before any type", p, i+1)
				}
				text := line
				if strings.HasPrefix(line, ">> ") {
					text, err = strconv.Unquote(strings.TrimSpace(line[3:]))
					if err != nil {
						return nil, err
					}
				}
				jc.cases = append(jc.cases, jsonCase{ID: fmt.Sprintf("%s:%d", filepath.Base(p), i+1), Type: typ, JSON: text})
			}
		}
		out = append(out, jc)
	}
	return out, nil
}

func readWitness(path string) (jsonNames, validate []string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kind, rest, _ := strings.Cut(line, " ")
		switch kind {
		case "json":
			jsonNames = append(jsonNames, strings.TrimSpace(rest))
		case "validate":
			validate = append(validate, strings.TrimSpace(rest))
		default:
			return nil, nil, fmt.Errorf("%s: bad witness line %q", path, line)
		}
	}
	return jsonNames, validate, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func recordProfile(lib, root, logDir, major, profile string, lists []namedList, cases []caseFile, witnessJSON, witnessVal []string) (int, error) {
	app, err := startJava(lib, root, logDir, profile)
	if err != nil {
		return 0, err
	}
	defer app.stop()
	var info map[string]string
	if err := app.getJSON("/__rec/info", &info); err != nil {
		return 0, err
	}
	info["profile"] = profile
	info["recorder"] = "docs/reviews/rt-web review application"
	version := strings.Split(info["boot"], ".")
	if len(version) < 2 {
		return 0, fmt.Errorf("boot version %q", info["boot"])
	}
	if major != "" && version[0] != major {
		return 0, fmt.Errorf("lib is Boot %s, process is %s", major, info["boot"])
	}
	line := "boot-" + version[0] + "." + version[1]
	webOut := filepath.Join(root, "fixtures", line, profile)
	if err := os.MkdirAll(webOut, 0o755); err != nil {
		return 0, err
	}
	count := 0
	for _, l := range lists {
		if !contains(l.list.Profiles, profile) {
			continue
		}
		f := &fixture.File{Recorded: info}
		for i := range l.list.Requests {
			req := l.list.Requests[i]
			resp, err := fixture.Send(app.addr, &req)
			if err != nil {
				return 0, fmt.Errorf("%s: %w", req.ID, err)
			}
			f.Exchange = append(f.Exchange, fixture.Exchange{Request: req, Response: *resp})
		}
		if err := fixture.Save(filepath.Join(webOut, l.name+".json"), f); err != nil {
			return 0, err
		}
		count += len(f.Exchange)
	}
	if err := app.postTo("/__rec/json/describe", witnessJSON, filepath.Join(webOut, "witness-json.json")); err != nil {
		return 0, err
	}
	if err := app.postTo("/__rec/validation/describe", witnessVal, filepath.Join(webOut, "witness-validation.json")); err != nil {
		return 0, err
	}
	if err := app.saveGet("/__rec/mvc/describe", filepath.Join(webOut, "witness-mvc.json")); err != nil {
		return 0, err
	}
	jsonOut := filepath.Join(root, "jsonfix", line, profile)
	types := map[string]bool{}
	wrote := false
	for _, c := range cases {
		if !contains(c.profiles, profile) {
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
		if err := fixture.SaveJSON(filepath.Join(jsonOut, c.name+".json"), map[string]any{"recorded": info, "cases": recorded}); err != nil {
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

func bootMajor(lib string) string {
	jars, _ := filepath.Glob(filepath.Join(lib, "spring-boot-[0-9]*.jar"))
	if len(jars) == 0 {
		return ""
	}
	version := strings.TrimPrefix(filepath.Base(jars[0]), "spring-boot-")
	major, _, _ := strings.Cut(version, ".")
	return major
}

func contextPath(root, profile string) string {
	data, err := os.ReadFile(filepath.Join(root, "app", "src", "main", "resources", "application-"+profile+".properties"))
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

type javaApp struct {
	cmd  *exec.Cmd
	addr string
	base string
	log  *os.File
}

func startJava(lib, root, logDir, profile string) (*javaApp, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if logDir == "" {
		logDir = os.TempDir()
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, err
	}
	logFile, err := os.Create(filepath.Join(logDir, "review-"+profile+".log"))
	if err != nil {
		return nil, err
	}
	argv := []string{
		"-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US",
		"-cp", filepath.Join(lib, "*"), "review.App",
		"--server.address=127.0.0.1", "--server.port=" + strconv.Itoa(port),
	}
	if profile != "default" {
		argv = append(argv, "--spring.profiles.active="+profile)
	}
	cmd := exec.Command("java", argv...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ap := &javaApp{cmd: cmd, addr: "127.0.0.1:" + strconv.Itoa(port), log: logFile}
	ap.base = ap.addr + contextPath(root, profile)
	deadline := time.Now().Add(90 * time.Second)
	for {
		resp, err := http.Get("http://" + ap.base + "/__rec/info")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return ap, nil
			}
		}
		if time.Now().After(deadline) {
			ap.stop()
			tail, _ := os.ReadFile(logFile.Name())
			if len(tail) > 4000 {
				tail = tail[len(tail)-4000:]
			}
			return nil, fmt.Errorf("review app did not start; see %s\n%s", logFile.Name(), tail)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (a *javaApp) stop() {
	if a.cmd.Process != nil {
		_ = a.cmd.Process.Kill()
		_, _ = a.cmd.Process.Wait()
	}
	a.log.Close()
}

func (a *javaApp) getJSON(path string, v any) error {
	resp, err := http.Get("http://" + a.base + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(v)
}

func (a *javaApp) post(path string, body []byte, v any) error {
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

func (a *javaApp) postTo(path string, list []string, file string) error {
	if list == nil {
		list = []string{}
	}
	body, _ := json.Marshal(list)
	resp, err := http.Post("http://"+a.base+path, "text/plain", bytes.NewReader(body))
	if err != nil {
		return err
	}
	return saveBody(path, resp, file)
}

func (a *javaApp) saveGet(path, file string) error {
	resp, err := http.Get("http://" + a.base + path)
	if err != nil {
		return err
	}
	return saveBody(path, resp, file)
}

func saveBody(path string, resp *http.Response, file string) error {
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s: %s", path, resp.Status, truncate(data))
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

func truncate(b []byte) string {
	if len(b) > 800 {
		return string(b[:800])
	}
	return string(b)
}
