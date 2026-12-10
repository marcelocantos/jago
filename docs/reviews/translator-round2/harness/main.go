//go:build jagoreview

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command reviewrun records round-2 held-out Java programs on the JVM,
// translates them with the frozen jago checkout, builds the Go and
// compares stdout and exit status. It does not modify the translator.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
)

const testModule = "jagoreview"

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: reviewrun <cases-dir> <repo-root> <out-dir>")
		os.Exit(2)
	}
	casesDir, repo, out := os.Args[1], os.Args[2], os.Args[3]
	if err := run(casesDir, repo, out); err != nil {
		fmt.Fprintln(os.Stderr, "reviewrun:", err)
		os.Exit(1)
	}
}

type diag struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Method  string `json:"method"`
	Text    string `json:"text"`
}

type caseResult struct {
	Name        string `json:"name"`
	Outcome     string `json:"outcome"`
	JVMExit     int    `json:"jvm_exit"`
	GoExit      int    `json:"go_exit"`
	JVMStdout   string `json:"jvm_stdout"`
	GoStdout    string `json:"go_stdout"`
	JVMStderr   string `json:"jvm_stderr"`
	GoStderr    string `json:"go_stderr"`
	Diagnostics []diag `json:"diagnostics"`
	BuildError  string `json:"build_error,omitempty"`
	Determinism string `json:"determinism"`
	NotEmitted  string `json:"not_emitted,omitempty"`
	Note        string `json:"note,omitempty"`
}

func run(casesDir, repo, out string) error {
	names, err := caseNames(casesDir)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("no cases in %s", casesDir)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return err
	}
	java, err := jdk.Tool("java")
	if err != nil {
		return err
	}
	ver, _ := exec.Command(java, "-version").CombinedOutput()
	fmt.Fprintf(os.Stderr, "jvm: %s", firstLine(string(ver)))
	fmt.Fprintf(os.Stderr, "cases: %d\n", len(names))

	work := os.Getenv("JAGO_REVIEW_WORK")
	if work == "" {
		var err error
		work, err = os.MkdirTemp("", "jago-review-r2-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(work)
	} else if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "work: %s\n", work)

	jvmOut := map[string]caseResult{}
	if err := recordJVM(javac, java, casesDir, names, work, jvmOut); err != nil {
		return err
	}

	src := filepath.Join(work, "src")
	for _, n := range names {
		if err := copyTree(filepath.Join(casesDir, n), filepath.Join(src, "cases", n), ".java"); err != nil {
			return err
		}
	}
	trees := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{src},
		OutDir:      trees,
		WorkDir:     filepath.Join(work, "javac"),
	})
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	if len(sum.Unresolved) > 0 {
		return fmt.Errorf("unresolved: %v", sum.Unresolved)
	}
	units, err := frontend.Load(trees)
	if err != nil {
		return err
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), nil)
	if err != nil {
		return err
	}
	m := model.Build(app, units)
	pm, err := packs.LoadModel()
	if err != nil {
		return err
	}

	root := filepath.Join(work, "mod")
	if err := writeModule(root, repo); err != nil {
		return err
	}
	results := map[string]*translate.Result{}
	det := map[string]string{}
	for _, name := range names {
		classes, err := requested(m, casesDir, name)
		if err != nil {
			return err
		}
		args := &translate.Args{Model: m, Packs: pm, Module: testModule, Classes: classes}
		a, err := translate.Translate(args)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		b, err := translate.Translate(args)
		if err != nil {
			return fmt.Errorf("%s second: %w", name, err)
		}
		det[name] = "same"
		if !sameResult(a, b) {
			det[name] = "differ"
		}
		if err := emitCase(root, name, a); err != nil {
			return err
		}
		results[name] = a
	}

	bin := filepath.Join(work, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	buildErr := map[string]string{}
	if outb, err := goCmd(root, "build", "-o", bin+string(os.PathSeparator), "./cases/..."); err != nil {
		fmt.Fprintf(os.Stderr, "corpus build failed, building case by case\n%s\n", outb)
		for _, name := range names {
			if out2, err2 := goCmd(root, "build", "-o", filepath.Join(bin, name), "./cases/"+name); err2 != nil {
				buildErr[name] = out2
			}
		}
		if len(buildErr) == 0 {
			return fmt.Errorf("go build failed for the corpus but for no single case: %w\n%s", err, outb)
		}
	}

	var rows []caseResult
	counts := map[string]int{}
	for _, name := range names {
		row := jvmOut[name]
		row.Name = name
		row.Determinism = det[name]
		res := results[name]
		for _, d := range res.Diagnostics {
			row.Diagnostics = append(row.Diagnostics, diag{
				File: d.File, Line: d.Line, Kind: d.Kind, Message: d.Message, Method: d.Method, Text: d.String(),
			})
		}
		row.NotEmitted = strings.Join(res.NotEmitted, ",")
		if msg, bad := buildErr[name]; bad {
			row.Outcome = "BUILD_FAILURE"
			row.BuildError = msg
		} else if mainStubbed(res, name) {
			row.Outcome = "REFUSED"
			row.Note = "main not emitted"
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			cmd := exec.CommandContext(ctx, filepath.Join(bin, name))
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			runErr := cmd.Run()
			cancel()
			row.GoStdout = stdout.String()
			row.GoStderr = stderr.String()
			if ctx.Err() == context.DeadlineExceeded {
				row.Outcome = "HANG"
			} else if runErr != nil {
				if ee, ok := runErr.(*exec.ExitError); ok {
					row.GoExit = ee.ExitCode()
				} else {
					row.Outcome = "CRASH"
					row.Note = runErr.Error()
				}
			}
			if row.Outcome == "" {
				if strings.Contains(row.GoStderr, "NotTranslated") {
					row.Outcome = "REFUSED"
					row.Note = "NotTranslated at run time"
				} else if row.GoStdout != row.JVMStdout || row.GoExit != row.JVMExit {
					row.Outcome = "MISMATCH"
				} else if len(row.Diagnostics) > 0 {
					row.Outcome = "REFUSED"
					row.Note = "main matched; other methods diagnosed"
				} else {
					row.Outcome = "MATCH"
				}
			}
		}
		if row.Determinism == "differ" && row.Outcome == "MATCH" {
			row.Note = strings.TrimSpace(row.Note + " determinism differs")
		}
		counts[row.Outcome]++
		rows = append(rows, row)
		fmt.Fprintf(os.Stderr, "%s %s diags=%d\n", row.Outcome, name, len(row.Diagnostics))
		writeCaseFiles(out, row)
	}
	buf, err := json.MarshalIndent(struct {
		Counts []kv         `json:"counts"`
		Cases  []caseResult `json:"cases"`
	}{Counts: countList(counts), Cases: rows}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "results.json"), buf, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "counts: %s\n", countList(counts))
	return nil
}

