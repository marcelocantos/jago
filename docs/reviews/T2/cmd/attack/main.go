// Command attack builds the review probes and runs them through jago-oracle.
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
)

func main() {
	mode := flag.String("mode", "", "build, summarize, pgequiv, flaky, or channels")
	ref := flag.String("ref", "", "recording directory for summarize")
	flag.Parse()
	root := repoRoot()
	switch *mode {
	case "build":
		fatal(build(root))
	case "summarize":
		fatal(summarize(*ref))
	case "pgequiv":
		fatal(pgequiv(root))
	case "flaky":
		fatal(flaky(root))
	case "channels":
		fatal(channels(root))
	default:
		fmt.Fprintln(os.Stderr, "usage: attack -mode build|summarize|pgequiv|flaky|channels")
		os.Exit(2)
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
	if h := os.Getenv("JAVA_HOME"); h != "" {
		return h
	}
	out, err := exec.Command("/usr/libexec/java_home", "-v", "21").Output()
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(out))
}

func build(root string) error {
	lib := filepath.Join(scratch(), "jago-review-t2-lib")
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
	src := filepath.Join(root, "docs/reviews/T2/defect/src/jago/review/ReviewDriver.java")
	javac := filepath.Join(javaHome(), "bin/javac")
	jar := filepath.Join(javaHome(), "bin/jar")
	if out, err := exec.Command(javac, "--release", "21", "-d", classes, src).CombinedOutput(); err != nil {
		return fmt.Errorf("javac driver: %v\n%s", err, out)
	}
	kafka := filepath.Join(lib, "kafka-clients.jar")
	if out, err := exec.Command("unzip", "-p", filepath.Join(root, "oracle/fixture/ledger/build/libs/ledger.jar"), "BOOT-INF/lib/kafka-clients-3.9.2.jar").CombinedOutput(); err != nil {
		return fmt.Errorf("extract kafka: %v\n%s", err, out)
	} else if err := os.WriteFile(kafka, out, 0o644); err != nil {
		return err
	}
	// unzip -p writes the jar bytes to stdout; CombinedOutput mixes stderr. Re-extract cleanly.
	cmd := exec.Command("unzip", "-p", filepath.Join(root, "oracle/fixture/ledger/build/libs/ledger.jar"), "BOOT-INF/lib/kafka-clients-3.9.2.jar")
	raw, err := cmd.Output()
	if err != nil {
		return err
	}
	if err := os.WriteFile(kafka, raw, 0o644); err != nil {
		return err
	}
	kSrc := []string{
		filepath.Join(root, "docs/reviews/T2/defect/src/jago/review/KeySwap.java"),
		filepath.Join(root, "docs/reviews/T2/defect/src/jago/review/ClockRewrite.java"),
	}
	args := []string{"--release", "21", "-cp", kafka, "-d", classes}
	args = append(args, kSrc...)
	if out, err := exec.Command(javac, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("javac kafka: %v\n%s", err, out)
	}
	reviewJar := filepath.Join(lib, "review.jar")
	if out, err := exec.Command(jar, "cf", reviewJar, "-C", classes, "jago").CombinedOutput(); err != nil {
		return fmt.Errorf("jar: %v\n%s", err, out)
	}
	if out, err := exec.Command(javaHome()+"/bin/java", "-cp", reviewJar+string(os.PathListSeparator)+kafka, "jago.review.KeySwap").CombinedOutput(); err != nil {
		return fmt.Errorf("murmur: %v\n%s", err, out)
	} else {
		fmt.Fprintf(os.Stderr, "kafka partitions:\n%s", out)
	}
	bin := filepath.Join(lib, "review-front")
	buildFront := exec.Command("go", "build", "-o", bin, "./cmd/front")
	buildFront.Dir = filepath.Join(root, "docs/reviews/T2")
	buildFront.Env = append(os.Environ(), "GOWORK=off")
	if out, err := buildFront.CombinedOutput(); err != nil {
		return fmt.Errorf("review-front: %v\n%s", err, out)
	}
	fmt.Println(lib)
	return nil
}

