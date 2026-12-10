// Command attack builds the round-2 probes and runs them through jago-oracle.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

func main() {
	mode := flag.String("mode", "", "build, channels, plaus, candidate, flaky, pgequiv, or tworuns")
	flag.Parse()
	root := repoRoot()
	var err error
	switch *mode {
	case "build":
		err = build(root)
	case "channels":
		err = channels(root)
	case "plaus":
		err = plaus(root)
	case "candidate":
		err = candidate(root)
	case "flaky":
		err = flaky(root)
	case "pgequiv":
		err = pgequiv(root)
	case "tworuns":
		err = twoRuns(root)
	default:
		fmt.Fprintln(os.Stderr, "usage: attack -mode build|channels|plaus|candidate|flaky|pgequiv|tworuns")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func repoRoot() string {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(out))
}

func scratch() string {
	out, err := exec.Command("scratch-root").Output()
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(out))
}

func javaHome() string {
	out, err := exec.Command("/usr/libexec/java_home", "-v", "21").Output()
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(out))
}

func reviewRoot(root string) string {
	return filepath.Join(root, "docs/reviews/T2-round2")
}

func libDir() string { return filepath.Join(scratch(), "jago-review-t2r2-lib") }

func workDir(name string) string {
	return filepath.Join(scratch(), "jago-review-t2r2-"+name)
}

func build(root string) error {
	lib := libDir()
	if err := os.RemoveAll(lib); err != nil {
		return err
	}
	if err := os.MkdirAll(lib, 0o755); err != nil {
		return err
	}
	classes := filepath.Join(lib, "classes")
	if err := os.MkdirAll(classes, 0o755); err != nil {
		return err
	}
	javac := filepath.Join(javaHome(), "bin/javac")
	jar := filepath.Join(javaHome(), "bin/jar")
	driver := filepath.Join(root, "docs/reviews/T2/defect/src/jago/review/ReviewDriver.java")
	if out, err := exec.Command(javac, "--release", "21", "-d", classes, driver).CombinedOutput(); err != nil {
		return fmt.Errorf("javac driver: %v\n%s", err, out)
	}
	kafka := filepath.Join(lib, "kafka-clients.jar")
	cmd := exec.Command("unzip", "-p", filepath.Join(root, "oracle/fixture/ledger/build/libs/ledger.jar"), "BOOT-INF/lib/kafka-clients-3.9.2.jar")
	raw, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("extract kafka: %w", err)
	}
	if err := os.WriteFile(kafka, raw, 0o644); err != nil {
		return err
	}
	kSrc := []string{
		filepath.Join(root, "docs/reviews/T2/defect/src/jago/review/KeySwap.java"),
		filepath.Join(root, "docs/reviews/T2/defect/src/jago/review/ClockRewrite.java"),
		filepath.Join(root, "docs/reviews/T2-round2/defect/src/jago/review2/MutateDriver.java"),
		filepath.Join(root, "docs/reviews/T2-round2/defect/src/jago/review2/UuidMap.java"),
		filepath.Join(root, "docs/reviews/T2-round2/defect/src/jago/review2/ValueRewrite.java"),
	}
	args := []string{"--release", "21", "-cp", kafka, "-d", classes}
	args = append(args, kSrc...)
	if out, err := exec.Command(javac, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("javac probes: %v\n%s", err, out)
	}
	reviewJar := filepath.Join(lib, "review.jar")
	if out, err := exec.Command(jar, "cf", reviewJar, "-C", classes, "jago").CombinedOutput(); err != nil {
		return fmt.Errorf("jar: %v\n%s", err, out)
	}
	// Round-1 stands ask for review.jar; round-2 stands ask for review2.jar.
	// Both names are the same jar: it contains both packages.
	if err := os.WriteFile(filepath.Join(lib, "review2.jar"), mustRead(reviewJar), 0o644); err != nil {
		return err
	}
	if out, err := exec.Command(javaHome()+"/bin/java", "-cp", reviewJar+string(os.PathListSeparator)+kafka, "jago.review.KeySwap").CombinedOutput(); err != nil {
		return fmt.Errorf("murmur: %v\n%s", err, out)
	} else {
		fmt.Fprintf(os.Stderr, "kafka partitions:\n%s", out)
	}
	front := exec.Command("go", "build", "-o", filepath.Join(lib, "review-front"), "./cmd/front")
	front.Dir = filepath.Join(root, "docs/reviews/T2")
	front.Env = append(os.Environ(), "GOWORK=off")
	if out, err := front.CombinedOutput(); err != nil {
		return fmt.Errorf("review-front: %v\n%s", err, out)
	}
	r2 := reviewRoot(root)
	tidy := exec.Command("go", "mod", "tidy")
	tidy.Dir = r2
	tidy.Env = append(os.Environ(), "GOWORK=off")
	if out, err := tidy.CombinedOutput(); err != nil {
		return fmt.Errorf("mod tidy: %v\n%s", err, out)
	}
	for _, pair := range [][2]string{{"review2-front", "./cmd/front"}, {"candidate", "./cmd/candidate"}} {
		b := exec.Command("go", "build", "-o", filepath.Join(lib, pair[0]), pair[1])
		b.Dir = r2
		b.Env = append(os.Environ(), "GOWORK=off")
		if out, err := b.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v\n%s", pair[0], err, out)
		}
	}
	fmt.Println(lib)
	return nil
}

