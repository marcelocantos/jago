package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

func main() {
	boot := flag.String("boot", "", "Spring Boot version (e.g. 4.0.2 or 3.5.16)")
	profiles := flag.String("profiles", "", "comma-separated profiles (empty = all)")
	skipEncoders := flag.Bool("skip-encoders", false, "skip encoder oracle")
	flag.Parse()
	if *boot == "" {
		fmt.Fprintln(os.Stderr, "-boot is required")
		os.Exit(2)
	}
	if err := run(*boot, *profiles, *skipEncoders); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

func cmdOut(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

func run(boot, onlyCSV string, skipEncoders bool) error {
	parts := strings.Split(boot, ".")
	if len(parts) < 2 {
		return fmt.Errorf("bad boot version %q", boot)
	}
	major, line := parts[0], parts[0]+"."+parts[1]
	root, err := cmdOut("scratch-root")
	if err != nil {
		return fmt.Errorf("scratch-root: %w", err)
	}
	javaHome, err := cmdOut("/usr/libexec/java_home", "-v", "21")
	if err != nil {
		return fmt.Errorf("java_home: %w", err)
	}
	scratch := filepath.Join(root, "jago-review-security-rec")
	buildDir := filepath.Join(scratch, "boot-"+line)
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return err
	}
	javaDir, err := filepath.Abs("docs/reviews/rt-security/java")
	if err != nil {
		return err
	}
	gradle := exec.Command("gradle", "-q", "--console=plain", "installDist",
		"-PbootVersion="+boot, "-PrecorderBuildDir="+buildDir,
		"--project-cache-dir", filepath.Join(scratch, "gradle-cache-"+line))
	gradle.Dir = javaDir
	gradle.Env = append(os.Environ(), "JAVA_HOME="+javaHome)
	gradle.Stdout, gradle.Stderr = os.Stderr, os.Stderr
	if err := gradle.Run(); err != nil {
		return fmt.Errorf("gradle installDist: %w", err)
	}
	lib := filepath.Join(buildDir, "install", "adv-recorder", "lib")
	versions, err := libVersions(lib)
	if err != nil {
		return err
	}

	outDir := filepath.Join("docs/reviews/rt-security/recordings", "boot-"+line)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	only := map[string]bool{}
	for _, p := range strings.Split(onlyCSV, ",") {
		if p != "" {
			only[p] = true
		}
	}

	reqPaths, err := filepath.Glob("docs/reviews/rt-security/requests/adv-*.txt")
	if err != nil {
		return err
	}
	sort.Strings(reqPaths)

	total := 0
	for _, rp := range reqPaths {
		profile := strings.TrimSuffix(filepath.Base(rp), ".txt")
		if len(only) > 0 && !only[profile] {
			continue
		}
		list, err := sectest.ReadList(rp)
		if err != nil {
			return err
		}
		reqs := list.For(major)
		if len(reqs) == 0 {
			continue
		}
		exchanges, chainsText, err := recordProfile(javaHome, scratch, lib, profile, reqs)
		if err != nil {
			return fmt.Errorf("profile %s: %w", profile, err)
		}
		f := &sectest.File{
			Recorded: map[string]string{"spring-boot": boot, "configuration": profile},
			Exchange: exchanges,
		}
		for k, v := range versions {
			f.Recorded[k] = v
		}
		if err := sectest.Save(filepath.Join(outDir, profile+".json"), f); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, profile+".chains.txt"), []byte(chainsText), 0o644); err != nil {
			return err
		}
		fmt.Printf("[boot-%s] %s: %d exchanges\n", line, profile, len(exchanges))
		total += len(exchanges)
	}
	fmt.Printf("[boot-%s] HTTP total: %d exchanges\n", line, total)

	if !skipEncoders && (len(only) == 0 || only["adv-encoders"]) {
		if err := recordEncoders(javaHome, scratch, lib, outDir); err != nil {
			return fmt.Errorf("encoders: %w", err)
		}
	}
	return nil
}

func libVersions(lib string) (map[string]string, error) {
	entries, err := os.ReadDir(lib)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".jar")
		for _, want := range []string{"spring-security-web", "spring-security-config", "spring-security-crypto", "spring-webmvc", "tomcat-embed-core"} {
			if rest, ok := strings.CutPrefix(name, want+"-"); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
				out[want] = rest
			}
		}
	}
	return out, nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func startReviewDB(ctx context.Context) (*harness.Postgres, *sectest.Hooks, error) {
	harness.ExtraLabels = []string{"jago-review-security"}
	pg, err := harness.StartPostgres(ctx)
	if err != nil {
		return nil, nil, err
	}
	conn, err := pg.Connect(ctx, "jago-review-setup")
	if err != nil {
		pg.Close()
		return nil, nil, err
	}
	defer conn.Close(ctx)
	for _, name := range []string{"schema.sql", "data.sql"} {
		sqlBytes, err := os.ReadFile(filepath.Join("docs/reviews/rt-security/jdbc", name))
		if err != nil {
			pg.Close()
			return nil, nil, err
		}
		if _, err := conn.Exec(ctx, string(sqlBytes)).ReadAll(); err != nil {
			pg.Close()
			return nil, nil, fmt.Errorf("jdbc/%s: %w", name, err)
		}
	}
	hooks := &sectest.Hooks{
		Before: func(*sectest.Request) error {
			c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return pg.Begin(c)
		},
		After: func(e *sectest.Exchange) error {
			c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			tr, err := pg.End(c)
			if err != nil {
				return err
			}
			for _, entry := range tr.Entries {
				if entry.Error != "" {
					return fmt.Errorf("pg error: %s", entry.Error)
				}
				e.SQL = append(e.SQL, sectest.Statement{Conn: entry.Conn, SQL: entry.SQL, Parameters: entry.Parameters, Simple: entry.Simple})
			}
			return nil
		},
	}
	return pg, hooks, nil
}

