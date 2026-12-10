//go:build jagoreview

// Command probes runs the dynamic spring.config.import review scenarios
// (symlink, existing absolute path, chmod 000 unreadable files, real java -jar
// pilot launch) and the Step 3 residue probe (directory classpath vs file:)
// against real Spring Boot 4.2.0, Spring Boot 4.1.3, and rt/config.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/rt/config"
)

type answer struct {
	Found bool   `json:"found"`
	Value string `json:"value"`
	Error string `json:"error"`
}

type bootOut struct {
	Error         string            `json:"error"`
	RootError     string            `json:"root_error"`
	ActiveProfile []string          `json:"active_profiles"`
	Sources       []string          `json:"property_sources"`
	Properties    map[string]answer `json:"properties"`
	Queries       map[string]answer `json:"queries"`
}

func main() {
	lib420 := flag.String("lib420", "", "Boot 4.2.0 lib dir")
	lib413 := flag.String("lib413", "", "Boot 4.1.3 lib dir")
	javaBin := flag.String("java", "java", "java binary")
	javacBin := flag.String("javac", "javac", "javac binary")
	work := flag.String("work", "", "scratch work dir")
	flag.Parse()

	if *lib420 == "" || *lib413 == "" || *work == "" {
		fmt.Fprintln(os.Stderr, "usage: probes -lib420 DIR -lib413 DIR -work DIR [-java BIN] [-javac BIN]")
		os.Exit(2)
	}
	absWork, _ := filepath.Abs(*work)
	abs420, _ := filepath.Abs(*lib420)
	abs413, _ := filepath.Abs(*lib413)
	recorderJava, _ := filepath.Abs("rt/config/testdata/recorder/Recorder.java")

	lines := []struct {
		name string
		lib  string
	}{
		{"4.2.0", abs420},
		{"4.1.3", abs413},
	}

	// 1. ri-22-loc-symlink-file-and-dedup
	runProbe("ri-22-loc-symlink-file-and-dedup", absWork, lines, *javaBin, recorderJava, func(dir string) (string, string, []string, []string, error) {
		w := filepath.Join(dir, "work")
		os.MkdirAll(w, 0o755)
		os.WriteFile(filepath.Join(w, "application.properties"), []byte("spring.config.import=real.properties,link.properties\nk=base\n"), 0o644)
		os.WriteFile(filepath.Join(w, "real.properties"), []byte("k=real\nfrom.real=1\n"), 0o644)
		if err := os.Symlink("real.properties", filepath.Join(w, "link.properties")); err != nil {
			return "", "", nil, nil, err
		}
		return w, "", nil, []string{"k", "from.real"}, nil
	})

	// 2. ri-23-loc-absolute-existing-file
	runProbe("ri-23-loc-absolute-existing-file", absWork, lines, *javaBin, recorderJava, func(dir string) (string, string, []string, []string, error) {
		w := filepath.Join(dir, "work")
		ext := filepath.Join(dir, "external")
		os.MkdirAll(w, 0o755)
		os.MkdirAll(ext, 0o755)
		f1 := filepath.Join(ext, "abs-extra.properties")
		f2 := filepath.Join(ext, "abs-bare.properties")
		os.WriteFile(f1, []byte("k.file=abs-file\nshared=file\n"), 0o644)
		os.WriteFile(f2, []byte("k.bare=abs-bare\nshared=bare\n"), 0o644)
		app := fmt.Sprintf("spring.config.import=file:%s,%s\nk.base=1\nshared=base\n", f1, f2)
		os.WriteFile(filepath.Join(w, "application.properties"), []byte(app), 0o644)
		return w, "", nil, []string{"k.base", "k.file", "k.bare", "shared"}, nil
	})

	// 3. ri-48a-unreadable-mandatory
	runProbe("ri-48a-unreadable-mandatory", absWork, lines, *javaBin, recorderJava, func(dir string) (string, string, []string, []string, error) {
		w := filepath.Join(dir, "work")
		os.MkdirAll(w, 0o755)
		os.WriteFile(filepath.Join(w, "application.properties"), []byte("spring.config.import=secret.properties\nk=base\n"), 0o644)
		sf := filepath.Join(w, "secret.properties")
		os.WriteFile(sf, []byte("k=secret\n"), 0o644)
		os.Chmod(sf, 0o000)
		return w, "", nil, []string{"k"}, nil
	})

	// 4. ri-48b-unreadable-optional
	runProbe("ri-48b-unreadable-optional", absWork, lines, *javaBin, recorderJava, func(dir string) (string, string, []string, []string, error) {
		w := filepath.Join(dir, "work")
		os.MkdirAll(w, 0o755)
		os.WriteFile(filepath.Join(w, "application.properties"), []byte("spring.config.import=optional:secret.properties\nk=base\n"), 0o644)
		sf := filepath.Join(w, "secret.properties")
		os.WriteFile(sf, []byte("k=secret\n"), 0o644)
		os.Chmod(sf, 0o000)
		return w, "", nil, []string{"k"}, nil
	})

	// 5. ri-61-pilot-real-java-jar
	runPilotJavaJar(absWork, lines, *javaBin, *javacBin)

	// 6. Step 3 Residue probe: directory classpath vs file: pointing to same file
	runProbe("residue-dir-classpath-vs-file", absWork, lines, *javaBin, recorderJava, func(dir string) (string, string, []string, []string, error) {
		w := filepath.Join(dir, "work")
		cp := filepath.Join(dir, "cp")
		os.MkdirAll(w, 0o755)
		os.MkdirAll(cp, 0o755)
		os.WriteFile(filepath.Join(cp, "a.properties"), []byte("k=from-a\n"), 0o644)
		os.WriteFile(filepath.Join(w, "application.properties"), []byte("spring.config.import=classpath:/a.properties,file:../cp/a.properties\nk=base\n"), 0o644)
		return w, cp, nil, []string{"k"}, nil
	})
}