func mustRead(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return b
}

func envFor(root string) []string {
	lib := libDir()
	return append(os.Environ(),
		"GOWORK=off",
		"JAVA_HOME="+javaHome(),
		"JAGO_REVIEW_LIB="+lib,
		"JAGO_REVIEW_BIN="+lib,
		"JAGO_REVIEW_JAR="+filepath.Join(root, "oracle/fixture/ledger/build/libs/ledger.jar"),
		"JAGO_REVIEW2_MAP="+filepath.Join(lib, "uuid-map.txt"),
	)
}

func resetMap() {
	_ = os.WriteFile(filepath.Join(libDir(), "uuid-map.txt"), nil, 0o644)
}

type runResult struct {
	Exit   int
	Stderr string
}

func oracle(root string, args ...string) runResult {
	bin := filepath.Join(root, "bin/jago-oracle")
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	cmd.Env = envFor(root)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
			stderr.WriteString(err.Error())
		}
	}
	fmt.Fprintf(os.Stderr, "$ jago-oracle %s\nexit %d\n%s\n", strings.Join(args, " "), code, stderr.String())
	return runResult{Exit: code, Stderr: stderr.String()}
}

func recordNoise(root, dir, suite, stand string, cases ...string) (ref, noise string, err error) {
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	ref = filepath.Join(dir, "ref")
	args := []string{"record", "--suite", suite, "--stand", stand, "--out", ref}
	for _, c := range cases {
		args = append(args, "--case", c)
	}
	if r := oracle(root, args...); r.Exit != 0 {
		return "", "", fmt.Errorf("record exited %d", r.Exit)
	}
	noise = filepath.Join(dir, "noise.json")
	if r := oracle(root, "noise", "--suite", suite, "--stand", stand, "--ref", ref, "--out", noise); r.Exit != 0 {
		return ref, noise, fmt.Errorf("noise exited %d", r.Exit)
	}
	return ref, noise, nil
}

func replayOne(root, suite, stand, ref, noise, report string) map[string]any {
	resetMap()
	r := oracle(root, "replay", "--suite", suite, "--stand", stand, "--ref", ref, "--noise", noise, "--report", report)
	parsed := map[string]any{}
	_ = readJSON(report, &parsed)
	return map[string]any{
		"stand": filepath.Base(stand), "exit": r.Exit, "result": parsed["result"],
		"passed": parsed["passed"], "failed": parsed["failed"], "errors": parsed["errors"],
		"diffs": diffBrief(parsed), "stderrTail": tail(r.Stderr, 30),
	}
}

