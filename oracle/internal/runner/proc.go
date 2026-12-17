// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// proc is the implementation under test, started from its stand.
// LoopbackEnv is the environment variable the oracle sets to 127.0.0.1
// for every stand command (Spring Boot's relaxed name of server.address).
const LoopbackEnv = "SERVER_ADDRESS"

type proc struct {
	cmd     *child.Cmd
	done    chan struct{}
	waitErr error
	logPath string
}

func standCommand(ctx context.Context, st *suite.Stand, args []string, vars map[string]string) (*child.Cmd, error) {
	argv := make([]string, len(args))
	for i, a := range args {
		v, err := suite.Expand(a, vars)
		if err != nil {
			return nil, err
		}
		argv[i] = v
	}
	cmd := child.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = st.FileDir
	if st.Dir != "" {
		d, err := suite.Expand(st.Dir, vars)
		if err != nil {
			return nil, err
		}
		if !filepath.IsAbs(d) {
			d = filepath.Join(st.FileDir, d)
		}
		cmd.Dir = d
	}
	cmd.Env = os.Environ()
	// Every listener a stand starts binds loopback unless the stand says
	// otherwise: a service listening on every address makes macOS ask
	// the owner whether to accept incoming connections, once per
	// executable. Spring Boot and the binaries jago generates read
	// server.address from SERVER_ADDRESS; checkLoopback refuses a
	// listener elsewhere whatever the service reads.
	cmd.Env = append(cmd.Env, LoopbackEnv+"=127.0.0.1")
	for _, k := range sortedKeys(st.Env) {
		v, err := suite.Expand(st.Env[k], vars)
		if err != nil {
			return nil, fmt.Errorf("stand env %s: %w", k, err)
		}
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	return cmd, nil
}

func startAlongside(st *suite.Stand, a suite.Alongside, vars map[string]string, logPath string) (*proc, error) {
	side := *st
	side.Command = a.Command
	side.Dir = a.Dir
	if a.Env != nil {
		side.Env = a.Env
	}
	p, err := startProc(&side, vars, logPath)
	if err != nil {
		return nil, fmt.Errorf("alongside: %w", err)
	}
	return p, nil
}

// waitLog waits until the process's log contains text.
func waitLog(ctx context.Context, p *proc, text string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if p.exited() {
			return fmt.Errorf("alongside process exited before logging %q (%v); log: %s\n%s", text, p.waitErr, p.logPath, tail(p.logPath))
		}
		b, _ := os.ReadFile(p.logPath)
		if strings.Contains(string(b), text) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("alongside process did not log %q within %s; log: %s\n%s", text, timeout, p.logPath, tail(p.logPath))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func startProc(st *suite.Stand, vars map[string]string, logPath string) (*proc, error) {
	cmd, err := standCommand(context.Background(), st, st.Command, vars)
	if err != nil {
		return nil, fmt.Errorf("stand command: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, err
	}
	logf, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(logf, "# %s\n", strings.Join(cmd.Args, " "))
	cmd.Stdout = logf
	cmd.Stderr = logf
	if err := cmd.Start(); err != nil {
		logf.Close()
		return nil, fmt.Errorf("start %s: %w", cmd.Args[0], err)
	}
	p := &proc{cmd: cmd, done: make(chan struct{}), logPath: logPath}
	go func() {
		p.waitErr = cmd.Wait()
		logf.Close()
		close(p.done)
	}()
	return p, nil
}

func (p *proc) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// waitReady polls the stand's readiness path.
func (p *proc) waitReady(ctx context.Context, st *suite.Stand, base string) error {
	deadline := time.Now().Add(time.Duration(st.Ready.Timeout))
	client := &http.Client{Timeout: time.Second}
	for {
		if p.exited() {
			return fmt.Errorf("the implementation exited before it was ready (%v); log: %s\n%s", p.waitErr, p.logPath, tail(p.logPath))
		}
		resp, err := client.Get(base + st.Ready.HTTP)
		if err == nil {
			resp.Body.Close()
			if len(st.Ready.Status) == 0 || slices.Contains(st.Ready.Status, resp.StatusCode) {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the implementation was not ready within %s; log: %s\n%s", time.Duration(st.Ready.Timeout), p.logPath, tail(p.logPath))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// stop sends SIGTERM to the process group, then SIGKILL after the
// stand's timeout. It reports whether SIGKILL was needed.
func (p *proc) stop(timeout time.Duration) (killed bool) {
	if p.exited() {
		return false
	}
	p.cmd.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
		return false
	case <-time.After(timeout):
	}
	p.cmd.Kill()
	<-p.done
	return true
}

// identityTimeout bounds the stand's identity command: a binary that
// does not know the flag may start serving instead of answering.
const identityTimeout = 60 * time.Second

var identityRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// readIdentity runs the stand's identity command and returns the build
// identity it printed. Anything but one line of 64 lower-case hex digits
// is an error: the case cannot be attributed to a build.
func readIdentity(ctx context.Context, st *suite.Stand, vars map[string]string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, identityTimeout)
	defer cancel()
	cmd, err := standCommand(cctx, st, st.Identity, vars)
	if err != nil {
		return "", fmt.Errorf("stand identity: %w", err)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limited{w: &stdout, n: 4096}, &limited{w: &stderr, n: 4096}
	err = cmd.Run()
	if cctx.Err() != nil {
		return "", fmt.Errorf("the stand's identity command %q gave no answer within %s", strings.Join(cmd.Args, " "), identityTimeout)
	}
	if err != nil {
		return "", fmt.Errorf("the stand's identity command %q failed: %v: %s", strings.Join(cmd.Args, " "), err, strings.TrimSpace(stderr.String()))
	}
	id := strings.TrimSpace(stdout.String())
	if !identityRE.MatchString(id) {
		return "", fmt.Errorf("the stand's identity command %q printed %q, not a build identity (64 lower-case hex digits)", strings.Join(cmd.Args, " "), id)
	}
	return id, nil
}

// limited keeps the first n bytes written to it and discards the rest.
type limited struct {
	w io.Writer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

func tail(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > 30 {
		lines = lines[len(lines)-30:]
	}
	return strings.Join(lines, "\n")
}
