//go:build ignore

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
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

type CaseReport struct {
	Name        string   `json:"name"`
	Outcome     string   `json:"outcome"` // MATCH, REFUSED, MISMATCH, BUILD_FAILURE, CRASH, HANG, JVM_FAIL
	JVMExit     int      `json:"jvm_exit"`
	GoExit      int      `json:"go_exit"`
	Diagnostics []string `json:"diagnostics,omitempty"`
	NotEmitted  []string `json:"not_emitted,omitempty"`
	Tainted     []string `json:"tainted,omitempty"`
	Detail      string   `json:"detail,omitempty"`
	JVMDuration string   `json:"jvm_duration,omitempty"`
	GoDuration  string   `json:"go_duration,omitempty"`
}

func main() {
	mode := flag.String("mode", "heldout", "heldout | refusals | determinism | threadtoken | decisions")
	casesDir := flag.String("dir", "docs/reviews/translator/heldout", "directory of cases")
	scratchDir := flag.String("scratch", "", "scratch directory (required)")
	outJSON := flag.String("out", "", "path to write JSON report")
	flag.Parse()

	if *scratchDir == "" {
		fmt.Fprintln(os.Stderr, "-scratch is required")
		os.Exit(1)
	}
	if err := os.MkdirAll(*scratchDir, 0o755); err != nil {
		fatal(err)
	}

	switch *mode {
	case "heldout":
		runHeldout(*casesDir, *scratchDir, *outJSON, true)
	case "decisions":
		runHeldout(*casesDir, *scratchDir, *outJSON, true)
	case "refusals":
		runRefusals(*casesDir, *scratchDir, *outJSON)
	case "determinism":
		runDeterminism(*casesDir, *scratchDir)
	case "threadtoken":
		runThreadToken(*casesDir, *scratchDir)
	case "shells":
		runShells(*casesDir, *scratchDir)
	default:
		fatal(fmt.Errorf("unknown mode: %s", *mode))
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "harness:", err)
	os.Exit(1)
}

func listCases(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		fatal(err)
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
	return names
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

func classesOf(m *model.Model, pkg string) []string {
	var out []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, pkg+"/") && m.Classes[n].Tree != nil {
			out = append(out, n)
		}
	}
	return out
}

func exportCases(work, casesDir string, names []string) (*model.Model, error) {
	src := filepath.Join(work, "src")
	_ = os.RemoveAll(src)
	for _, n := range names {
		if err := copyTree(filepath.Join(casesDir, n), filepath.Join(src, "cases", n), ".java"); err != nil {
			return nil, err
		}
	}
	out := filepath.Join(work, "trees")
	_ = os.RemoveAll(out)
	jwork := filepath.Join(work, "javac")
	_ = os.RemoveAll(jwork)
	sum, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{src},
		OutDir:      out,
		WorkDir:     jwork,
	})
	if err != nil {
		return nil, err
	}
	if len(sum.Unresolved) > 0 {
		fmt.Fprintf(os.Stderr, "WARNING: javac left %d unresolved expressions: %v\n", len(sum.Unresolved), sum.Unresolved)
	}
	units, err := frontend.Load(out)
	if err != nil {
		return nil, err
	}
	app, err := appjar.Load(filepath.Join(jwork, "classes"), nil)
	if err != nil {
		return nil, err
	}
	return model.Build(app, units), nil
}

func runJVM(classesDir, name string) (stdout, stderr []byte, exitCode int, dur time.Duration, timedOut bool, err error) {
	java, err := jdk.Tool("java")
	if err != nil {
		return nil, nil, -1, 0, false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := time.Now()
	cmd := exec.CommandContext(ctx, java, "-cp", classesDir, "cases."+name+".Main")
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
	cmd.Env = append(os.Environ(), "TZ=UTC", "JAVA_TOOL_OPTIONS=-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8")
	runErr := cmd.Run()
	dur = time.Since(start)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return outBuf.Bytes(), errBuf.Bytes(), -1, dur, true, nil
	}
	exitCode = 0
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			return outBuf.Bytes(), errBuf.Bytes(), -1, dur, false, runErr
		}
	}
	return outBuf.Bytes(), errBuf.Bytes(), exitCode, dur, false, nil
}

