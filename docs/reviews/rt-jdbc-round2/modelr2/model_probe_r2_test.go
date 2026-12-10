//go:build jagoreview

package modelr2_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
)

var ansiCSI = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func scratchDir(t *testing.T, name string) string {
	t.Helper()
	out, err := exec.Command("scratch-root").Output()
	if err != nil {
		t.Fatalf("scratch-root: %v", err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func resolveClasspath(t *testing.T, root, scratch, boot string) []string {
	t.Helper()
	gradleHome := os.Getenv("R2_GRADLE_HOME")
	if gradleHome == "" {
		gradleHome = filepath.Join(scratch, "gradle-home")
	}
	cmd := exec.Command("gradle", "-q", "--console=plain", "--no-daemon",
		"-p", filepath.Join(root, "rt", "jdbc", "testdata", "recorder"),
		"-PrecorderBuildDir="+filepath.Join(scratch, "probe-"+boot),
		"--project-cache-dir", filepath.Join(scratch, "gradle-cache-"+boot),
		"-PspringBootVersion="+boot, "probeClasspath")
	cmd.Env = append(os.Environ(), "GRADLE_USER_HOME="+gradleHome)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		t.Fatalf("gradle probeClasspath (%s): %v\n%s", boot, err, stderr.String())
	}
	var cp []string
	for _, l := range strings.Split(string(stdout), "\n") {
		if p, ok := strings.CutPrefix(l, "@@classpath "); ok {
			p = ansiCSI.ReplaceAllString(strings.TrimSpace(p), "")
			if p != "" {
				cp = append(cp, p)
			}
		}
	}
	if len(cp) == 0 {
		t.Fatalf("empty classpath for boot %s", boot)
	}
	return cp
}

func translateAndCheck(t *testing.T, root, work string, cp []string) *translate.Result {
	t.Helper()
	src := filepath.Join(work, "src", "r2probe")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	javaSrc, err := os.ReadFile("ModelProbeR2.java")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "ModelProbeR2.java"), javaSrc, 0o644); err != nil {
		t.Fatal(err)
	}

	trees := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{filepath.Join(work, "src")},
		Classpath:   cp,
		OutDir:      trees,
		WorkDir:     filepath.Join(work, "javac"),
	})
	if err != nil {
		t.Fatalf("frontend.Export: %v", err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("unresolved references: %v", sum.Unresolved)
	}
	units, err := frontend.Load(trees)
	if err != nil {
		t.Fatal(err)
	}
	compiled := filepath.Join(work, "javac", "classes")
	app, err := appjar.Load(compiled, cp)
	if err != nil {
		t.Fatal(err)
	}
	packModel, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	err = filepath.WalkDir(compiled, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".class") {
			return err
		}
		rel, _ := filepath.Rel(compiled, path)
		classes = append(classes, strings.TrimSuffix(filepath.ToSlash(rel), ".class"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("translating classes: %v", classes)

	res, err := translate.Translate(&translate.Args{
		Model:   model.Build(app, units),
		Packs:   packModel,
		Module:  "github.com/marcelocantos/jago",
		Package: "r2probe",
		Classes: classes,
	})
	if err != nil {
		t.Fatalf("translate.Translate: %v", err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("translator diagnostic: %s: %s (%s %s)", d.Kind, d.Message, d.Class, d.Method)
	}
	if len(res.NotEmitted) > 0 {
		t.Errorf("not emitted (%d): %v", len(res.NotEmitted), res.NotEmitted)
	}

	buildDiags, err := translate.CheckBuild(&translate.Args{
		Module:  "github.com/marcelocantos/jago",
		Package: "r2probe",
	}, res, root, work)
	if err != nil {
		t.Fatalf("translate.CheckBuild: %v", err)
	}
	for _, d := range buildDiags {
		t.Errorf("go build %s:%d: %s (%s %s)", d.File, d.Line, d.Message, d.Class, d.Method)
	}
	return res
}

const javaRunnerSrc = `package r2probe;

import com.zaxxer.hikari.HikariConfig;
import com.zaxxer.hikari.HikariDataSource;
import java.util.List;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.jdbc.support.JdbcTransactionManager;

public class Runner {
    public static void main(String[] args) throws Exception {
        String url = args[0];
        String user = args[1];
        String pass = args[2];
        HikariConfig cfg = new HikariConfig();
        cfg.setJdbcUrl(url);
        cfg.setUsername(user);
        cfg.setPassword(pass);
        cfg.setMaximumPoolSize(4);
        try (HikariDataSource ds = new HikariDataSource(cfg)) {
            JdbcTemplate jdbc = new JdbcTemplate(ds);
            NamedParameterJdbcTemplate named = new NamedParameterJdbcTemplate(jdbc);
            JdbcClient client = JdbcClient.create(named);
            JdbcTransactionManager txm = new JdbcTransactionManager(ds);
            List<String> lines = ModelProbeR2.runLive(ds, jdbc, named, client, txm);
            for (String l : lines) {
                System.out.println("@@LINE " + l);
            }
        }
    }
}
`

const goRunnerSrc = `package main

import (
	"context"
	"fmt"
	"os"

	"r2live/r2probe"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

func main() {
	url, user, pass := os.Args[1], os.Args[2], os.Args[3]
	env := jdbctest.Env{
		"spring.datasource.url":                      url,
		"spring.datasource.username":                 user,
		"spring.datasource.password":                 pass,
		"spring.datasource.hikari.maximum-pool-size": "4",
	}.Load()
	ds, err := jdbc.NewDataSource(env)
	if err != nil {
		panic(err)
	}
	defer ds.Close()
	tpl := jdbc.NewTemplate(ds)
	named := jdbc.NewNamedTemplate(tpl)
	client := jdbc.NewClientNamed(named)
	txm, err := jdbc.NewTransactionManager(ds, env)
	if err != nil {
		panic(err)
	}
	th := java.NewThread(context.Background(), "main")
	lines := r2probe.ModelProbeR2_runLive(th, ds, tpl, named, client, txm)
	for i := int32(0); i < lines.Size(); i++ {
		fmt.Println("@@LINE " + java.AStr(lines.Get(i)))
	}
}
`

func extractLines(stdout string) []string {
	var out []string
	for _, l := range strings.Split(stdout, "\n") {
		if v, ok := strings.CutPrefix(l, "@@LINE "); ok {
			out = append(out, v)
		}
	}
	return out
}

func TestModelProbeR2TranslateBuildAndRunLive(t *testing.T) {
	root := repoRoot(t)
	scratch := scratchDir(t, "jago-review-jdbc-r2-step4")

	// 1. Translate + CheckBuild on Boot 3.5.16 AND Boot 4.2.0
	cp35 := resolveClasspath(t, root, scratch, "3.5.16")
	res35 := translateAndCheck(t, root, filepath.Join(scratch, "work-3.5"), cp35)

	cp42 := resolveClasspath(t, root, scratch, "4.2.0")
	_ = translateAndCheck(t, root, filepath.Join(scratch, "work-4.2"), cp42)
	if t.Failed() {
		t.Fatalf("translation or CheckBuild failed; emitted files saved under %s", scratch)
	}

	// 2. Start Postgres 16 labeled jago-review
	harness.ExtraLabels = []string{"jago-review"}
	ctx := context.Background()
	pg, err := harness.StartPostgres(ctx)
	if err != nil {
		t.Fatalf("StartPostgres: %v", err)
	}
	defer pg.Close()

	// 3. Run ModelProbeR2.runLive on REAL JVM (JDK 21 + Boot 3.5.16)
	if err := pg.Reset(ctx); err != nil {
		t.Fatalf("pg.Reset for JVM: %v", err)
	}
	jvmDir := filepath.Join(scratch, "jvm-run")
	if err := os.MkdirAll(filepath.Join(jvmDir, "r2probe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jvmDir, "r2probe", "Runner.java"), []byte(javaRunnerSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	classes35 := filepath.Join(scratch, "work-3.5", "javac", "classes")
	cpStr := classes35 + string(os.PathListSeparator) + strings.Join(cp35, string(os.PathListSeparator))
	javacCmd := exec.Command("javac", "-cp", cpStr, "-d", jvmDir, filepath.Join(jvmDir, "r2probe", "Runner.java"))
	if out, err := javacCmd.CombinedOutput(); err != nil {
		t.Fatalf("javac Runner.java: %v\n%s", err, out)
	}
	javaCmd := exec.Command("java", "-Duser.timezone=America/New_York",
		"-cp", jvmDir+string(os.PathListSeparator)+cpStr,
		"r2probe.Runner", pg.JDBCURL(), pg.User, pg.Password)
	javaCmd.Env = append(os.Environ(), "TZ=America/New_York")
	jvmOutBytes, err := javaCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("java Runner failed: %v\n%s", err, jvmOutBytes)
	}
	jvmLines := extractLines(string(jvmOutBytes))
	if len(jvmLines) == 0 {
		t.Fatalf("JVM produced 0 @@LINE outputs:\n%s", jvmOutBytes)
	}
	t.Logf("JVM produced %d live lines", len(jvmLines))

	// 4. Reset Postgres and run the EMITTED TRANSLATED Go code!
	if err := pg.Reset(ctx); err != nil {
		t.Fatalf("pg.Reset for Go: %v", err)
	}
	goDir := filepath.Join(scratch, "go-run")
	pkgDir := filepath.Join(goDir, "r2probe")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range res35.Files {
		if err := os.WriteFile(filepath.Join(pkgDir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(goDir, "main.go"), []byte(goRunnerSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	// Copy go.mod / go.sum requirements from root module via a minimal go.mod replacing jago.
	goMod := fmt.Sprintf("module r2live\n\ngo 1.25.0\n\nrequire github.com/marcelocantos/jago v0.0.0\n\nreplace github.com/marcelocantos/jago => %s\n", root)
	if err := os.WriteFile(filepath.Join(goDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	// Run go mod tidy to pull indirect deps from repo
	tidyCmd := exec.Command("go", "mod", "tidy")
	tidyCmd.Dir = goDir
	tidyCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := tidyCmd.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, out)
	}
	goCmd := exec.Command("go", "run", ".", pg.JDBCURL(), pg.User, pg.Password)
	goCmd.Dir = goDir
	goCmd.Env = append(os.Environ(), "GOWORK=off", "TZ=America/New_York")
	goOutBytes, err := goCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("translated Go run failed: %v\n%s", err, goOutBytes)
	}
	goLines := extractLines(string(goOutBytes))
	t.Logf("Translated Go produced %d live lines", len(goLines))

	// 5. Compare every line byte-for-byte!
	n := max(len(jvmLines), len(goLines))
	matches := 0
	for i := 0; i < n; i++ {
		var j, g string
		if i < len(jvmLines) {
			j = jvmLines[i]
		}
		if i < len(goLines) {
			g = goLines[i]
		}
		if j == g {
			matches++
			t.Logf("MATCH [%02d]: %s", i+1, j)
		} else {
			t.Errorf("MISMATCH [%02d]:\n  JVM: %s\n  Go:  %s", i+1, j, g)
		}
	}
	t.Logf("Summary: %d/%d live checks matched byte-for-byte", matches, n)
}

func TestPreparedStatementAsStatementWidening(t *testing.T) {
	root := repoRoot(t)
	scratch := scratchDir(t, "jago-review-jdbc-r2-step4")
	cp35 := resolveClasspath(t, root, scratch, "3.5.16")
	work := filepath.Join(scratch, "work-ps-widening")
	src := filepath.Join(work, "src", "r2wide")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	javaSrc := `package r2wide;
import java.sql.*;
public class PsAsStmt {
    public static int timeoutOf(Connection con) throws SQLException {
        Statement st = con.prepareStatement("SELECT 1");
        return st.getQueryTimeout();
    }
}
`
	if err := os.WriteFile(filepath.Join(src, "PsAsStmt.java"), []byte(javaSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	trees := filepath.Join(work, "trees")
	if _, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{filepath.Join(work, "src")},
		Classpath:   cp35,
		OutDir:      trees,
		WorkDir:     filepath.Join(work, "javac"),
	}); err != nil {
		t.Fatalf("export: %v", err)
	}
	units, err := frontend.Load(trees)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp35)
	if err != nil {
		t.Fatal(err)
	}
	packModel, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	res, err := translate.Translate(&translate.Args{
		Model:   model.Build(app, units),
		Packs:   packModel,
		Module:  "github.com/marcelocantos/jago",
		Package: "r2wide",
		Classes: []string{"r2wide/PsAsStmt"},
	})
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	t.Logf("diagnostics=%d notEmitted=%d", len(res.Diagnostics), len(res.NotEmitted))
	for _, d := range res.Diagnostics {
		t.Logf("diag: %s: %s", d.Kind, d.Message)
	}
	buildDiags, err := translate.CheckBuild(&translate.Args{
		Module:  "github.com/marcelocantos/jago",
		Package: "r2wide",
	}, res, root, work)
	if err != nil {
		t.Fatalf("CheckBuild: %v", err)
	}
	for _, d := range buildDiags {
		t.Logf("build diag: %s:%d: %s", d.File, d.Line, d.Message)
	}
}