func channels(root string) error {
	if err := build(root); err != nil {
		return err
	}
	dir := workDir("channels")
	_ = os.RemoveAll(dir)
	suite := filepath.Join(root, "oracle/fixture/ledger/suite.yaml")
	base := filepath.Join(root, "oracle/fixture/ledger/stand-jvm.yaml")
	ref, noise, err := recordNoise(root, dir, suite, base, "transfer-ok")
	if err != nil {
		return err
	}
	names := []string{
		"header", "numbers", "clock", "bind-swap", "extra-read", "split-tx",
		"rollback-replay", "drop-tenant-read", "hidden-column", "message-key", "outbound-repeat",
	}
	var out []map[string]any
	for _, name := range names {
		stand := filepath.Join(root, "docs/reviews/T2/stands", "stand-"+name+".yaml")
		out = append(out, replayOne(root, suite, stand, ref, noise, filepath.Join(dir, name+".json")))
	}
	ref2, noise2, err := recordNoise(root, filepath.Join(dir, "tenant"), suite, base, "transfer-ok", "cache-tenant-isolation")
	if err != nil {
		return err
	}
	stand := filepath.Join(root, "docs/reviews/T2/stands/stand-drop-tenant-read.yaml")
	out = append(out, replayOne(root, suite, stand, ref2, noise2, filepath.Join(dir, "drop-tenant-both.json")))
	return writeJSON(filepath.Join(reviewRoot(root), "channels.json"), map[string]any{"stands": out})
}

func plaus(root string) error {
	if err := build(root); err != nil {
		return err
	}
	dir := workDir("plaus")
	_ = os.RemoveAll(dir)
	suite := filepath.Join(root, "oracle/fixture/ledger/suite.yaml")
	base := filepath.Join(root, "oracle/fixture/ledger/stand-jvm.yaml")
	ref, noise, err := recordNoise(root, dir, suite, base, "transfer-ok")
	if err != nil {
		return err
	}
	names := []string{"plus1s", "truncate", "uuid-consistent", "uuid-split", "time-split", "seq-offset", "shuffle-rows", "drop-message"}
	var out []map[string]any
	for _, name := range names {
		stand := filepath.Join(reviewRoot(root), "stands", "stand-"+name+".yaml")
		out = append(out, replayOne(root, suite, stand, ref, noise, filepath.Join(dir, name+".json")))
	}
	// Two cases, so a constant UUID can be seen to repeat.
	ref2, noise2, err := recordNoise(root, filepath.Join(dir, "two"), suite, base, "transfer-ok", "transfer-decimal")
	if err != nil {
		return err
	}
	fixed := filepath.Join(reviewRoot(root), "stands/stand-uuid-fixed.yaml")
	out = append(out, replayOne(root, suite, fixed, ref2, noise2, filepath.Join(dir, "uuid-fixed.json")))
	// A noise file that marks the message channel unstable must not let a
	// missing message pass.
	poisoned := filepath.Join(dir, "noise-unstable.json")
	if err := poisonUnstable(noise, poisoned); err != nil {
		return err
	}
	drop := filepath.Join(reviewRoot(root), "stands/stand-drop-message.yaml")
	item := replayOne(root, suite, drop, ref, poisoned, filepath.Join(dir, "drop-unstable.json"))
	item["note"] = "noise file with an unstable message entry"
	out = append(out, item)
	return writeJSON(filepath.Join(reviewRoot(root), "plaus.json"), map[string]any{"stands": out})
}

func poisonUnstable(src, dest string) error {
	var n map[string]any
	if err := readJSON(src, &n); err != nil {
		return err
	}
	cases, _ := n["cases"].(map[string]any)
	one, _ := cases["transfer-ok"].(map[string]any)
	if one == nil {
		return fmt.Errorf("noise has no transfer-ok")
	}
	entries, _ := one["entries"].([]any)
	entries = append(entries, map[string]any{"channel": "message", "path": "", "token": -1, "kind": "unstable"})
	one["entries"] = entries
	return writeJSON(dest, n)
}

