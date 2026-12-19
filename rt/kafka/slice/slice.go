// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package slice is the one statement of what rt/kafka models of
// spring-kafka: the configuration keys a converted listener honours and
// the @KafkaListener attributes it supports. The runtime refuses the
// rest at startup; jago try refuses it statically. Both read this
// package, so they cannot disagree.
package slice

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// keys maps each honoured key under spring.kafka (as Boot's binder spells
// it, kebab case) to the values accepted, lower case; nil accepts any.
var keys = map[string][]string{
	"bootstrap-servers":           nil,
	"client-id":                   nil,
	"consumer.bootstrap-servers":  nil,
	"consumer.client-id":          nil,
	"consumer.group-id":           nil,
	"consumer.auto-offset-reset":  {"earliest", "latest", "none"},
	"consumer.max-poll-records":   nil,
	"consumer.enable-auto-commit": {"false"},
	"consumer.key-deserializer":   {"org.apache.kafka.common.serialization.stringdeserializer"},
	"consumer.value-deserializer": {"org.apache.kafka.common.serialization.stringdeserializer"},
	"listener.ack-mode":           {"batch"},
	"listener.concurrency":        {"1"},
	"listener.type":               {"single"},
}

// otherOperations are spring.kafka sections that never reach a consumer:
// the producer, admin client, template, Kafka Streams and retry topics
// belong to other operations and are not judged here.
var otherOperations = []string{"producer.", "admin.", "template.", "streams.", "retry.topic."}

// Base returns key without a list index (bootstrap-servers[0],
// bootstrap-servers.0) and whether it had one.
func Base(key string) (string, bool) {
	if i := strings.LastIndexByte(key, '['); i > 0 && strings.HasSuffix(key, "]") {
		return key[:i], true
	}
	if i := strings.LastIndexByte(key, '.'); i > 0 {
		if _, err := strconv.Atoi(key[i+1:]); err == nil {
			return key[:i], true
		}
	}
	return key, false
}

// Key judges one key below spring.kafka with its value. ok is true when
// the key is honoured with that value or does not concern a consumer;
// otherwise why names the key and what is supported.
func Key(key, value string) (ok bool, why string) {
	if slices.ContainsFunc(otherOperations, func(p string) bool { return strings.HasPrefix(key, p) }) {
		return true, ""
	}
	base, indexed := Base(key)
	vals, known := keys[Canonical(base)]
	if !known {
		return false, "spring.kafka." + key
	}
	if indexed || vals == nil || slices.Contains(vals, strings.ToLower(strings.TrimSpace(value))) {
		return true, ""
	}
	return false, fmt.Sprintf("spring.kafka.%s=%s (supported: %s)", key, value, strings.Join(vals, ", "))
}

// Canonical is a key below spring.kafka in the kebab-case form the keys
// table uses. Boot's binder accepts the same property as listener.ack-mode,
// listener.ackMode, listener.ack_mode or (from SPRING_KAFKA_LISTENER_ACKMODE)
// listener.ackmode; they are one property when they agree with dashes,
// underscores and case removed.
func Canonical(key string) string {
	flat := func(s string) string {
		return strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(s))
	}
	f := flat(key)
	for k := range keys {
		if flat(k) == f {
			return k
		}
	}
	return key
}

// ConsumerKey reports whether a key below spring.kafka is one a
// consumer reads (and so one Key may refuse).
func ConsumerKey(key string) bool {
	return !slices.ContainsFunc(otherOperations, func(p string) bool { return strings.HasPrefix(key, p) })
}

// Attributes lists the @KafkaListener attributes a converted listener
// honours. Every other attribute must keep its default.
var Attributes = []string{"id", "topics", "groupId", "idIsGroup"}

// Defaults are the defaults of the other attributes (spring-kafka 3.3
// and 4.0 agree). A value equal to its default is not a use.
var Defaults = map[string]any{
	"containerFactory":       "",
	"topicPattern":           "",
	"topicPartitions":        []any{},
	"containerGroup":         "",
	"errorHandler":           "",
	"clientIdPrefix":         "",
	"beanRef":                "__listener",
	"concurrency":            "",
	"autoStartup":            "",
	"properties":             []any{},
	"splitIterables":         true,
	"contentTypeConverter":   "",
	"batch":                  "",
	"filter":                 "",
	"info":                   "",
	"containerPostProcessor": "",
}

// StringParameter is the one payload type the slice deserialises.
const StringParameter = "Ljava/lang/String;"