func recordProfile(javaHome, scratch, lib, profile string, reqs []sectest.Request) ([]sectest.Exchange, string, error) {
	port, err := freePort()
	if err != nil {
		return nil, "", err
	}
	var extra []string
	var hooks *sectest.Hooks
	if profile == "adv-jdbc" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		pg, h, err := startReviewDB(ctx)
		if err != nil {
			return nil, "", err
		}
		defer pg.Close()
		extra = []string{
			"--spring.datasource.url=" + pg.JDBCURL(),
			"--spring.datasource.username=" + pg.User,
			"--spring.datasource.password=" + pg.Password,
		}
		hooks = h
	}
	logPath := filepath.Join(scratch, "log-"+profile+".txt")
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, "", err
	}
	defer logFile.Close()
	cmd := exec.Command(filepath.Join(javaHome, "bin", "java"),
		"-Duser.timezone=UTC", "-Dfile.encoding=UTF-8", "-cp", filepath.Join(lib, "*"), "adv.AdvApp",
		"--spring.profiles.active="+profile, fmt.Sprintf("--server.port=%d", port), "--server.address=127.0.0.1",
		"--logging.level.org.springframework.security.web.DefaultSecurityFilterChain=DEBUG")
	cmd.Args = append(cmd.Args, extra...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		return nil, "", err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer func() {
		_ = cmd.Process.Kill()
		<-exited
	}()

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(90 * time.Second)
	for {
		select {
		case err := <-exited:
			exited <- err
			tail, _ := os.ReadFile(logPath)
			if len(tail) > 4000 {
				tail = tail[len(tail)-4000:]
			}
			return nil, "", fmt.Errorf("app exited early (%v):\n%s", err, tail)
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, "", fmt.Errorf("app did not listen within 90s; see %s", logPath)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if hooks != nil {
		time.Sleep(2 * time.Second)
	}
	exchanges, err := sectest.RunWith(addr, reqs, hooks)
	if err != nil {
		return nil, "", err
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		return nil, "", err
	}
	var chains strings.Builder
	for _, line := range strings.Split(string(logData), "\n") {
		_, filters, ok := strings.Cut(line, " with filters: ")
		if !ok || !strings.Contains(line, "Will secure ") {
			continue
		}
		chains.WriteString(strings.Join(strings.Split(strings.TrimSpace(filters), ", "), " ") + "\n")
	}
	return exchanges, chains.String(), nil
}

func recordEncoders(javaHome, scratch, lib, outDir string) error {
	// Generate Go hashes to cross-verify with real Spring!
	goHashesPath := filepath.Join(scratch, "go-hashes.tsv")
	if err := writeGoHashes(goHashesPath); err != nil {
		return err
	}
	outPath := filepath.Join(outDir, "adv-encoders.jsonl")
	cmd := exec.Command(filepath.Join(javaHome, "bin", "java"), "-Dfile.encoding=UTF-8",
		"-cp", filepath.Join(lib, "*"), "adv.AdvEncoders", outPath, goHashesPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("AdvEncoders: %w\n%s", err, out)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return err
	}
	fmt.Printf("adv-encoders: %d cases recorded\n", bytes.Count(data, []byte("\n")))
	return nil
}

func writeGoHashes(path string) error {
	encoders := map[string]security.PasswordEncoder{
		"bcrypt":        security.NewBCryptPasswordEncoder(nil),
		"bcrypt($2a,4)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2a", Strength: 4}),
		"bcrypt($2b,5)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2b", Strength: 5}),
		"bcrypt($2y,6)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2y", Strength: 6}),
		"delegating":    security.CreateDelegatingPasswordEncoder(),
		"noop":          security.NoOpPasswordEncoderInstance(),
		"pbkdf2(v5_8)":  security.Pbkdf2DefaultsForSpringSecurity_v5_8(),
		"pbkdf2(v5_5)":  security.Pbkdf2DefaultsForSpringSecurity_v5_5(),
		"scrypt(v5_8)":  security.SCryptDefaultsForSpringSecurity_v5_8(),
		"scrypt(v4_1)":  security.SCryptDefaultsForSpringSecurity_v4_1(),
		"argon2(v5_8)":  security.Argon2DefaultsForSpringSecurity_v5_8(),
		"argon2(v5_2)":  security.Argon2DefaultsForSpringSecurity_v5_2(),
		"sha256":        security.NewStandardPasswordEncoder(),
		"MD5":           security.NewMessageDigestPasswordEncoder("MD5"),
		"SHA-256":       security.NewMessageDigestPasswordEncoder("SHA-256"),
		"ldap":          security.NewLdapShaPasswordEncoder(),
	}
	names := make([]string, 0, len(encoders))
	for k := range encoders {
		names = append(names, k)
	}
	sort.Strings(names)
	pws := []string{
		"",
		"secret",
		strings.Repeat("a", 72),
		strings.Repeat("é", 36), // 72 UTF-8 bytes
		"abc\x00def",
		"päss🔑密码\u00ff\u0080",
	}
	var b strings.Builder
	for _, name := range names {
		enc := encoders[name]
		for _, pw := range pws {
			h := enc.Encode(pw)
			fmt.Fprintf(&b, "%s\t%s\t%s\n", name, hex.EncodeToString([]byte(pw)), h)
		}
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
