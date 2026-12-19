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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/internal/child"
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
	cmd := child.CommandContext(ctx, "docker", args...)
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
	cmd := child.CommandContext(ctx, "docker", append(args, c.ID)...)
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

	// Refusals while down. Reset when the outage starts.
	// refusals counts Kafka Produce requests, plus connections whose
	// request could not be read. Metadata and other chatter is other:
	// a client keeps refreshing metadata long after a record has expired,
	// so that chatter is not the producer still sending (D47).
	refusals      int
	other         int
	lastRefusal   time.Time
	maxRefusalGap time.Duration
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
	if down && !f.down {
		f.refusals = 0
		f.other = 0
		f.lastRefusal = time.Time{}
		f.maxRefusalGap = 0
	}
	f.down = down
	if down {
		for c := range f.conns {
			c.Close()
		}
	}
}

// Refusals reports produce attempts refused since the outage started:
// how many, when the latest one arrived, and the longest gap between
// two consecutive ones. A connection that sent no readable Kafka
// request counts as a produce attempt, so a give-up is never declared
// from a request the forwarder did not see. Metadata does not count
// (D47).
func (f *Forwarder) Refusals() (n int, last time.Time, maxGap time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refusals, f.lastRefusal, f.maxRefusalGap
}

// OtherRefusals is connections refused since the outage started that
// carried a Kafka request other than Produce, mostly metadata refresh.
func (f *Forwarder) OtherRefusals() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.other
}

func (f *Forwarder) noteRefusal(now time.Time, produce bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !produce {
		f.other++
		return
	}
	if !f.lastRefusal.IsZero() {
		if g := now.Sub(f.lastRefusal); g > f.maxRefusalGap {
			f.maxRefusalGap = g
		}
	}
	f.lastRefusal = now
	f.refusals++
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
			f.wg.Add(1)
			go func() {
				defer f.wg.Done()
				f.refuse(c)
			}()
			continue
		}
		f.wg.Add(1)
		go func() {
			defer f.wg.Done()
			f.relay(c, target)
		}()
	}
}

// kafkaMaxFrame is a bound on one request or response while the broker
// is down. A larger frame is not forwarded; the connection is a produce
// attempt the forwarder could not classify, and it is closed.
const kafkaMaxFrame = 32 << 20

// refuse relays every Kafka request except Produce. The client's first
// request on a connection is ApiVersions, and Produce follows only after
// that handshake; resetting the first request hides the send (cv 4308,
// 5513 non-produce connections and no Produce). A Produce request is
// counted and the connection reset, so the record cannot be delivered
// while the outage lasts (D47).
func (f *Forwarder) refuse(c net.Conn) {
	f.mu.Lock()
	target := f.target
	f.mu.Unlock()
	up, err := net.DialTimeout("tcp", target, 5*time.Second)
	if err != nil {
		resetConn(c)
		f.noteRefusal(time.Now(), true)
		return
	}
	f.mu.Lock()
	f.conns[c] = struct{}{}
	f.conns[up] = struct{}{}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.conns, c)
		delete(f.conns, up)
		f.mu.Unlock()
		c.Close()
		up.Close()
	}()
	for {
		dropped, err := relayKafkaRequest(c, up, func(api int) bool {
			f.mu.Lock()
			down := f.down
			f.mu.Unlock()
			if !down {
				return false
			}
			// Produce is api key 0. Anything else is relayed so the
			// handshake can finish and the next request can be a Produce.
			f.noteRefusal(time.Now(), api == 0)
			return api == 0
		})
		if err != nil || dropped {
			if dropped {
				resetConn(c)
			}
			return
		}
		f.mu.Lock()
		down := f.down
		f.mu.Unlock()
		if !down {
			splice(c, up)
			return
		}
	}
}

// relayKafkaRequest reads one request from client. drop reports whether
// that request must not reach the broker. A dropped request is not
// written; the caller resets the connection. Otherwise the request is
// written upstream and one response frame is copied back.
func relayKafkaRequest(client, up net.Conn, drop func(api int) bool) (bool, error) {
	size, err := readFrameSize(client)
	if err != nil {
		return false, err
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(client, body); err != nil {
		return false, err
	}
	api := int(body[0])<<8 | int(body[1])
	if drop(api) {
		return true, nil
	}
	var szb [4]byte
	szb[0] = byte(size >> 24)
	szb[1] = byte(size >> 16)
	szb[2] = byte(size >> 8)
	szb[3] = byte(size)
	if _, err := up.Write(szb[:]); err != nil {
		return false, err
	}
	if _, err := up.Write(body); err != nil {
		return false, err
	}
	return false, copyFrame(up, client)
}

func readFrameSize(c net.Conn) (int, error) {
	var szb [4]byte
	if _, err := io.ReadFull(c, szb[:]); err != nil {
		return 0, err
	}
	size := int(szb[0])<<24 | int(szb[1])<<16 | int(szb[2])<<8 | int(szb[3])
	if size < 2 || size > kafkaMaxFrame {
		return 0, fmt.Errorf("kafka frame size %d", size)
	}
	return size, nil
}

func copyFrame(from, to net.Conn) error {
	size, err := readFrameSize(from)
	if err != nil {
		return err
	}
	if _, err := to.Write([]byte{byte(size >> 24), byte(size >> 16), byte(size >> 8), byte(size)}); err != nil {
		return err
	}
	_, err = io.CopyN(to, from, int64(size))
	return err
}

func resetConn(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		tc.SetLinger(0)
	}
	c.Close()
}

func splice(a, b net.Conn) {
	done := make(chan struct{}, 2)
	go func() { io.Copy(b, a); b.Close(); done <- struct{}{} }()
	go func() { io.Copy(a, b); a.Close(); done <- struct{}{} }()
	<-done
	<-done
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