type kv struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func countList(m map[string]int) []kv {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var out []kv
	for _, k := range ks {
		out = append(out, kv{k, m[k]})
	}
	return out
}

func writeCaseFiles(out string, row caseResult) {
	dir := filepath.Join(out, row.Name)
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "jvm.stdout"), []byte(row.JVMStdout), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "jvm.stderr"), []byte(row.JVMStderr), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "jvm.exit"), []byte(fmt.Sprintf("%d\n", row.JVMExit)), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "go.stdout"), []byte(row.GoStdout), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "go.stderr"), []byte(row.GoStderr), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "outcome.txt"), []byte(row.Outcome+"\n"), 0o644)
	var b strings.Builder
	for _, d := range row.Diagnostics {
		fmt.Fprintf(&b, "%s\n", d.Text)
	}
	_ = os.WriteFile(filepath.Join(dir, "diagnostics.txt"), []byte(b.String()), 0o644)
	if row.BuildError != "" {
		_ = os.WriteFile(filepath.Join(dir, "build_error.txt"), []byte(row.BuildError), 0o644)
	}
}

func mainStubbed(res *translate.Result, name string) bool {
	if res == nil || res.Symbols == nil || res.Symbols.Methods == nil {
		return true
	}
	key := "cases/" + name + "/Main.main([Ljava/lang/String;)V"
	for _, n := range res.NotEmitted {
		if n == key {
			return true
		}
	}
	if sym, ok := res.Symbols.Methods[key]; ok && sym.Stub {
		return true
	}
	return false
}

func sameResult(a, b *translate.Result) bool {
	if len(a.Files) != len(b.Files) {
		return false
	}
	for k, v := range a.Files {
		if !bytes.Equal(v, b.Files[k]) {
			return false
		}
	}
	return fmt.Sprint(a.Diagnostics) == fmt.Sprint(b.Diagnostics)
}

