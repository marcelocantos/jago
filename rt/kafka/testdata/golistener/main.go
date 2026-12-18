// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command golistener is the Go side of TestListenerMatchesJVM: the
// fixture's Listeners.java written against rt/kafka the way generated code
// calls it (configuration through rt/config from the fixture's own
// application.properties and the command line, the listener bodies as
// translated code behaves: Java exceptions are panics). It stands in for
// the generator's output until the end-to-end build test runs the real one.
//
// JAGO_KAFKA_SEED selects a seeded fault, so the test can show the
// comparison catches it.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/kafka"
)

func main() {
	res := os.Args[1]
	env, err := config.Load(&config.Args{Dir: ".", Classpath: os.DirFS(res), Environ: os.Environ(), Args: os.Args[2:]})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	seed := os.Getenv("JAGO_KAFKA_SEED")
	get := func(k string) string { v, _ := env.Get(k); return v }
	text := &kafka.Listener{
		ID:        "org.springframework.kafka.KafkaListenerEndpointContainer#0",
		IDIsGroup: true,
		Topics:    []string{get("fixture.text-topic")},
		OnString: func(th *java.Thread, payload string) {
			fmt.Printf("EFFECT text %s len=%d hash=%d\n", payload, java.StringLength(payload), java.StringHashCode(payload))
			if java.StringStartsWith(payload, "fail") {
				panic(java.NewIllegalStateException("refused " + payload))
			}
			if java.StringStartsWith(payload, "cast") {
				panic(java.New1((*java.ClassCastException).InitM, "class java.lang.String cannot be cast to class java.lang.Integer"))
			}
			if java.StringStartsWith(payload, "wrapped") {
				cause := java.New1((*java.ClassCastException).InitM, "inner")
				panic(java.New2((*java.RuntimeException).InitMC, "outer", java.Throwable(cause)))
			}
		},
	}
	orders := &kafka.Listener{
		ID:        "org.springframework.kafka.KafkaListenerEndpointContainer#1",
		IDIsGroup: true,
		GroupID:   get("fixture.orders-group"),
		Topics:    []string{"orders"},
		OnString: func(th *java.Thread, payload string) {
			var o struct {
				ID       string `json:"id"`
				Quantity int32  `json:"quantity"`
			}
			if err := json.Unmarshal([]byte(payload), &o); err != nil {
				panic(java.New1((*java.RuntimeException).InitM, "JsonParseException: "+err.Error()))
			}
			fmt.Printf("EFFECT order %s %d\n", o.ID, o.Quantity)
			if o.Quantity < 0 {
				panic(java.NewIllegalArgumentException("negative quantity " + o.ID))
			}
		},
	}
	switch seed {
	case "group":
		// The annotation's groupId ignored: the default group is used.
		orders.GroupID = ""
	case "topic":
		// The placeholder resolved from the wrong property.
		text.Topics = []string{strings.TrimSuffix(get("fixture.text-topic"), "t") + "s"}
	}
	var reg kafka.Registry
	if err := reg.StartAll(seeded(env, seed), []*kafka.Listener{text, orders}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	if err := reg.StopAll(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// seeded wraps env for faults that live in the configuration read.
func seeded(env *config.Environment, seed string) kafka.Env {
	if seed == "reset" {
		return resetLatest{env}
	}
	return env
}

// resetLatest drops spring.kafka.consumer.auto-offset-reset.
type resetLatest struct{ *config.Environment }

func (r resetLatest) Bind(prefix string) (map[string]string, error) {
	m, err := r.Environment.Bind(prefix)
	delete(m, "consumer.auto-offset-reset")
	return m, err
}