func envFor(root string) []string {
	lib := filepath.Join(scratch(), "jago-review-t2-lib")
	return append(os.Environ(),
		"GOWORK=off",
		"JAVA_HOME="+javaHome(),
		"JAGO_REVIEW_LIB="+lib,
		"JAGO_REVIEW_BIN="+lib,
		"JAGO_REVIEW_JAR="+filepath.Join(root, "oracle/fixture/ledger/build/libs/ledger.jar"),
	)
}

type runResult struct {
	Args     []string
	Exit     int
	Stderr   string
	Report   any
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
	return runResult{Args: args, Exit: code, Stderr: stderr.String()}
}

func flaky(root string) error {
	dir := filepath.Join(scratch(), "jago-review-t2-flaky")
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	suite := filepath.Join(root, "oracle/fixture/ledger/suite.yaml")
	stand := filepath.Join(root, "oracle/fixture/ledger/stand-jvm.yaml")
	ref := filepath.Join(dir, "ref")
	if r := oracle(root, "record", "--suite", suite, "--stand", stand, "--out", ref); r.Exit != 0 {
		return fmt.Errorf("record exited %d", r.Exit)
	}
	noise := filepath.Join(dir, "noise.json")
	if r := oracle(root, "noise", "--suite", suite, "--stand", stand, "--ref", ref, "--out", noise); r.Exit != 0 {
		return fmt.Errorf("noise exited %d", r.Exit)
	}
	var runs []map[string]any
	for i := 1; i <= 5; i++ {
		report := filepath.Join(dir, fmt.Sprintf("replay-%d.json", i))
		r := oracle(root, "replay", "--suite", suite, "--stand", stand, "--ref", ref, "--noise", noise, "--report", report)
		parsed := map[string]any{}
		_ = readJSON(report, &parsed)
		runs = append(runs, map[string]any{"n": i, "exit": r.Exit, "result": parsed["result"], "passed": parsed["passed"], "failed": parsed["failed"], "errors": parsed["errors"], "diffs": diffBrief(parsed)})
	}
	return writeJSON(filepath.Join(root, "docs/reviews/T2/flaky.json"), map[string]any{"runs": runs})
}

func channels(root string) error {
	dir := filepath.Join(scratch(), "jago-review-t2-channels")
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	suite := filepath.Join(root, "oracle/fixture/ledger/suite.yaml")
	base := filepath.Join(root, "oracle/fixture/ledger/stand-jvm.yaml")
	ref := filepath.Join(dir, "ref")
	if r := oracle(root, "record", "--suite", suite, "--stand", base, "--out", ref, "--case", "transfer-ok"); r.Exit != 0 {
		return fmt.Errorf("record exited %d", r.Exit)
	}
	noise := filepath.Join(dir, "noise.json")
	if r := oracle(root, "noise", "--suite", suite, "--stand", base, "--ref", ref, "--out", noise); r.Exit != 0 {
		return fmt.Errorf("noise exited %d", r.Exit)
	}
	stands := []string{
		"header", "numbers", "clock", "bind-swap", "extra-read", "split-tx",
		"rollback-replay", "drop-tenant-read", "hidden-column", "message-key", "outbound-repeat",
	}
	var out []map[string]any
	for _, name := range stands {
		report := filepath.Join(dir, name+".json")
		stand := filepath.Join(root, "docs/reviews/T2/stands", "stand-"+name+".yaml")
		r := oracle(root, "replay", "--suite", suite, "--stand", stand, "--ref", ref, "--noise", noise, "--report", report)
		parsed := map[string]any{}
		_ = readJSON(report, &parsed)
		out = append(out, map[string]any{"stand": name, "exit": r.Exit, "result": parsed["result"], "diffs": diffBrief(parsed), "stderrTail": tail(r.Stderr, 40)})
	}
	// The read that drops its tenant is invisible on transfer-ok. The
	// suite's cache-tenant-isolation case is the one that would show it.
	ref2 := filepath.Join(dir, "ref-tenant")
	if r := oracle(root, "record", "--suite", suite, "--stand", base, "--out", ref2, "--case", "transfer-ok", "--case", "cache-tenant-isolation"); r.Exit != 0 {
		return fmt.Errorf("tenant record exited %d", r.Exit)
	}
	noise2 := filepath.Join(dir, "noise-tenant.json")
	if r := oracle(root, "noise", "--suite", suite, "--stand", base, "--ref", ref2, "--out", noise2); r.Exit != 0 {
		return fmt.Errorf("tenant noise exited %d", r.Exit)
	}
	report2 := filepath.Join(dir, "drop-tenant-both.json")
	stand := filepath.Join(root, "docs/reviews/T2/stands/stand-drop-tenant-read.yaml")
	r := oracle(root, "replay", "--suite", suite, "--stand", stand, "--ref", ref2, "--noise", noise2, "--report", report2)
	parsed := map[string]any{}
	_ = readJSON(report2, &parsed)
	out = append(out, map[string]any{"stand": "drop-tenant-read+cache-tenant-isolation", "exit": r.Exit, "result": parsed["result"], "diffs": diffBrief(parsed)})
	return writeJSON(filepath.Join(root, "docs/reviews/T2/channels.json"), map[string]any{"stands": out})
}