func requested(m *model.Model, casesDir, name string) ([]string, error) {
	req := filepath.Join(casesDir, name, "request.txt")
	if data, err := os.ReadFile(req); err == nil {
		var out []string
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				out = append(out, line)
			}
		}
		return out, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	prefix := "cases/" + name + "/"
	var out []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, prefix) && m.Classes[n].Tree != nil {
			out = append(out, n)
		}
	}
	return out, nil
}

func recordJVM(javac, javaBin, casesDir string, names []string, work string, into map[string]caseResult) error {
	var sources []string
	for _, n := range names {
		s, err := javaFiles(filepath.Join(casesDir, n))
		if err != nil {
			return err
		}
		sources = append(sources, s...)
	}
	classes := filepath.Join(work, "jvmclasses")
	argv := append([]string{"-g", "-parameters", "-encoding", "UTF-8", "-nowarn", "-d", classes}, sources...)
	if out, err := exec.Command(javac, argv...).CombinedOutput(); err != nil {
		return fmt.Errorf("javac: %w\n%s", err, out)
	}
	for _, n := range names {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cmd := exec.CommandContext(ctx, javaBin, "-cp", classes, "cases."+n+".Main")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		cmd.Env = append(os.Environ(), "TZ=UTC", "JAVA_TOOL_OPTIONS=-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8")
		exit := 0
		err := cmd.Run()
		cancel()
		if ctx.Err() == context.DeadlineExceeded {
			into[n] = caseResult{JVMExit: -1, JVMStdout: stdout.String(), JVMStderr: stderr.String() + "\nJVM_HANG\n"}
			fmt.Fprintf(os.Stderr, "jvm hang %s\n", n)
			continue
		}
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				exit = ee.ExitCode()
			} else {
				return fmt.Errorf("%s jvm: %w", n, err)
			}
		}
		into[n] = caseResult{JVMExit: exit, JVMStdout: stdout.String(), JVMStderr: stderr.String()}
	}
	return nil
}

func emitCase(root, name string, res *translate.Result) error {
	dir := filepath.Join(root, "cases", name)
	if err := os.MkdirAll(filepath.Join(dir, "app"), 0o755); err != nil {
		return err
	}
	for file, src := range res.Files {
		if err := os.WriteFile(filepath.Join(dir, "app", file), src, 0o644); err != nil {
			return err
		}
	}
	key := "cases/" + name + "/Main.main([Ljava/lang/String;)V"
	if res.Symbols == nil || res.Symbols.Methods == nil {
		main := "package main\nfunc main() { println(\"NO_MAIN_SYMBOL\") }\n"
		return os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644)
	}
	sym, ok := res.Symbols.Methods[key]
	if !ok {
		// Refused before a symbol exists: still emit a main that reports it.
		main := "package main\nfunc main() { println(\"NO_MAIN_SYMBOL\") }\n"
		return os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644)
	}
	call := sym.GoName + "([]string{})"
	if sym.Thread {
		call = sym.GoName + "(th, []string{})"
	}
	entry := "package app\n\nimport \"" + testModule + "/rt/java\"\n\nfunc JagoMain() {\n\tjava.RunMainThread(func(th *java.Thread) { " + call + " })\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "app", "zz_entry.go"), []byte(entry), 0o644); err != nil {
		return err
	}
	main := "package main\n\nimport app \"" + testModule + "/cases/" + name + "/app\"\n\nfunc main() { app.JagoMain() }\n"
	return os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644)
}

func writeModule(root, repo string) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+testModule+"\n\ngo 1.24\n"), 0o644); err != nil {
		return err
	}
	return copyTree(filepath.Join(repo, "rt", "java"), filepath.Join(root, "rt", "java"), ".go")
}

func goCmd(dir string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func caseNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			if _, err := os.Stat(filepath.Join(dir, e.Name(), "Main.java")); err == nil {
				names = append(names, e.Name())
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

func javaFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".java") {
			out = append(out, p)
		}
		return err
	})
	sort.Strings(out)
	return out, err
}

func copyTree(from, to, suffix string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, suffix) || strings.HasSuffix(p, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i+1]
	}
	return s + "\n"
}