func runProbe(name, work string, lines []struct{ name, lib string }, javaBin, recorderJava string, setup func(dir string) (workDir, cpDir string, args, queries []string, err error)) {
	dir := filepath.Join(work, "probe-"+name)
	os.RemoveAll(dir)
	os.MkdirAll(dir, 0o755)
	defer func() {
		filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				os.Chmod(p, 0o644)
			}
			return nil
		})
	}()

	w, cp, cliArgs, queries, err := setup(dir)
	if err != nil {
		fmt.Printf("PROBE %-36s SETUP ERROR: %v\n", name, err)
		return
	}

	// Run Go rt/config
	goArgs := &config.Args{Dir: w, Args: cliArgs}
	if cp != "" {
		goArgs.Classpath = os.DirFS(cp)
	} else {
		goArgs.Classpath = fstest.MapFS{}
	}
	env, goErr := config.Load(goArgs)

	for _, ln := range lines {
		out, err := invokeRecorder(dir, ln.name, ln.lib, w, cp, cliArgs, queries, javaBin, recorderJava)
		if err != nil {
			fmt.Printf("PROBE %-36s %s RECORDER_ERR: %v\n", name, ln.name, err)
			continue
		}
		status, detail := compareProbe(env, goErr, out, queries)
		fmt.Printf("PROBE %-36s %s %-16s %s\n", name, ln.name, status, detail)
	}
}

func invokeRecorder(dir, tag, lib, workDir, cpDir string, cliArgs, queries []string, javaBin, recorderJava string) (*bootOut, error) {
	var in strings.Builder
	for _, a := range cliArgs {
		in.WriteString("arg\t" + a + "\n")
	}
	for _, q := range queries {
		in.WriteString("query\t" + q + "\n")
	}
	inFile := filepath.Join(dir, "in-"+tag+".txt")
	outFile := filepath.Join(dir, "out-"+tag+".json")
	os.WriteFile(inFile, []byte(in.String()), 0o644)
	cp := cpDir
	if cp == "" {
		cp = filepath.Join(dir, "empty-cp")
		os.MkdirAll(cp, 0o755)
	}
	cmd := exec.Command(javaBin, "-XX:TieredStopAtLevel=1", "-XX:+UseSerialGC",
		"-cp", cp+string(os.PathListSeparator)+filepath.Join(lib, "*"),
		recorderJava, inFile, outFile)
	cmd.Dir = workDir
	cmd.Env = []string{}
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, buf.String())
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		return nil, err
	}
	var out bootOut
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func compareProbe(env *config.Environment, goErr error, out *bootOut, queries []string) (string, string) {
	if goErr != nil {
		var ue *config.UnsupportedError
		if errors.As(goErr, &ue) {
			return "REFUSED BY NAME", fmt.Sprintf("feature=%q BootErr=%q BootSources=%q", ue.Feature, out.Error, out.Sources)
		}
		if out.Error != "" {
			return "MATCH", fmt.Sprintf("both failed | Boot=%q (root=%q) | Go=%v", out.Error, out.RootError, goErr)
		}
		return "MISMATCH", fmt.Sprintf("Go failed (%v), Boot succeeded (sources=%q)", goErr, out.Sources)
	}
	if out.Error != "" {
		return "MISMATCH", fmt.Sprintf("Boot failed (%s | root=%s), Go succeeded (sources=%q)", out.Error, out.RootError, env.Sources())
	}
	var diffs []string
	if !eqStrings(env.Sources(), out.Sources) {
		diffs = append(diffs, fmt.Sprintf("Sources Go=%q Boot=%q", env.Sources(), out.Sources))
	}
	for _, q := range queries {
		gv, gok, gerr := env.Lookup(q)
		bw := out.Queries[q]
		if gerr != nil {
			diffs = append(diffs, fmt.Sprintf("query(%s) GoErr=%v Boot=(%v,%q)", q, gerr, bw.Found, bw.Value))
		} else if gok != bw.Found || (gok && gv != bw.Value) {
			diffs = append(diffs, fmt.Sprintf("query(%s) Go=(%v,%q) Boot=(%v,%q)", q, gok, gv, bw.Found, bw.Value))
		}
	}
	if len(diffs) > 0 {
		return "MISMATCH", strings.Join(diffs, " ; ")
	}
	return "MATCH", fmt.Sprintf("sources=%q", env.Sources())
}

