// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package kafka

import (
	"reflect"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/config"
)

func env(t *testing.T, args ...string) *config.Environment {
	t.Helper()
	e, err := config.Load(&config.Args{Dir: t.TempDir(), Args: args})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestConsumerConfigDefaults(t *testing.T) {
	cfg, err := ConsumerConfigFrom(env(t))
	if err != nil {
		t.Fatal(err)
	}
	want := &ConsumerConfig{BootstrapServers: []string{"localhost:9092"}, AutoOffsetReset: "latest", MaxPollRecords: 500}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}

func TestConsumerConfigReadsBootKeys(t *testing.T) {
	cfg, err := ConsumerConfigFrom(env(t,
		"--spring.kafka.bootstrap-servers=a:1,b:2",
		"--spring.kafka.consumer.group-id=g",
		"--spring.kafka.consumer.auto-offset-reset=EARLIEST",
		"--spring.kafka.consumer.max-poll-records=7",
		"--spring.kafka.producer.acks=all", // another operation's
		"--spring.kafka.listener.ack-mode=BATCH",
	))
	if err != nil {
		t.Fatal(err)
	}
	want := &ConsumerConfig{BootstrapServers: []string{"a:1", "b:2"}, GroupID: "g", AutoOffsetReset: "earliest", MaxPollRecords: 7}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
	cfg, err = ConsumerConfigFrom(env(t, "--spring.kafka.bootstrap-servers=a:1", "--spring.kafka.consumer.bootstrap-servers=c:3"))
	if err != nil || !reflect.DeepEqual(cfg.BootstrapServers, []string{"c:3"}) {
		t.Fatalf("consumer.bootstrap-servers does not win: %v %v", cfg, err)
	}
}

// Every key that changes what the listener does and is not modelled is
// refused by its name.
func TestConsumerConfigRefusesByName(t *testing.T) {
	for _, arg := range []string{
		"--spring.kafka.listener.ack-mode=MANUAL",
		"--spring.kafka.listener.concurrency=3",
		"--spring.kafka.listener.type=batch",
		"--spring.kafka.consumer.enable-auto-commit=true",
		"--spring.kafka.consumer.value-deserializer=org.springframework.kafka.support.serializer.JsonDeserializer",
		"--spring.kafka.consumer.isolation-level=read-committed",
		"--spring.kafka.properties.security.protocol=SSL",
		"--spring.kafka.security.protocol=SSL",
		"--spring.kafka.consumer.properties.spring.json.trusted.packages=*",
	} {
		_, err := ConsumerConfigFrom(env(t, arg))
		key := strings.TrimPrefix(strings.SplitN(arg, "=", 2)[0], "--")
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: got %v, want a refusal naming %s", arg, err, key)
		}
	}
}

func TestGroupResolution(t *testing.T) {
	cfg := &ConsumerConfig{GroupID: "default"}
	for _, c := range []struct {
		l    Listener
		want string
	}{
		{Listener{ID: "x#0", IDIsGroup: true}, "default"},
		{Listener{ID: "mine", ExplicitID: true, IDIsGroup: true}, "mine"},
		{Listener{ID: "mine", ExplicitID: true, IDIsGroup: false}, "default"},
		{Listener{ID: "mine", ExplicitID: true, IDIsGroup: true, GroupID: "g"}, "g"},
	} {
		if got, err := c.l.group(cfg); err != nil || got != c.want {
			t.Errorf("%+v: %q %v, want %q", c.l, got, err, c.want)
		}
	}
	if _, err := (&Listener{ID: "x#0"}).group(&ConsumerConfig{}); err == nil || !strings.Contains(err.Error(), "No group.id found") {
		t.Errorf("no group: %v", err)
	}
}

func TestDecodeIsJavas(t *testing.T) {
	// x, two malformed bytes, y, a truncated sequence, z, an emoji: the
	// JVM decodes it to 8 UTF-16 units (TestListenerMatchesJVM records it).
	s := decode([]byte("x\xff\xfey\xc3z\xf0\x9f\x98\x80"))
	if s != "x��y�z\U0001F600" {
		t.Fatalf("%q", s)
	}
}

// Boot's relaxed names are one property: the environment variable form
// is honoured and refused like the kebab-case one.
func TestConsumerConfigRelaxedNames(t *testing.T) {
	e, err := config.Load(&config.Args{Dir: t.TempDir(), Environ: []string{
		"SPRING_KAFKA_CONSUMER_GROUPID=env-group", "SPRING_KAFKA_LISTENER_ACKMODE=batch"}})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ConsumerConfigFrom(e)
	if err != nil || cfg.GroupID != "env-group" {
		t.Fatalf("%+v %v", cfg, err)
	}
	e, err = config.Load(&config.Args{Dir: t.TempDir(), Environ: []string{"SPRING_KAFKA_LISTENER_ACKMODE=record"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ConsumerConfigFrom(e); err == nil || !strings.Contains(err.Error(), "ackmode=record") {
		t.Fatalf("want a refusal of ack mode record: %v", err)
	}
}