func runHeldout(casesDir, scratchDir, outJSON string, saveArtifacts bool) {
	names := listCases(casesDir)
	fmt.Fprintf(os.Stderr, "Running %d cases from %s\n", len(names), casesDir)

	javac, err := jdk.Tool("javac")
	if err != nil {
		fatal(err)
	}
	java, err := jdk.Tool("java")
	if err != nil {
		fatal(err)
	}
	ver, _ := exec.Command(java, "-version").CombinedOutput()
	fmt.Fprintf(os.Stderr, "JVM: %s\n", strings.Split(strings.TrimSpace(string(ver)), "\n")[0])

	// 1. Compile all cases on javac individually so one syntax error doesn't block all
	jvmClasses := filepath.Join(scratchDir, "jvm-classes")
	_ = os.RemoveAll(jvmClasses)
	if err := os.MkdirAll(jvmClasses, 0o755); err != nil {
		fatal(err)
	}
	var compilable []string
	reports := map[string]*CaseReport{}
	for _, n := range names {
		var srcs []string
		_ = filepath.WalkDir(filepath.Join(casesDir, n), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".java") {
				srcs = append(srcs, p)
			}
			return nil
		})
		argv := append([]string{"-g", "-parameters", "-encoding", "UTF-8", "-nowarn", "-d", jvmClasses}, srcs...)
		if out, err := exec.Command(javac, argv...).CombinedOutput(); err != nil {
			reports[n] = &CaseReport{Name: n, Outcome: "JVM_FAIL", Detail: "javac failed:\n" + string(out)}
			fmt.Fprintf(os.Stderr, "  [JVM_FAIL] %s: javac failed\n%s\n", n, string(out))
			continue
		}
		compilable = append(compilable, n)
	}

	// 2. Run compilable cases on real JVM and save expected outputs
	jvmStdout := map[string][]byte{}
	jvmStderr := map[string][]byte{}
	jvmExit := map[string]int{}
	jvmDur := map[string]time.Duration{}
	for _, n := range compilable {
		out, errOut, code, dur, to, err := runJVM(jvmClasses, n)
		if err != nil {
			fatal(err)
		}
		if to {
			reports[n] = &CaseReport{Name: n, Outcome: "JVM_FAIL", Detail: "JVM timed out after 15s"}
			fmt.Fprintf(os.Stderr, "  [JVM_FAIL] %s: JVM timed out\n", n)
			continue
		}
		jvmStdout[n] = out
		jvmStderr[n] = errOut
		jvmExit[n] = code
		jvmDur[n] = dur
		if saveArtifacts {
			cdir := filepath.Join(casesDir, n)
			_ = os.WriteFile(filepath.Join(cdir, "expected.txt"), out, 0o644)
			if code != 0 {
				_ = os.WriteFile(filepath.Join(cdir, "expected.exit"), []byte(strconv.Itoa(code)+"\n"), 0o644)
			} else {
				_ = os.Remove(filepath.Join(cdir, "expected.exit"))
			}
			if len(errOut) > 0 {
				_ = os.WriteFile(filepath.Join(cdir, "expected.stderr"), errOut, 0o644)
			} else {
				_ = os.Remove(filepath.Join(cdir, "expected.stderr"))
			}
		}
	}

	// Filter to cases that ran on JVM
	var runnable []string
	for _, n := range compilable {
		if _, failed := reports[n]; !failed {
			runnable = append(runnable, n)
		}
	}

	// 3. Export via frontend + build model
	m, err := exportCases(filepath.Join(scratchDir, "export"), casesDir, runnable)
	if err != nil {
		fatal(err)
	}
	pm, err := packs.LoadModel()
	if err != nil {
		fatal(err)
	}

	// 4. Prepare Go module in scratch
	modRoot := filepath.Join(scratchDir, "gomod")
	_ = os.RemoveAll(modRoot)
	if err := os.MkdirAll(modRoot, 0o755); err != nil {
		fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modRoot, "go.mod"), []byte("module "+testModule+"\n\ngo 1.24\n"), 0o644); err != nil {
		fatal(err)
	}
	if err := copyTree(filepath.Join("rt", "java"), filepath.Join(modRoot, "rt", "java"), ".go"); err != nil {
		fatal(err)
	}

	binDir := filepath.Join(scratchDir, "bin")
	_ = os.RemoveAll(binDir)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		fatal(err)
	}

	// 5. Translate each case
	var toBuild []string
	for _, n := range runnable {
		pkg := "cases/" + n
		res, err := translate.Translate(&translate.Args{
			Model:   m,
			Packs:   pm,
			Module:  testModule,
			Classes: classesOf(m, pkg),
		})
		if err != nil {
			reports[n] = &CaseReport{Name: n, Outcome: "CRASH", Detail: "Translate error: " + err.Error()}
			continue
		}
		if len(res.Diagnostics) > 0 {
			var diags []string
			var dtxt strings.Builder
			for _, d := range res.Diagnostics {
				line := fmt.Sprintf("%s:%d: %s: %s (method=%s)", d.File, d.Line, d.Kind, d.Message, d.Method)
				diags = append(diags, line)
				dtxt.WriteString(line + "\n")
			}
			reports[n] = &CaseReport{
				Name:        n,
				Outcome:     "REFUSED",
				JVMExit:     jvmExit[n],
				Diagnostics: diags,
				NotEmitted:  res.NotEmitted,
				Tainted:     res.Tainted,
				JVMDuration: jvmDur[n].Round(time.Millisecond).String(),
			}
			if saveArtifacts {
				_ = os.WriteFile(filepath.Join(casesDir, n, "diagnostics.txt"), []byte(dtxt.String()), 0o644)
			}
			continue
		}
		// Write Go files
		cdir := filepath.Join(modRoot, "cases", n)
		if err := os.MkdirAll(filepath.Join(cdir, "app"), 0o755); err != nil {
			fatal(err)
		}
		for file, src := range res.Files {
			if err := os.WriteFile(filepath.Join(cdir, "app", file), src, 0o644); err != nil {
				fatal(err)
			}
		}
		mainKey := pkg + "/Main.main([Ljava/lang/String;)V"
		sym, ok := res.Symbols.Methods[mainKey]
		if !ok {
			reports[n] = &CaseReport{Name: n, Outcome: "BUILD_FAILURE", Detail: "Main.main not found in Symbols"}
			continue
		}
		call := sym.GoName + "([]string{})"
		if sym.Thread {
			call = sym.GoName + "(th, []string{})"
		}
		entry := "package app\n\nimport \"" + testModule + "/rt/java\"\n\nfunc JagoMain() {\n\tjava.RunMainThread(func(th *java.Thread) { " + call + " })\n}\n"
		if err := os.WriteFile(filepath.Join(cdir, "app", "zz_entry.go"), []byte(entry), 0o644); err != nil {
			fatal(err)
		}
		mainGo := "package main\n\nimport app \"" + testModule + "/cases/" + n + "/app\"\n\nfunc main() { app.JagoMain() }\n"
		if err := os.WriteFile(filepath.Join(cdir, "main.go"), []byte(mainGo), 0o644); err != nil {
			fatal(err)
		}
		toBuild = append(toBuild, n)
	}

	// 6. Build all clean cases together first; on failure build individually
	buildErr := map[string]string{}
	if len(toBuild) > 0 {
		cmd := exec.Command("go", "build", "-o", binDir+string(os.PathSeparator), "./cases/...")
		cmd.Dir = modRoot
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
		if _, err := cmd.CombinedOutput(); err != nil {
			for _, n := range toBuild {
				c2 := exec.Command("go", "build", "-o", filepath.Join(binDir, n), "./cases/"+n)
				c2.Dir = modRoot
				c2.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
				if out2, err2 := c2.CombinedOutput(); err2 != nil {
					buildErr[n] = string(out2)
				}
			}
		}
	}

	// 7. Run built binaries and compare
	for _, n := range toBuild {
		if berr, bad := buildErr[n]; bad {
			reports[n] = &CaseReport{
				Name:        n,
				Outcome:     "BUILD_FAILURE",
				JVMExit:     jvmExit[n],
				Detail:      berr,
				JVMDuration: jvmDur[n].Round(time.Millisecond).String(),
			}
			if saveArtifacts {
				_ = os.WriteFile(filepath.Join(casesDir, n, "go.build_error.txt"), []byte(berr), 0o644)
			}
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		start := time.Now()
		cmd := exec.CommandContext(ctx, filepath.Join(binDir, n))
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		runErr := cmd.Run()
		gdur := time.Since(start)
		cancel()

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reports[n] = &CaseReport{
				Name:        n,
				Outcome:     "HANG",
				JVMExit:     jvmExit[n],
				Detail:      "Go binary timed out after 15s",
				JVMDuration: jvmDur[n].Round(time.Millisecond).String(),
				GoDuration:  gdur.Round(time.Millisecond).String(),
			}
			if saveArtifacts {
				_ = os.WriteFile(filepath.Join(casesDir, n, "go.stdout.txt"), outBuf.Bytes(), 0o644)
				_ = os.WriteFile(filepath.Join(casesDir, n, "go.stderr.txt"), errBuf.Bytes(), 0o644)
			}
			continue
		}
		gexit := 0
		if runErr != nil {
			if ee, ok := runErr.(*exec.ExitError); ok {
				gexit = ee.ExitCode()
			} else {
				reports[n] = &CaseReport{Name: n, Outcome: "CRASH", Detail: runErr.Error()}
				continue
			}
		}
		if bytes.Equal(outBuf.Bytes(), jvmStdout[n]) && gexit == jvmExit[n] {
			reports[n] = &CaseReport{
				Name:        n,
				Outcome:     "MATCH",
				JVMExit:     jvmExit[n],
				GoExit:      gexit,
				JVMDuration: jvmDur[n].Round(time.Millisecond).String(),
				GoDuration:  gdur.Round(time.Millisecond).String(),
			}
			if saveArtifacts && len(errBuf.Bytes()) > 0 {
				_ = os.WriteFile(filepath.Join(casesDir, n, "go.stderr.txt"), errBuf.Bytes(), 0o644)
			}
			continue
		}
		// Distinguish CRASH (Go runtime panic / fatal error / signal) from MISMATCH
		outcome := "MISMATCH"
		errStr := errBuf.String()
		if gexit != jvmExit[n] && (strings.Contains(errStr, "panic:") || strings.Contains(errStr, "fatal error:") || strings.Contains(errStr, "SIGSEGV") || gexit < 0 || gexit > 128) {
			outcome = "CRASH"
		}
		detail := diffText(string(jvmStdout[n]), outBuf.String())
		if gexit != jvmExit[n] {
			detail += fmt.Sprintf("exit status: jvm=%d go=%d\n", jvmExit[n], gexit)
		}
		if errStr != "" {
			detail += "go stderr:\n" + tail(errStr, 20)
		}
		reports[n] = &CaseReport{
			Name:        n,
			Outcome:     outcome,
			JVMExit:     jvmExit[n],
			GoExit:      gexit,
			Detail:      detail,
			JVMDuration: jvmDur[n].Round(time.Millisecond).String(),
			GoDuration:  gdur.Round(time.Millisecond).String(),
		}
		if saveArtifacts {
			_ = os.WriteFile(filepath.Join(casesDir, n, "go.stdout.txt"), outBuf.Bytes(), 0o644)
			if len(errBuf.Bytes()) > 0 {
				_ = os.WriteFile(filepath.Join(casesDir, n, "go.stderr.txt"), errBuf.Bytes(), 0o644)
			}
			if gexit != 0 {
				_ = os.WriteFile(filepath.Join(casesDir, n, "go.exit"), []byte(strconv.Itoa(gexit)+"\n"), 0o644)
			}
			_ = os.WriteFile(filepath.Join(casesDir, n, "diff.txt"), []byte(detail), 0o644)
		}
	}

	// Print summary
	counts := map[string]int{}
	var ordered []*CaseReport
	for _, n := range names {
		r := reports[n]
		ordered = append(ordered, r)
		counts[r.Outcome]++
		fmt.Printf("%-30s %-14s (jvm=%d go=%d, diags=%d)\n", r.Name, r.Outcome, r.JVMExit, r.GoExit, len(r.Diagnostics))
	}
	fmt.Println("---")
	for _, k := range []string{"MATCH", "REFUSED", "MISMATCH", "BUILD_FAILURE", "CRASH", "HANG", "JVM_FAIL"} {
		if counts[k] > 0 {
			fmt.Printf("%s: %d\n", k, counts[k])
		}
	}
	if outJSON != "" {
		b, _ := json.MarshalIndent(ordered, "", "  ")
		_ = os.WriteFile(outJSON, b, 0o644)
	}
}

