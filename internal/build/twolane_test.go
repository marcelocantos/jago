// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func waitPort(t *testing.T, port int, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			c.Close()
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("nothing listens on %d after %v", port, limit)
}

func get(t *testing.T, port int, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// An emitted two-lane binary in front of the live JVM answers one
// operation itself and proxies the other (third web review, finding
// 8): GET /greeting is converted, GET /env stays on Java and must reach
// the JVM through rt/web's proxy, which needs the connections accepted
// through web.Listen. Both answers are compared with the JVM's own.
func TestTwoLaneBinaryProxiesTheJavaLane(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	home, err := java21()
	if err != nil {
		t.Fatal(err)
	}
	m, _ := manifest(t, seed.jar, decisionsFile(""))
	res, err := Build(m, &Options{Version: "test", Provisional: true})
	if err != nil {
		t.Fatal(err)
	}
	javaPort, goPort := freePort(t), freePort(t)
	java := exec.Command(filepath.Join(home, "bin", "java"), "-jar", seed.jar, fmt.Sprintf("--server.port=%d", javaPort))
	java.Dir = t.TempDir()
	if err := java.Start(); err != nil {
		t.Fatal(err)
	}
	defer java.Process.Kill()
	waitPort(t, javaPort, 3*time.Minute)
	bin := exec.Command(res.Binary, fmt.Sprintf("--server.port=%d", goPort), fmt.Sprintf("--jago.upstream.url=http://127.0.0.1:%d", javaPort))
	bin.Dir = t.TempDir()
	bin.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	var stderr strings.Builder
	bin.Stderr = &stderr
	if err := bin.Start(); err != nil {
		t.Fatal(err)
	}
	defer bin.Process.Kill()
	waitPort(t, goPort, time.Minute)
	for _, path := range []string{"/greeting?name=lanes", "/env"} {
		js, jb := get(t, javaPort, path)
		gs, gb := get(t, goPort, path)
		if js != gs || jb != gb {
			t.Errorf("%s: JVM %d %q, Go %d %q\n%s", path, js, jb, gs, gb, stderr.String())
		}
	}
}

// The emitted startup gives the web pack the environment's keys, so a
// map-shaped property the pack refuses by name is refused (third web
// review, finding 9); here a Jackson write feature set through its map
// key (the review used a read feature and a media-type mapping).
func TestEmittedStartupSeesMapShapedKeys(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	m, _ := manifest(t, seed.jar, decisionsFile(""))
	res, err := Build(m, &Options{Version: "test", Provisional: true})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(res.Binary, "--server.port=0", "--spring.jackson.json.write.escape-non-ascii=true")
	cmd.Dir = t.TempDir()
	done := make(chan struct{})
	go func() {
		select {
		case <-done:
		case <-time.After(2 * time.Minute):
			cmd.Process.Kill()
		}
	}()
	out, err := cmd.CombinedOutput()
	close(done)
	if err == nil || !strings.Contains(string(out), "spring.jackson.json.write") {
		t.Errorf("a map-shaped key the pack refuses started: %v\n%s", err, out)
	}
}

// Facts without the message converter inventory stop the build (third
// web review, finding 7). A converter the web pack does not model no
// longer stops it: the binary starts with the converter plan, forwards
// to Java a request that converter may write (a 501 naming it with no
// Java service), and serves it in Go once the witness records that the
// converter cannot write the handler's type (rt/web W42, W46).
func TestConverterInventoryIsRequiredAndChecked(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	data, err := os.ReadFile(filepath.Join(seed.facts, "default.json"))
	if err != nil {
		t.Fatal(err)
	}
	var facts map[string]any
	if err := json.Unmarshal(data, &facts); err != nil {
		t.Fatal(err)
	}
	mvc := facts["mvc"].(map[string]any)
	if _, ok := mvc["messageConverters"]; !ok {
		t.Fatal("the witness recorded no message converters")
	}
	// The witness records what Spring's converters say of the handler's
	// types: Jackson writes the Greeting as JSON, the String converter
	// does not write it (rt/web W46).
	facts2 := map[string]string{}
	for _, c := range mvc["messageConverters"].([]any) {
		cm := c.(map[string]any)
		if w, ok := cm["canWrite"].(map[string]any)["seed.web.Greeting"].(map[string]any); ok {
			facts2[cm["class"].(string)] = fmt.Sprint(w["supported"], w["mediaTypes"])
		}
	}
	if got := facts2["org.springframework.http.converter.json.JacksonJsonHttpMessageConverter"]; !strings.HasPrefix(got, "true [application/json") {
		t.Errorf("Jackson's canWrite of seed.web.Greeting: %q (all: %v)", got, facts2)
	}
	if got := facts2["org.springframework.http.converter.StringHttpMessageConverter"]; got != "false []" {
		t.Errorf("the String converter's canWrite of seed.web.Greeting: %q", got)
	}
	write := func(edit func(map[string]any)) string {
		var f map[string]any
		json.Unmarshal(data, &f)
		edit(f["mvc"].(map[string]any))
		dir := t.TempDir()
		out, _ := json.Marshal(f)
		os.WriteFile(filepath.Join(dir, "default.json"), out, 0o644)
		return dir
	}
	m, _ := manifest(t, seed.jar, decisionsFile(""))
	m.Facts = write(func(mvc map[string]any) { delete(mvc, "messageConverters") })
	if _, err := Build(m, &Options{Version: "test", Provisional: true, NoCheck: true}); err == nil || !strings.Contains(err.Error(), "record no message converters") {
		t.Errorf("facts without the inventory: %v", err)
	}
	xml := func(facts map[string]any) func(mvc map[string]any) {
		return func(mvc map[string]any) {
			c := map[string]any{"class": "org.springframework.http.converter.xml.MappingJackson2XmlHttpMessageConverter", "mediaTypes": []any{"application/xml"}}
			if facts != nil {
				c["canWrite"] = facts
			}
			mvc["messageConverters"] = append(mvc["messageConverters"].([]any), c)
		}
	}
	ask := func(facts map[string]any) (int, string) {
		m, _ := manifest(t, seed.jar, decisionsFile(""))
		m.Facts = write(xml(facts))
		res, err := Build(m, &Options{Version: "test", Provisional: true})
		if err != nil {
			t.Fatalf("an unmodelled converter stopped the build: %v", err)
		}
		port := freePort(t)
		bin := exec.Command(res.Binary, fmt.Sprintf("--server.port=%d", port))
		bin.Dir = t.TempDir()
		bin.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
		if err := bin.Start(); err != nil {
			t.Fatal(err)
		}
		defer bin.Process.Kill()
		waitPort(t, port, time.Minute)
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/greeting?name=x", port), nil)
		req.Header.Set("Accept", "application/xml")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.Header.Get("X-Jago-Not-Converted") == "" {
			return resp.StatusCode, ""
		}
		return resp.StatusCode, string(body)
	}
	if status, why := ask(nil); status != http.StatusNotImplemented || !strings.Contains(why, "MappingJackson2XmlHttpMessageConverter") {
		t.Errorf("Accept: application/xml with no facts: %d %q, want a 501 whose body names the converter", status, why)
	}
	if status, why := ask(map[string]any{"seed.web.Greeting": map[string]any{"supported": false, "mediaTypes": []any{}}}); status == http.StatusNotImplemented || why != "" {
		t.Errorf("Accept: application/xml when the converter cannot write the type: %d %q, want an answer from Go", status, why)
	}
}

var adviceSeed seedVariant

// TestProblemDetailEntityFromAdvice: an exception handler returning
// ResponseEntity<ProblemDetail> is written by rt/web itself, with no
// JSON description of ProblemDetail (petclinic's advice panicked at
// startup asking for one). The advice variant's GET /fail, answered by
// the advice, is compared with the JVM's.
func TestProblemDetailEntityFromAdvice(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	adviceSeed.build(t, "advice")
	home, err := java21()
	if err != nil {
		t.Fatal(err)
	}
	root, _ := filepath.Abs(filepath.Join("testdata", "seedapp", "src", "advice", "java"))
	variant := func(dec string) *Manifest {
		m, _ := manifest(t, adviceSeed.jar, dec)
		m.Facts = adviceSeed.facts
		m.SourceRoots = append(m.SourceRoots, root)
		return m
	}
	// The advice is in every operation's closure: GET /env's keep
	// decision takes the fingerprint its question has here.
	_, err = Build(variant(decisionsFile("")), &Options{Version: "test", Provisional: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) || questionByID(qe.Questions, "op:GET /env") == nil {
		t.Fatalf("want the GET /env question, got %v", err)
	}
	dec := strings.Replace(decisionsFile(""), seed.envFP, questionByID(qe.Questions, "op:GET /env").Fingerprint, 1)
	res, err := Build(variant(dec), &Options{Version: "test", Provisional: true})
	if err != nil {
		t.Fatal(err)
	}
	converted := false
	for _, op := range res.State.Plan.Operations {
		converted = converted || (op.Name == "GET /fail" && op.Lane == "go")
	}
	if !converted {
		t.Fatalf("GET /fail did not convert: %+v", res.State.Plan.Operations)
	}
	javaPort, goPort := freePort(t), freePort(t)
	java := exec.Command(filepath.Join(home, "bin", "java"), "-jar", adviceSeed.jar, fmt.Sprintf("--server.port=%d", javaPort))
	java.Dir = t.TempDir()
	if err := java.Start(); err != nil {
		t.Fatal(err)
	}
	defer java.Process.Kill()
	waitPort(t, javaPort, 3*time.Minute)
	bin := exec.Command(res.Binary, fmt.Sprintf("--server.port=%d", goPort))
	bin.Dir = t.TempDir()
	bin.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	var stderr strings.Builder
	bin.Stderr = &stderr
	if err := bin.Start(); err != nil {
		t.Fatal(err)
	}
	defer bin.Process.Kill()
	waitPort(t, goPort, time.Minute)
	for _, path := range []string{"/fail", "/fail?why=other"} {
		js, jb := get(t, javaPort, path)
		gs, gb := get(t, goPort, path)
		if js != gs || jb != gb {
			t.Errorf("%s: JVM %d %q, Go %d %q\n%s", path, js, jb, gs, gb, stderr.String())
		}
	}
}
