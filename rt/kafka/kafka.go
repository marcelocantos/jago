// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package kafka runs spring-kafka @KafkaListener methods in Go, on
// franz-go (BSD-3-Clause). It reproduces what Boot's default listener
// container does for a record listener: one consumer per listener in the
// listener's group, String deserialisation, ack mode BATCH (offsets
// committed synchronously after each poll's records), and the
// DefaultErrorHandler's default: a failing record is delivered ten times
// in all (FixedBackOff(0, 9)), then logged and skipped, its offset
// committed; exceptions the handler classifies as fatal are not retried.
//
// Anything outside that is refused by name at startup (ConsumerConfig).
// Design: docs/design/kafka.md. Held to the JVM by jvm_test.go.
package kafka

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/marcelocantos/jago/rt/java"
	rtlog "github.com/marcelocantos/jago/rt/log"
)

// Env is the part of *config.Environment the container reads.
type Env interface {
	Lookup(key string) (string, bool, error)
	Bind(prefix string) (map[string]string, error)
}

// ConsumerConfig is what Boot's KafkaProperties give every listener's
// consumer.
type ConsumerConfig struct {
	BootstrapServers []string
	ClientID         string
	GroupID          string // spring.kafka.consumer.group-id; "" when unset
	AutoOffsetReset  string // earliest, latest (Kafka's default) or none
	MaxPollRecords   int    // 500 unless set
}

// allowed lists the keys under spring.kafka that this package honours,
// with the values it accepts ("" = any). Every other consumer, listener
// or client-wide key is refused by name: it would change what the
// listener does and is not modelled.
var allowed = map[string][]string{
	"bootstrap-servers":           nil,
	"client-id":                   nil,
	"consumer.bootstrap-servers":  nil,
	"consumer.client-id":          nil,
	"consumer.group-id":           nil,
	"consumer.auto-offset-reset":  {"earliest", "latest", "none"},
	"consumer.max-poll-records":   nil,
	"consumer.enable-auto-commit": {"false"},
	"consumer.key-deserializer":   {"org.apache.kafka.common.serialization.StringDeserializer"},
	"consumer.value-deserializer": {"org.apache.kafka.common.serialization.StringDeserializer"},
	"listener.ack-mode":           {"batch"},
	"listener.concurrency":        {"1"},
	"listener.type":               {"single"},
}

// clientWide are spring.kafka sections that do not reach a consumer:
// the producer, admin, template, streams and retry topics belong to
// other operations and are not this package's to judge.
var clientWide = []string{"producer.", "admin.", "template.", "streams.", "retry.topic."}