func runRefusals(casesDir, scratchDir, outJSON string) {
	names := listCases(casesDir)
	m, err := exportCases(filepath.Join(scratchDir, "export-refusals"), casesDir, names)
	if err != nil {
		fatal(err)
	}
	pm, err := packs.LoadModel()
	if err != nil {
		fatal(err)
	}
	var ordered []*CaseReport
	for _, n := range names {
		pkg := "cases/" + n
		res, err := translate.Translate(&translate.Args{
			Model:   m,
			Packs:   pm,
			Module:  testModule,
			Classes: classesOf(m, pkg),
		})
		if err != nil {
			fatal(err)
		}
		var diags []string
		for _, d := range res.Diagnostics {
			diags = append(diags, fmt.Sprintf("%s:%d: [%s] %s (method=%s)", d.File, d.Line, d.Kind, d.Message, d.Method))
		}
		outcome := "ACCEPTED"
		if len(diags) > 0 {
			outcome = "REFUSED"
		}
		ordered = append(ordered, &CaseReport{
			Name:        n,
			Outcome:     outcome,
			Diagnostics: diags,
			NotEmitted:  res.NotEmitted,
			Tainted:     res.Tainted,
		})
		fmt.Printf("%-32s %-10s diags=%d notEmitted=%d tainted=%d\n", n, outcome, len(diags), len(res.NotEmitted), len(res.Tainted))
		for _, d := range diags {
			fmt.Printf("    %s\n", d)
		}
	}
	if outJSON != "" {
		b, _ := json.MarshalIndent(ordered, "", "  ")
		_ = os.WriteFile(outJSON, b, 0o644)
	}
}