func candidate(root string) error {
	if err := build(root); err != nil {
		return err
	}
	dir := workDir("candidate")
	_ = os.RemoveAll(dir)
	suite := filepath.Join(root, "oracle/fixture/ledger/suite.yaml")
	base := filepath.Join(root, "oracle/fixture/ledger/stand-jvm.yaml")
	ref, noise, err := recordNoise(root, dir, suite, base, "get-account")
	if err != nil {
		return err
	}
	brief, err := sqlBrief(filepath.Join(ref, "cases/get-account.json"))
	if err != nil {
		return err
	}
	stand := filepath.Join(reviewRoot(root), "stands/stand-pgx-account.yaml")
	item := replayOne(root, suite, stand, ref, noise, filepath.Join(dir, "pgx.json"))
	candBrief, _ := sqlBrief(filepath.Join(dir, "pgx.json.recording/cases/get-account.json"))
	return writeJSON(filepath.Join(reviewRoot(root), "candidate.json"), map[string]any{
		"replay": item, "referenceSQL": brief, "candidateSQL": candBrief,
	})
}

func flaky(root string) error {
	if _, err := os.Stat(filepath.Join(libDir(), "review.jar")); err != nil {
		if err := build(root); err != nil {
			return err
		}
	}
	dir := workDir("flaky")
	_ = os.RemoveAll(dir)
	suite := filepath.Join(root, "oracle/fixture/ledger/suite.yaml")
	stand := filepath.Join(root, "oracle/fixture/ledger/stand-jvm.yaml")
	ref, noise, err := recordNoise(root, dir, suite, stand)
	noiseExit := 0
	if err != nil {
		noiseExit = 1
		// Keep going only when the recording itself exists; a noise failure
		// is the result the review is looking for.
		if !strings.Contains(err.Error(), "noise exited") {
			return err
		}
	}
	var runs []map[string]any
	if noiseExit == 0 {
		for i := 1; i <= 5; i++ {
			report := filepath.Join(dir, fmt.Sprintf("replay-%d.json", i))
			r := oracle(root, "replay", "--suite", suite, "--stand", stand, "--ref", ref, "--noise", noise, "--report", report)
			parsed := map[string]any{}
			_ = readJSON(report, &parsed)
			runs = append(runs, map[string]any{"n": i, "exit": r.Exit, "result": parsed["result"], "passed": parsed["passed"], "failed": parsed["failed"], "errors": parsed["errors"], "diffs": diffBrief(parsed)})
		}
	}
	return writeJSON(filepath.Join(reviewRoot(root), "flaky.json"), map[string]any{
		"noiseExit": noiseExit, "noiseError": errString(err), "runs": runs,
	})
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func pgequiv(root string) error {
	dir := workDir("pgequiv")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	combined := filepath.Join(dir, "proxy_test_review.go")
	if err := spliceProbe(root, combined); err != nil {
		return err
	}
	overlay := map[string]any{"Replace": map[string]string{
		filepath.Join(root, "oracle/internal/pgwire/proxy_test.go"): combined,
	}}
	overlayPath := filepath.Join(dir, "overlay.json")
	if err := writeJSON(overlayPath, overlay); err != nil {
		return err
	}
	out := filepath.Join(reviewRoot(root), "pgequiv-diff.txt")
	cmd := exec.Command("go", "test", "-tags", "reviewoverlay", "-overlay", overlayPath, "-count=1", "-timeout", "15m", "-v", "./oracle/internal/pgwire/", "-run", "TestReviewEquivalenceGaps")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "JAVA_HOME="+javaHome(), "JAGO_REVIEW_OUT="+out,
		"JAGO_REVIEW_PROBE="+filepath.Join(root, "docs/reviews/T2/pgequiv/ExtraProbe.java"))
	raw, err := cmd.CombinedOutput()
	logPath := filepath.Join(reviewRoot(root), "pgequiv-go-test.txt")
	_ = os.WriteFile(logPath, raw, 0o644)
	fmt.Fprintf(os.Stderr, "%s\n", raw)
	if err != nil {
		return fmt.Errorf("pgequiv test failed: %v (log %s, diff %s)", err, logPath, out)
	}
	return nil
}

