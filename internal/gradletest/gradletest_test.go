// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gradletest

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
)

func TestCacheMiss(t *testing.T) {
	for out, want := range map[string]bool{
		"> No cached version of org.springframework.boot:spring-boot-loader-tools:4.0.2 available for offline mode.":                        true,
		"Plugin [id: 'org.springframework.boot'] was not found ... (could not resolve plugin artifact) ... offline mode":                    true,
		"- Plugin Repositories (could not resolve plugin artifact 'org.springframework.boot:org.springframework.boot.gradle.plugin:4.0.2')": true,
		"error: cannot find symbol\n  symbol: class Foo":                                                                                    false,
		"Received status code 429 from server: Too Many Requests":                                                                           false,
	} {
		if got := CacheMiss([]byte(out)); got != want {
			t.Errorf("CacheMiss(%q) = %v, want %v", out, got, want)
		}
	}
}

// A second holder of the online lock waits until the first releases it.
func TestLockExcludes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jago-online.lock")
	unlock, err := lock(path)
	if err != nil {
		t.Fatal(err)
	}
	var got atomic.Bool
	done := make(chan struct{})
	go func() {
		u, err := lock(path)
		if err != nil {
			t.Error(err)
		} else {
			got.Store(true)
			u()
		}
		close(done)
	}()
	time.Sleep(300 * time.Millisecond)
	if got.Load() {
		t.Fatal("a second holder took the lock while the first held it")
	}
	unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the second holder never took the released lock")
	}
}

// proxy counts the connections Gradle opens when told to use it for
// HTTP and HTTPS, and closes each at once.
type proxy struct {
	ln    net.Listener
	conns atomic.Int64
}

func startProxy(t *testing.T) *proxy {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &proxy{ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			p.conns.Add(1)
			c.Close()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return p
}

func (p *proxy) args() []string {
	port := p.ln.Addr().(*net.TCPAddr).Port
	var a []string
	for _, s := range []string{"http", "https"} {
		a = append(a, "-D"+s+".proxyHost=127.0.0.1", "-D"+s+".proxyPort="+strconv.Itoa(port))
	}
	return append(a, "-Dhttp.nonProxyHosts=")
}

func java21(t *testing.T) string {
	if _, err := exec.LookPath("gradle"); err != nil {
		t.Skip("gradle is not on PATH")
	}
	if h := os.Getenv("JAGO_JAVA_HOME"); h != "" {
		return h
	}
	out, err := child.Command("/usr/libexec/java_home", "-v", "21").Output()
	if err != nil {
		t.Skip("no JDK 21")
	}
	return strings.TrimSpace(string(out))
}

// seedArgs builds the seeded application, the fixture every gate builds.
func seedArgs(t *testing.T, dir string) []string {
	src, _ := filepath.Abs(filepath.Join("..", "build", "testdata", "seedapp"))
	return []string{"-q", "-p", src, "bootJar", "printClasspath", "-PseedBuildDir=" + filepath.Join(dir, "build"),
		"--project-cache-dir", filepath.Join(dir, "gradle-project")}
}

// Two concurrent fixture builds on the warm shared home make no network
// request. The counting proxy is shown to see Gradle's requests first:
// an online build on an empty home goes through it.
func TestConcurrentWarmBuildsMakeNoNetworkRequests(t *testing.T) {
	jh := java21(t)

	// The proxy sees an online build: Run on an empty home misses the
	// cache offline, takes the lock and goes online, through the proxy
	// (which refuses it, so the build fails).
	seen := startProxy(t)
	t.Setenv("JAGO_GRADLE_HOME", t.TempDir())
	res, err := Run(jh, append(seedArgs(t, t.TempDir()), seen.args()...)...)
	if err == nil || !res.Online {
		t.Fatalf("an empty home should miss offline and go online: online=%v err=%v", res.Online, err)
	}
	if seen.conns.Load() == 0 {
		t.Fatal("the proxy saw no request from an online build, so it cannot show the warm builds made none")
	}

	// Warm: the shared home. The first build fills it if it is cold
	// (online, through the real network); then two run at once through
	// the counting proxy.
	t.Setenv("JAGO_GRADLE_HOME", "")
	if _, err := Run(jh, seedArgs(t, t.TempDir())...); err != nil {
		t.Skipf("could not warm the shared home (network?): %v", err)
	}
	p := startProxy(t)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	online := make([]bool, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := Run(jh, append(seedArgs(t, t.TempDir()), p.args()...)...)
			errs[i], online[i] = err, r.Online
		}()
	}
	wg.Wait()
	for i := range 2 {
		if errs[i] != nil {
			t.Errorf("warm build %d: %v", i, errs[i])
		}
		if online[i] {
			t.Errorf("warm build %d went online", i)
		}
	}
	if n := p.conns.Load(); n != 0 {
		t.Errorf("two warm builds opened %d network connections, want 0", n)
	}
}