func runDeterminism(casesDir, scratchDir string) {
	names := listCases(casesDir)
	m, err := exportCases(filepath.Join(scratchDir, "export-det"), casesDir, names)
	if err != nil {
		fatal(err)
	}
	pm, err := packs.LoadModel()
	if err != nil {
		fatal(err)
	}
	diffs := 0
	for _, n := range names {
		args := &translate.Args{
			Model:   m,
			Packs:   pm,
			Module:  testModule,
			Classes: classesOf(m, "cases/"+n),
		}
		a, err := translate.Translate(args)
		if err != nil {
			fatal(err)
		}
		b, err := translate.Translate(args)
		if err != nil {
			fatal(err)
		}
		if len(a.Files) != len(b.Files) {
			fmt.Printf("DIFF file count: %s (%d vs %d)\n", n, len(a.Files), len(b.Files))
			diffs++
			continue
		}
		for fn, src := range a.Files {
			if !bytes.Equal(src, b.Files[fn]) {
				fmt.Printf("DIFF bytes: %s / %s\n", n, fn)
				diffs++
			}
		}
		if fmt.Sprint(a.Diagnostics) != fmt.Sprint(b.Diagnostics) {
			fmt.Printf("DIFF diags: %s\n", n)
			diffs++
		}
		if fmt.Sprint(a.NotEmitted) != fmt.Sprint(b.NotEmitted) || fmt.Sprint(a.Tainted) != fmt.Sprint(b.Tainted) {
			fmt.Printf("DIFF taint/notemitted: %s\n", n)
			diffs++
		}
	}
	fmt.Printf("Determinism check across %d cases: %d diffs\n", len(names), diffs)
	if diffs > 0 {
		os.Exit(1)
	}
}