func pgequiv(root string) error {
	dir := filepath.Join(scratch(), "jago-review-t2-pgequiv")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The package loader lists the directory, so an overlay entry for a
	// file that is not already there is never read. Splice the probe onto
	// the existing test file and overlay that.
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
	out := filepath.Join(dir, "equiv.txt")
	cmd := exec.Command("go", "test", "-tags", "reviewoverlay", "-overlay", overlayPath, "-count=1", "-timeout", "10m", "-v", "./oracle/internal/pgwire/", "-run", "TestReviewEquivalenceGaps")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "JAVA_HOME="+javaHome(), "JAGO_REVIEW_OUT="+out,
		"JAGO_REVIEW_PROBE="+filepath.Join(root, "docs/reviews/T2/pgequiv/ExtraProbe.java"))
	raw, err := cmd.CombinedOutput()
	logPath := filepath.Join(dir, "go-test.txt")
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

func summarize(ref string) error {
	entries, err := os.ReadDir(filepath.Join(ref, "cases"))
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".json"))
	}
	want := []string{"transfer-ok", "transfer-insufficient-funds", "stale-read"}
	var cases []any
	for _, name := range want {
		var c map[string]any
		if err := readJSON(filepath.Join(ref, "cases", name+".json"), &c); err != nil {
			return err
		}
		cases = append(cases, briefCase(c))
	}
	return writeJSON(filepath.Join(ref, "..", "recording-brief.json"), map[string]any{"dir": ref, "casesOnDisk": names, "brief": cases})
}

func briefCase(c map[string]any) map[string]any {
	sql, _ := c["sql"].([]any)
	var stmts []map[string]any
	for _, raw := range sql {
		st, _ := raw.(map[string]any)
		stmts = append(stmts, map[string]any{"kind": st["kind"], "sql": st["sql"], "params": st["params"], "tags": st["tags"], "error": st["error"]})
	}
	tx, _ := c["tx"].([]any)
	var txs []map[string]any
	for _, raw := range tx {
		t, _ := raw.(map[string]any)
		txs = append(txs, map[string]any{"id": t["id"], "conn": t["conn"], "implicit": t["implicit"], "isolation": t["isolation"], "readOnly": t["readOnly"], "outcome": t["outcome"], "n": nOf(t["statements"])})
	}
	state, _ := c["state"].(map[string]any)
	tables := map[string]any{}
	for name, raw := range state {
		tb, _ := raw.(map[string]any)
		tables[name] = map[string]any{"columns": tb["columns"], "rows": nOf(tb["rows"])}
	}
	return map[string]any{
		"case": c["case"], "operation": c["operation"], "error": c["error"],
		"http": nOf(c["http"]), "sql": stmts, "tx": txs,
		"messages": c["messages"], "outbound": nOf(c["outbound"]),
		"state": tables, "peer": c["peer"], "housekeeping": nOf(c["housekeeping"]),
		"anomalies": c["anomalies"],
	}
}

func nOf(v any) int {
	switch t := v.(type) {
	case []any:
		return len(t)
	default:
		return 0
	}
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
		out = append(out, map[string]any{"case": c["case"], "operation": c["operation"], "result": c["result"], "error": c["error"], "differences": brief})
	}
	return out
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

func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
