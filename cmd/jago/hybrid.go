// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/cut"
)

func init() {
	commands["hybrid"] = command{"run the Java service on an internal port and the generated Go binary in front of it", runHybrid}
}

// runHybrid is one command line for an oracle stand: the original
// service, unchanged, on a free loopback port, and the converted
// binary where the service listened, with jago.upstream.url pointing
// at the Java service. The Go binary starts only once the Java service
// answers, so a readiness probe through it means both are up. Either
// process exiting stops the other; SIGTERM and SIGINT reach both.
func runHybrid(args []string) error {
	fs := flag.NewFlagSet("hybrid", flag.ContinueOnError)
	goBin := fs.String("go", "", "the generated binary (required)")
	jar := fs.String("jar", "", "the original application's jar (required)")
	javaCmd := fs.String("java", "", "the java launcher (default: $JAVA_HOME/bin/java)")
	var jvmArgs multiFlag
	fs.Var(&jvmArgs, "jvm-arg", "a JVM option for the Java service (repeatable)")
	ready := fs.String("ready", "/", "path the Java service must answer (any status) before the Go binary starts")
	timeout := fs.Duration("timeout", 3*time.Minute, "bound on the Java service's start")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago hybrid -go BIN -jar APP.jar [-java JAVA] [-jvm-arg ARG]... [-ready PATH] -- [Spring arguments ...]")
		fmt.Fprintln(fs.Output(), "Both processes get the Spring arguments and this environment; the Java service's --server.port is replaced by a free port.")
		fmt.Fprintln(fs.Output(), "Kafka listeners the binary converted get no container in the Java service (docs/design/kafka.md, Hybrid deployment);")
		fmt.Fprintln(fs.Output(), "Temporal activity beans whose activities the binary runs are registered on no task queue there (docs/design/temporal.md, Hybrid deployment).")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if *goBin == "" || *jar == "" {
		fs.Usage()
		return fmt.Errorf("hybrid: -go and -jar are required")
	}
	spring := fs.Args()
	java := *javaCmd
	if java == "" {
		home := os.Getenv("JAVA_HOME")
		if home == "" {
			return fmt.Errorf("hybrid: set -java or JAVA_HOME")
		}
		java = home + "/bin/java"
	}
	port, err := freePort()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "jago-hybrid-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	// What the binary converted is cut from the Java service
	// (internal/cut): a Kafka listener gets no container, or both join
	// its group and each sees only the partitions it is assigned; a
	// Temporal activity bean is registered on no task queue, or the two
	// take each other's tasks.
	launch, err := cut.Launch(*goBin, *jar, work)
	if err != nil {
		return fmt.Errorf("hybrid: %w", err)
	}
	var javaArgs []string
	javaArgs = append(javaArgs, jvmArgs...)
	javaArgs = append(javaArgs, launch...)
	contextPath := ""
	for _, a := range spring {
		// The Java service is bound to loopback below; the Go binary keeps
		// the stand's own --server.address. Two values would be one
		// comma-separated address that Spring cannot parse.
		if strings.HasPrefix(a, "--server.port=") || strings.HasPrefix(a, "--server.address=") {
			continue
		}
		if v, ok := strings.CutPrefix(a, "--server.servlet.context-path="); ok {
			contextPath = strings.TrimSuffix(v, "/")
		}
		javaArgs = append(javaArgs, a)
	}
	javaArgs = append(javaArgs, "--server.port="+strconv.Itoa(port), "--server.address=127.0.0.1")
	jproc := child.Command(java, javaArgs...)
	// Both services stay in this process's group: whoever runs jago hybrid,
	// the oracle included, signals them and counts them as its own.
	jproc.SameGroup = true
	jproc.Stdout, jproc.Stderr = os.Stdout, os.Stderr
	if err := jproc.Start(); err != nil {
		return fmt.Errorf("hybrid: starting the Java service: %w", err)
	}
	exited := make(chan string, 2)
	statuses := map[string]error{}
	go func() {
		err := jproc.Wait()
		statuses["java"] = err
		exited <- "java"
	}()
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGTERM, os.Interrupt)
	stop := func(p *os.Process) {
		if p != nil {
			_ = p.Signal(syscall.SIGTERM)
		}
	}
	// Wait for the Java service to answer.
	upstream := "http://127.0.0.1:" + strconv.Itoa(port)
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second}
	probe := upstream + contextPath + *ready
	for {
		resp, err := client.Get(probe)
		if err == nil {
			resp.Body.Close()
			break
		}
		select {
		case who := <-exited:
			return fmt.Errorf("hybrid: the %s service exited before it was ready: %v", who, statuses[who])
		case s := <-signals:
			stop(jproc.Process)
			waitExit(exited, 1, shutdownGrace, func() { _ = jproc.Kill() })
			return fmt.Errorf("hybrid: %v before the Java service was ready", s)
		case <-ctx.Done():
			stop(jproc.Process)
			waitExit(exited, 1, shutdownGrace, func() { _ = jproc.Kill() })
			return fmt.Errorf("hybrid: the Java service did not answer %s within %v", probe, *timeout)
		case <-time.After(200 * time.Millisecond):
		}
	}
	gproc := child.Command(*goBin, append(append([]string{}, spring...), "--jago.upstream.url="+upstream)...)
	gproc.SameGroup = true
	gproc.Stdout, gproc.Stderr = os.Stdout, os.Stderr
	if err := gproc.Start(); err != nil {
		stop(jproc.Process)
		waitExit(exited, 1, shutdownGrace, func() { _ = jproc.Kill() })
		return fmt.Errorf("hybrid: starting the Go binary: %w", err)
	}
	go func() {
		err := gproc.Wait()
		statuses["go"] = err
		exited <- "go"
	}()
	var first string
	select {
	case first = <-exited:
		fmt.Fprintf(os.Stderr, "jago hybrid: the %s process exited (%v); stopping the other\n", first, statuses[first])
	case s := <-signals:
		fmt.Fprintf(os.Stderr, "jago hybrid: %v; stopping both\n", s)
	}
	stop(gproc.Process)
	stop(jproc.Process)
	remaining := 2
	if first != "" {
		remaining = 1
	}
	waitExit(exited, remaining, shutdownGrace, func() {
		_ = gproc.Kill()
		_ = jproc.Kill()
	})
	if first != "" {
		if err := statuses[first]; err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				os.RemoveAll(work) // os.Exit skips the deferred removal
				os.Exit(ee.ExitCode())
			}
			return err
		}
	}
	return nil
}

// shutdownGrace is how long a service or a user-invoked build is given
// to exit after SIGTERM or SIGINT before it is killed.
const shutdownGrace = 30 * time.Second

// waitExit waits for n processes to report on exited. If they are still
// running after grace, kill runs. The caller has already asked them to stop.
func waitExit(exited <-chan string, n int, grace time.Duration, kill func()) {
	if n <= 0 {
		return
	}
	timer := time.NewTimer(grace)
	defer timer.Stop()
	for n > 0 {
		select {
		case <-exited:
			n--
		case <-timer.C:
			kill()
			return
		}
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