// ConsumerConfigFrom reads spring.kafka.* as Boot binds it, refusing by
// name every key that is not modelled.
func ConsumerConfigFrom(env Env) (*ConsumerConfig, error) {
	props, err := env.Bind("spring.kafka")
	if err != nil {
		return nil, fmt.Errorf("kafka: spring.kafka: %w", err)
	}
	cfg := &ConsumerConfig{AutoOffsetReset: "latest", MaxPollRecords: 500}
	var refused []string
	lists := map[string][]string{}
	for _, k := range slices.Sorted(mapKeys(props)) {
		v := props[k]
		if slices.ContainsFunc(clientWide, func(p string) bool { return strings.HasPrefix(k, p) }) {
			continue
		}
		base := k
		// A list bound from YAML or indexed properties: bootstrap-servers[0].
		if i := strings.LastIndexByte(k, '['); i > 0 && strings.HasSuffix(k, "]") {
			base = k[:i]
		} else if i := strings.LastIndexByte(k, '.'); i > 0 {
			if _, err := strconv.Atoi(k[i+1:]); err == nil {
				base = k[:i]
			}
		}
		vals, ok := allowed[base]
		if !ok {
			refused = append(refused, "spring.kafka."+k)
			continue
		}
		if base != k {
			lists[base] = append(lists[base], v)
			continue
		}
		if vals != nil && !slices.Contains(vals, strings.ToLower(strings.TrimSpace(v))) {
			refused = append(refused, fmt.Sprintf("spring.kafka.%s=%s (supported: %s)", k, v, strings.Join(vals, ", ")))
			continue
		}
		lists[base] = append(lists[base], v)
	}
	if len(refused) > 0 {
		return nil, fmt.Errorf("kafka: not modelled for a converted listener: %s", strings.Join(refused, "; "))
	}
	split := func(vs []string) []string {
		var out []string
		for _, v := range vs {
			for _, s := range strings.Split(v, ",") {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	}
	cfg.BootstrapServers = split(lists["bootstrap-servers"])
	if s := split(lists["consumer.bootstrap-servers"]); len(s) > 0 {
		cfg.BootstrapServers = s
	}
	if len(cfg.BootstrapServers) == 0 {
		cfg.BootstrapServers = []string{"localhost:9092"}
	}
	first := func(k string) string {
		if v := lists[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	cfg.ClientID = first("client-id")
	if v := first("consumer.client-id"); v != "" {
		cfg.ClientID = v
	}
	cfg.GroupID = first("consumer.group-id")
	if v := first("consumer.auto-offset-reset"); v != "" {
		cfg.AutoOffsetReset = strings.ToLower(v)
	}
	if v := first("consumer.max-poll-records"); v != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 {
			return nil, fmt.Errorf("kafka: spring.kafka.consumer.max-poll-records=%q is not a positive integer", v)
		}
		cfg.MaxPollRecords = n
	}
	return cfg, nil
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// Record is one consumed record, as the container hands it over.
type Record struct {
	Topic     string
	Partition int32
	Offset    int64
	Key       []byte
	Value     []byte // nil for a tombstone
	Headers   []kgo.RecordHeader
	Timestamp time.Time
}

// StringValue is StringDeserializer: the value decoded as UTF-8 the way
// new String(bytes, UTF_8) decodes it, malformed input replaced.
func (r *Record) StringValue() string { return decode(r.Value) }

func decode(b []byte) string {
	i8 := make([]int8, len(b))
	for i, c := range b {
		i8[i] = int8(c)
	}
	return java.StringFromBytes(i8, java.CharsetUTF8)
}

// Listener is one @KafkaListener method in the slice: a single String
// payload parameter on the default container factory.
type Listener struct {
	// ID is the container's id: the annotation's id, or
	// org.springframework.kafka.KafkaListenerEndpointContainer#<n> in
	// registration order. It names the consumer thread.
	ID string
	// GroupID is the annotation's groupId, resolved; "" when absent.
	GroupID string
	// IDIsGroup is the annotation's idIsGroup (true unless set false)
	// with an explicit id: the id is then the group when GroupID is "".
	IDIsGroup  bool
	ExplicitID bool
	Topics     []string
	// OnString is the listener method: called with the deserialised
	// payload on the consumer's logical thread. A Java exception is a
	// panic with a java.Throwable, as translated code throws.
	OnString func(th *java.Thread, payload string)
}

func (l *Listener) group(cfg *ConsumerConfig) (string, error) {
	switch {
	case l.GroupID != "":
		return l.GroupID, nil
	case l.ExplicitID && l.IDIsGroup:
		return l.ID, nil
	case cfg.GroupID != "":
		return cfg.GroupID, nil
	}
	return "", fmt.Errorf("kafka: listener %s: No group.id found in consumer config, container properties, or @KafkaListener annotation; a group.id is required when group management is used", l.ID)
}

// Container is a running listener container.
type Container struct {
	l      *Listener
	cl     *kgo.Client
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

var errLog = rtlog.GetLogger("org.springframework.kafka.listener.DefaultErrorHandler")

// Start starts the listener's consumer. It returns once the client is
// made; partitions are assigned asynchronously, as on the JVM.
func Start(cfg *ConsumerConfig, l *Listener) (*Container, error) {
	if l.OnString == nil {
		return nil, fmt.Errorf("kafka: listener %s has no method", l.ID)
	}
	if len(l.Topics) == 0 {
		return nil, fmt.Errorf("kafka: listener %s has no topics", l.ID)
	}
	group, err := l.group(cfg)
	if err != nil {
		return nil, err
	}
	reset := kgo.NewOffset().AtEnd()
	switch cfg.AutoOffsetReset {
	case "earliest":
		reset = kgo.NewOffset().AtStart()
	case "none":
		reset = kgo.NoResetOffset()
	}
	opts := []kgo.Opt{
		kgo.SeedBrokers(cfg.BootstrapServers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(l.Topics...),
		kgo.ConsumeResetOffset(reset),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	}
	if cfg.ClientID != "" {
		opts = append(opts, kgo.ClientID(cfg.ClientID))
	}
	cl, err := kgo.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("kafka: listener %s: %w", l.ID, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Container{l: l, cl: cl, cancel: cancel, done: make(chan struct{})}
	th := java.NewThread(ctx, l.ID+"-0-C-1")
	go func() {
		defer close(c.done)
		unbind := java.Bind(th)
		defer unbind()
		c.err = c.loop(ctx, th, cfg.MaxPollRecords)
	}()
	return c, nil
}

// Stop stops polling after the record in hand, commits what was
// processed and leaves the group, as the container's stop does.
func (c *Container) Stop() error {
	c.cancel()
	<-c.done
	c.cl.LeaveGroup()
	c.cl.Close()
	return c.err
}

func (c *Container) loop(ctx context.Context, th *java.Thread, max int) error {
	for {
		fetches := c.cl.PollRecords(ctx, max)
		if ctx.Err() != nil || fetches.IsClientClosed() {
			c.cl.AllowRebalance()
			return nil
		}
		fetches.EachError(func(topic string, p int32, err error) {
			if !errors.Is(err, context.Canceled) {
				rtlog.GetLogger("org.springframework.kafka.listener.KafkaMessageListenerContainer").
					Log(rtlog.Error, "Consumer exception on {}-{}: {}", []any{topic, p, err.Error()})
			}
		})
		var stopped bool
		pending := map[string]map[int32]kgo.EpochOffset{}
		fetches.EachRecord(func(r *kgo.Record) {
			if stopped {
				return
			}
			c.deliver(th, &Record{Topic: r.Topic, Partition: r.Partition, Offset: r.Offset,
				Key: r.Key, Value: r.Value, Headers: r.Headers, Timestamp: r.Timestamp})
			if pending[r.Topic] == nil {
				pending[r.Topic] = map[int32]kgo.EpochOffset{}
			}
			pending[r.Topic][r.Partition] = kgo.EpochOffset{Epoch: r.LeaderEpoch, Offset: r.Offset + 1}
			// Stop takes effect between records, as the container's
			// isRunning check between records does.
			stopped = ctx.Err() != nil
		})
		// Ack mode BATCH: commit everything this poll returned, synchronously.
		if err := c.commit(pending); err != nil {
			rtlog.GetLogger("org.springframework.kafka.listener.KafkaMessageListenerContainer").
				Log(rtlog.Error, "Commit failed: {}", []any{err.Error()})
		}
		c.cl.AllowRebalance()
		if stopped {
			return nil
		}
	}
}

// commit commits offsets synchronously, as commitSync does.
func (c *Container) commit(offsets map[string]map[int32]kgo.EpochOffset) error {
	if len(offsets) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var failed error
	c.cl.CommitOffsetsSync(ctx, offsets, func(_ *kgo.Client, _ *kmsg.OffsetCommitRequest, resp *kmsg.OffsetCommitResponse, err error) {
		if err != nil {
			failed = err
			return
		}
		for _, t := range resp.Topics {
			for _, p := range t.Partitions {
				if e := kerr.ErrorForCode(p.ErrorCode); e != nil {
					failed = fmt.Errorf("%s-%d: %w", t.Topic, p.Partition, e)
				}
			}
		}
	})
	return failed
}

// Attempts is DefaultErrorHandler's default: FixedBackOff(0, 9), so one
// delivery and nine retries.
const Attempts = 10

// deliver runs the listener on one record under the default error
// handler. It returns when the record succeeded or was recovered.
func (c *Container) deliver(th *java.Thread, r *Record) {
	for attempt := 1; ; attempt++ {
		failure, fatal := c.invoke(th, r)
		if failure == nil {
			return
		}
		if fatal || attempt >= Attempts {
			max := Attempts - 1
			if fatal {
				max = 0
			}
			errLog.Log(rtlog.Error, "Backoff FixedBackOff{interval=0, currentAttempts={}, maxAttempts={}} exhausted for {}-{}@{}",
				[]any{strconv.Itoa(attempt), strconv.Itoa(max), r.Topic, strconv.Itoa(int(r.Partition)), strconv.FormatInt(r.Offset, 10), failure})
			return
		}
	}
}

// failure is a delivery that threw: the Java throwable, or a failure of
// the container's own (a payload the parameter cannot take).
type failure = any

// invoke runs the listener once. It reports the failure, if any, and
// whether the DefaultErrorHandler classifies it as fatal (not retried).
func (c *Container) invoke(th *java.Thread, r *Record) (f failure, fatal bool) {
	if r.Value == nil {
		// A tombstone: KafkaNull cannot bind to a required String
		// payload; spring-messaging throws MethodArgumentNotValidException,
		// a MethodArgumentResolutionException, which is fatal.
		return "MethodArgumentNotValidException: Payload value must not be empty", true
	}
	payload := r.StringValue()
	defer func() {
		if p := recover(); p != nil {
			t := java.Caught(p)
			if t == nil {
				// Not a Java exception: a Go-level failure in the
				// runtime or a stub. Never swallowed.
				panic(p)
			}
			f, fatal = t, fatalCause(t)
		}
	}()
	c.l.OnString(th, payload)
	return nil, false
}

// fatalCause is the DefaultErrorHandler's default classification as
// translated code can raise it: the exception or any cause is a
// ClassCastException or NoSuchMethodException. (The framework's own
// fatal types, DeserializationException and the conversion and
// argument-resolution exceptions, are raised by the container, not by
// listener code.)
func fatalCause(t java.Throwable) bool {
	seen := map[java.Throwable]bool{}
	for ; t != nil && !seen[t]; t = t.GetCause() {
		seen[t] = true
		switch t.Self().(type) {
		case interface {
			As_ClassCastException() *java.ClassCastException
		}:
			return true
		}
		if n := t.Class_().GetName(); n == "java.lang.NoSuchMethodException" {
			return true
		}
	}
	return false
}

// Registry holds the listeners a generated application starts after its
// context is ready, and stops them at shutdown.
type Registry struct {
	mu         sync.Mutex
	containers []*Container
}

// StartAll starts every listener; on a failure it stops those started.
func (reg *Registry) StartAll(env Env, ls []*Listener) error {
	if len(ls) == 0 {
		return nil
	}
	cfg, err := ConsumerConfigFrom(env)
	if err != nil {
		return err
	}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	for _, l := range ls {
		c, err := Start(cfg, l)
		if err != nil {
			for _, s := range reg.containers {
				s.Stop()
			}
			reg.containers = nil
			return err
		}
		reg.containers = append(reg.containers, c)
	}
	return nil
}

// StopAll stops every container, in reverse start order.
func (reg *Registry) StopAll() error {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	var errs []error
	for i := len(reg.containers) - 1; i >= 0; i-- {
		errs = append(errs, reg.containers[i].Stop())
	}
	reg.containers = nil
	return errors.Join(errs...)
}