func runThreadToken(casesDir, scratchDir string) {
	names := listCases(casesDir)
	m, err := exportCases(filepath.Join(scratchDir, "export-th"), casesDir, names)
	if err != nil {
		fatal(err)
	}
	pm, err := packs.LoadModel()
	if err != nil {
		fatal(err)
	}
	for _, n := range names {
		pkg := "cases/" + n
		res, err := translate.Translate(&translate.Args{
			Model:   m,
			Packs:   pm,
			Module:  testModule,
			Classes: classesOf(m, pkg),
		})
		if err != nil {
			fatal(err)
		}
		fmt.Printf("=== %s (diags=%d) ===\n", n, len(res.Diagnostics))
		for _, d := range res.Diagnostics {
			fmt.Printf("  DIAG: %s\n", d)
		}
		var keys []string
		for k := range res.Symbols.Methods {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			s := res.Symbols.Methods[k]
			fmt.Printf("  %-65s thread=%-5v stub=%-5v go=%s\n", strings.TrimPrefix(k, pkg+"/"), s.Thread, s.Stub, s.GoName)
		}
	}
}

func runShells(casesDir, scratchDir string) {
	m, err := exportCases(filepath.Join(scratchDir, "export-shells"), casesDir, []string{"shell_probe"})
	if err != nil {
		fatal(err)
	}
	pm, err := packs.LoadModel()
	if err != nil {
		fatal(err)
	}
	args := &translate.Args{
		Model:   m,
		Packs:   pm,
		Module:  testModule,
		Classes: []string{"cases/shell_probe/Main$RequestedSub", "cases/shell_probe/Main$RequestedCaller"},
	}
	res, err := translate.Translate(args)
	if err != nil {
		fatal(err)
	}
	fmt.Println("=== Classes ===")
	var ckeys []string
	for k := range res.Symbols.Classes {
		ckeys = append(ckeys, k)
	}
	sort.Strings(ckeys)
	for _, k := range ckeys {
		cs := res.Symbols.Classes[k]
		fmt.Printf("  %-45s go=%-30s shell=%v iface=%v\n", k, cs.GoType, cs.Shell, cs.Interface)
	}
	fmt.Println("=== Diagnostics ===")
	for _, d := range res.Diagnostics {
		fmt.Printf("  %s (method=%s)\n", d, d.Method)
	}
	fmt.Println("=== NotEmitted ===")
	for _, k := range res.NotEmitted {
		fmt.Printf("  %s\n", k)
	}
	fmt.Println("=== Tainted ===")
	for _, k := range res.Tainted {
		fmt.Printf("  %s\n", k)
	}
	// CheckBuild
	wd, _ := os.Getwd()
	cbDir := filepath.Join(scratchDir, "checkbuild")
	_ = os.MkdirAll(cbDir, 0o755)
	bdiags, err := translate.CheckBuild(args, res, wd, cbDir)
	fmt.Printf("=== CheckBuild (err=%v, diags=%d) ===\n", err, len(bdiags))
	for _, d := range bdiags {
		fmt.Printf("  %s (method=%s)\n", d, d.Method)
	}
}

func diffText(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	shown := 0
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, c string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			c = g[i]
		}
		if a == c {
			continue
		}
		fmt.Fprintf(&b, "line %d:\n  jvm: %q\n  go:  %q\n", i+1, a, c)
		if shown++; shown >= 15 {
			b.WriteString("  ...\n")
			break
		}
	}
	return b.String()
}

func tail(s string, maxLines int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return strings.Join(lines, "\n")
}
