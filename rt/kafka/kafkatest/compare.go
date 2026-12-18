// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package kafkatest

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The comparison rt/kafka's tests and the generator's end-to-end test
// run: one implementation of a listener service against a fresh broker,
// judged by what it did (docs/design/kafka.md section 6).

// Outcome is everything a listener run is judged on.
type Outcome struct {
	// Effects are the listener's side effects in order, per listener.
	Effects map[string][]string
	// Committed is each group's committed offset per partition.
	Committed map[string]map[string]int64
}

func (o Outcome) String() string {
	var b strings.Builder
	for _, k := range sortedKeys(o.Effects) {
		fmt.Fprintf(&b, "  effects %s (%d): %s\n", k, len(o.Effects[k]), strings.Join(o.Effects[k], " | "))
	}
	for _, g := range sortedKeys(o.Committed) {
		fmt.Fprintf(&b, "  committed %s: %v\n", g, o.Committed[g])
	}
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Scenario is one case: topics, input records, and the groups whose
// offsets are read.
type Scenario struct {
	Name   string
	Topics map[string]int32
	Input  []Record
	Groups []string
	// args are extra command-line properties for both sides.
	Args []string
	// limit bounds the run (120 s when zero).
	Limit time.Duration
}

// Impl starts one implementation of the fixture against addr and
// returns a process whose standard output carries EFFECT lines.
type Impl func(ctx context.Context, addr string, args []string) (*exec.Cmd, io.ReadCloser, error)

func JVM(jar string) Impl {
	return func(ctx context.Context, addr string, args []string) (*exec.Cmd, io.ReadCloser, error) {
		java := "java"
		if home := os.Getenv("JAVA_HOME"); home != "" {
			java = filepath.Join(home, "bin", "java")
		}
		cmd := exec.CommandContext(ctx, java, append([]string{"-jar", jar,
			"--spring.kafka.bootstrap-servers=" + addr, "--server.port=0", "--server.address=127.0.0.1"}, args...)...)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, nil, err
		}
		cmd.Stderr = cmd.Stdout
		return cmd, out, cmd.Start()
	}
}

// Run plays sc on a fresh broker against one implementation: input
// first, then the service, until every group has committed the end of
// every partition it reads and the effects have been quiet for settle.
func Run(ctx context.Context, sc Scenario, start Impl) (Outcome, string, error) {
	limit := sc.Limit
	if limit == 0 {
		limit = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	b, err := Start(ctx)
	if err != nil {
		return Outcome{}, "", err
	}
	defer b.Close()
	var topics []string
	for name, parts := range sc.Topics {
		if err := b.CreateTopic(ctx, name, parts); err != nil {
			return Outcome{}, "", err
		}
		topics = append(topics, name)
	}
	if err := b.Produce(ctx, sc.Input); err != nil {
		return Outcome{}, "", err
	}
	ends, err := b.EndOffsets(ctx, topics...)
	if err != nil {
		return Outcome{}, "", err
	}
	pctx, pcancel := context.WithCancel(ctx)
	defer pcancel()
	cmd, stdout, err := start(pctx, b.Addr, sc.Args)
	if err != nil {
		return Outcome{}, "", err
	}
	var mu sync.Mutex
	effects := map[string][]string{}
	var log strings.Builder
	last := time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			mu.Lock()
			log.WriteString(line + "\n")
			if rest, ok := strings.CutPrefix(line, "EFFECT "); ok {
				l, v, _ := strings.Cut(rest, " ")
				effects[l] = append(effects[l], v)
				last = time.Now()
			}
			mu.Unlock()
		}
	}()
	stop := func() {
		cmd.Process.Signal(os.Interrupt)
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			cmd.Process.Kill()
			<-done
		}
		cmd.Wait()
	}
	committed := map[string]map[string]int64{}
	const settle = 1500 * time.Millisecond
	for {
		all := true
		for _, g := range sc.Groups {
			c, err := b.Committed(ctx, g)
			if err != nil {
				all = false
				continue
			}
			committed[g] = c
		}
		for k, end := range ends {
			if end == 0 {
				continue
			}
			found := false
			for _, c := range committed {
				if v, ok := c[k]; ok && v >= end {
					found = true
				}
			}
			if !found {
				all = false
			}
		}
		mu.Lock()
		quiet := time.Since(last) > settle
		mu.Unlock()
		if all && quiet {
			break
		}
		select {
		case <-ctx.Done():
			stop()
			mu.Lock()
			defer mu.Unlock()
			return Outcome{}, log.String(), fmt.Errorf("%s: groups did not reach the end %v; committed %v; effects %v", sc.Name, ends, committed, effects)
		case <-time.After(100 * time.Millisecond):
		}
	}
	stop()
	mu.Lock()
	defer mu.Unlock()
	return Outcome{Effects: effects, Committed: committed}, log.String(), nil
}

// Binary starts a generated Go binary the way JVM starts the jar: the
// broker address, an ephemeral loopback HTTP port, then args. dir is its
// working directory.
func Binary(bin, dir string, args ...string) Impl {
	return func(ctx context.Context, addr string, extra []string) (*exec.Cmd, io.ReadCloser, error) {
		cmd := exec.CommandContext(ctx, bin, append(append([]string{
			"--spring.kafka.bootstrap-servers=" + addr, "--server.port=0", "--server.address=127.0.0.1"}, args...), extra...)...)
		cmd.Dir = dir
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, nil, err
		}
		cmd.Stderr = cmd.Stdout
		return cmd, out, cmd.Start()
	}
}
