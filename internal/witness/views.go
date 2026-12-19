// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package witness

import (
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
)

// The view recorder is separate from the witness's other sources: it
// needs Thymeleaf and Spring MVC on the application's class path.
//
//go:embed views
var viewSource embed.FS

// ViewStep is one request of a recording. A Path of "@location" follows
// the redirect of the step before it.
type ViewStep struct {
	Name   string            `json:"name"`
	Method string            `json:"method"`
	Path   string            `json:"path"`
	Form   map[string]string `json:"form,omitempty"`
}

// ViewArgs are the inputs of RecordViews.
type ViewArgs struct {
	// Jar is the application's executable jar.
	Jar string `json:"-"`
	// WorkDir holds the exploded jar, the recorder and the log.
	WorkDir string `json:"-"`
	// OutDir receives events.json and, for each locale and step,
	// <locale>/<step>.hdr, .html (the body the JVM sent) and, when a
	// template was rendered, .json (what it was rendered from).
	OutDir string `json:"-"`
	// Locales are the lang parameters; each has a session of its own,
	// whose first step carries ?lang=.
	Locales []string   `json:"locales"`
	Steps   []ViewStep `json:"steps"`
}

// RecordViews runs the application with the view recorder attached,
// sends the steps and writes what was sent and what it was rendered
// from. The JVM is stopped before it returns.
func RecordViews(ctx context.Context, args *ViewArgs) error {
	java, err := jdk.Tool("java")
	if err != nil {
		return err
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return err
	}
	work, err := filepath.Abs(args.WorkDir)
	if err != nil {
		return err
	}
	out, err := filepath.Abs(args.OutDir)
	if err != nil {
		return err
	}
	exploded := filepath.Join(work, "exploded")
	startClass, err := explode(args.Jar, exploded)
	if err != nil {
		return err
	}
	cp := strings.Join([]string{filepath.Join(exploded, "BOOT-INF", "classes"), filepath.Join(exploded, "BOOT-INF", "lib", "*")}, string(os.PathListSeparator))
	classes := filepath.Join(work, "recorder")
	if err := buildViewRecorder(ctx, javac, classes, cp); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	port, err := freePort()
	if err != nil {
		return err
	}
	log, err := os.Create(filepath.Join(work, "boot.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	// The JVM's default locale is where a language with no bundle of
	// its own ends up: pinned, so that recordings do not depend on the
	// machine.
	cmd := child.CommandContext(ctx, java, "-Duser.language=en", "-Duser.country=AU",
		"-Djago.views.out="+out, "-Djago.views.packages="+startClass[:strings.LastIndexByte(startClass, '.')],
		"-cp", cp+string(os.PathListSeparator)+classes, startClass,
		fmt.Sprintf("--server.port=%d", port), "--server.address=127.0.0.1")
	cmd.Dir = work
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	defer func() {
		_ = cmd.Process.Kill()
		<-exited
	}()
	for {
		data, err := os.ReadFile(log.Name())
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "jago views: ready") {
			break
		}
		select {
		case <-exited:
			return fmt.Errorf("witness: the application stopped; end of its log:\n%s", data[max(0, len(data)-4000):])
		case <-ctx.Done():
			return fmt.Errorf("witness: %w; end of the log:\n%s", ctx.Err(), data[max(0, len(data)-4000):])
		case <-time.After(200 * time.Millisecond):
		}
	}
	client := &http.Client{
		Timeout:       2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	for _, locale := range args.Locales {
		if err := recordSession(ctx, client, base, out, locale, args.Steps); err != nil {
			return err
		}
	}
	return nil
}

func recordSession(ctx context.Context, client *http.Client, base, out, locale string, steps []ViewStep) error {
	cookie, location := "", ""
	for i, step := range steps {
		path := step.Path
		if path == "@location" {
			u, err := url.Parse(location)
			if err != nil || location == "" {
				return fmt.Errorf("witness: step %s follows no redirect (%q)", step.Name, location)
			}
			path = u.RequestURI()
		}
		if i == 0 {
			sep := "?"
			if strings.Contains(path, "?") {
				sep = "&"
			}
			path += sep + "lang=" + url.QueryEscape(locale)
		}
		var body io.Reader
		if step.Form != nil {
			form := url.Values{}
			for k, v := range step.Form {
				form.Set(k, v)
			}
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, step.Method, base+path, body)
		if err != nil {
			return err
		}
		name := locale + "/" + step.Name
		req.Header.Set("Accept", "text/html")
		req.Header.Set("X-Jago-Case", name)
		if body != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("witness: %s: %w", name, err)
		}
		page, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("witness: %s: %w", name, err)
		}
		for _, c := range resp.Cookies() {
			if c.Name == "JSESSIONID" {
				cookie = c.Name + "=" + c.Value
			}
		}
		location = resp.Header.Get("Location")
		var hdr strings.Builder
		fmt.Fprintf(&hdr, "%s %d \n", resp.Proto, resp.StatusCode)
		var keys []string
		for k := range resp.Header {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			for _, v := range resp.Header[k] {
				fmt.Fprintf(&hdr, "%s: %s\n", k, v)
			}
		}
		file := filepath.Join(out, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file+".hdr", []byte(hdr.String()), 0o644); err != nil {
			return err
		}
		if resp.StatusCode/100 != 3 {
			if err := os.WriteFile(file+".html", page, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func buildViewRecorder(ctx context.Context, javac, dir, classpath string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	var paths []string
	err := fs.WalkDir(viewSource, "views", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := viewSource.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, "src", strings.TrimPrefix(p, "views/"))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		paths = append(paths, dst)
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		return err
	}
	out, err := child.CommandContext(ctx, javac, append([]string{"-nowarn", "--release", "17", "-cp", classpath, "-d", dir}, paths...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("witness: compiling the view recorder: %w\n%s", err, out)
	}
	meta := filepath.Join(dir, "META-INF")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return err
	}
	const factories = "org.springframework.context.ApplicationListener=jago.witness.views.ViewRecorder\n" +
		"org.springframework.context.ApplicationContextInitializer=jago.witness.views.ViewRecorder\n"
	return os.WriteFile(filepath.Join(meta, "spring.factories"), []byte(factories), 0o644)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