func runPilotJavaJar(work string, lines []struct{ name, lib string }, javaBin, javacBin string) {
	base := filepath.Join(work, "probe-ri-61-pilot-java-jar")
	os.RemoveAll(base)
	os.MkdirAll(base, 0o755)

	src := `import org.springframework.boot.SpringApplication;
import org.springframework.boot.WebApplicationType;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.core.env.ConfigurableEnvironment;
import org.springframework.core.env.PropertySource;
import java.util.ArrayList;
import java.util.List;

public class PilotMain {
    public static void main(String[] args) {
        SpringApplication app = new SpringApplication(PilotMain.class);
        app.setWebApplicationType(WebApplicationType.NONE);
        app.setBannerMode(org.springframework.boot.Banner.Mode.OFF);
        try (ConfigurableApplicationContext ctx = app.run(args)) {
            ConfigurableEnvironment env = ctx.getEnvironment();
            String oidc = env.getProperty("oidc.client-id");
            String appv = env.getProperty("app");
            List<String> srcs = new ArrayList<>();
            for (PropertySource<?> ps : env.getPropertySources()) {
                srcs.add(ps.getName());
            }
            System.out.println("RESULT|oidc=" + oidc + "|app=" + appv + "|sources=" + String.join(",", srcs));
        }
    }
}
`
	placements := []struct {
		name      string
		inWork    bool
		besideJar bool
		inJar     bool
		inConfig  bool
		inCfgWild bool
	}{
		{"nowhere", false, false, false, false, false},
		{"working-dir", true, false, false, false, false},
		{"beside-jar", false, true, false, false, false},
		{"inside-jar", false, false, true, false, false},
		{"config-dir", false, false, false, true, false},
		{"config-wildcard-dir", false, false, false, false, true},
		{"all-six", true, true, true, true, true},
	}

	for _, ln := range lines {
		// Compile PilotMain against this Boot line
		clsDir := filepath.Join(base, "classes-"+ln.name)
		os.MkdirAll(clsDir, 0o755)
		javaFile := filepath.Join(clsDir, "PilotMain.java")
		os.WriteFile(javaFile, []byte(src), 0o644)
		cpJars, _ := filepath.Glob(filepath.Join(ln.lib, "*.jar"))
		sort.Strings(cpJars)
		compileCmd := exec.Command(javacBin, "-cp", strings.Join(cpJars, string(os.PathListSeparator)), "-d", clsDir, javaFile)
		if out, err := compileCmd.CombinedOutput(); err != nil {
			fmt.Printf("PROBE ri-61-pilot-real-java-jar          %s COMPILE_ERR: %v\n%s\n", ln.name, err, string(out))
			continue
		}
		classBytes, _ := os.ReadFile(filepath.Join(clsDir, "PilotMain.class"))

		// Build manifest Class-Path with absolute file URIs (72-byte wrapped per JAR spec)
		var cpList []string
		for _, j := range cpJars {
			cpList = append(cpList, "file://"+j)
		}
		manifest := formatManifest("PilotMain", strings.Join(cpList, " "))

		allMatch := true
		var details []string
		for _, pl := range placements {
			pdir := filepath.Join(base, ln.name+"-"+pl.name)
			workDir := filepath.Join(pdir, "cwd")
			jarDir := filepath.Join(pdir, "jardir")
			os.MkdirAll(workDir, 0o755)
			os.MkdirAll(jarDir, 0o755)

			jarFiles := map[string][]byte{
				"META-INF/MANIFEST.MF":   []byte(manifest),
				"PilotMain.class":        classBytes,
				"application.properties": []byte("spring.config.import=optional:oidc.properties\napp=jar\n"),
			}
			cpMap := fstest.MapFS{
				"application.properties": {Data: []byte("spring.config.import=optional:oidc.properties\napp=jar\n")},
			}
			if pl.inJar {
				jarFiles["oidc.properties"] = []byte("oidc.client-id=from-jar\n")
				cpMap["oidc.properties"] = &fstest.MapFile{Data: []byte("oidc.client-id=from-jar\n")}
			}
			if pl.inWork {
				os.WriteFile(filepath.Join(workDir, "oidc.properties"), []byte("oidc.client-id=from-workdir\n"), 0o644)
			}
			if pl.besideJar {
				os.WriteFile(filepath.Join(jarDir, "oidc.properties"), []byte("oidc.client-id=from-beside-jar\n"), 0o644)
			}
			if pl.inConfig {
				os.MkdirAll(filepath.Join(workDir, "config"), 0o755)
				os.WriteFile(filepath.Join(workDir, "config", "oidc.properties"), []byte("oidc.client-id=from-config\n"), 0o644)
			}
			if pl.inCfgWild {
				os.MkdirAll(filepath.Join(workDir, "config", "oidc"), 0o755)
				os.WriteFile(filepath.Join(workDir, "config", "oidc", "oidc.properties"), []byte("oidc.client-id=from-config-wild\n"), 0o644)
			}

			jarPath := filepath.Join(jarDir, "pilot.jar")
			if err := writeJar(jarPath, jarFiles); err != nil {
				allMatch = false
				details = append(details, pl.name+":jarerr="+err.Error())
				continue
			}

			cmd := exec.Command(javaBin, "-XX:TieredStopAtLevel=1", "-XX:+UseSerialGC", "-jar", jarPath)
			cmd.Dir = workDir
			cmd.Env = []string{}
			out, err := cmd.CombinedOutput()
			if err != nil {
				allMatch = false
				details = append(details, fmt.Sprintf("%s:javaerr=%v(%s)", pl.name, err, tailStr(string(out), 200)))
				continue
			}
			bootVal := "<missing>"
			for _, line := range strings.Split(string(out), "\n") {
				if strings.HasPrefix(line, "RESULT|") {
					for _, part := range strings.Split(line, "|") {
						if v, ok := strings.CutPrefix(part, "oidc="); ok {
							bootVal = v
						}
					}
				}
			}

			env, gerr := config.Load(&config.Args{Dir: workDir, Classpath: cpMap})
			goVal := "<err>"
			if gerr != nil {
				goVal = "ERR:" + gerr.Error()
			} else if v, ok, _ := env.Lookup("oidc.client-id"); ok {
				goVal = v
			} else {
				goVal = "null"
			}
			if bootVal != goVal {
				allMatch = false
				details = append(details, fmt.Sprintf("%s(Boot=%s,Go=%s)", pl.name, bootVal, goVal))
			} else {
				details = append(details, fmt.Sprintf("%s=%s", pl.name, goVal))
			}
		}
		status := "MATCH"
		if !allMatch {
			status = "MISMATCH"
		}
		fmt.Printf("PROBE %-36s %s %-16s %s\n", "ri-61-pilot-real-java-jar", ln.name, status, strings.Join(details, ", "))
	}
}

func formatManifest(mainClass, classPath string) string {
	var b strings.Builder
	b.WriteString("Manifest-Version: 1.0\r\n")
	b.WriteString("Main-Class: " + mainClass + "\r\n")
	line := "Class-Path: " + classPath
	for len(line) > 70 {
		b.WriteString(line[:70] + "\r\n")
		line = " " + line[70:]
	}
	b.WriteString(line + "\r\n\r\n")
	return b.String()
}

func writeJar(path string, files map[string][]byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	var keys []string
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	// Put manifest first
	for _, k := range keys {
		if k == "META-INF/MANIFEST.MF" {
			w, err := zw.Create(k)
			if err != nil {
				return err
			}
			w.Write(files[k])
		}
	}
	for _, k := range keys {
		if k == "META-INF/MANIFEST.MF" {
			continue
		}
		w, err := zw.Create(k)
		if err != nil {
			return err
		}
		w.Write(files[k])
	}
	return zw.Close()
}

func tailStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func eqStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
