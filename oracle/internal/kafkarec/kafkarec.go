// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package kafkarec reads what an application produced to a Kafka broker:
// it notes the end of every partition before a case and reads everything
// after it once the case is over.
package kafkarec

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Offsets maps topic → partition → offset.
type Offsets map[string]map[int32]int64

// Broker is the oracle's own connection to the broker.
type Broker struct {
	addr string
	cl   *kgo.Client
	adm  *kadm.Client
}

// Connect opens an admin connection.
func Connect(addr string) (*Broker, error) {
	cl, err := kgo.NewClient(kgo.SeedBrokers(addr), kgo.RequestRetries(3))
	if err != nil {
		return nil, err
	}
	return &Broker{addr: addr, cl: cl, adm: kadm.NewClient(cl)}, nil
}

// Close closes the connection.
func (b *Broker) Close() { b.cl.Close() }

// Ping waits until the broker answers metadata requests.
func (b *Broker) Ping(ctx context.Context) error {
	for {
		pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := b.adm.BrokerMetadata(pctx)
		cancel()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("broker %s: %w (last error: %v)", b.addr, ctx.Err(), err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// CreateTopic creates a topic with replication factor 1.
func (b *Broker) CreateTopic(ctx context.Context, name string, partitions int) error {
	if partitions <= 0 {
		partitions = 1
	}
	resp, err := b.adm.CreateTopics(ctx, int32(partitions), 1, nil, name)
	if err != nil {
		return err
	}
	for _, r := range resp {
		if r.Err != nil {
			return fmt.Errorf("create topic %s: %w", name, r.Err)
		}
	}
	return nil
}

// Ends returns the end offset of every partition of every user topic.
func (b *Broker) Ends(ctx context.Context) (Offsets, error) {
	topics, err := b.adm.ListTopics(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, t := range topics.Sorted() {
		if t.IsInternal || strings.HasPrefix(t.Topic, "_") {
			continue
		}
		names = append(names, t.Topic)
	}
	out := Offsets{}
	if len(names) == 0 {
		return out, nil
	}
	ends, err := b.adm.ListEndOffsets(ctx, names...)
	if err != nil {
		return nil, err
	}
	var firstErr error
	ends.Each(func(o kadm.ListedOffset) {
		if o.Err != nil && firstErr == nil {
			firstErr = fmt.Errorf("end offset %s/%d: %w", o.Topic, o.Partition, o.Err)
			return
		}
		if out[o.Topic] == nil {
			out[o.Topic] = map[int32]int64{}
		}
		out[o.Topic][o.Partition] = o.Offset
	})
	return out, firstErr
}

// Total sums every partition's offset: a cheap fingerprint of "has
// anything been written".
func (o Offsets) Total() int64 {
	var t int64
	for _, parts := range o {
		for _, v := range parts {
			t += v
		}
	}
	return t
}

// Record is one record read back.
type Record struct {
	Topic     string
	Partition int32
	Index     int64 // offset minus the case's start offset
	Key       []byte
	Value     []byte
	Headers   []kgo.RecordHeader
	Timestamp time.Time
}

// ReadSince reads every record written after start (partitions missing
// from start are read from the beginning) up to ends (nil: the ends as
// they are now), in topic, partition and offset order. Every partition
// must be read to its end within limit; a shortfall is an error, never
// a shorter list.
func (b *Broker) ReadSince(ctx context.Context, start, ends Offsets, limit time.Duration) ([]Record, error) {
	if ends == nil {
		var err error
		if ends, err = b.Ends(ctx); err != nil {
			return nil, err
		}
	}
	consume := map[string]map[int32]kgo.Offset{}
	want := 0
	for topic, parts := range ends {
		for p, end := range parts {
			from := start[topic][p]
			if end <= from {
				continue
			}
			if consume[topic] == nil {
				consume[topic] = map[int32]kgo.Offset{}
			}
			consume[topic][p] = kgo.NewOffset().At(from)
			want++
		}
	}
	if want == 0 {
		return nil, nil
	}
	cl, err := kgo.NewClient(kgo.SeedBrokers(b.addr), kgo.ConsumePartitions(consume),
		kgo.FetchIsolationLevel(kgo.ReadCommitted()))
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	var out []Record
	next := map[string]map[int32]int64{}
	for topic, parts := range consume {
		next[topic] = map[int32]int64{}
		for p := range parts {
			next[topic][p] = start[topic][p]
		}
	}
	complete := func() bool {
		for topic, parts := range next {
			for p, n := range parts {
				if n < ends[topic][p] {
					return false
				}
			}
		}
		return true
	}
	deadline := time.Now().Add(limit)
	for !complete() {
		if time.Now().After(deadline) {
			var short []string
			for topic, parts := range next {
				for p, n := range parts {
					if n < ends[topic][p] {
						short = append(short, fmt.Sprintf("%s/%d at %d of %d", topic, p, n, ends[topic][p]))
					}
				}
			}
			sort.Strings(short)
			return nil, fmt.Errorf("reading messages: partitions did not reach their end within %s (timeouts.messagesMax): %s"+
				" (a transactional producer's commit markers also cause this; it is not supported)", limit, strings.Join(short, ", "))
		}
		pctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		fs := cl.PollFetches(pctx)
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for _, fe := range fs.Errors() {
			if fe.Err == context.DeadlineExceeded || fe.Err == context.Canceled {
				continue
			}
			return nil, fmt.Errorf("reading %s/%d: %w", fe.Topic, fe.Partition, fe.Err)
		}
		fs.EachRecord(func(r *kgo.Record) {
			from := start[r.Topic][r.Partition]
			out = append(out, Record{Topic: r.Topic, Partition: r.Partition, Index: r.Offset - from,
				Key: r.Key, Value: r.Value, Headers: r.Headers, Timestamp: r.Timestamp})
			if r.Offset+1 > next[r.Topic][r.Partition] {
				next[r.Topic][r.Partition] = r.Offset + 1
			}
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Topic != b.Topic {
			return a.Topic < b.Topic
		}
		if a.Partition != b.Partition {
			return a.Partition < b.Partition
		}
		return a.Index < b.Index
	})
	return out, nil
}
