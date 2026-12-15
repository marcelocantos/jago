// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package deps starts the external dependencies of a run in Docker:
// PostgreSQL and a Kafka-compatible broker (Redpanda). Every container
// carries the label jago-oracle and its run id, publishes its ports on
// 127.0.0.1 at ports Docker chooses, and is removed by Stop.
package deps

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Label marks every container the oracle starts.
const Label = "jago-oracle"

// LabelRun carries the run id, so a run removes only its own containers.
const LabelRun = "jago-oracle.run"

// LabelPID carries the oracle process id, for `jago-oracle clean`.
const LabelPID = "jago-oracle.pid"

// dockerPipeGrace bounds draining command output if a Docker helper
// inherits its pipes and outlives cancellation of the CLI.
const dockerPipeGrace = 100 * time.Millisecond

func docker(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.WaitDelay = dockerPipeGrace
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("docker %s: %w", args[0], ctx.Err())
		}
		return "", fmt.Errorf("docker %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// Container is one running container.
type Container struct {
	ID   string
	Name string
}

// RunArgs describes a container to start.
type RunArgs struct {
	RunID string
	Image string
	Env   map[string]string
	// Ports are container ports to publish on 127.0.0.1 at a random host
	// port, as "5432/tcp".
	Ports []string
	// FixedPorts maps container port to a chosen host port.
	FixedPorts map[string]int
	// ShmSize sets /dev/shm (Docker's default, 64 MB, is small for
	// PostgreSQL's dynamic shared memory).
	ShmSize string
	Cmd     []string
}

// Run starts a detached container.
func Run(ctx context.Context, a *RunArgs) (*Container, error) {
	args := []string{"run", "-d", "--rm",
		"--label", Label,
		"--label", LabelRun + "=" + a.RunID,
		"--label", LabelPID + "=" + strconv.Itoa(os.Getpid()),
	}
	for k, v := range a.Env {
		args = append(args, "-e", k+"="+v)
	}
	for _, p := range a.Ports {
		args = append(args, "-p", "127.0.0.1::"+p)
	}
	if a.ShmSize != "" {
		args = append(args, "--shm-size", a.ShmSize)
	}
	for p, host := range a.FixedPorts {
		args = append(args, "-p", fmt.Sprintf("127.0.0.1:%d:%s", host, p))
	}
	args = append(args, a.Image)
	args = append(args, a.Cmd...)
	id, err := docker(ctx, args...)
	if err != nil {
		return nil, err
	}
	return &Container{ID: id}, nil
}

// HostPort returns the host address a container port is published on.
func (c *Container) HostPort(ctx context.Context, port string) (string, error) {
	out, err := docker(ctx, "port", c.ID, port)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "127.0.0.1:") {
			return line, nil
		}
	}
	return "", fmt.Errorf("container %s: port %s not published on 127.0.0.1 (%q)", c.ID[:12], port, out)
}

// Exec runs a command in the container.
func (c *Container) Exec(ctx context.Context, cmd ...string) (string, error) {
	return docker(ctx, append([]string{"exec", c.ID}, cmd...)...)
}

// Stop removes the container.
func (c *Container) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := docker(ctx, "rm", "-f", "-v", c.ID)
	return err
}

// Logs returns the last lines of the container's output.
func (c *Container) Logs(ctx context.Context) string {
	return c.LogsTail(ctx, 50)
}

// LogsTail returns the last n lines (n <= 0: all) of the container's
// output, stdout and stderr together.
func (c *Container) LogsTail(ctx context.Context, n int) string {
	args := []string{"logs"}
	if n > 0 {
		args = append(args, "--tail", fmt.Sprint(n))
	}
	cmd := exec.CommandContext(ctx, "docker", append(args, c.ID)...)
	out, _ := cmd.CombinedOutput()
	return strings.TrimSpace(string(out))
}

// RemoveRun removes every container of a run.
func RemoveRun(runID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ids, err := docker(ctx, "ps", "-aq", "--filter", "label="+LabelRun+"="+runID)
	if err != nil || ids == "" {
		return err
	}
	_, err = docker(ctx, append([]string{"rm", "-f", "-v"}, strings.Fields(ids)...)...)
	return err
}

// Orphans lists oracle containers whose oracle process has gone.
func Orphans(ctx context.Context) ([]string, error) {
	out, err := docker(ctx, "ps", "-a", "--filter", "label="+Label, "--format", `{{.ID}} {{.Label "`+LabelPID+`"}}`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		alive := false
		if len(f) == 2 {
			if pid, err := strconv.Atoi(f[1]); err == nil {
				alive = processAlive(pid)
			}
		}
		if !alive {
			ids = append(ids, f[0])
		}
	}
	return ids, nil
}

// Remove removes the named containers.
func Remove(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := docker(ctx, append([]string{"rm", "-f", "-v"}, ids...)...)
	return err
}

// FreePort asks the kernel for a free TCP port on 127.0.0.1.
func FreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// WaitTCP waits until addr accepts connections.
func WaitTCP(ctx context.Context, addr string) error {
	for {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s did not open: %w", addr, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Forwarder relays TCP from a local port to a target and can refuse
// connections on demand, to make a dependency unavailable.
type Forwarder struct {
	ln     net.Listener
	target string

	mu    sync.Mutex
	down  bool
	conns map[net.Conn]struct{}
	wg    sync.WaitGroup
}

// Forward listens on addr ("127.0.0.1:0" for any port) and relays to
// target.
func Forward(addr, target string) (*Forwarder, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	f := &Forwarder{ln: ln, target: target, conns: map[net.Conn]struct{}{}}
	f.wg.Add(1)
	go f.accept()
	return f, nil
}

// Addr is the local address.
func (f *Forwarder) Addr() string { return f.ln.Addr().String() }

// SetTarget changes where new connections go.
func (f *Forwarder) SetTarget(t string) {
	f.mu.Lock()
	f.target = t
	f.mu.Unlock()
}

// SetDown makes the forwarder close existing connections and refuse new
// ones (true), or relay again (false).
func (f *Forwarder) SetDown(down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = down
	if down {
		for c := range f.conns {
			c.Close()
		}
	}
}

// Close stops the forwarder.
func (f *Forwarder) Close() {
	f.ln.Close()
	f.SetDown(true)
	f.wg.Wait()
}

func (f *Forwarder) accept() {
	defer f.wg.Done()
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		down, target := f.down, f.target
		f.mu.Unlock()
		if down {
			// Reset rather than a clean close: closer to a dead broker.
			if tc, ok := c.(*net.TCPConn); ok {
				tc.SetLinger(0)
			}
			c.Close()
			continue
		}
		f.wg.Add(1)
		go func() {
			defer f.wg.Done()
			f.relay(c, target)
		}()
	}
}

func (f *Forwarder) relay(c net.Conn, target string) {
	s, err := net.DialTimeout("tcp", target, 5*time.Second)
	if err != nil {
		c.Close()
		return
	}
	f.mu.Lock()
	f.conns[c] = struct{}{}
	f.conns[s] = struct{}{}
	f.mu.Unlock()
	done := make(chan struct{}, 2)
	go func() { io.Copy(s, c); s.Close(); done <- struct{}{} }()
	go func() { io.Copy(c, s); c.Close(); done <- struct{}{} }()
	<-done
	<-done
	f.mu.Lock()
	delete(f.conns, c)
	delete(f.conns, s)
	f.mu.Unlock()
}
