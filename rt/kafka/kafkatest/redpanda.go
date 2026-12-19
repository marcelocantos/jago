// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package kafkatest starts a throwaway Redpanda broker for rt/kafka's
// tests and reads what a consumer group did on it.
//
// Every container carries the label jago-kafka and its owner's pid, and
// each start removes the containers whose owner has gone, so a test run
// killed before Close (a timeout, a cancelled cv job) leaves nothing
// behind past the next run.
package kafkatest

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/marcelocantos/jago/internal/child"
)

const (
	// Label marks every container this package starts.
	Label = "jago-kafka"
	// OwnerLabel carries the pid of the process that started it.
	OwnerLabel = "jago-kafka.owner-pid"
	// Image is the broker the fixtures are recorded against; the oracle
	// uses the same one.
	Image = "docker.redpanda.com/redpandadata/redpanda:v24.3.6"
)

// Broker is one running Redpanda container.
type Broker struct {
	ID   string
	Addr string // host:port, advertised as such
	cl   *kgo.Client
	Adm  *kadm.Client
}

// Start runs a fresh broker on a free 127.0.0.1 port and waits until it
// answers.
func Start(ctx context.Context) (*Broker, error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil, fmt.Errorf("kafkatest: docker is required: %w", err)
	}
	sweepStale(ctx)
	var lastErr error
	for range 3 {
		port, err := freePort()
		if err != nil {
			return nil, err
		}
		addr := "127.0.0.1:" + strconv.Itoa(port)
		out, err := child.CommandContext(ctx, "docker", "run", "-d", "--rm",
			"--label", Label, "--label", OwnerLabel+"="+strconv.Itoa(os.Getpid()),
			"-p", fmt.Sprintf("%s:9092", addr), Image,
			"redpanda", "start", "--mode", "dev-container", "--smp", "1", "--memory", "1G",
			"--overprovisioned", "--node-id", "0", "--check=false",
			"--kafka-addr", "PLAINTEXT://0.0.0.0:9092",
			"--advertise-kafka-addr", "PLAINTEXT://"+addr).CombinedOutput()
		if err != nil {
			lastErr = fmt.Errorf("docker run: %v: %s", err, out)
			continue
		}
		b := &Broker{ID: strings.TrimSpace(string(out)), Addr: addr}
		if err := b.connect(ctx); err != nil {
			b.Close()
			return nil, err
		}
		return b, nil
	}
	return nil, lastErr
}

func (b *Broker) connect(ctx context.Context) error {
	cl, err := kgo.NewClient(kgo.SeedBrokers(b.Addr))
	if err != nil {
		return err
	}
	b.cl, b.Adm = cl, kadm.NewClient(cl)
	deadline := time.Now().Add(60 * time.Second)
	for {
		pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := b.Adm.BrokerMetadata(pctx)
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return fmt.Errorf("kafkatest: broker %s did not answer: %v", b.Addr, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Close removes the container.
func (b *Broker) Close() {
	if b.cl != nil {
		b.cl.Close()
	}
	child.Command("docker", "rm", "-f", "-v", b.ID).Run()
}

// CreateTopic creates a topic with replication factor 1.
func (b *Broker) CreateTopic(ctx context.Context, name string, partitions int32) error {
	res, err := b.Adm.CreateTopics(ctx, partitions, 1, nil, name)
	if err != nil {
		return err
	}
	return res.Error()
}

// Record is one input message.
type Record struct {
	Topic     string
	Partition int32
	Key       string
	Value     string
	Null      bool // a tombstone: no value at all
	Headers   map[string]string
}

// Produce writes records synchronously, in order, to their partitions.
func (b *Broker) Produce(ctx context.Context, recs []Record) error {
	cl, err := kgo.NewClient(kgo.SeedBrokers(b.Addr), kgo.RecordPartitioner(kgo.ManualPartitioner()))
	if err != nil {
		return err
	}
	defer cl.Close()
	for _, r := range recs {
		kr := &kgo.Record{Topic: r.Topic, Partition: r.Partition}
		if !r.Null {
			kr.Value = []byte(r.Value)
		}
		if r.Key != "" {
			kr.Key = []byte(r.Key)
		}
		for k, v := range r.Headers {
			kr.Headers = append(kr.Headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
		}
		if err := cl.ProduceSync(ctx, kr).FirstErr(); err != nil {
			return err
		}
	}
	return nil
}

// Committed returns the group's committed offsets as topic/partition → offset.
func (b *Broker) Committed(ctx context.Context, group string) (map[string]int64, error) {
	offs, err := b.Adm.FetchOffsets(ctx, group)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	offs.Each(func(o kadm.OffsetResponse) {
		out[fmt.Sprintf("%s-%d", o.Topic, o.Partition)] = o.At
	})
	return out, nil
}

// EndOffsets returns each partition's end offset of topics.
func (b *Broker) EndOffsets(ctx context.Context, topics ...string) (map[string]int64, error) {
	ends, err := b.Adm.ListEndOffsets(ctx, topics...)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	ends.Each(func(o kadm.ListedOffset) {
		out[fmt.Sprintf("%s-%d", o.Topic, o.Partition)] = o.Offset
	})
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

// sweepStale removes containers this package started whose owner is gone.
func sweepStale(ctx context.Context) {
	out, err := child.CommandContext(ctx, "docker", "ps", "-a", "--filter", "label="+Label,
		"--format", `{{.ID}} {{.Label "`+OwnerLabel+`"}}`).Output()
	if err != nil {
		return
	}
	var dead []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		if pid, err := strconv.Atoi(f[1]); err == nil && !processAlive(pid) {
			dead = append(dead, f[0])
		}
	}
	if len(dead) > 0 {
		child.CommandContext(ctx, "docker", append([]string{"rm", "-f", "-v"}, dead...)...).Run()
	}
}

func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// Members returns each group's member count once every group is Stable
// with at least one member and has stayed so for hold: the consumers
// that will take part have joined and rebalancing has ended.
func (b *Broker) Members(ctx context.Context, groups []string, hold time.Duration) (map[string]int, error) {
	var since time.Time
	var last map[string]int
	for {
		gs, err := b.Adm.DescribeGroups(ctx, groups...)
		stable := err == nil
		counts := map[string]int{}
		for _, g := range groups {
			d, ok := gs[g]
			if !ok || d.Err != nil || d.State != "Stable" || len(d.Members) == 0 {
				stable = false
				continue
			}
			counts[g] = len(d.Members)
		}
		switch {
		case !stable:
			since = time.Time{}
		case since.IsZero() || !reflect.DeepEqual(counts, last):
			since = time.Now()
		case time.Since(since) >= hold:
			return counts, nil
		}
		last = counts
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("groups %v not stable: last seen %v", groups, last)
		case <-time.After(200 * time.Millisecond):
		}
	}
}