func spliceProbe(root, dest string) error {
	base, err := os.ReadFile(filepath.Join(root, "oracle/internal/pgwire/proxy_test.go"))
	if err != nil {
		return err
	}
	probe, err := os.ReadFile(filepath.Join(root, "docs/reviews/T2/pgequiv/equiv_test.go"))
	if err != nil {
		return err
	}
	text := string(probe)
	idx := strings.Index(text, "// TestReviewEquivalenceGaps")
	if idx < 0 {
		return fmt.Errorf("probe has no TestReviewEquivalenceGaps")
	}
	merged := strings.Replace(string(base), "\t\"fmt\"\n", "\t\"fmt\"\n\t\"math\"\n", 1)
	return os.WriteFile(dest, []byte(merged+"\n"+text[idx:]), 0o644)
}

func twoRuns(root string) error {
	suite := filepath.Join(root, "oracle/fixture/ledger/suite.yaml")
	stand := filepath.Join(root, "oracle/fixture/ledger/stand-jvm.yaml")
	var wg sync.WaitGroup
	results := make([]map[string]any, 2)
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			dir := workDir(fmt.Sprintf("tworuns-%d", i))
			_ = os.RemoveAll(dir)
			ref := filepath.Join(dir, "ref")
			r := oracle(root, "record", "--suite", suite, "--stand", stand, "--out", ref, "--case", "transfer-ok", "--case", "get-account")
			mu.Lock()
			results[i] = map[string]any{"n": i, "exit": r.Exit, "stderrTail": tail(r.Stderr, 20)}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	return writeJSON(filepath.Join(reviewRoot(root), "tworuns.json"), map[string]any{"runs": results})
}

func sqlBrief(path string) (map[string]any, error) {
	var c map[string]any
	if err := readJSON(path, &c); err != nil {
		return nil, err
	}
	return map[string]any{
		"sql": listBrief(c["sql"]), "housekeeping": listBrief(c["housekeeping"]),
		"tx": txBrief(c["tx"]), "http": httpBrief(c["http"]),
	}, nil
}

func listBrief(v any) []any {
	raw, _ := v.([]any)
	var out []any
	for _, item := range raw {
		st, _ := item.(map[string]any)
		out = append(out, map[string]any{"kind": st["kind"], "sql": st["sql"], "params": st["params"], "tags": st["tags"]})
	}
	return out
}

func txBrief(v any) []any {
	raw, _ := v.([]any)
	var out []any
	for _, item := range raw {
		t, _ := item.(map[string]any)
		out = append(out, map[string]any{"implicit": t["implicit"], "isolation": t["isolation"], "readOnly": t["readOnly"], "outcome": t["outcome"], "statements": nOf(t["statements"])})
	}
	return out
}

func httpBrief(v any) []any {
	raw, _ := v.([]any)
	var out []any
	for _, item := range raw {
		ex, _ := item.(map[string]any)
		out = append(out, map[string]any{"status": ex["status"], "headers": ex["headers"], "body": ex["body"]})
	}
	return out
}

func diffBrief(report map[string]any) []any {
	cases, _ := report["cases"].([]any)
	var out []any
	for _, raw := range cases {
		c, _ := raw.(map[string]any)
		diffs, _ := c["differences"].([]any)
		var brief []any
		for _, d := range diffs {
			m, _ := d.(map[string]any)
			brief = append(brief, map[string]any{
				"channel": m["channel"], "step": m["step"], "index": m["index"], "path": m["path"],
				"expected": m["expected"], "actual": m["actual"], "note": m["note"], "more": m["more"],
			})
		}
		info, _ := c["info"].([]any)
		var infoBrief []any
		for i, d := range info {
			if i >= 6 {
				break
			}
			m, _ := d.(map[string]any)
			infoBrief = append(infoBrief, map[string]any{"channel": m["channel"], "path": m["path"], "expected": m["expected"], "actual": m["actual"], "note": m["note"]})
		}
		out = append(out, map[string]any{
			"case": c["case"], "operation": c["operation"], "result": c["result"], "error": c["error"],
			"lenient": c["lenient"], "info": infoBrief, "infoCount": len(info), "differences": brief,
		})
	}
	return out
}

func nOf(v any) int {
	if t, ok := v.([]any); ok {
		return len(t)
	}
	return 0
}

func tail(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return dec.Decode(v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}
