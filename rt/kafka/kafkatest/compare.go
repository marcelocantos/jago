// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package kafkatest

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/internal/child"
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
	// WhenStable produces the input only once the services' groups are
	// stable (RunSides), instead of before they start.
	WhenStable bool
}

// Impl starts one implementation of the fixture against addr and
// returns a process whose standard output carries EFFECT lines.
type Impl func(ctx context.Context, addr string, args []string) (*child.Cmd, io.ReadCloser, error)

func JVM(jar string) Impl { return JVMLaunch([]string{"-jar", jar}) }

// JVMLaunch starts the JVM with launch (what follows the java command
// up to the application's own arguments: "-jar app.jar", or a class
// path and main class as internal/cut builds them).
func JVMLaunch(launch []string) Impl {
	return func(ctx context.Context, addr string, args []string) (*child.Cmd, io.ReadCloser, error) {
		java := "java"
		if home := os.Getenv("JAVA_HOME"); home != "" {
			java = filepath.Join(home, "bin", "java")
		}
		cmd := child.CommandContext(ctx, java, append(append(append([]string{}, launch...),
			"--spring.kafka.bootstrap-servers="+addr, "--server.port=0", "--server.address=127.0.0.1"), args...)...)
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
	m, logs, err := RunSides(ctx, sc, map[string]Impl{"": start})
	return Outcome{Effects: m.Effects[""], Committed: m.Committed}, logs[""], err
}

// Mixed is what several services sharing one broker did: each side's
// effects, and the groups' committed offsets.
type Mixed struct {
	Effects   map[string]map[string][]string
	Committed map[string]map[string]int64
	// Members is each group's member count when the input was produced
	// (Scenario.WhenStable).
	Members map[string]int
}

// RunSides plays sc with several services at once on one broker, each
// side's standard output read on its own: a hybrid deployment's Java
// service and Go binary, judged by which of them handled each record.
func RunSides(ctx context.Context, sc Scenario, sides map[string]Impl) (Mixed, map[string]string, error) {
	limit := sc.Limit
	if limit == 0 {
		limit = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	logs := map[string]string{}
	b, err := Start(ctx)
	if err != nil {
		return Mixed{}, logs, err
	}
	defer b.Close()
	var topics []string
	for name, parts := range sc.Topics {
		if err := b.CreateTopic(ctx, name, parts); err != nil {
			return Mixed{}, logs, err
		}
		topics = append(topics, name)
	}
	if !sc.WhenStable {
		if err := b.Produce(ctx, sc.Input); err != nil {
			return Mixed{}, logs, err
		}
	}
	pctx, pcancel := context.WithCancel(ctx)
	defer pcancel()
	var mu sync.Mutex
	effects := map[string]map[string][]string{}
	logb := map[string]*strings.Builder{}
	last := time.Now()
	type proc struct {
		cmd  *child.Cmd
		done chan struct{}
	}
	var procs []proc
	stop := func() {
		for _, p := range procs {
			p.cmd.Process.Signal(os.Interrupt)
		}
		for _, p := range procs {
			select {
			case <-p.done:
			case <-time.After(15 * time.Second):
				p.cmd.Kill()
				<-p.done
			}
			p.cmd.Wait()
		}
		mu.Lock()
		for k, l := range logb {
			logs[k] = l.String()
		}
		mu.Unlock()
	}
	for _, side := range sortedKeys(sides) {
		cmd, stdout, err := sides[side](pctx, b.Addr, sc.Args)
		if err != nil {
			stop()
			return Mixed{}, logs, err
		}
		effects[side] = map[string][]string{}
		logb[side] = &strings.Builder{}
		done := make(chan struct{})
		procs = append(procs, proc{cmd, done})
		go func() {
			defer close(done)
			s := bufio.NewScanner(stdout)
			s.Buffer(make([]byte, 1<<20), 1<<20)
			for s.Scan() {
				line := s.Text()
				mu.Lock()
				logb[side].WriteString(line + "\n")
				if rest, ok := strings.CutPrefix(line, "EFFECT "); ok {
					l, v, _ := strings.Cut(rest, " ")
					effects[side][l] = append(effects[side][l], v)
					last = time.Now()
				}
				mu.Unlock()
			}
		}()
	}
	var members map[string]int
	if sc.WhenStable {
		// Every consumer has joined and the groups have settled before
		// any record exists, so a consumer that should not be there gets
		// its share of the partitions and shows in the effects.
		// A JVM joins within about 10 s (measured); a group that has
		// no member by 45 s never will.
		mctx, mcancel := context.WithTimeout(ctx, 45*time.Second)
		members, err = b.Members(mctx, sc.Groups, 3*time.Second)
		mcancel()
		if err != nil {
			stop()
			return Mixed{}, logs, fmt.Errorf("%s: %w", sc.Name, err)
		}
		if err := b.Produce(ctx, sc.Input); err != nil {
			stop()
			return Mixed{}, logs, err
		}
		mu.Lock()
		last = time.Now()
		mu.Unlock()
	}
	ends, err := b.EndOffsets(ctx, topics...)
	if err != nil {
		stop()
		return Mixed{}, logs, err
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
			return Mixed{}, logs, fmt.Errorf("%s: groups did not reach the end %v; committed %v; effects %v", sc.Name, ends, committed, effects)
		case <-time.After(100 * time.Millisecond):
		}
	}
	stop()
	mu.Lock()
	defer mu.Unlock()
	return Mixed{Effects: effects, Committed: committed, Members: members}, logs, nil
}

// Binary starts a generated Go binary the way JVM starts the jar: the
// broker address, an ephemeral loopback HTTP port, then args. dir is its
// working directory.
func Binary(bin, dir string, args ...string) Impl {
	return func(ctx context.Context, addr string, extra []string) (*child.Cmd, io.ReadCloser, error) {
		cmd := child.CommandContext(ctx, bin, append(append([]string{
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
